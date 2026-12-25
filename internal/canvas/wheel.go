package canvas

import (
	"math"

	"gioui.org/f32"
)

// Wheel handling for a Mac trackpad and a low-resolution dial (Gaomon-type
// tablets).
//
// A Mac trackpad reports smooth, precise scrolling (pointer.Event.ScrollPrecise)
// on both axes. It passes straight through with a bounded step, so horizontal
// and vertical swipes feel identical with no direction-deciding delay.
//
// The dial reports pointer.Scroll with alternating sign spikes: one direction
// of turn can send -38, -40, -10, +18, +38, +36 … so applying every event
// as-is makes the page jump, and applying the big negative ones makes it jump
// the other way. wheelFilter collects a few ticks to name a stroke's
// direction, then hands out bounded steps that agree with it; ticks against
// the direction are absorbed until the dial really turns the other way.
type wheelFilter struct {
	acc  f32.Point // ticks collected while deciding the direction
	dir  int       // +1 / -1: direction of the current stroke; 0 = deciding
	run  int       // ticks since the stroke began (or since the last tick in dir)
	step f32.Point // pending step in dir
}

const (
	// wheelLeak: an idle leak on the deciding sum.
	wheelLeak = 0.55
	// wheelDecide: ticks collected before a stroke's direction is fixed.
	// The dial's strokes open with a couple of spikes against the real
	// direction (-38, -40, -10 then +18, +38 …); this many ticks lets the
	// real turn outweigh them.
	wheelDecide = 5
	// wheelReverse: consecutive ticks against dir that confirm a reversal.
	wheelReverse = 2
	// wheelMin: don't hand out micro-steps (keeps the page from jittering).
	wheelMin = 2.0
	// wheelMax: the biggest single step the page takes, px.
	wheelMax = 40.0
)

// signedDir returns +1 / -1 / 0 for the sign of v.
func signedDir(v float32) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// feed runs one raw scroll event through the filter. Precise (Mac trackpad)
// scrolling passes straight through on both axes with a wheelMax cap; coarse
// wheel / dial ticks go through the direction filter below.
func (w *wheelFilter) feed(in f32.Point, precise bool) f32.Point {
	if precise {
		*w = wheelFilter{}
		if d := hypot(in); d > wheelMax {
			return in.Mul(wheelMax / d)
		}
		return in
	}
	s := signedDir(in.Y)
	if s == 0 {
		return f32.Point{}
	}
	if w.dir != 0 {
		return w.committed(s, in)
	}
	// Deciding the stroke's direction: collect wheelDecide ticks, then take
	// the sign of the (leaky) sum. Nothing moves the page yet.
	w.acc.X = w.acc.X*wheelLeak + in.X
	w.acc.Y = w.acc.Y*wheelLeak + in.Y
	w.run++
	if w.run < wheelDecide {
		return f32.Point{}
	}
	w.dir = signedDir(w.acc.Y)
	w.step = w.acc
	w.acc = f32.Point{}
	w.run = 0
	if w.dir == 0 {
		return f32.Point{}
	}
	return w.emit()
}

// committed handles ticks once the stroke's direction is fixed.
func (w *wheelFilter) committed(s int, in f32.Point) f32.Point {
	if s != w.dir {
		w.run++
		if w.run < wheelReverse {
			return f32.Point{}
		}
		// A real reversal: start over so the new stroke is read from its
		// own ticks.
		*w = wheelFilter{}
		return f32.Point{}
	}
	w.run = 0
	w.step.X = w.step.X*wheelLeak + in.X
	w.step.Y = w.step.Y*wheelLeak + in.Y
	return w.emit()
}

// emit hands out the pending step, if it is big enough to matter.
func (w *wheelFilter) emit() f32.Point {
	out := w.step
	w.step = f32.Point{}
	if hypot(out) < wheelMin {
		return f32.Point{}
	}
	if hypot(out) > wheelMax {
		out = out.Mul(wheelMax / hypot(out))
	}
	return out
}

// fabs is the float32 absolute value helper used by the filter tests.
func fabs(v float32) float32 {
	return float32(math.Abs(float64(v)))
}
