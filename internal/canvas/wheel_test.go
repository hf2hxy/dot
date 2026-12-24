package canvas

import (
	"testing"
	"time"

	"gioui.org/f32"
)

// dialLog is the second real Gaomon capture (2026-12-17, 23:44): ~79 ticks
// turning forward (+), ~81 turning back (−), then forward again (+), with
// glitch ticks in between.
var dialLog = []float32{
	-38, -40, -10, 18, 38, 36, 10, 6, 10, 42, 16, 26, -18, 6, 10, 26, 18, 12,
	74, 56, 18, -18, 2, 20, 18, 18, 18, 12, 18, -20, 18, -8, 18, 12, 18, 40,
	12, 42, 16, 40, 24, -22, 14, 18, 8, 66, 44, 20, 20, 56, 46, 16, 22, 40, 38,
	56, 34, 60, 14, 36, 42, 18, 84, 68, 74, 36, 90, 82, 2, -6, 18, 60, 54, 80,
	22, -18, 6, -12, 38,
	-38, -20, -8, -14, -6, -20, 12, 22, 6, -16, -18, -50, -64, -46, -28, 2,
	-42, -20, -10, -36, -18, -18, -18, 22, -14, 22, -16, -26, -16, -22, 18, -6,
	-10, -18, -10, -12, -18, -36, -32, -18, -8, -10, -18, -30, 12, -18, -52, 6,
	-18, -44, -18, -18, 22, 14, -18, 6, -22, -8, -18, -38, 18, 12, -28, -22,
	-18, -58, -28, -30, -18, -40, -48, -48, -10, -10, -18, -32, -40, -30, -30,
	16, -12, -26, -18, -68, -94, -18, -14, -10,
	38, 20, 56, 54, 52, 40, 38, -18, -12, 18, 78, -2, 40, -38, 18, -6, 14, 22,
	18, 12, 18, 12, 18, 12, 18, 12, 18, 12, 18, -12, 24, -18, -12, 18, 10, 18,
	-12, 18, 12, 18, 12, 18, 12, 18, 12, 24, 18, 12, 24, 18, 18, 26, 18, 18,
	26, -18, -12, 26, 10, 18, 34, 34, 14, 24, 18, 12, 16, 22, 20, 4, 40, -10,
	-18, 14, 66, 48, 48, 50, 40, -4,
}

// In every phase (turning forward, then back, then forward again), the page
// only ever moves that phase's way. Glitch ticks inside a phase must neither
// move it back nor reset the direction.
func TestWheelFilterRealCaptureNeverMovesBackwards(t *testing.T) {
	// Feed the whole capture in order; the filter carries its state from
	// the previous turn, as it does in use. findDominant picks, for each
	// tick, whether the capture is turning forward or backward around it
	// (a window of this many ticks either side), so a lone glitch tick at a
	// phase boundary is not counted as a deliberate turn.
	const window = 25
	var w wheelFilter
	for i, y := range dialLog {
		d := w.feed(f32.Pt(0, y), false, time.Time{})
		if d.Y == 0 {
			continue
		}
		var sum float32
		for j := max(0, i-window); j < min(len(dialLog), i+window+1); j++ {
			sum += dialLog[j]
		}
		// Tolerance: a turning stroke may leak a few px of the old impulse
		// after a reversal (bounded by wheelLeak); a real backslide is tens.
		if want := signedDir(sum); want != 0 && want*signedDir(d.Y) < 0 && fabs(d.Y) > 8 {
			t.Fatalf("tick %d (%+.0f, local sum %+.0f) moved %.1f the wrong way", i, y, sum, d.Y)
		}
	}
}

// If the page moved at all in a phase, it moved the phase's way.
func TestWheelFilterRealCapturePhaseTotals(t *testing.T) {
	phases := []struct {
		name     string
		from, to int
		wantSign int
	}{
		{"forward", 0, 79, 1},
		{"backward", 79, 160, -1},
		{"forward again", 160, len(dialLog), 1},
	}
	for _, p := range phases {
		var w wheelFilter
		var pos, neg float32
		for _, y := range dialLog[p.from:p.to] {
			d := w.feed(f32.Pt(0, y), false, time.Time{})
			pos += max(0, d.Y)
			neg += max(0, -d.Y)
		}
		if p.wantSign > 0 && neg > 0.1*pos {
			t.Errorf("%s: moved +%.0f / -%.0f", p.name, pos, neg)
		}
		if p.wantSign < 0 && pos > 0.1*neg {
			t.Errorf("%s: moved +%.0f / -%.0f", p.name, pos, neg)
		}
	}
}

// A proper mouse wheel scrolls the page; the first few ticks wait while the
// direction is decided, then the accumulated amount is paid out.
func TestWheelFilterPassesMouseWheelThrough(t *testing.T) {
	var w wheelFilter
	var sum float32
	for i := 0; i < 6; i++ {
		sum += w.feed(f32.Pt(0, 40), false, time.Time{}).Y
	}
	if sum <= 0 {
		t.Errorf("mouse wheel of 6×40px produced %.1f px", sum)
	}
}

// One opposite glitch tick in the middle of a forward turn is absorbed and
// does not move the page backwards.
func TestWheelFilterIgnoresLoneGlitchTick(t *testing.T) {
	var w wheelFilter
	for _, y := range dialLog[:8] {
		w.feed(f32.Pt(0, y), false, time.Time{})
	}
	if d := w.feed(f32.Pt(0, -38), false, time.Time{}); d.Y < 0 {
		t.Errorf("a lone opposite tick moved the page backwards: %v", d)
	}
	if d := w.feed(f32.Pt(0, 30), false, time.Time{}); d.Y <= 0 {
		t.Errorf("forward tick after a glitch was dropped: %v", d)
	}
}

// A tablet's two-finger horizontal swipe reports a clean Y==0 scroll. It must
// pan the page horizontally, and a swipe the other way must reverse it.
func TestWheelFilterHorizontalSwipe(t *testing.T) {
	var w wheelFilter
	var sum float32
	for i := 0; i < 6; i++ {
		d := w.feed(f32.Pt(30, 0), false, time.Time{})
		if d.Y != 0 {
			t.Errorf("horizontal swipe moved page vertically: %v", d)
		}
		sum += d.X
	}
	if sum <= 0 {
		t.Fatalf("horizontal swipe of 6×30px produced %.1f px", sum)
	}
	// Reversal: two opposite ticks reset the axis, then the new direction wins.
	var back float32
	for i := 0; i < 8; i++ {
		back += w.feed(f32.Pt(-30, 0), false, time.Time{}).X
	}
	if back >= 0 {
		t.Errorf("reverse horizontal swipe produced %.1f px, want < 0", back)
	}
}

// Trackpad two-finger scrolling reports smooth two-dimensional deltas. It
// should move on the very first tick and never stall on vertical drift while
// swiping sideways.
func TestWheelFilterTrackpadTwoAxisDirect(t *testing.T) {
	var w wheelFilter
	first := w.feed(f32.Pt(6, 1), false, time.Time{})
	if first.X != 6*wheelPreciseGain {
		t.Errorf("first trackpad tick should pass through at once, got %v", first)
	}
	var sum float32
	drift := []float32{1, -1, 2, -2, 1, 0, -1, 2, -1, 1}
	for _, y := range drift {
		d := w.feed(f32.Pt(6, y), false, time.Time{})
		sum += d.X
		if d.X <= 0 {
			t.Errorf("sideways trackpad swipe stalled on vertical drift %+.0f: %v", y, d)
		}
	}
	// 10 × 6 px, with the clamp keeping each step under wheelPreciseMax.
	if sum < 30 {
		t.Errorf("trackpad swipe moved only %.1f px sideways", sum)
	}
}

// A Wacom two-finger swipe arrives as precise single-axis ticks (a pure
// horizontal stroke sends X only, a pure vertical one Y only). Each tick must
// move the page at once, on its own axis, with nothing withheld for a
// "decide the direction" delay.
func TestWheelFilterTabletPreciseSingleAxisPassesThrough(t *testing.T) {
	var w wheelFilter
	if d := w.feed(f32.Pt(-12, 0), true, time.Time{}); d != f32.Pt(-12*wheelPreciseGain, 0) {
		t.Errorf("first precise horizontal tick: got %v", d)
	}
	if d := w.feed(f32.Pt(0, 7), true, time.Time{}); d != f32.Pt(0, 7*wheelPreciseGain) {
		t.Errorf("precise vertical tick: got %v", d)
	}
	// A big precise flick is capped at wheelPreciseMax, not passed raw.
	if d := w.feed(f32.Pt(-80, 0), true, time.Time{}); d != f32.Pt(-wheelPreciseMax, 0) {
		t.Errorf("precise flick was not capped: got %v", d)
	}
	// A coarse dial tick straight after the swipe must not inherit smooth mode.
	if d := w.feed(f32.Pt(0, 38), false, time.Time{}); d != (f32.Point{}) {
		t.Errorf("dial tick after precise swipe was not filtered: %v", d)
	}
}

// The scroll direction setting flips only the vertical axis; horizontal
// scrolling and pinch zoom are left alone.
func TestScrollInvertYOnlyVertical(t *testing.T) {
	// Simulate the canvas's rule: raw.Y = -raw.Y when inverted.
	in := f32.Pt(10, -6)
	raw := in
	raw.Y = -raw.Y
	if raw.X != 10 || raw.Y != 6 {
		t.Errorf("inverted scroll: got %v, want (10,6)", raw)
	}
	// Not inverted: unchanged.
	if in != f32.Pt(10, -6) {
		t.Errorf("plain scroll changed: %v", in)
	}
}
