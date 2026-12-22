package canvas

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
)

// drawHold70 draws with the pen along pts (page coordinates) and rests the
// pen long enough for draw-and-hold to snap — but does NOT lift the pen.
// No modifier is held anywhere: plan 70's grab and its snapping must work
// without Alt.
func drawHold70(c *Canvas, frame func(...pointer.Event), pts []f32.Point) {
	page := c.Doc.Pages[0]
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	ev := func(k pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
	}
	frame(ev(pointer.Press, at(pts[0])))
	for _, p := range pts[1:] {
		frame(ev(pointer.Move, at(p)))
	}
	for range 40 { // 16 ms frames: ≥ the 550 ms holdSnap
		frame(ev(pointer.Move, at(pts[len(pts)-1])))
	}
	if !c.snapped {
		panic("70 test setup: stroke did not snap")
	}
}

// Plan 70: after a hold-snap, moving the pen past the stillness slop —
// without lifting — commits the shape, selects it and grabs its end handle
// as a bend drag. The far end stays anchored; the release bakes the bend
// and clears the once-only snapping.
func TestHoldDragGrabsEndHandle(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	a, b := f32.Pt(180, 300), f32.Pt(440, 300)
	drawHold70(c, frame, linePts(a, b))
	before := len(page.TopLayer().Items)

	// A real move past the slop: the grab.
	frame(evg(pointer.Move, at(b.Add(f32.Pt(30, -20)))))
	if c.gesture != gBend {
		t.Fatalf("after the grab the gesture is %v, want gBend", c.gesture)
	}
	if c.sel == nil {
		t.Fatal("the held shape is not selected during the hold-drag")
	}
	if !c.holdDrag || c.snapHeld {
		t.Fatalf("holdDrag %v snapHeld %v, want holdDrag true and snapHeld false (no Alt: no snapping)", c.holdDrag, c.snapHeld)
	}
	if len(page.TopLayer().Items) != before+1 {
		t.Fatalf("the held shape was not committed: %d items, want %d", len(page.TopLayer().Items), before+1)
	}
	if c.bend == nil || c.bend.handle != 2 {
		t.Fatalf("bend handle is %v, want 2 (the end)", c.bend)
	}

	// Keep dragging: the end follows the pen, the far end stays put.
	drag := b.Add(f32.Pt(80, -60))
	frame(evg(pointer.Move, at(drag)))
	if c.bend == nil || hypot(c.bend.cur.Ctrl[2].Sub(drag)) > 1 {
		t.Fatalf("end handle did not follow the pen: %v want ~%v", c.bend.cur.Ctrl[2], drag)
	}
	if hypot(c.bend.cur.Ctrl[0].Sub(a)) > 0.01 {
		t.Fatalf("far end moved: %v want %v", c.bend.cur.Ctrl[0], a)
	}

	// Release with no modifier: the bend bakes, snapping is off again.
	frame(evg(pointer.Release, at(drag)))
	if c.gesture != gNone || c.holdDrag || c.snapHeld {
		t.Fatalf("release: gesture %v holdDrag %v snapHeld %v, want all cleared", c.gesture, c.holdDrag, c.snapHeld)
	}
	s, ok := page.TopLayer().Items[before].(*document.Stroke)
	if !ok || hypot(s.Ctrl[2].Sub(drag)) > 1 || hypot(s.Ctrl[0].Sub(a)) > 0.01 {
		t.Fatalf("the baked stroke did not keep the bent shape: %+v", s)
	}
}

// evg is a mouse event without any modifier (plan 70's no-Alt dragging).
func evg(k pointer.Kind, p f32.Point) pointer.Event {
	return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
}

// Plan 70: small drift while the pen rests on the snapped shape must not
// grab it — only a real move past the slop does.
func TestHoldDragJitterDoesNotGrab(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	tip := f32.Pt(440, 300)
	drawHold70(c, frame, linePts(f32.Pt(180, 300), tip))
	before := len(page.TopLayer().Items)
	for i := range 10 {
		frame(evg(pointer.Move, at(tip).Add(f32.Pt(float32(i%2)*8, 0)))) // 8 screen px < holdSlop
	}
	if c.gesture != gInk || c.bend != nil || c.sel != nil || len(page.TopLayer().Items) != before {
		t.Fatalf("8 px drift grabbed the shape: gesture %v bend %v sel %v items %d (was %d)",
			c.gesture, c.bend, c.sel, len(page.TopLayer().Items), before)
	}
}

// Plan 70's once-only snapping is OFF (user, 21 Dec): a hold-drag snaps
// without Alt no more — dropping the dragged end on a box does NOT stick it
// there; the end just lands where the pen left it.
func TestHoldDragSnapsWithoutAlt(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.TopLayer().Items = nil
	box := boxAt(f32.Pt(100, 100), f32.Pt(220, 180))
	page.TopLayer().Items = append(page.TopLayer().Items, box)
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }

	// Draw a line whose tip rests near (but not on) the box's top edge.
	tip := f32.Pt(160, 120) // inside the box, off the outline
	drawHold70(c, frame, linePts(f32.Pt(320, 320), tip))

	// Grab and drag the end onto the top edge; no Alt anywhere.
	edge := f32.Pt(160, 100)
	frame(evg(pointer.Move, at(tip.Add(f32.Pt(20, 10))))) // the grab
	if c.gesture != gBend {
		t.Fatalf("gesture %v, want gBend after the grab", c.gesture)
	}
	if c.snapHeld {
		t.Fatal("after the grab: snapHeld is true without Alt; the hold-drag must not snap on its own")
	}
	frame(evg(pointer.Move, at(edge)))
	if c.bend != nil && c.bend.sb != nil {
		t.Fatalf("the dragged end snapped to %v without Alt; want no snapping", c.bend.sb)
	}
	frame(evg(pointer.Release, at(edge)))
	s, ok := page.TopLayer().Items[1].(*document.Stroke)
	if !ok {
		t.Fatalf("item after release is %T", page.TopLayer().Items[1])
	}
	if s.Bind&document.BindEnd != 0 {
		t.Error("the end got bound to the box without Alt; want no snapping on a hold-drag")
	}
}
