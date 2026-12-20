package canvas

import (
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"

	"dot/internal/document"
	inp "dot/internal/input"
)

// fakeView is a stylus hook that also reports a window view handle, so
// the trackpad gesture queue (keyed by view) can be driven in a test.
type fakeView struct{ v uintptr }

func (f fakeView) Name() string                        { return "fake" }
func (f fakeView) Attach(app.ViewEvent)                {}
func (f fakeView) At(time.Duration) (inp.Reading, bool) { return inp.Reading{}, false }
func (f fakeView) View() uintptr                       { return f.v }

// Plan 45: NextZoomCycleTouch runs the shared ladder 100→200→300→100% when
// the zoom is on a preset, and resets to 100% from any other zoom (the
// "first tap goes to 100%" the plan asks for). 12-18: step 50% -> 100%.
func TestNextZoomCycleTouch(t *testing.T) {
	cases := []struct{ cur, want float32 }{
		{1, 2}, {2, 3}, {3, 1}, // on the ladder: advance, wrap
		{2.34, 1}, {0.7, 1}, {4, 1}, {1.42, 1}, // off-ladder: first tap -> 100%
		{1.499999, 1}, {2.0004, 3}, // eps tolerance: just-reached preset counts
	}
	for _, c := range cases {
		if got := NextZoomCycleTouch(c.cur); got != c.want {
			t.Errorf("NextZoomCycleTouch(%v) = %v, want %v", c.cur, got, c.want)
		}
	}
	if NextZoomCycleTouch(1) != NextZoomCycle(1) {
		t.Error("on-ladder step must agree with the plan-23 ladder")
	}
}

// Plan 45: a trackpad two-finger double tap (smart zoom) steps the zoom
// cycle via the canvas gesture queue; repeated taps walk 100→200→300→100,
// even while a zoom animation is still running (the target is the base).
func TestSmartZoomStepsCycle(t *testing.T) {
	doc := document.New()
	doc.Pages[0].Layers[0].Items = nil
	const view = uintptr(424242)
	c := New(doc, &document.History{}, inp.NewProviderFor(fakeView{v: view}), nil)
	c.zooming, c.zoomTarget, c.Zoom = false, 1, 1
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Now: time.Unix(1000, 0)}
	frame := func() {
		gtx.Now = gtx.Now.Add(16 * time.Millisecond)
		c.animate(gtx)
	}
	frame() // baseline: no gesture pending
	want := []float32{2, 3, 1}
	for i, w := range want {
		inp.PushSmart(view)
		frame() // takes the gesture
		if c.ZoomTarget() != w {
			t.Fatalf("tap %d: smart zoom target %v, want %v", i, c.ZoomTarget(), w)
		}
		if i%2 == 0 {
			// Let the animation run a few frames: still the same target,
			// and the next tap (mid-animation) must advance from the target.
			frame()
			if c.ZoomTarget() != w {
				t.Fatalf("tap %d: target moved mid-animation to %v (want %v)", i, c.ZoomTarget(), w)
			}
		}
		c.Zoom, c.zooming = c.ZoomTarget(), false // settle instantly for the next step
	}
	// From an off-ladder zoom (a pinch or wheel), the first tap goes to 100%.
	c.Zoom, c.zooming = 2.34, false
	inp.PushSmart(view)
	frame()
	if c.ZoomTarget() != 1 {
		t.Fatalf("off-ladder tap: target %v, want 1 (100%%)", c.ZoomTarget())
	}
	// Pinch (z != 1) still zooms directly, not through the cycle.
	c.Zoom, c.zooming = 1, false
	inp.PushPinch(view, 0.25) // magnify 0.25 -> *1.25
	frame()
	if !(c.Zoom > 1.1 && c.Zoom < 1.4) {
		t.Fatalf("pinch: zoom %v, want about 1.25", c.Zoom)
	}
}
