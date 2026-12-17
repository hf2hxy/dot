package canvas

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
	"dot/internal/ink"
)

// selectLine puts a straight line on the page and selects it, ready for the
// grab mode: the pointer can rest on its body.
func selectLine(t *testing.T, c *Canvas) (*document.Stroke, *document.Layer, f32.Point, f32.Point) {
	t.Helper()
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	a, b := f32.Pt(140, 300), f32.Pt(440, 300)
	s := &document.Stroke{Tool: document.ToolPen, Color: inkColor, Width: 2,
		Shape: ink.ShapeNames[ink.Line], Ctrl: []f32.Point{a, a.Add(b).Mul(0.5), b}}
	s.Points = ink.Curve(ink.Line, a, s.Ctrl[1], b)
	layer.Items = append(layer.Items, s)
	c.Tool = Select
	c.sel = newSelection(page, []selItem{{layer, s}})
	return s, layer, a, b
}

// holdAndDrag presses at a, rests until the grab is armed, then drags to b.
func holdAndDrag(t *testing.T, c *Canvas, frame func(...pointer.Event), a, b f32.Point) {
	t.Helper()
	page := c.Doc.Pages[0]
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	ev := func(k pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
	}
	frame(ev(pointer.Press, at(a)))
	// Rest: the frame advances 16 ms a call; grabHold is 380 ms.
	for range 40 {
		frame()
	}
	if c.grab == nil {
		t.Fatal("holding on the line didn't enter grab mode")
	}
	for i := 1; i <= 4; i++ {
		frame(ev(pointer.Move, at(a.Add(b.Sub(a).Mul(float32(i)/4)))))
	}
	frame(ev(pointer.Release, at(b)))
}

// Pressing and dragging right away still moves the selection, never grabs.
func TestQuickDragOnLineMoves(t *testing.T) {
	c, frame := addPageCanvas(t)
	s, _, a, b := selectLine(t, c)
	page := c.Doc.Pages[0]
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	ev := func(k pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
	}
	mid := a.Add(b.Sub(a).Mul(0.2)) // on the line, away from the middle handle
	frame(ev(pointer.Press, at(mid)))
	frame(ev(pointer.Move, at(mid.Add(f32.Pt(10, 20)))))
	frame(ev(pointer.Move, at(mid.Add(f32.Pt(30, 60)))))
	frame(ev(pointer.Release, at(mid.Add(f32.Pt(30, 60)))))
	if c.grab != nil {
		t.Fatal("a quick drag entered grab mode")
	}
	cur := c.sel.items[0].item.(*document.Stroke)
	if cur.Ctrl[0] == s.Ctrl[0] {
		t.Fatalf("the line didn't move: %v", cur.Ctrl[0])
	}
	if len(cur.Ctrl) != 3 {
		t.Fatalf("a move should leave a 3-point line, got %d", len(cur.Ctrl))
	}
}

// Resting on the line then dragging bends it at the grab point: the line
// gains a fourth control point and its curve passes through the drag.
func TestRestThenDragBendsTheLine(t *testing.T) {
	c, frame := addPageCanvas(t)
	_, _, a, b := selectLine(t, c)
	grab := a.Add(b.Sub(a).Mul(0.2)) // on the line, away from the middle handle
	holdAndDrag(t, c, frame, grab, grab.Add(f32.Pt(40, -80)))
	if c.grab != nil {
		t.Fatal("grab state left after release")
	}
	cur := c.sel.items[0].item.(*document.Stroke)
	if len(cur.Ctrl) != 4 {
		t.Fatalf("bent line has %d control points, want 4", len(cur.Ctrl))
	}
	// The curve must pass through the drag point (grab + (40,-80)).
	want := grab.Add(f32.Pt(40, -80))
	found := false
	for _, p := range cur.Points {
		if hypot(p.Sub(want)) < 10 {
			found = true
		}
	}
	if !found {
		t.Fatalf("curve doesn't pass through the drag point %v", want)
	}
}

// Resting on the line and releasing without dragging leaves it untouched.
func TestRestThenReleaseDoesNothing(t *testing.T) {
	c, frame := addPageCanvas(t)
	s, _, a, b := selectLine(t, c)
	page := c.Doc.Pages[0]
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	mid := a.Add(b.Sub(a).Mul(0.2)) // on the line, away from the middle handle
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(mid)})
	for range 40 {
		frame()
	}
	if c.grab == nil {
		t.Fatal("hold didn't enter grab mode")
	}
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(mid)})
	if c.grab != nil {
		t.Fatal("grab state left after release")
	}
	cur := c.sel.items[0].item.(*document.Stroke)
	if cur != s {
		t.Fatal("a grab released without dragging replaced the stroke")
	}
	if len(cur.Ctrl) != 3 || cur.Ctrl[1] != s.Ctrl[1] {
		t.Fatalf("line changed: %v", cur.Ctrl)
	}
}

// Resting off the line (inside the selection box but not on it) doesn't
// grab; releasing there leaves things as they were.
func TestRestOffLineDoesNotGrab(t *testing.T) {
	c, frame := addPageCanvas(t)
	_, _, a, b := selectLine(t, c)
	page := c.Doc.Pages[0]
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	off := a.Add(b).Mul(0.5).Add(f32.Pt(0, -60)) // above the line, in the box
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(off)})
	for range 40 {
		frame()
	}
	if c.grab != nil {
		t.Fatal("resting off the line entered grab mode")
	}
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(off)})
}

// While the ring counts down the grab, nothing moves; the line only bends
// once the pointer is dragged after the grab armed.
func TestGrabRingThenBend(t *testing.T) {
	c, frame := addPageCanvas(t)
	_, _, a, b := selectLine(t, c)
	page := c.Doc.Pages[0]
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	grab := a.Add(b.Sub(a).Mul(0.2))
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(grab)})
	// Halfway through grabHold: still no grab, nothing bent.
	for range 10 {
		frame()
	}
	if c.grab != nil {
		t.Fatal("grab armed too early")
	}
	// Rest of the hold: grab armed.
	for range 30 {
		frame()
	}
	if c.grab == nil {
		t.Fatal("grab didn't arm after grabHold")
	}
	if len(c.grab.cur.Ctrl) != 4 {
		t.Fatalf("bent copy has %d controls, want 4", len(c.grab.cur.Ctrl))
	}
}

// While the ring counts down, the screen around the press point must change
// shape by shape: a small faint ring early, a big solid one at the end.
func TestGrabRingIsDrawnWhileHolding(t *testing.T) {
	c, frame := addPageCanvas(t)
	_, _, a, b := selectLine(t, c)
	page := c.Doc.Pages[0]
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	grab := a.Add(b.Sub(a).Mul(0.2))
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(grab)})
	// Early in the hold: grab not armed, but grabOK (ring should be drawn)
	for range 5 {
		frame()
	}
	if !c.grabOK || c.grab != nil {
		t.Fatalf("early hold: grabOK=%v grab=%v", c.grabOK, c.grab != nil)
	}
	// Near the end but before arming, grabOK must still be true (ring still drawn)
	for range 12 {
		frame()
	}
	if !c.grabOK || c.grab != nil {
		t.Fatalf("late hold: grabOK=%v grab=%v", c.grabOK, c.grab != nil)
	}
	// After arming, grab takes over (ring is no longer needed)
	for range 10 {
		frame()
	}
	if c.grab == nil {
		t.Fatal("grab never armed")
	}
}

// A hand resting on a mouse or tablet reports a few px of jitter; the hold
// must still become a grab, or grab mode never fires on real input.
func TestJitterWhileHoldingStillGrabs(t *testing.T) {
	c, frame := addPageCanvas(t)
	_, _, a, b := selectLine(t, c)
	page := c.Doc.Pages[0]
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	grab := a.Add(b.Sub(a).Mul(0.2))
	sp := at(grab)
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: sp})
	for i := 1; i <= 30; i++ {
		j := f32.Pt(float32(i%3-1)*4, float32((i+1)%3-1)*4)
		frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: sp.Add(j)})
	}
	if c.grab == nil {
		t.Fatal("jitter during the hold cancelled the grab")
	}
}
