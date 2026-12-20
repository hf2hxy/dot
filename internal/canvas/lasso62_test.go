package canvas

import (
	"math"
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
)

// Plan 62: selectRect is the axis-aligned rectangle through two corners,
// in TL→TR→BR→BL order, whichever corner is first.
func TestSelectRectCorners(t *testing.T) {
	r := selectRect(f32.Pt(300, 330), f32.Pt(180, 270)) // reversed corners
	want := []f32.Point{{X: 180, Y: 270}, {X: 300, Y: 270}, {X: 300, Y: 330}, {X: 180, Y: 330}}
	if len(r) != 4 {
		t.Fatalf("selectRect returned %d points, want 4", len(r))
	}
	for i, p := range want {
		if math.Abs(float64(r[i].X-p.X)) > 1e-6 || math.Abs(float64(r[i].Y-p.Y)) > 1e-6 {
			t.Fatalf("corner %d = %v, want %v", i, r[i], p)
		}
	}
}

func TestPolyBoundsRectClosedTrail(t *testing.T) {
	r := polyBoundsRect([]f32.Point{{X: 5, Y: 9}, {X: -2, Y: 3}, {X: 12, Y: -4}})
	want := []f32.Point{{X: -2, Y: -4}, {X: 12, Y: -4}, {X: 12, Y: 9}, {X: -2, Y: 9}}
	for i, p := range want {
		if r[i] != p {
			t.Fatalf("corner %d = %v, want %v", i, r[i], p)
		}
	}
}

// Plan 62: on an open lasso held to select, the region is the rectangle
// through the start and pen-stop points — NOT the freehand path and NOT the
// trail's whole bounding box. Here the trail detours up to y=110 (above the
// start/stop band y=270..330); a stroke up there must NOT be selected,
// while one inside the corner rectangle must be.
func TestLassoHoldSelectsByStartStopRectangle(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	// Inside the rectangle: x 180..300, y 270..330.
	inside := &document.Stroke{Tool: document.ToolPen, Width: 2, Points: []f32.Point{{X: 200, Y: 290}, {X: 260, Y: 310}}}
	// In the trail's detour band (y≈120) but outside the corner rectangle.
	outside := &document.Stroke{Tool: document.ToolPen, Width: 2, Points: []f32.Point{{X: 220, Y: 120}, {X: 260, Y: 120}}}
	layer.Items = append(layer.Items, inside, outside)
	c.Tool = Select
	at := func(x, y float32) f32.Point { return c.toScreen(page, f32.Pt(x, y)) }

	// Open lasso: start top-left of the rectangle, detour up, end bottom-right.
	lasso := []f32.Point{
		at(180, 270), // start (one corner)
		at(180, 110), // detour up, outside the start/stop Y band
		at(400, 110),
		at(300, 330), // pen-stop (opposite corner)
	}
	lassoDraw(frame, lasso, 40) // hold past holdSnap

	if c.sel == nil {
		t.Fatal("holding the open lasso selected nothing")
	}
	if len(c.sel.items) != 1 || c.sel.items[0].item != inside {
		t.Fatalf("hold selection = %d items (%v), want only the stroke inside the start/stop rectangle", len(c.sel.items), c.sel.items)
	}
}
