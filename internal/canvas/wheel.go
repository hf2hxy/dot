package canvas

import (
	"math"
	"time"

	"gioui.org/f32"
)

// Wheel handling for scrolling tablets, touchpads and dials.
//
// A drawing tablet's two-finger swipe and the Mac trackpad both arrive as
// pointer.Scroll with pointer.Mouse source: they are smooth (precise)
// scrolling and the OS has already applied the user's natural-scroll
// direction to them. They pass straight through, so a tablet swipe lands
// the same way as the trackpad — both axes, every frame.
//
// A low-resolution dial (Gaomon-type tablets) reports pointer.Scroll too,
// but with alternating sign spikes: one direction of turn can send
// -38, -40, -10, +18, +38, +36 … so applying every event as-is makes the
// page jump, and applying the big negative ones makes it jump the other
// way. Those ticks arrive as single-axis, non-precise scroll events; they
// go through a dial filter that collects a few ticks to name the stroke's
// direction, then hands out bounded steps that agree with it, absorbing
// ticks against the direction until the dial really turns the other way.
//
// A real Wacom two-finger swipe can be single-axis per event (a pure
// horizontal or vertical stroke gives only X or only Y). It is told apart
// from the dial by whether the stroke is precise-and-smooth (Wacom / Mac
// touch) or a coarse discrete wheel tick (dial): the smoothing class is
// only available through the platform event (see ScrollPrecise).
type axisFilter struct {
	acc  float32 // ticks collected while deciding the direction
	dir  int     // +1 / -1: direction of the current stroke; 0 = deciding
	run  int     // ticks since the stroke began (or since the last tick in dir)
	step float32 // pending step in dir
}

type wheelFilter struct {
	x, y     axisFilter
	smooth   int       // remaining smooth-mode frames before the dial filter resumes
	lastTick time.Time // when the previous scroll event arrived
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
	// wheelSmoothHold: a trackpad / tablet swipe often has a frame with one
	// axis == 0 in the middle of a gesture. Keep passing smoothly for this
	// many single-axis frames before handing back to the dial filter.
	wheelSmoothHold = 10
	// wheelSmoothIdle: a gap longer than this between ticks ends the smooth
	// stroke, so the next tick is classified afresh (a dial tick right after
	// a swipe must not inherit smooth mode).
	wheelSmoothIdle = 150 * time.Millisecond
	// wheelPreciseMax: the biggest single step for a precise (trackpad /
	// tablet two-finger) scroll, px. Tighter than the dial cap so a fast
	// flick neither jumps the page nor feels overly sensitive.
	wheelPreciseMax = 24.0
	// wheelPreciseGain: precise (trackpad / tablet) deltas are scaled down
	// before they reach the page. Gio delivers them in backing pixels (×2 on
	// Retina) while the page moves in the same pixels, so a finger movement
	// of a few millimetres scrolled the page many times its own travel;
	// half speed brings it back near one-to-one.
	wheelPreciseGain = 0.5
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

// feed runs one raw tick on a single axis through the dial filter. It returns
// the step the page should apply right now on that axis, or zero.
func (a *axisFilter) feed(v float32) float32 {
	s := signedDir(v)
	if s == 0 {
		return 0
	}
	if a.dir != 0 {
		return a.committed(s, v)
	}
	// Deciding the stroke's direction: collect wheelDecide ticks, then take
	// the sign of the (leaky) sum. Nothing moves the page yet.
	a.acc = a.acc*wheelLeak + v
	a.run++
	if a.run < wheelDecide {
		return 0
	}
	a.dir = signedDir(a.acc)
	a.step = a.acc
	a.acc = 0
	a.run = 0
	if a.dir == 0 {
		return 0
	}
	return a.emit()
}

// committed handles ticks once the stroke's direction is fixed.
func (a *axisFilter) committed(s int, v float32) float32 {
	if s != a.dir {
		a.run++
		if a.run < wheelReverse {
			return 0
		}
		// A real reversal: start over so the new stroke is read from its
		// own ticks.
		*a = axisFilter{}
		return 0
	}
	a.run = 0
	a.step = a.step*wheelLeak + v
	return a.emit()
}

// emit hands out the pending step, if it is big enough to matter.
func (a *axisFilter) emit() float32 {
	out := a.step
	a.step = 0
	if fabs(out) < wheelMin {
		return 0
	}
	if fabs(out) > wheelMax {
		out = float32(signedDir(out)) * wheelMax
	}
	return out
}

// feed runs one raw scroll event through the filter. Smooth (precise)
// scrolling — Mac trackpad, Wacom two-finger swipe — passes straight through
// on both axes. So does any two-dimensional event. Only single-axis events
// outside a smooth stroke fall to the dial filter.
//
// precise reports whether the platform marked this event as precise scrolling
// (zero value false keeps the pre-existing behaviour for callers that don't
// carry it). now is the event time, used to end a smooth stroke after idle.
func (w *wheelFilter) feed(in f32.Point, precise bool, now time.Time) f32.Point {
	// An idle gap ends a smooth stroke; a zero timestamp (tests) is not idle.
	ext := now.IsZero() || (w.lastTick != (time.Time{}) && now.Sub(w.lastTick) < wheelSmoothIdle)
	if !now.IsZero() {
		w.lastTick = now
	}
	if precise {
		*w = wheelFilter{lastTick: now}
		return clampStep(in.Mul(wheelPreciseGain), wheelPreciseMax)
	}
	if in.X != 0 && in.Y != 0 {
		*w = wheelFilter{smooth: wheelSmoothHold, lastTick: now}
		return clampStep(in.Mul(wheelPreciseGain), wheelPreciseMax)
	}
	if ext && w.smooth > 0 {
		w.smooth--
		return clampStep(in.Mul(wheelPreciseGain), wheelPreciseMax)
	}
	return f32.Pt(w.x.feed(in.X), w.y.feed(in.Y))
}

// clampStep bounds a trackpad delta so a fast flick doesn't jump the page.
func clampStep(in f32.Point, limit float32) f32.Point {
	if limit <= 0 {
		limit = wheelMax
	}
	d := hypot(in)
	if d > limit {
		return in.Mul(limit / d)
	}
	return in
}

// fabs is the float32 absolute value helper used by the filter tests.
func fabs(v float32) float32 {
	return float32(math.Abs(float64(v)))
}
