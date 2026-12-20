package canvas

import (
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
	"dot/internal/ink"
)

// Plan 43 rolled plan 39 back and plan 44 cleaned the Quarters machinery
// out: a one-stroke line shows the ordinary three bend handles (two ends
// and the middle), like a Shape-tool line.
func TestSnappedLineHasThreeHandles(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	a, b := f32.Pt(140, 300), f32.Pt(460, 300)
	penSnap(t, c, frame, linePts(a, b))
	hs, ok := c.bendHandles()
	if !ok || len(hs) != 3 {
		t.Fatalf("bend handles: %v %v, want 3 (ends + middle)", hs, ok)
	}
	// Dragging the middle handle bends the line through the drag point.
	target := hs[1].Add(f32.Pt(0, -60))
	drag(frame, hs[1], target)
	cur := c.sel.items[0].item.(*document.Stroke)
	if len(cur.Ctrl) != 3 {
		t.Fatalf("bent line has %d control points, want 3 (quadratic)", len(cur.Ctrl))
	}
	pt := c.local(c.Doc.Pages[0], target)
	best := float32(1e9)
	for _, p := range cur.Points {
		best = min(best, hypot(p.Sub(pt)))
	}
	if best > 12 {
		t.Fatalf("curve misses the dragged middle handle by %v", best)
	}
	if hs, ok := c.bendHandles(); !ok || len(hs) != 3 {
		t.Fatalf("after bend: %v %v, want 3 handles", hs, ok)
	}
}

// A line made by the Shape tool keeps the same three handles.
func TestShapeLineHasThreeHandles(t *testing.T) {
	c, _ := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	a, b := f32.Pt(140, 300), f32.Pt(460, 300)
	s := &document.Stroke{Tool: document.ToolPen, Color: inkColor, Width: 2,
		Shape: ink.ShapeNames[ink.Line], Ctrl: []f32.Point{a, a.Add(b).Mul(0.5), b}}
	s.Points = ink.Curve(ink.Line, s.Ctrl[0], s.Ctrl[1], s.Ctrl[2])
	layer.Items = append(layer.Items, s)
	c.Tool = Select
	c.sel = newSelection(page, []selItem{{layer, s}})
	hs, ok := c.bendHandles()
	if !ok || len(hs) != 3 {
		t.Fatalf("shape-tool line handles: %d %v, want 3", len(hs), ok)
	}
}
