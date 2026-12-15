package ui

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"github.com/pion/webrtc/v4"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/live"
)

func liveStroke(x float32) *document.Stroke {
	return &document.Stroke{Tool: document.ToolPen, Color: color.NRGBA{A: 255}, Width: 2,
		Points: []f32.Point{{X: x, Y: 100}, {X: x + 40, Y: 140}, {X: x + 80, Y: 110}}}
}

func inkCount(a *App) int { return len(a.doc.Pages[0].TopLayer().Items) }

// Ann hosts her notebook, invites Bob; Bob joins, and both write.
func TestLiveTogether(t *testing.T) {
	live.UseLoopback()
	old := liveICE
	liveICE = func(context.Context) []webrtc.ICEServer { return nil }
	defer func() { liveICE = old }()

	ann := live.Person{ID: "ann", Name: "Ann Lee", Email: "ann@example.com"}
	bob := live.Person{ID: "bob", Name: "Bob Ray", Email: "bob@example.com"}
	local := live.NewLocal()

	host, guest := newPaletteApp(t), newPaletteApp(t)
	host.home, guest.home = false, false
	host.liveUI.who = func() (live.Person, bool) { return ann, true }
	guest.liveUI.who = func() (live.Person, bool) { return bob, true }
	host.liveUI.via, guest.liveUI.via = local.As, local.As
	host.path = "/tmp/Physics.dott"
	p := host.doc.Pages[0]
	p.TopLayer().Items = append(p.TopLayer().Items, liveStroke(60))
	p.Touch()

	var ops op.Ops
	size := image.Pt(1200, 800)
	frames := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatal("gave up waiting: " + what)
			}
			host.fullFrame(&ops, size, 1)
			guest.fullFrame(&ops, size, 1)
			time.Sleep(15 * time.Millisecond)
		}
	}

	// Ann opens the panel and starts a room; she gets a code.
	host.fullFrame(&ops, size, 1)
	host.liveUI.btn.Click()
	host.fullFrame(&ops, size, 1)
	if !host.liveUI.on {
		t.Fatal("the people button didn't open the panel")
	}
	shot(t, host.keyApp(), "live-start.png")
	host.liveUI.start.Click()
	frames("Ann's room opens", func() bool { return host.liveOn() })
	defer host.endLive(true)
	code := host.liveUI.s.Code()
	if code == "" {
		t.Fatal("no code")
	}
	shot(t, host.keyApp(), "live-code.png")

	// Bob, on Home, chooses Join room and types it.
	guest.home = true
	guest.liveUI.joinRoom.Click()
	guest.fullFrame(&ops, size, 1)
	if !guest.liveUI.dialog {
		t.Fatal("Join room didn't ask for a code")
	}
	guest.liveUI.code.SetText(code)
	shot(t, guest.keyApp(), "live-join.png")
	guest.liveUI.joinGo.Click()
	frames("Bob has Ann's notebook", func() bool { return guest.liveCopy && inkCount(guest.App) == 1 })
	if guest.home {
		t.Error("Bob is still on Home")
	}
	if guest.baseName() != "Physics" {
		t.Errorf("Bob's window says %q", guest.baseName())
	}

	// Both write; both see both.
	gp := guest.doc.Pages[0]
	gp.TopLayer().Items = append(gp.TopLayer().Items, liveStroke(300))
	gp.Touch()
	frames("Ann sees Bob's stroke", func() bool { return inkCount(host.App) == 2 })
	p.TopLayer().Items = append(p.TopLayer().Items, liveStroke(500))
	p.Touch()
	frames("Bob sees Ann's", func() bool { return inkCount(guest.App) == 3 })

	// What Bob sees Ann doing on page 1 that isn't in the notebook yet.
	working := func() (show, hide int) {
		r := guest.othersWork()[guest.doc.Pages[0]]
		return len(r.Show), len(r.Hide)
	}
	same := func() bool { // both have the same items on page 1
		a, b := host.doc.Pages[0].TopLayer().Items, guest.doc.Pages[0].TopLayer().Items
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if document.EncodeItem(a[i]) != document.EncodeItem(b[i]) {
				return false
			}
		}
		return true
	}
	mouse := func(kind pointer.Kind, at f32.Point, down bool) {
		e := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: at}
		if down {
			e.Buttons = pointer.ButtonPrimary
		}
		host.r.Queue(e)
		host.fullFrame(&ops, size, 1)
	}
	settle := func() {
		for range 5 {
			host.fullFrame(&ops, size, 1)
			guest.fullFrame(&ops, size, 1)
			time.Sleep(15 * time.Millisecond)
		}
	}

	// While Ann is still drawing, Bob already sees her stroke grow.
	before := inkCount(guest.App)
	at := f32.Pt(560, 420)
	mouse(pointer.Move, at, false)
	mouse(pointer.Press, at, true)
	for i := 1; i <= 12; i++ {
		mouse(pointer.Move, at.Add(f32.Pt(float32(i*8), float32(i%3*4))), true)
		time.Sleep(10 * time.Millisecond)
	}
	p0, show, _ := host.cv.Preview()
	if p0 == nil || len(show) != 1 {
		t.Fatal("Ann's drag isn't drawing")
	}
	// Where the canvas is in the window: the stroke began under the mouse.
	first, _ := host.cv.PageToScreen(0, show[0].(*document.Stroke).Points[0])
	off := at.Sub(first)
	frames("Bob sees Ann's stroke as she draws", func() bool {
		n, _ := working()
		return n == 1 && inkCount(guest.App) == before
	})
	mouse(pointer.Release, at.Add(f32.Pt(100, 0)), false)
	frames("Bob gets Ann's finished stroke, once", func() bool {
		n, _ := working()
		return inkCount(guest.App) == before+1 && n == 0
	})
	settle()
	if n, _ := working(); n != 0 || inkCount(guest.App) != before+1 || inkCount(host.App) != before+1 {
		t.Fatalf("after Ann lifts the pen: Bob has %d strokes and %d being drawn, Ann %d", inkCount(guest.App), n, inkCount(host.App))
	}

	// Ann moves everything: Bob sees it move, in place of where it was.
	host.cv.SetTool(canvas.Select)
	host.cv.SelectAll()
	host.fullFrame(&ops, size, 1)
	r, ok := host.cv.SelectionRect()
	if !ok {
		t.Fatal("nothing selected")
	}
	n := inkCount(host.App)
	wasFirst := document.EncodeItem(guest.doc.Pages[0].TopLayer().Items[0])
	grab := f32.Pt(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2).Add(off)
	mouse(pointer.Move, grab, false)
	mouse(pointer.Press, grab, true)
	for i := 1; i <= 8; i++ {
		mouse(pointer.Move, grab.Add(f32.Pt(float32(i*5), float32(i*3))), true)
		time.Sleep(10 * time.Millisecond)
	}
	frames("Bob sees the selection moving", func() bool {
		show, hide := working()
		return show == n && hide == n
	})
	shot(t, guest.keyApp(), "live-moving.png")
	if was := document.EncodeItem(guest.doc.Pages[0].TopLayer().Items[0]); was != wasFirst {
		t.Fatal("Ann's move is in Bob's notebook before she lets go")
	}
	mouse(pointer.Release, grab.Add(f32.Pt(40, 24)), false)
	frames("Bob gets the move", func() bool { show, _ := working(); return show == 0 && same() })
	if document.EncodeItem(guest.doc.Pages[0].TopLayer().Items[0]) == wasFirst {
		t.Fatal("Bob's notebook didn't move")
	}

	// Ann rubs out her stroke: it goes for Bob as she rubs.
	host.cv.SetTool(canvas.Eraser)
	last := host.doc.Pages[0].TopLayer().Items[n-1].(*document.Stroke)
	pts := last.Points
	start, _ := host.cv.PageToScreen(0, pts[0])
	mouse(pointer.Move, start.Add(off), false)
	mouse(pointer.Press, start.Add(off), true)
	for _, pt := range pts {
		q, _ := host.cv.PageToScreen(0, pt)
		mouse(pointer.Move, q.Add(off), true)
	}
	frames("Bob sees the stroke rubbed out before Ann lets go", func() bool { return inkCount(guest.App) < n && same() })
	end, _ := host.cv.PageToScreen(0, pts[len(pts)-1])
	mouse(pointer.Release, end.Add(off), false)
	settle()
	if !same() {
		t.Fatal("after rubbing out, Ann and Bob differ")
	}
	host.cv.SetTool(canvas.Pen)

	// A page Bob adds shows up for Ann.
	guest.addPageAtEnd()
	frames("Ann gets Bob's page", func() bool { return len(host.doc.Pages) == 2 })

	// Ann's pointer shows on Bob's page, with her name.
	host.liveUI.s.Send(live.Msg{T: "cursor", Page: host.doc.Pages[0].ID, X: 200, Y: 200})
	frames("Bob sees Ann's pointer", func() bool { _, ok := guest.liveUI.s.Cursors()["ann"]; return ok })
	guest.liveUI.on = true
	shot(t, guest.keyApp(), "live-guest.png")
	host.liveUI.on = true
	shot(t, host.keyApp(), "live-host.png")
	guest.liveUI.s.Send(live.Msg{T: "cursor", Page: guest.doc.Pages[0].ID, X: 250, Y: 260})
	frames("Ann sees Bob's pointer", func() bool { _, ok := host.liveUI.s.Cursors()["bob"]; return ok })
	host.liveUI.on = false
	shot(t, host.keyApp(), "live-cursor.png")

	// Bob's copy isn't saved while the session goes on (only when he
	// leaves, it ends, or he chooses to).
	guest.doSave(false, true)
	if _, err := os.Stat(guest.keptPath()); err == nil || !guest.liveCopy {
		t.Error("Bob's copy was saved during the session")
	}

	// Ann ends it; Bob's copy is saved to his notebooks.
	kept := guest.keptPath()
	host.endLive(true)
	frames("Bob sees it end", func() bool { return guest.liveUI.s == nil })
	if guest.liveCopy || guest.path != kept || inkCount(guest.App) != inkCount(host.App) {
		t.Fatalf("Bob's copy: live %v, at %q (want %q)", guest.liveCopy, guest.path, kept)
	}
	if filepath.Base(kept) != "Physics (from Ann).dott" {
		t.Errorf("saved as %q", filepath.Base(kept))
	}
	d, err := document.OpenFile(kept)
	if err != nil || len(d.Pages[0].TopLayer().Items) != inkCount(host.App) {
		t.Errorf("the saved copy: %v", err)
	}
}

// shot saves the window to DOT_SHOTS, when it's set, to look at.
func shot(t *testing.T, k *keyApp, name string) {
	dir := os.Getenv("DOT_SHOTS")
	if dir == "" {
		return
	}
	size := image.Pt(1200, 800)
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skip(err)
	}
	defer win.Release()
	var ops op.Ops
	for range 20 { // past the panels' slide
		k.fullFrame(&ops, size, 1)
		time.Sleep(20 * time.Millisecond)
	}
	win.Frame(&ops)
	img := image.NewRGBA(image.Rectangle{Max: size})
	win.Screenshot(img)
	f, _ := os.Create(filepath.Join(dir, name))
	png.Encode(f, img)
	f.Close()
}

// keyApp is the window's test wrapper, for shot.
func (k *keyApp) keyApp() *keyApp { return k }

// The host leaves: the others carry on, the first to join hosting.
func TestLiveHostLeaves(t *testing.T) {
	live.UseLoopback()
	old := liveICE
	liveICE = func(context.Context) []webrtc.ICEServer { return nil }
	defer func() { liveICE = old }()
	ann := live.Person{ID: "ann", Name: "Ann", Email: "ann@example.com"}
	bob := live.Person{ID: "bob", Name: "Bob", Email: "bob@example.com"}
	cat := live.Person{ID: "cat", Name: "Cat", Email: "cat@example.com"}
	local := live.NewLocal()
	apps := map[string]*keyApp{}
	for _, p := range []live.Person{ann, bob, cat} {
		k := newPaletteApp(t)
		k.home = false
		k.liveUI.who = func() (live.Person, bool) { return p, true }
		k.liveUI.via = local.As
		apps[p.ID] = k
	}
	A, B, C := apps["ann"], apps["bob"], apps["cat"]
	A.path = "/tmp/Maths.dott"
	A.doc.Pages[0].TopLayer().Items = append(A.doc.Pages[0].TopLayer().Items, liveStroke(10))
	A.doc.Pages[0].Touch()
	var ops op.Ops
	size := image.Pt(1200, 800)
	frames := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(25 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatal("gave up waiting: " + what)
			}
			for _, k := range []*keyApp{A, B, C} {
				k.fullFrame(&ops, size, 1)
			}
			time.Sleep(15 * time.Millisecond)
		}
	}
	A.liveUI.start.Click()
	A.liveUI.on = true
	frames("Ann's room opens", func() bool { return A.liveOn() })
	code := A.liveUI.s.Code()
	for _, k := range []*keyApp{B, C} {
		k.joinRoom(code)
		frames("joins", func() bool { return k.liveCopy && inkCount(k.App) >= 1 })
	}
	frames("all see three", func() bool { return len(C.liveUI.s.People()) == 3 })

	A.endLive(false) // Ann leaves; Bob and Cat carry on
	frames("Bob hosts", func() bool { return B.liveUI.s != nil && B.liveUI.s.Hosting() })
	frames("Cat is back, with Bob", func() bool {
		if C.liveUI.s == nil {
			return false
		}
		st, _ := C.liveUI.s.State()
		return st == live.Live && C.liveUI.s.Host().ID == "bob"
	})
	C.doc.Pages[0].TopLayer().Items = append(C.doc.Pages[0].TopLayer().Items, liveStroke(200))
	C.doc.Pages[0].Touch()
	frames("Bob sees Cat's stroke", func() bool { return inkCount(B.App) == 2 })
	if A.liveOn() || A.liveCopy || A.path != "/tmp/Maths.dott" {
		t.Error("Ann's own notebook isn't hers as before")
	}
	if C.baseName() != "Maths" {
		t.Errorf("Cat's window says %q", C.baseName())
	}
	B.endLive(true)
	frames("Cat's session ends", func() bool { return C.liveUI.s == nil })
	if C.liveCopy {
		t.Error("Cat's copy wasn't saved")
	}
}
