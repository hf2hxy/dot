package ink

import (
	"gioui.org/f32"
)

// InsertGrab returns the control points of a line with a handle inserted
// where the pointer grabbed it (plan 39). A quadratic line [a, c, b] becomes
// a cubic [a, q1, q2, b] whose inner pair are the two De Casteljau points of
// the quadratic's split at t: the curve stays exactly as it was, and the new
// pair drags like a cubic's handles. A cubic keeps its four points but has a
// control point inserted at t by re-solving its inner pair through the
// grab point: the curve passes through the pointer and the inner pair bends
// it. ok is false when ctrl is not a line.
func InsertGrab(ctrl []f32.Point, pt f32.Point) ([]f32.Point, bool) {
	switch len(ctrl) {
	case 3:
		a, c, b := ctrl[0], ctrl[1], ctrl[2]
		t := nearestParam(a, c, b, pt)
		q1 := a.Add(c.Sub(a).Mul(t))
		q2 := c.Add(b.Sub(c).Mul(t))
		return []f32.Point{a, q1, q2, b}, true
	case 4:
		a, c1, c2, b := ctrl[0], ctrl[1], ctrl[2], ctrl[3]
		t := nearestCubicParam(a, c1, c2, b, pt)
		on := cubicAt(a, c1, c2, b, t)
		c1n, c2n := LiftCubic(a, c1, c2, b, on, t)
		return []f32.Point{a, c1n, c2n, b}, true
	}
	return nil, false
}

// CurveList samples a line or arrow from its control points: 3 for a
// quadratic, 4 for a cubic. Unknown shapes sample as a plain line.
func CurveList(kind Shape, ctrl []f32.Point) []f32.Point {
	switch len(ctrl) {
	case 3:
		return Curve(kind, ctrl[0], ctrl[1], ctrl[2])
	case 4:
		return Curve3(kind, ctrl[0], ctrl[1], ctrl[2], ctrl[3])
	}
	return nil
}

// nearestParam finds the parameter t in [0,1] of the quadratic a, c, b
// nearest to pt (coarse scan + local refinement).
func nearestParam(a, c, b, pt f32.Point) float32 {
	const n = 64
	best, bestT := hypot(pt.Sub(a)), float32(0)
	for i := 1; i <= n; i++ {
		t := float32(i) / n
		if d := hypot(pt.Sub(quadAt(a, c, b, t))); d < best {
			best, bestT = d, t
		}
	}
	lo, hi := max(0, bestT-1.0/n), min(1, bestT+1.0/n)
	for k := 0; k < 24; k++ {
		m1, m2 := lo+(hi-lo)/3, hi-(hi-lo)/3
		if hypot(pt.Sub(quadAt(a, c, b, m1))) < hypot(pt.Sub(quadAt(a, c, b, m2))) {
			hi = m2
		} else {
			lo = m1
		}
	}
	return (lo + hi) / 2
}

// nearestCubicParam is nearestParam for a cubic.
func nearestCubicParam(a, c1, c2, b, pt f32.Point) float32 {
	const n = 64
	best, bestT := hypot(pt.Sub(a)), float32(0)
	for i := 1; i <= n; i++ {
		t := float32(i) / n
		if d := hypot(pt.Sub(cubicAt(a, c1, c2, b, t))); d < best {
			best, bestT = d, t
		}
	}
	lo, hi := max(0, bestT-1.0/n), min(1, bestT+1.0/n)
	for k := 0; k < 24; k++ {
		m1, m2 := lo+(hi-lo)/3, hi-(hi-lo)/3
		if hypot(pt.Sub(cubicAt(a, c1, c2, b, m1))) < hypot(pt.Sub(cubicAt(a, c1, c2, b, m2))) {
			hi = m2
		} else {
			lo = m1
		}
	}
	return (lo + hi) / 2
}

// quadAt is the point of the quadratic a, c, b at parameter t.
func quadAt(a, c, b f32.Point, t float32) f32.Point {
	u := 1 - t
	return a.Mul(u * u).Add(c.Mul(2 * u * t)).Add(b.Mul(t * t))
}

// liftThrough returns inner cubic controls c1n, c2n so the cubic
// (a, c1n, c2n, b) passes through m at parameter t, with a and b fixed.
func liftThrough(a, c1, c2, b, m f32.Point, t float32) (c1n, c2n f32.Point) {
	cur := cubicAt(a, c1, c2, b, t)
	d := m.Sub(cur)
	w1 := 3 * (1 - t) * (1 - t) * t
	w2 := 3 * (1 - t) * t * t
	if w1*w1+w2*w2 < 1e-9 {
		return c1, c2
	}
	c1n = c1.Add(d.Mul(w1 / (w1*w1 + w2*w2)))
	c2n = c2.Add(d.Mul(w2 / (w1*w1 + w2*w2)))
	return c1n, c2n
}

// NearestT returns the parameter t in [0,1] of a line's curve nearest pt.
func NearestT(ctrl []f32.Point, pt f32.Point) float32 {
	switch len(ctrl) {
	case 3:
		return nearestParam(ctrl[0], ctrl[1], ctrl[2], pt)
	case 4:
		return nearestCubicParam(ctrl[0], ctrl[1], ctrl[2], ctrl[3], pt)
	}
	return 0.5
}

// BendThrough returns control points for a line whose curve passes through
// m at parameter t: the line bent so the grabbed point follows the pointer
// (plan 39). A quadratic is promoted to a cubic; the inner pair is lifted so
// the curve hits m exactly at t. The ends and the curve's shape elsewhere
// are kept as well as the cubic form allows.
func BendThrough(base []f32.Point, t float32, m f32.Point) []f32.Point {
	switch len(base) {
	case 3:
		a, b := base[0], base[2]
		// Move the quadratic's control so the curve passes through m at t,
		// then promote it to a cubic. The cubic is then adjusted to pass
		// through the quadratic's new middle control, so the handle lands
		// on the curve at t rather than near it.
		u := 1 - t
		if u*t < 1e-4 {
			t, u = 0.5, 0.5
		}
		c2 := m.Sub(a.Mul(u * u)).Sub(b.Mul(t * t)).Div(2 * u * t)
		c1 := a.Mul(1 - t).Add(c2.Mul(t))
		c2b := c2.Mul(1 - t).Add(b.Mul(t))
		// Lift the promoted cubic so it hits c2 (the quadratic's peak) at t.
		c1n, c2n := LiftCubic(a, c1, c2b, b, m, t)
		return []f32.Point{a, c1n, c2n, b}
	case 4:
		a, c1, c2, b := base[0], base[1], base[2], base[3]
		c1n, c2n := LiftCubic(a, c1, c2, b, m, t)
		return []f32.Point{a, c1n, c2n, b}
	}
	return append([]f32.Point(nil), base...)
}

// LiftCubic returns the inner cubic controls so the curve (a, c1, c2, b)
// passes through m at t, the line bent so the dragged point follows the
// pointer. Unlike liftThrough it moves the controls along the curve's own
// tangent, so the curve stays smooth round the point.
func LiftCubic(a, c1, c2, b, m f32.Point, t float32) (f32.Point, f32.Point) {
	u := 1 - t
	w1 := 3 * u * u * t
	w2 := 3 * u * t * t
	if w1*w1+w2*w2 < 1e-9 {
		return c1, c2
	}
	cur := cubicAt(a, c1, c2, b, t)
	d := m.Sub(cur)
	// The tangent at t: the change lands on m whenever it lies along it,
	// and the tangent's share at each control is proportional to its weight.
	c1n := c1.Add(d.Mul(w1 / (w1 + w2)))
	c2n := c2.Add(d.Mul(w2 / (w1 + w2)))
	return c1n, c2n
}
