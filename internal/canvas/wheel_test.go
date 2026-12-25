package canvas

import (
	"testing"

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
	-18, -44, -18, -18, 22, 14, -18, 6, -22, -8, -18, -38, 18, -6, -28, -22,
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
		d := w.feed(f32.Pt(0, y), false)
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
			d := w.feed(f32.Pt(0, y), false)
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
		sum += w.feed(f32.Pt(0, 40), false).Y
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
		w.feed(f32.Pt(0, y), false)
	}
	if d := w.feed(f32.Pt(0, -38), false); d.Y < 0 {
		t.Errorf("a lone opposite tick moved the page backwards: %v", d)
	}
	if d := w.feed(f32.Pt(0, 30), false); d.Y <= 0 {
		t.Errorf("forward tick after a glitch was dropped: %v", d)
	}
}

// Plan 86: Mac trackpad (precise) scroll passes straight through on both
// axes from the very first frame, with no Y gate and no direction-deciding
// wait. Pure horizontal, pure vertical and diagonal all behave alike.
func TestWheelFilterPreciseBothAxes(t *testing.T) {
	var w wheelFilter
	cases := []f32.Point{
		{X: 12, Y: 0},
		{X: -8, Y: 0},
		{X: 0, Y: 15},
		{X: 9, Y: -11},
	}
	for _, in := range cases {
		if d := w.feed(in, true); d != in {
			t.Errorf("precise scroll %v returned %v, want pass-through", in, d)
		}
	}
	// A fast flick is capped by wheelMax, preserving the X/Y ratio.
	fast := f32.Pt(120, 0)
	if d := w.feed(fast, true); d.X != wheelMax || d.Y != 0 {
		t.Errorf("precise flick %v returned %v, want X=%v", fast, d, wheelMax)
	}
}

// Plan 86: the coarse dial / wheel filter is untouched — a pure horizontal
// coarse tick is still gated by Y, so the Gaomon dial keeps its plan-40
// behaviour byte-for-byte.
func TestWheelFilterCoarseHorizontalStillFiltered(t *testing.T) {
	var w wheelFilter
	for i := 0; i < 8; i++ {
		if d := w.feed(f32.Pt(30, 0), false); d != (f32.Point{}) {
			t.Fatalf("coarse horizontal tick %d moved the page: %v", i, d)
		}
	}
}
