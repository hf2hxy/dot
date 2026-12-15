package live

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dot/internal/document"
)

func init() { UseLoopback() }

// side is one person's app: their session, notebook and tracker, run as
// the UI goroutine would.
type side struct {
	s  *Session
	tr *Tracker
}

func (sd *side) frame(t *testing.T) {
	t.Helper()
	in := sd.s.Take()
	st, _ := sd.s.State()
	rejoin := false
	for _, m := range in {
		rejoin = rejoin || m.T == "snapshot" && sd.tr != nil
	}
	var pending []Msg // edits made while the host changed
	switch {
	case rejoin:
		pending = append(sd.s.Recent(), sd.tr.Changes()...)
	case sd.tr != nil && st != Moving:
		sd.s.Send(sd.tr.Changes()...)
	}
	for _, m := range in {
		if m.T == "snapshot" {
			dir := t.TempDir()
			d, err := document.LoadDott(m.Data, filepath.Join(dir, "live.dott"))
			if err != nil {
				t.Fatal(err)
			}
			a := NewAssets(dir)
			a.Share(d)
			sd.tr = NewTrackerFrom(d, a, m.Hashes)
			for _, p := range pending {
				sd.tr.Apply(p)
			}
			sd.s.Send(pending...)
			continue
		}
		if sd.tr != nil {
			sd.tr.Apply(m)
		}
	}
	if sd.s.Hosting() {
		if ids := sd.s.Waiting(); len(ids) > 0 {
			sd.s.Send(sd.tr.Changes()...)
			hashes, snap := sd.tr.Hashes(), sd.tr.Doc.Snapshot()
			sd.tr.Assets.Share(sd.tr.Doc)
			go func() { // packed off the UI goroutine, as the app does
				var buf bytes.Buffer
				document.SaveDott(&buf, snap, nil)
				sd.s.Admit(ids, Msg{T: "snapshot", Data: buf.Bytes(), Hashes: hashes, Title: sd.s.Title})
			}()
		}
	}
}

func until(t *testing.T, what string, sides []*side, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("gave up waiting: " + what)
		}
		for _, sd := range sides {
			sd.frame(t)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func strokes(tr *Tracker) int {
	if tr == nil {
		return -1
	}
	return len(tr.Doc.Pages[0].TopLayer().Items)
}

func TestThreePeopleOverWebRTC(t *testing.T) {
	ann := Person{ID: "ann", Name: "Ann Lee", Email: "ann@example.com"}
	bob := Person{ID: "bob", Name: "Bob", Email: "bob@example.com"}
	cat := Person{ID: "cat", Name: "Cat", Email: "cat@example.com"}
	srv := NewLocal()
	ctx := context.Background()

	d := document.New()
	add(d.Pages[0], stroke(1))
	big := filepath.Join(t.TempDir(), "scan.png") // a big background: it goes in pieces
	os.WriteFile(big, bytes.Repeat([]byte("0123456789abcdef"), 200_000), 0o600)
	d.Pages[0].Background = document.Background{Type: "pixmap", ImagePath: big}
	hs, err := Open(ctx, ann, "Physics", srv.As(ann), nil)
	if err != nil {
		t.Fatal(err)
	}
	host := &side{s: hs, tr: NewTracker(d, NewAssets(t.TempDir()))}
	defer host.s.End()
	code := hs.Code()

	// A wrong code finds nothing.
	eve := Person{ID: "eve", Name: "Eve", Email: "eve@example.com"}
	if _, err := JoinCode(ctx, eve, "NOPE-NOPE", srv.As(eve), nil); err == nil {
		t.Fatal("joined with a wrong code")
	}

	join := func(p Person) *side {
		s, err := JoinCode(ctx, p, code, srv.As(p), nil)
		if err != nil {
			t.Fatal(err)
		}
		if s.Code() != code || s.Title != "Physics" {
			t.Errorf("joined %q %q", s.Code(), s.Title)
		}
		return &side{s: s}
	}
	b := join(bob)
	all := []*side{host, b}
	until(t, "bob gets the notebook", all, func() bool { return strokes(b.tr) == 1 })
	if got, _ := os.ReadFile(b.tr.Doc.Pages[0].Background.ImagePath); len(got) != 3_200_000 {
		t.Fatalf("bob's copy of the background: %d bytes", len(got))
	}
	c := join(cat)
	all = append(all, c)
	until(t, "cat gets the notebook", all, func() bool { return strokes(c.tr) == 1 })
	if b.s.needsServer() || c.s.needsServer() {
		t.Error("guests who are in still ask the server")
	}

	// Everyone draws; everyone sees all of it (bob's and cat's pass
	// through the host).
	add(host.tr.Doc.Pages[0], stroke(100))
	add(b.tr.Doc.Pages[0], stroke(200))
	add(c.tr.Doc.Pages[0], stroke(300))
	until(t, "everyone has four strokes", all, func() bool {
		return strokes(host.tr) == 4 && strokes(b.tr) == 4 && strokes(c.tr) == 4
	})

	// Who's here, with colours told apart.
	until(t, "bob sees three people", all, func() bool { return len(b.s.People()) == 3 })
	seen := map[int]bool{}
	for _, p := range b.s.People() {
		if seen[p.Color] {
			t.Errorf("two people share colour %d: %+v", p.Color, b.s.People())
		}
		seen[p.Color] = true
	}

	// Cursors reach the others.
	c.s.Send(Msg{T: "cursor", Page: c.tr.Doc.Pages[0].ID, X: 50, Y: 60})
	until(t, "bob sees cat's pointer", all, func() bool { _, ok := b.s.Cursors()["cat"]; return ok })

	// The host leaves; the others carry on. Bob joined first: he hosts now,
	// and Cat reconnects to him. What Cat draws meanwhile isn't lost.
	host.s.Leave()
	add(c.tr.Doc.Pages[0], stroke(400))
	until(t, "bob hosts", all, func() bool { return b.s.Hosting() })
	until(t, "cat is back, with bob", all, func() bool {
		st, _ := c.s.State()
		return st == Live && c.s.Host().ID == "bob"
	})
	until(t, "everyone has cat's stroke", all, func() bool { return strokes(b.tr) == 5 && strokes(c.tr) == 5 })
	add(b.tr.Doc.Pages[0], stroke(500))
	until(t, "cat sees bob's", all, func() bool { return strokes(c.tr) == 6 })
	for _, p := range c.s.People() {
		if p.ID == "ann" {
			t.Error("ann is still listed")
		}
	}

	// Bob ends it: Cat is told.
	b.s.End()
	until(t, "cat sees it end", all, func() bool { st, _ := c.s.State(); return st == Ended })
	if _, why := c.s.State(); why != "Bob ended the session" {
		t.Errorf("why: %q", why)
	}
}

// Without a room that uses dot!'s server, nothing asks it anything.
func TestNoRoomNoRequests(t *testing.T) {
	if usesServer() {
		t.Fatal("a room is open before any test opened one")
	}
	ann := Person{ID: "ann", Name: "Ann", Email: "ann@example.com"}
	s, err := Open(context.Background(), ann, "x", NewLocal().As(ann), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.End()
	polling.Lock()
	on := polling.on
	polling.Unlock()
	if on || usesServer() {
		t.Error("polling the server for a room that doesn't use it")
	}
}

// A room no one writes in for restAfter rests: its host stops needing the
// server. The next edit opens it again, with the same code.
func TestRoomRests(t *testing.T) {
	now := time.Now()
	clock = func() time.Time { return now }
	defer func() { clock = time.Now }()
	ann := Person{ID: "ann", Name: "Ann", Email: "ann@example.com"}
	srv := NewLocal()
	s, err := Open(context.Background(), ann, "Maths", srv.As(ann), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.End()
	code := s.Code()
	if !s.needsServer() {
		t.Fatal("a fresh room doesn't listen for people joining")
	}
	now = now.Add(9 * time.Minute)
	s.Send(Msg{T: "cursor", Page: "p1"}) // moving the pointer isn't writing
	now = now.Add(2 * time.Minute)
	if s.needsServer() || !s.Resting() {
		t.Fatal("11 quiet minutes, and the room still asks the server")
	}
	srv.Forget(code) // the server lets it go
	s.Send(Msg{T: "items", Page: "p1", Add: []string{"<stroke/>"}})
	deadline := time.Now().Add(5 * time.Second)
	for len(srv.Opened()) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if s.Resting() || !s.needsServer() {
		t.Error("writing didn't wake the room")
	}
	if o := srv.Opened(); len(o) != 2 || o[1] != code || s.Code() != code {
		t.Errorf("opened again as %v, code now %q (was %q)", o, s.Code(), code)
	}
}
