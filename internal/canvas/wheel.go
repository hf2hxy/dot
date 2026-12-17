package canvas

import (
	"math"

	"gioui.org/f32"
)

// Wheel smoothing for a low-resolution dial (Gaomon-type tablets).
//
// The dial reports pointer.Scroll with large alternating sign spikes: one
// direction of turn can send -38, +64, +46, +54, -6, +16 … so applying every
// event as-is makes the page jump, and applying the big negative ones makes
// it jump the other way. wheelFilter runs the dial's ticks through a leaky
// integrator and only hands the page steps that agree with the direction the
// user is really turning, capped at what one tick should move.
//
// A mouse wheel's ticks all share one sign and a steady size, so they come
// out as they went in.
type wheelFilter struct {
	acc f32.Point // integral of the dial's signal
	dir int       // +1 / -1: direction the user is really turning
	run int       // consecutive ticks against dir (for reversal)
}

const (
	// wheelLeak: how much an opposite impulse stays in the integral.
	wheelLeak = 0.55
	// wheelReverse: consecutive opposite ticks that confirm a real reversal.
	wheelReverse = 2
	// wheelMin: don't hand out micro-steps (keeps the page from jittering).
	wheelMin = 2.0
	// wheelMax: the biggest single step the page takes, px — one dial tick.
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

// feed runs one raw dial tick through the filter. It returns the scroll the
// page should apply right now, or zero when nothing should move yet.
func (w *wheelFilter) feed(in f32.Point) f32.Point {
	s := signedDir(in.Y)
	if s != 0 {
		switch {
		case w.dir == 0:
			w.dir = s
		case s == w.dir:
			w.run = 0
		default:
			w.run++
			if w.run >= wheelReverse {
				// A real reversal: start the other direction clean.
				w.dir, w.run = s, 0
				w.acc = f32.Point{}
			}
		}
	}
	// Leaky integrator: a tick in the current direction adds up; an opposite
	// one only pulls the integral back, never past zero (so a glitch can
	// never move the page backwards).
	w.acc.X = w.acc.X*wheelLeak + in.X
	w.acc.Y = w.acc.Y*wheelLeak + in.Y
	if w.dir != 0 && signedDir(w.acc.Y) != w.dir {
		w.acc = f32.Point{}
		return f32.Point{}
	}
	if hypot(w.acc) < wheelMin {
		return f32.Point{}
	}
	out := w.acc
	w.acc = f32.Point{}
	if hypot(out) > wheelMax {
		out = out.Mul(wheelMax / hypot(out))
	}
	return out
}

// fabs is the float32 absolute value helper used by the filter tests.
func fabs(v float32) float32 {
	return float32(math.Abs(float64(v)))
}
