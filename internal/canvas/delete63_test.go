package canvas

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"dot/internal/document"
)

// Plan 63 regression: the real crash was a lasso hold that switched to the
// "select object" move gesture (gesture==gMove) while the button was still
// down, then Delete removed c.sel but left gesture==gMove. The next pointer
// move entered drag()'s `case gMove` and dereferenced the nil c.sel:
//
//   panic: SIGSEGV addr=0x70
//   canvas.(*Canvas).drag  tools.go:346  c.sel.move, c.guides = ...
//
// Reproduce that exact sequence and assert it neither panics nor leaves a
// dangling gesture. (A panic in this test = the bug is back.)
func TestDeleteDuringLassoMoveGestureDoesNotPanic(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	stroke := &document.Stroke{Tool: document.ToolPen, Width: 2, Points: []f32.Point{{X: 200, Y: 290}, {X: 260, Y: 310}}}
	layer.Items = append(layer.Items, stroke)
	c.Tool = Select

	at := func(x, y float32) f32.Point { return c.toScreen(page, f32.Pt(x, y)) }
	ev := func(k pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
	}

	// A closed lasso around the stroke, held long enough to auto-select, and
	// crucially WITHOUT a Release: the pointer/button is still down.
	frame(ev(pointer.Press, at(180, 270)))
	frame(ev(pointer.Move, at(280, 270)))
	frame(ev(pointer.Move, at(280, 330)))
	frame(ev(pointer.Move, at(180, 330)))
	frame(ev(pointer.Move, at(180, 270)))
	for range 40 {
		frame() // hold past holdSnap -> checkLassoHold selects and sets gesture=gMove
	}
	if c.sel == nil {
		t.Fatal("lasso hold did not select anything")
	}
	if c.gesture != gMove {
		t.Fatalf("gesture after lasso hold = %v, want gMove", c.gesture)
	}

	// Delete the selection while the gesture is still gMove and the button is
	// still down — this is what the user did.
	c.DeleteSelection()
	if c.sel != nil {
		t.Fatal("DeleteSelection left a selection")
	}
	if c.gesture != gNone {
		t.Fatalf("gesture after delete = %v, want gNone (stale move gesture must end)", c.gesture)
	}

	// The very next drag used to crash on c.sel.move (tools.go:346).
	frame(ev(pointer.Move, at(200, 300)))
	frame(ev(pointer.Move, at(240, 320)))
	// Releasing must also be safe.
	frame(ev(pointer.Release, at(240, 320)))
	if c.gesture != gNone {
		t.Fatalf("gesture after release = %v, want gNone", c.gesture)
	}
}

// Each transform gesture dereferences c.sel in drag(). If a selection is
// removed while one of them is live, endSelectionGesture must end it so no
// later drag can act on a nil selection.
func TestEndSelectionGestureCoversAllTransforms(t *testing.T) {
	for _, g := range []gesture{gMove, gRotate, gScale, gStretch, gVertex} {
		c, _ := addPageCanvas(t)
		c.gesture = g
		c.guides = []guide{{}}
		c.dragHandle = 3
		c.endSelectionGesture()
		if c.gesture != gNone {
			t.Fatalf("gesture %v: endSelectionGesture left %v", g, c.gesture)
		}
		if c.guides != nil || c.dragHandle != -1 {
			t.Fatalf("gesture %v: stale guides/dragHandle not cleared", g)
		}
	}
}

// The drag() safety net: even if a caller leaves a sel-dependent gesture live
// with c.sel==nil (bypassing DeleteSelection), a drag must not panic. We call
// drag() directly: a bare pointer.Move without a preceding Press is treated as
// hover by Gio's router and never reaches drag().
func TestDragNilSelectionGuard(t *testing.T) {
	for _, g := range []gesture{gMove, gRotate, gScale, gStretch, gVertex} {
		c, _ := addPageCanvas(t)
		c.sel = nil
		c.gesture = g
		c.gPage = c.Doc.Pages[0] // drag() bails early when no page is under the pen
		// Need a non-nil gtx.Now? drag() only reads gtx.Now in gInk/gLasso
		// branches we never enter here.
		c.drag(layout.Context{}, pointer.Event{
			Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary,
			Position: c.toScreen(c.Doc.Pages[0], f32.Pt(200, 300)),
		})
		if c.gesture != gNone {
			t.Fatalf("gesture %v: drag guard left %v", g, c.gesture)
		}
	}
}
