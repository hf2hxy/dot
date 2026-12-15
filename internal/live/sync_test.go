package live

import (
	"bytes"
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
)

func stroke(x float32) *document.Stroke {
	return &document.Stroke{Tool: document.ToolPen, Color: color.NRGBA{A: 255}, Width: 1.4,
		Points: []f32.Point{{X: x, Y: 10}, {X: x + 5, Y: 20}, {X: x + 9, Y: 12}}}
}

// pair is a host's notebook and a guest's copy of it, joined as a
// snapshot would join them.
func pair(t *testing.T, d *document.Document) (host, guest *Tracker) {
	t.Helper()
	host = NewTracker(d, NewAssets(t.TempDir()))
	var buf bytes.Buffer
	if err := document.SaveDott(&buf, d, nil); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	gd, err := document.LoadDott(buf.Bytes(), filepath.Join(dir, "live.dott"))
	if err != nil {
		t.Fatal(err)
	}
	ga := NewAssets(dir)
	ga.Share(gd)
	guest = NewTrackerFrom(gd, ga, host.Hashes())
	return host, guest
}

// send carries messages across, through JSON as they'd travel.
func send(t *testing.T, to *Tracker, ms []Msg) {
	t.Helper()
	for _, m := range ms {
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		var back Msg
		json.Unmarshal(b, &back)
		to.Apply(back)
	}
}

// same: both notebooks have the same pages and items, in order.
func same(t *testing.T, a, b *Tracker) {
	t.Helper()
	var x, y bytes.Buffer
	enc := func(tr *Tracker, w *bytes.Buffer) {
		for _, p := range tr.Doc.Pages {
			w.WriteString("page " + p.ID + "\n")
			for _, l := range p.Layers {
				for _, it := range l.Items {
					w.WriteString(document.EncodeItem(it))
				}
			}
		}
	}
	enc(a, &x)
	enc(b, &y)
	if x.String() != y.String() {
		t.Fatalf("the notebooks differ:\n--- one\n%s\n--- other\n%s", x.String(), y.String())
	}
}

func add(p *document.Page, it document.Item) {
	l := p.TopLayer()
	l.Items = append(l.Items, it)
	p.Touch()
}

func TestBothDrawAtOnce(t *testing.T) {
	d := document.New()
	add(d.Pages[0], stroke(1))
	host, guest := pair(t, d)
	if ms := host.Changes(); len(ms) != 0 {
		t.Fatalf("changes before any edit: %+v", ms)
	}
	if ms := guest.Changes(); len(ms) != 0 {
		t.Fatalf("the guest's copy differs at the start: %+v", ms)
	}
	// Both draw on the same page at the same time.
	add(host.Doc.Pages[0], stroke(100))
	add(guest.Doc.Pages[0], stroke(200))
	fromHost, fromGuest := host.Changes(), guest.Changes()
	send(t, guest, fromHost)
	send(t, host, fromGuest)
	if n := len(host.Doc.Pages[0].TopLayer().Items); n != 3 {
		t.Fatalf("host has %d strokes", n)
	}
	// Order may differ (each saw the other's last); after either reorders,
	// both hold the same three strokes.
	hs := func(tr *Tracker) []string {
		var out []string
		for _, it := range tr.Doc.Pages[0].TopLayer().Items {
			out = append(out, tr.hashOf(it))
		}
		slices.Sort(out)
		return out
	}
	if !slices.Equal(hs(host), hs(guest)) {
		t.Fatal("different strokes")
	}
	// Applying others' changes isn't sent back.
	if ms := host.Changes(); len(ms) != 0 {
		t.Errorf("echo: %+v", ms)
	}
	// The guest erases the host's stroke; the host sees it go.
	gl := guest.Doc.Pages[0].TopLayer()
	for k, it := range gl.Items {
		if s, ok := it.(*document.Stroke); ok && s.Points[0].X == 100 {
			gl.Items = slices.Delete(gl.Items, k, k+1)
			break
		}
	}
	guest.Doc.Pages[0].Touch()
	send(t, host, guest.Changes())
	for _, it := range host.Doc.Pages[0].TopLayer().Items {
		if it.(*document.Stroke).Points[0].X == 100 {
			t.Fatal("the erased stroke is still at the host")
		}
	}
}

func TestMovesAndOrder(t *testing.T) {
	d := document.New()
	for i := range 4 {
		add(d.Pages[0], stroke(float32(i*10)))
	}
	host, guest := pair(t, d)
	// Moving a stroke replaces it with a moved copy, in place.
	l := host.Doc.Pages[0].TopLayer()
	l.Items[1] = document.Transformed(l.Items[1], f32.AffineId().Offset(f32.Pt(50, 50)), 1)
	// And bring the first to the front.
	l.Items = append(l.Items[1:], l.Items[0])
	host.Doc.Pages[0].Touch()
	send(t, guest, host.Changes())
	same(t, host, guest)
}

func TestPagesComeAndGo(t *testing.T) {
	d := document.New()
	add(d.Pages[0], stroke(1))
	host, guest := pair(t, d)
	// The guest adds two pages, one with ink, and moves one first.
	p2, p3 := document.NewPage(595, 842, document.StyleGraph, color.NRGBA{255, 255, 255, 255}), document.NewPage(595, 842, document.StylePlain, color.NRGBA{255, 255, 255, 255})
	add(p3, stroke(7))
	guest.Doc.Pages = append(guest.Doc.Pages, p2, p3)
	send(t, host, guest.Changes())
	same(t, host, guest)
	if len(host.Doc.Pages) != 3 || host.Doc.Pages[1].Background.Style != document.StyleGraph {
		t.Fatalf("host's pages: %d", len(host.Doc.Pages))
	}
	// The host moves the last page first, and deletes the middle one.
	hp := host.Doc.Pages
	host.Doc.Pages = []*document.Page{hp[2], hp[0]}
	send(t, guest, host.Changes())
	same(t, host, guest)
	// A page's background changes.
	host.Doc.Pages[1].Background.Style = document.StyleDotted
	host.Doc.Pages[1].Touch()
	send(t, guest, host.Changes())
	if guest.Doc.Pages[1].Background.Style != document.StyleDotted {
		t.Error("background didn't follow")
	}
	if ms := guest.Changes(); len(ms) != 0 {
		t.Errorf("echo: %+v", ms)
	}
}

func TestAssetsTravel(t *testing.T) {
	d := document.New()
	pic := filepath.Join(t.TempDir(), "bg.png")
	os.WriteFile(pic, []byte("not really a png"), 0o600)
	host, guest := pair(t, d)
	host.Doc.Pages[0].Background = document.Background{Type: "pixmap", ImagePath: pic}
	host.Doc.Pages[0].Touch()
	ms := host.Changes()
	if len(ms) != 2 || ms[0].T != "asset" || ms[1].T != "head" {
		t.Fatalf("%+v", ms)
	}
	send(t, guest, ms)
	got := guest.Doc.Pages[0].Background.ImagePath
	if b, err := os.ReadFile(got); err != nil || string(b) != "not really a png" {
		t.Errorf("guest's copy %q: %v", got, err)
	}
	// Sent once.
	host.Doc.Pages[0].Background.Soften = 0.3
	host.Doc.Pages[0].Touch()
	for _, m := range host.Changes() {
		if m.T == "asset" {
			t.Error("the file was sent again")
		}
	}
}
