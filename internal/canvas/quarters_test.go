package canvas

import (
	"bytes"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
	"dot/internal/ink"
)

// Plan 39: a one-stroke line shows bend handles at 1/4, 1/2 and 3/4; dragging
// any of them bends the line through the dragged point.
func TestSnappedLineQuarterHandles(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	a, b := f32.Pt(140, 300), f32.Pt(460, 300)
	s := penSnap(t, c, frame, linePts(a, b))
	if !s.Quarters {
		t.Fatal("snapped line isn't marked Quarters")
	}
	hs, ok := c.bendHandles()
	if !ok || len(hs) != 5 {
		t.Fatalf("bend handles: %v %v, want 5 (ends + 1/4, 1/2, 3/4)", hs, ok)
	}
	// The handles sit at 1/4, 1/2 and 3/4 of the snapped line's own curve
	// (the stroke's Ctrl, which line snapping may have slightly angled).
	q1, q2, q3 := ink.QuarterPoints(s.Ctrl)
	for i, want := range []f32.Point{q1, q2, q3} {
		w := c.toScreen(c.Doc.Pages[0], want)
		if d := hypot(hs[i+1].Sub(w)); d > 3 {
			t.Fatalf("handle %d at %v, want %v", i+1, hs[i+1], w)
		}
	}
	// Drag the 1/4 handle up: the curve must pass through the drag point.
	target := hs[1].Add(f32.Pt(0, -90))
	drag(frame, hs[1], target)
	cur := c.sel.items[0].item.(*document.Stroke)
	if len(cur.Ctrl) != 4 {
		t.Fatalf("bent line has %d control points, want 4 (cubic)", len(cur.Ctrl))
	}
	// Convert the drag point to page coordinates and check the curve passes
	// near it.
	pg := c.toScreen(c.Doc.Pages[0], f32.Point{})
	_ = pg
	pt := c.local(c.Doc.Pages[0], target)
	best := float32(1e9)
	for _, p := range cur.Points {
		best = min(best, hypot(p.Sub(pt)))
	}
	if best > 12 {
		t.Fatalf("curve misses the dragged 1/4 handle by %v", best)
	}
	if !cur.Quarters {
		t.Fatal("bent line lost its quarter flags")
	}
	// The bent line still shows five handles: ends + 1/4, 1/2, 3/4.
	if hs, ok := c.bendHandles(); !ok || len(hs) != 5 {
		t.Fatalf("after bend: %v %v, want 5 handles", hs, ok)
	}
}

// A line made by the Shape tool (not one-stroke) keeps the old single bend
// handle: it isn't marked Quarters.
func TestShapeLineHasNoQuarters(t *testing.T) {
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

// Round trip: Quarters survives xopp save/load.
func TestQuartersRoundTrip(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	penSnap(t, c, frame, linePts(f32.Pt(140, 300), f32.Pt(460, 300)))
	// save and load the document through xopp
	var buf bytes.Buffer
	if err := document.Save(&buf, c.Doc); err != nil {
		t.Fatalf("save: %v", err)
	}
	d2, err := document.Load(&buf)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	st, ok := d2.Pages[0].TopLayer().Items[0].(*document.Stroke)
	if !ok || !st.Quarters {
		t.Fatalf("Quarters lost in xopp round-trip: %+v", d2.Pages[0].TopLayer().Items)
	}
	_ = pointer.Press
}
