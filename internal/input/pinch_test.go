package input

import (
	"math"
	"testing"
	"time"
)

func takeZoom(view uintptr) float32 {
	gestures.Lock()
	defer gestures.Unlock()
	q := queue(view)
	z := q.zoom
	q.zoom = 1
	return z
}

func resetGesture(view uintptr) {
	gestures.Lock()
	defer gestures.Unlock()
	delete(gestures.byView, view)
}

// Tiny magnify jitter from a two-finger drag (fingers stay the same distance
// apart) must never zoom the canvas.
func TestPinchDeadZoneIgnoresDragJitter(t *testing.T) {
	const view = uintptr(9001)
	defer resetGesture(view)
	for _, m := range []float32{0.003, -0.002, 0.004, -0.005, 0.002, -0.001, 0.003, -0.002} {
		pushGesture(view, m, false)
	}
	if got := takeZoom(view); got != 1 {
		t.Errorf("drag jitter zoomed to %v, want 1", got)
	}
}

// A deliberate pinch (sustained distance change) crosses the dead zone and
// zooms in both directions.
func TestPinchDeliberateZoom(t *testing.T) {
	for _, sign := range []float32{1, -1} {
		view := uintptr(9100)
		if sign < 0 {
			view = 9101
		}
		resetGesture(view)
		for i := 0; i < 8; i++ {
			pushGesture(view, sign*0.01, false)
		}
		got := takeZoom(view)
		want := float32(1) + sign*0.08
		if math.Abs(float64(got-want)) > 0.005 {
			t.Errorf("pinch sign %+.0f: zoom=%v, want ~%v", sign, got, want)
		}
		resetGesture(view)
	}
}

// Pausing longer than pinchIdle between small drifts must not accumulate them
// into a phantom pinch.
func TestPinchIdleResetsDeadZone(t *testing.T) {
	const view = uintptr(9201)
	defer resetGesture(view)
	pushGesture(view, 0.03, false)
	gestures.Lock()
	queue(view).lastMagnify = time.Now().Add(-pinchIdle - time.Second)
	gestures.Unlock()
	pushGesture(view, 0.03, false)
	if got := takeZoom(view); got != 1 {
		t.Errorf("separate drifts accumulated into zoom %v", got)
	}
}
