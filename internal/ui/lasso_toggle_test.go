package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
)

// Pressing V twice in a row: pen → V → lasso → V → back to pen (user, 21
// Dec — mirrors the eraser's press-again cancel; plan 69).
func TestVToggleLassoAndBack(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.cv.SetTool(canvas.Pen)
	k.press(0, "V")
	if k.cv.Tool != canvas.Select || k.arrowSel || k.cv.SelectBox {
		t.Fatalf("after V: tool=%v arrowSel=%v SelectBox=%v, want Select/lasso (not arrow)", k.cv.Tool, k.arrowSel, k.cv.SelectBox)
	}
	k.press(0, "V")
	if k.cv.Tool != canvas.Pen || k.arrowSel || k.cv.SelectBox {
		t.Fatalf("after second V: tool=%v arrowSel=%v SelectBox=%v, want pen back", k.cv.Tool, k.arrowSel, k.cv.SelectBox)
	}
}

// V picks the lasso from arrow mode too, and pressing it again restores arrow
// mode (both the tool and the arrow flag come back).
func TestVToggleRestoresArrowMode(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.pickArrow()
	k.press(0, "V")
	if k.cv.Tool != canvas.Select || k.arrowSel || k.cv.SelectBox {
		t.Fatalf("arrow → V: tool=%v arrowSel=%v SelectBox=%v, want lasso", k.cv.Tool, k.arrowSel, k.cv.SelectBox)
	}
	k.press(0, "V")
	if k.cv.Tool != canvas.Select || !k.arrowSel || !k.cv.SelectBox {
		t.Fatalf("V → V: tool=%v arrowSel=%v SelectBox=%v, want arrow mode back", k.cv.Tool, k.arrowSel, k.cv.SelectBox)
	}
}

// Picking another tool while in lasso clears the selection (SetTool does so
// for non-Select tools); V toggles back to pen and clears the selection too.
func TestVBackToPenClearsSelection(t *testing.T) {
	k := newKeyApp(t, document.New())
	page := k.doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = append(layer.Items, &document.Stroke{Tool: document.ToolPen, Width: 2,
		Points: nil})
	k.cv.SetTool(canvas.Select)
	k.cv.SelectBox = false
	k.arrowSel = false
	k.lassoBefore, k.lassoBeforeArrow = canvas.Pen, false

	if !k.toolActive(canvas.Select) {
		t.Fatal("expected to be in lasso mode")
	}
	k.press(0, "V")
	if k.cv.Tool != canvas.Pen || k.arrowSel || k.cv.SelectBox {
		t.Fatalf("after V: tool=%v arrowSel=%v SelectBox=%v, want pen back", k.cv.Tool, k.arrowSel, k.cv.SelectBox)
	}
	if k.cv.HasSelection() {
		t.Fatal("selection stayed after V left the lasso")
	}
}

// While a selection is being dragged, V is ignored (still); a hand-picked
// lasso pressed again goes back to the tool it came from.
func TestIgnoredWhileDragging(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.cv.SetTool(canvas.Select)
	k.arrowSel, k.cv.SelectBox = false, false
	k.lassoBefore, k.lassoBeforeArrow = canvas.Pen, false
	k.press(0, "V")
	if k.cv.Tool != canvas.Pen || k.arrowSel || k.cv.SelectBox {
		t.Fatalf("V while in lasso: tool=%v arrowSel=%v SelectBox=%v, want pen back", k.cv.Tool, k.arrowSel, k.cv.SelectBox)
	}
}

// A draw-and-hold snap lands in the lasso mode (plan 19); with plan 37 V no
// longer leaves it — tapping empty space does (plan 33, see
// TestSnapLassoClearsOnEmptyTapReturnsToPen).
func TestSnapLandsInLassoAndVReturnsToPen(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.cv.OnSnapped = k.onSnappedToLasso
	k.cv.SetTool(canvas.Pen)

	// Draw a straight line with draw-and-hold on the page, through the
	// app's real pointer router.
	var ops op.Ops
	now := time.Now()
	frame := func(evs ...pointer.Event) {
		for _, e := range evs {
			k.r.Queue(e)
		}
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
			Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
		now = now.Add(16 * time.Millisecond)
		k.handleKeys(gtx)
		k.handleClicks(gtx)
		k.canvasArea(gtx)
		k.r.Frame(&ops)
	}
	// Lay out once so the canvas knows its view, then pick page points.
	frame()
	scr := func(x, y float32) f32.Point {
		p, ok := k.cv.PageToScreen(0, f32.Pt(x, y))
		if !ok {
			t.Fatalf("page point (%v,%v) off screen", x, y)
		}
		return p
	}
	ev := func(kind pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
	}
	a, b := f32.Pt(180, 150), f32.Pt(420, 160)
	frame(ev(pointer.Press, scr(a.X, a.Y)))
	for i := 1; i <= 12; i++ {
		q := a.Add(b.Sub(a).Mul(float32(i) / 12))
		frame(ev(pointer.Move, scr(q.X, q.Y)))
	}
	for range 40 { // 640 ms: past holdSnap
		frame()
	}
	frame(ev(pointer.Release, scr(b.X, b.Y)))

	if k.cv.Tool != canvas.Select || k.arrowSel || k.cv.SelectBox {
		t.Fatalf("after snap: tool=%v arrowSel=%v SelectBox=%v, want lasso (Select, not arrow)", k.cv.Tool, k.arrowSel, k.cv.SelectBox)
	}
	if !k.cv.HasSelection() {
		t.Fatal("the snapped shape wasn't selected")
	}
	// A snapped lasso (lassoAuto) is not hand-picked: pressing V must NOT
	// yank it back to the pen (user, 21 Dec — "② 不要").
	k.press(0, "V")
	if k.cv.Tool != canvas.Select || k.arrowSel || k.cv.SelectBox {
		t.Fatalf("after V on snapped lasso: tool=%v arrowSel=%v SelectBox=%v, want still lasso", k.cv.Tool, k.arrowSel, k.cv.SelectBox)
	}
}

// snapShapedPen draws a straight line with draw-and-hold through the app's
// pointer router and returns the frame function, so tests can keep using
// the canvas (plan 33).
func snapShapedPen(t *testing.T, k *keyApp) func(evs ...pointer.Event) {
	t.Helper()
	k.cv.SetTool(canvas.Pen)
	var ops op.Ops
	now := time.Now()
	frame := func(evs ...pointer.Event) {
		for _, e := range evs {
			k.r.Queue(e)
		}
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
			Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
		now = now.Add(16 * time.Millisecond)
		k.handleKeys(gtx)
		k.handleClicks(gtx)
		k.canvasArea(gtx)
		k.r.Frame(&ops)
	}
	frame()
	scr := func(x, y float32) f32.Point {
		p, ok := k.cv.PageToScreen(0, f32.Pt(x, y))
		if !ok {
			t.Fatalf("page point (%v,%v) off screen", x, y)
		}
		return p
	}
	ev := func(kind pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
	}
	a, b := f32.Pt(180, 150), f32.Pt(420, 160)
	frame(ev(pointer.Press, scr(a.X, a.Y)))
	for i := 1; i <= 12; i++ {
		q := a.Add(b.Sub(a).Mul(float32(i) / 12))
		frame(ev(pointer.Move, scr(q.X, q.Y)))
	}
	for range 40 { // 640 ms: past holdSnap
		frame()
	}
	frame(ev(pointer.Release, scr(b.X, b.Y)))
	return frame
}

// A draw-and-hold snap enters the lasso; tapping empty space drops the
// selection and goes back to the pen the snap came from (plan 33).
func TestSnapLassoClearsOnEmptyTapReturnsToPen(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.cv.OnSnapped = k.onSnappedToLasso
	k.cv.OnLassoCleared = k.onLassoCleared
	frame := snapShapedPen(t, k)
	if k.cv.Tool != canvas.Select || k.arrowSel || !k.cv.HasSelection() {
		t.Fatalf("after snap: tool=%v arrowSel=%v sel=%v, want selected in lasso", k.cv.Tool, k.arrowSel, k.cv.HasSelection())
	}
	// Tap empty page space inside the window, far from the line.
	empty, ok := k.cv.PageToScreen(0, f32.Pt(300, 420))
	if !ok {
		t.Fatal("empty page point off screen")
	}
	ev := func(kind pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
	}
	frame(ev(pointer.Press, empty))
	frame(ev(pointer.Move, empty.Add(f32.Pt(2, 0))))
	frame(ev(pointer.Release, empty))
	if k.cv.Tool != canvas.Pen || k.arrowSel {
		t.Fatalf("after empty tap: tool=%v arrowSel=%v, want pen", k.cv.Tool, k.arrowSel)
	}
	if k.cv.HasSelection() {
		t.Fatal("selection stayed after the empty tap")
	}
}

// Plan 76 (user, 21 Dec): a lasso entered by hand (V) also exits on a tap
// on empty space — back to the tool it came from (was: plan 33 only
// auto-restored the snap path).
func TestManualVLassoExitsOnEmptyTap(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.cv.OnLassoCleared = k.onLassoCleared
	k.cv.OnLassoBlankTap = k.onLassoBlankTap
	k.cv.SetTool(canvas.Pen)
	k.press(0, "V")
	if k.cv.Tool != canvas.Select {
		t.Fatal("V did not enter lasso")
	}
	// The hand-picked lasso remembers where it came from, so the empty tap
	// can restore it.
	if k.lassoBefore != canvas.Pen {
		t.Fatalf("after V: lassoBefore = %v, want pen", k.lassoBefore)
	}
	// Select something with a real lasso, then tap empty space.
	var ops op.Ops
	now := time.Now()
	ev := func(kind pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
	}
	frame := func(evs ...pointer.Event) {
		for _, e := range evs {
			k.r.Queue(e)
		}
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
			Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
		now = now.Add(16 * time.Millisecond)
		k.handleKeys(gtx)
		k.handleClicks(gtx)
		k.canvasArea(gtx)
		k.r.Frame(&ops)
	}
	frame()
	// Put a small stroke on the page and lasso around it.
	scr := func(x, y float32) f32.Point {
		p, ok := k.cv.PageToScreen(0, f32.Pt(x, y))
		if !ok {
			t.Fatalf("page point (%v,%v) off screen", x, y)
		}
		return p
	}
	frame(ev(pointer.Press, scr(100, 100)))
	for i := 1; i <= 10; i++ {
		frame(ev(pointer.Move, scr(100+float32(i)*10, 100)))
	}
	frame(ev(pointer.Release, scr(200, 100)))
	// A click on empty space (press + release, no loop drawn): the lasso
	// exits, back to the pen it came from.
	empty := scr(400, 350)
	frame(ev(pointer.Press, empty))
	frame(ev(pointer.Release, empty))
	if k.cv.Tool != canvas.Pen {
		t.Fatalf("manual V lasso after empty tap: tool=%v, want pen", k.cv.Tool)
	}
	if k.cv.HasSelection() {
		t.Fatal("selection stayed after the empty tap")
	}
}

// Pressing V in a hand-picked lasso goes back to the tool it came from
// (user, 21 Dec — mirrors the eraser's press-again cancel). P still switches
// back like any other tool key.
func TestVPickStaysLasso(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.cv.SetTool(canvas.Pen)
	k.press(0, "V")
	if k.cv.Tool != canvas.Select || k.arrowSel || k.cv.SelectBox {
		t.Fatalf("after V: tool=%v arrowSel=%v SelectBox=%v, want lasso", k.cv.Tool, k.arrowSel, k.cv.SelectBox)
	}
	k.press(0, "V")
	if k.cv.Tool != canvas.Pen || k.arrowSel || k.cv.SelectBox {
		t.Fatalf("after second V: tool=%v arrowSel=%v SelectBox=%v, want pen back", k.cv.Tool, k.arrowSel, k.cv.SelectBox)
	}
	// P still switches back, like any other tool key.
	k.cv.SetTool(canvas.Select)
	k.press(0, "P")
	if k.cv.Tool != canvas.Pen {
		t.Fatalf("after P: tool=%v, want pen", k.cv.Tool)
	}
}

// A lasso entered by a draw-and-hold snap (lassoAuto) is not hand-picked:
// pressing V stays in the lasso (user, 21 Dec — "② 不要").
func TestVSkippedOnSnappedLasso(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.cv.SetTool(canvas.Pen)
	k.enterLassoFrom(canvas.Pen, false, true) // as onSnappedToLasso does
	k.press(0, "V")
	if k.cv.Tool != canvas.Select || k.arrowSel || k.cv.SelectBox {
		t.Fatalf("after V on snapped lasso: tool=%v arrowSel=%v SelectBox=%v, want still lasso", k.cv.Tool, k.arrowSel, k.cv.SelectBox)
	}
}
