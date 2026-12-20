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
