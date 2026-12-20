package canvas

import (
	"image"
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
)

// Plan 68: a selection that holds at least one stroke gets the dotted box
// outline (selectionHasStroke gates the dottedPolyline call in
// drawSelectionChrome); selections without strokes (text, image, ...) get no
// outline.
func TestSelectionHasStroke(t *testing.T) {
	c, _ := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()

	c.sel = nil
	if c.selectionHasStroke() {
		t.Fatal("nil selection reported a stroke")
	}

	stroke := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
		Points: []f32.Point{{X: 100, Y: 100}, {X: 200, Y: 120}}}
	c.sel = newSelection(page, []selItem{{layer, stroke}})
	if !c.selectionHasStroke() {
		t.Fatal("selection holding a stroke not detected")
	}

	// A text element alone: no stroke → no dotted outline.
	txt := &document.RawElement{Name: "text"}
	txt.SetAttr("x", "10")
	txt.SetAttr("y", "10")
	txt.SetText("hello")
	c.sel = newSelection(page, []selItem{{layer, txt}})
	if c.selectionHasStroke() {
		t.Fatal("text-only selection reported a stroke")
	}

	// Mixed selection (stroke + text): outline shown.
	c.sel = newSelection(page, []selItem{{layer, stroke}, {layer, txt}})
	if !c.selectionHasStroke() {
		t.Fatal("mixed selection with a stroke not detected")
	}
}

// Plan 68: the dotted outline is the four edges of selScreenRect, closed, so
// dotCenters walks the whole perimeter (dots on all four sides, none outside
// the rect).
func TestSelectionOutlineDots(t *testing.T) {
	r := image.Rect(100, 80, 300, 220)
	pts := []f32.Point{
		f32.Pt(float32(r.Min.X), float32(r.Min.Y)),
		f32.Pt(float32(r.Max.X), float32(r.Min.Y)),
		f32.Pt(float32(r.Max.X), float32(r.Max.Y)),
		f32.Pt(float32(r.Min.X), float32(r.Max.Y)),
	}
	const w = float32(2)
	cs := dotCenters(pts, true, w)
	if len(cs) < 20 {
		t.Fatalf("only %d dots around the selection box", len(cs))
	}
	var top, bottom, left, right int
	for _, q := range cs {
		if q.X < float32(r.Min.X)-1 || q.X > float32(r.Max.X)+1 || q.Y < float32(r.Min.Y)-1 || q.Y > float32(r.Max.Y)+1 {
			t.Fatalf("dot %v outside the selection rect %v", q, r)
		}
		switch {
		case q.Y <= float32(r.Min.Y)+1:
			top++
		case q.Y >= float32(r.Max.Y)-1:
			bottom++
		case q.X <= float32(r.Min.X)+1:
			left++
		case q.X >= float32(r.Max.X)-1:
			right++
		}
	}
	if top == 0 || bottom == 0 || left == 0 || right == 0 {
		t.Fatalf("dots missing on an edge: top=%d bottom=%d left=%d right=%d", top, bottom, left, right)
	}
}

// Plan 68 follow-up: the dotted box shows only while the selection is at
// rest (gesture gNone); it hides while the selection is moving — dragged as
// a whole (gMove) or reshaped by a handle (gScale / gRotate / gStretch /
// gVertex / gBend / gConnect).
func TestSelectionMovingHidesDottedBox(t *testing.T) {
	c, _ := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	s := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
		Points: []f32.Point{{X: 100, Y: 100}, {X: 200, Y: 120}}}
	c.sel = newSelection(page, []selItem{{layer, s}})

	c.gesture = gNone
	if c.selectionMoving(func() bool { _, d := c.dragging(); return d }()) {
		t.Fatal("at rest (gNone) the selection must not count as moving")
	}
	c.gesture = gMove
	if !c.selectionMoving(func() bool { _, d := c.dragging(); return d }()) {
		t.Fatal("gMove (dragging the selection) must count as moving")
	}
	for _, g := range []gesture{gScale, gRotate, gStretch, gVertex, gBend, gConnect} {
		c.gesture = g
		_, d := c.dragging()
		if !c.selectionMoving(d) {
			t.Errorf("gesture %v must count as moving", g)
		}
	}
	// A gesture unrelated to the selection (e.g. drawing with the pen) does
	// not hide the box.
	c.gesture = gInk
	_, d := c.dragging()
	if c.selectionMoving(d) {
		t.Error("gInk must not count as the selection moving")
	}
}
