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

// Plan 50: clicking a thumbnail jumps the page to the spot the click shows
// at the middle of the screen (like clicking a code editor's minimap).
func TestThumbnailClickCentresOnThatSpot(t *testing.T) {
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
	g := k.pageDrag.geom
	if len(g) != 2 || g[0].scale <= 0 {
		t.Fatalf("thumbnail geometry not recorded: %+v", g)
	}
	// Click the middle of the first thumbnail's box: page pt = area mid (≈ page centre).
	b := g[0].border
	padX, padY := g[0].padX, g[0].padY
	th := k.pageDrag.h[0]
	// reconstruct where the box is on screen is not needed: pointer events go
	// to the tag in item-local coords, so aim at the box centre in those coords.
	_ = th
	// From the recorded geometry: the box's top-left in item coords is (padX, padY);
	// its inner width in px = (area width) * scale.
	innerW := (g[0].area.Max.X - g[0].area.Min.X) * g[0].scale
	innerH := (g[0].area.Max.Y - g[0].area.Min.Y) * g[0].scale
	// We don't know the item's screen origin, so click through the panel: use the
	// same widget-drawn rectangles via a direct call instead: simulate what
	// thumbJump does with a release position relative to the item.
	at := f32.Pt(float32(padX+b)+innerW*0.25, float32(padY+b)+innerH*0.75)
	k.thumbJump(0, at)
	wantX := g[0].area.Min.X + (at.X-float32(padX+b))/g[0].scale
	wantY := g[0].area.Min.Y + (at.Y-float32(padY+b))/g[0].scale
	// let the scroll animation settle (frames carry real time)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		k.fullFrame(&ops, size, 1)
		s, _ := k.cv.PageToScreen(0, f32.Pt(wantX, wantY))
		if abs(s.Y-float32(size.Y)/2) <= 2 {
			break
		}
		time.Sleep(16 * time.Millisecond)
	}
	screen, _ := k.cv.PageToScreen(0, f32.Pt(wantX, wantY))
	// Vertically the clicked spot is put at the middle of the view (if the
	// document can scroll that far: page 0, 75% down a 2-page doc can).
	if abs(screen.Y-float32(size.Y)/2) > 2 {
		t.Fatalf("clicked page pt (%v,%v) shows at screen y %v, want the view middle %v",
			wantX, wantY, screen.Y, float32(size.Y)/2)
	}
	// Horizontally the page is narrower than the view at 100%: it stays
	// centred as usual, not scrolled to a negative slack.
	_ = screen.X
	_ = time.Now
	_ = pointer.Press
}
