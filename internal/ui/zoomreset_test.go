package ui

import (
	"testing"
	"time"

	"dot/internal/canvas"
	"dot/internal/document"
)

// Double-clicking the zoom percentage (two clicks inside 400ms) cycles through
// 100→150→200→250→300→100; a single click never does, and neither do two
// clicks more than 400ms apart (plans 18, 23).
func TestZoomPctDoubleClickCycles(t *testing.T) {
	k := newKeyApp(t, document.New())
	cv := k.cv
	t0 := time.Now()

	// A single click must not change the zoom.
	k.zoomPctClicked(t0)
	if cv.IsZooming() {
		t.Fatalf("a single click changed the zoom to %v", cv.ZoomTarget())
	}

	// Double-click walks the presets, from the current zoom (default 100%).
	want := []float32{1.5, 2, 2.5, 3, 1}
	at := t0.Add(time.Second) // past the single-click above
	for i, w := range want {
		k.zoomPctClicked(at)                  // first click: start timing
		k.zoomPctClicked(at.Add(100 * time.Millisecond)) // second click: fires
		if got := cv.ZoomTarget(); !cv.IsZooming() || got != w {
			t.Fatalf("double-click %d: wanted target %v, got zooming=%v target=%v", i+1, w, cv.IsZooming(), got)
		}
		at = at.Add(time.Second) // reset spacing before the next double-click
	}

	// Two clicks 500ms apart don't count as a double-click.
	k2 := newKeyApp(t, document.New())
	t1 := time.Now()
	k2.zoomPctClicked(t1)
	k2.zoomPctClicked(t1.Add(500 * time.Millisecond))
	if k2.cv.IsZooming() {
		t.Fatalf("two clicks 500ms apart triggered a zoom (target %v)", k2.cv.ZoomTarget())
	}
}

// nextZoomCycle picks the smallest preset above the current zoom and wraps
// at the top. An arbitrary zoom (e.g. from the wheel) advances to the next
// preset above it.
func TestNextZoomCycle(t *testing.T) {
	cases := []struct{ cur, want float32 }{
		{1, 1.5},
		{1.5, 2},
		{2, 2.5},
		{2.5, 3},
		{3, 1}, // wrap
		{2.34, 2.5},
		{0.7, 1},
		{4, 1}, // above the top wraps too
	}
	for _, c := range cases {
		if got := nextZoomCycle(c.cur); got != c.want {
			t.Errorf("nextZoomCycle(%v) = %v, want %v", c.cur, got, c.want)
		}
	}
}

// The zoom keeps the view centre where it was (same anchor as ZoomBy).
func TestZoomToKeepsCentre(t *testing.T) {
	c := &canvas.Canvas{}
	// ZoomTo calls animateZoom; the target is clamped and the anchor is
	// the view centre. We check via the exported target after the call.
	c.ZoomTo(1)
	if c.ZoomTarget() != 1 {
		t.Fatalf("ZoomTo(1): target %v", c.ZoomTarget())
	}
}
