package ink

import "gioui.org/f32"

// Quarter handles (plan 39): a straight line made by one-stroke snapping
// shows three bend handles at 1/4, 1/2 and 3/4 of its length. Dragging one
// bends the line through the dragged point; the line is promoted from a
// quadratic (3 controls) to a cubic (4 controls) the first time.

// QuarterPoints returns the points on the curve at parameters 1/4, 1/2, 3/4,
// for a quadratic or cubic line.
func QuarterPoints(ctrl []f32.Point) (q1, q2, q3 f32.Point) {
	if len(ctrl) == 4 {
		return cubicAt(ctrl[0], ctrl[1], ctrl[2], ctrl[3], 0.25),
			cubicAt(ctrl[0], ctrl[1], ctrl[2], ctrl[3], 0.5),
			cubicAt(ctrl[0], ctrl[1], ctrl[2], ctrl[3], 0.75)
	}
	if len(ctrl) == 3 {
		return quadAt(ctrl[0], ctrl[1], ctrl[2], 0.25),
			quadAt(ctrl[0], ctrl[1], ctrl[2], 0.5),
			quadAt(ctrl[0], ctrl[1], ctrl[2], 0.75)
	}
	return
}

// BendQuadThrough bends a line (a, c, b) so its curve passes through m at
// parameter t, returning cubic controls. The ends stay put; the two inner
// controls move along the curve's own direction so C(t) hits m exactly.
func BendQuadThrough(ctrl []f32.Point, t float32, m f32.Point) []f32.Point {
	if len(ctrl) != 3 {
		return BendCubicThrough(ctrl, t, m)
	}
	a, c, b := ctrl[0], ctrl[1], ctrl[2]
	if u := 1 - t; u < 1e-4 || t < 1e-4 {
		return liftCubic2(a, a.Add(c.Sub(a).Div(3)), a.Add(b.Sub(a).Mul(2.0/3)), b, m, 0.5)
	}
	// First move the quadratic's control so the quadratic passes through m at
	// t, then promote it to a cubic whose handles sit 1/3, 2/3 of the way:
	// the promoted cubic's C(t) equals the quadratic's C(t).
	u := 1 - t
	// Quadratic: Q(t) = a u^2 + 2u t c + b t^2. Solve c so Q(t)=m.
	c2 := m.Sub(a.Mul(u * u)).Sub(b.Mul(t * t)).Div(2 * u * t)
	// Promote the quadratic (a, c2, b) to a cubic: the handles are 1/3 and
	// 2/3 of the way from a to c2 and from c2 to b (the exact power-basis
	// elevation), which keeps C(t) identical to Q(t).
	c1 := a.Add(c2.Mul(2)).Div(3)
	c2b := c2.Mul(2).Add(b).Div(3)
	return []f32.Point{a, c1, c2b, b}
}

// liftCubic2 returns a cubic's controls after moving both inner controls by
// the same amount d so C(t) hits m.
func liftCubic2(a, c1, c2, b, m f32.Point, t float32) []f32.Point {
	u := 1 - t
	w1 := 3 * u * u * t
	w2 := 3 * u * t * t
	if w1+w2 < 1e-9 {
		return []f32.Point{a, c1, c2, b}
	}
	cur := cubicAt(a, c1, c2, b, t)
	d := m.Sub(cur).Div(w1 + w2)
	return []f32.Point{a, c1.Add(d), c2.Add(d), b}
}

// BendCubicThrough bends the cubic line so its curve passes through m at
// parameter t.
func BendCubicThrough(ctrl []f32.Point, t float32, m f32.Point) []f32.Point {
	if len(ctrl) != 4 {
		return BendQuadThrough(ctrl, t, m)
	}
	c1n, c2n := liftCubic(ctrl[0], ctrl[1], ctrl[2], ctrl[3], m, t)
	return []f32.Point{ctrl[0], c1n, c2n, ctrl[3]}
}

// quadAt is the point of the quadratic a, c, b at parameter t.
func quadAt(a, c, b f32.Point, t float32) f32.Point {
	u := 1 - t
	return a.Mul(u * u).Add(c.Mul(2 * u * t)).Add(b.Mul(t * t))
}

// liftCubic returns inner cubic controls so (a, c1n, c2n, b) passes through
// m at t. C(t) is linear in the controls with weights w1, w2; moving c1 by
// d*w1/(w1^2+w2^2) and c2 by d*w2/(w1^2+w2^2) shifts C(t) by exactly d.
func liftCubic(a, c1, c2, b, m f32.Point, t float32) (c1n, c2n f32.Point) {
	cur := cubicAt(a, c1, c2, b, t)
	d := m.Sub(cur)
	u := 1 - t
	w1 := 3 * u * u * t
	w2 := 3 * u * t * t
	if w1*w1+w2*w2 < 1e-9 {
		return c1, c2
	}
	c1n = c1.Add(d.Mul(w1 / (w1*w1 + w2*w2)))
	c2n = c2.Add(d.Mul(w2 / (w1*w1 + w2*w2)))
	return c1n, c2n
}
