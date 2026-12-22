package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"dot/internal/document"
)

// Plan 50 end to end: a real click on a page thumbnail jumps the view so the
// clicked spot is in the middle (vertical), like a code editor's minimap.
func TestThumbnailClickJumpsToSpot(t *testing.T) {
	old := motionOff
	motionOff = true
	defer func() { motionOff = old }()

	a4 := document.PaperSizes[0]
	k := newPaletteApp(t)
	doc := k.doc
	doc.Pages = []*document.Page{
		document.NewPage(a4.W, a4.H, document.StylePlain, document.White),
		document.NewPage(a4.W, a4.H, document.StylePlain, document.White),
	}
	k.cv.SetDocument(doc)
	k.home = false
	k.thumbs.Axis = layout.Vertical
	k.cfg.KeepButtons = true
	k.showPages = true
	k.pagesPin = true // plan 57: pin the auto-hiding pages panel open for the test
	k.cv.Zoom = 1
	var ops op.Ops
	size := image.Pt(1200, 800)
	for range 5 {
		k.fullFrame(&ops, size, 1)
	}
	// The first thumbnail sits in the pages panel at the left; find a spot
	// inside it (pressing a few known positions is enough).
	var hit f32.Point
	found := false
	for _, p := range []f32.Point{{X: 60, Y: 120}, {X: 60, Y: 200}, {X: 100, Y: 150}} {
		k.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p})
		k.fullFrame(&ops, size, 1)
		if k.pageDrag.on && k.pageDrag.from == 0 {
			hit, found = p, true
			break
		}
		k.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		k.fullFrame(&ops, size, 1)
	}
	if !found {
		t.Fatal("no press landed on the first thumbnail")
	}
	// Release at the same spot: a click (no drag) — must jump the view.
	before, _ := k.cv.PageToScreen(0, f32.Pt(0, 0))
	k.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: hit})
	k.fullFrame(&ops, size, 1)
	time.Sleep(10 * time.Millisecond)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		k.fullFrame(&ops, size, 1)
		time.Sleep(16 * time.Millisecond)
		after, _ := k.cv.PageToScreen(0, f32.Pt(0, 0))
		if after != before {
			break
		}
	}
	after, _ := k.cv.PageToScreen(0, f32.Pt(0, 0))
	if after == before {
		t.Fatal("clicking a thumbnail did not scroll the page")
	}
}

// User, 22 Dec: a click on a thumbnail (minimap jump) must glide straight to
// the clicked spot — no first step shoved towards the page's top (the old
// ScrollToPage call set panTarget to the top, animate took one step there,
// then thumbJump set the real target: "先靠顶，然后滑到位置").
func TestThumbnailClickGlidesDirectly(t *testing.T) {
	old := motionOff
	motionOff = true
	defer func() { motionOff = old }()

	a4 := document.PaperSizes[0]
	k := newPaletteApp(t)
	doc := k.doc
	doc.Pages = []*document.Page{
		document.NewPage(a4.W, a4.H, document.StylePlain, document.White),
		document.NewPage(a4.W, a4.H, document.StylePlain, document.White),
		document.NewPage(a4.W, a4.H, document.StylePlain, document.White),
	}
	k.cv.SetDocument(doc)
	k.home = false
	k.thumbs.Axis = layout.Vertical
	k.cfg.KeepButtons = true
	k.showPages = true
	k.pagesPin = true
	k.cv.Zoom = 1
	var ops op.Ops
	size := image.Pt(1200, 800)
	for range 5 {
		k.fullFrame(&ops, size, 1)
	}
	// Press on the second thumbnail (page 2), lower part.
	var hit f32.Point
	found := false
	for _, p := range []f32.Point{{X: 60, Y: 400}, {X: 60, Y: 450}, {X: 60, Y: 500}, {X: 60, Y: 350}} {
		k.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p})
		k.fullFrame(&ops, size, 1)
		if k.pageDrag.on && k.pageDrag.from == 1 {
			hit, found = p, true
			break
		}
		k.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		k.fullFrame(&ops, size, 1)
	}
	if !found {
		t.Fatal("no press landed on the second thumbnail")
	}
	start, _ := k.cv.PageToScreen(0, f32.Pt(0, 0))
	// A realistic frame gap before the release, so the animate step is a
	// normal ~20% one (as in the app after pointer moves).
	time.Sleep(20 * time.Millisecond)
	k.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: hit})
	// Walk the glide frame by frame: remember the first frame that moves.
	var first f32.Point
	prev := start
	sawMove := false
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		k.fullFrame(&ops, size, 1)
		time.Sleep(16 * time.Millisecond)
		cur, _ := k.cv.PageToScreen(0, f32.Pt(0, 0))
		if !sawMove && abs(cur.Y-prev.Y) > 0.5 {
			first, sawMove = cur, true
		}
		prev = cur
	}
	final := prev
	total := final.Y - start.Y
	if abs(total) < 100 {
		t.Fatalf("setup: the click did not move the view far (%.1f → %.1f)", start.Y, final.Y)
	}
	if !sawMove {
		t.Fatal("the click never moved the view")
	}
	// The first moving step must be a normal fraction of the whole travel,
	// not a jump to the page top: k(20ms) ≈ 25%, allow up to 40%; the old
	// top-target step was (page-top − start) / (final − start) ≈ 43%.
	if step := first.Y - start.Y; abs(step) > 0.40*abs(total) {
		t.Fatalf("first step %.1f of %.1f travel — jumped towards the page top first (%.1f → %.1f → %.1f)",
			step, total, start.Y, first.Y, final.Y)
	}
}
