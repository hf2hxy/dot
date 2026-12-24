package ink

import (
	"math"
	"sort"

	"gioui.org/f32"
)

type Shape int

const (
	NoShape Shape = iota
	Line
	Arrow
	Rect
	Ellipse
	Triangle
	Polygon
	DoubleArrow
	RoundRect
	Diamond
	Pentagon
	Hexagon
	Star
	Polyline // plan 43: an open polyline from a paused one-stroke drawing
)

var ShapeNames = []string{"", "Line", "Arrow", "Rectangle", "Ellipse", "Triangle", "Polygon",
	"Double arrow", "Rounded rectangle", "Diamond", "Pentagon", "Hexagon", "Star", "Polyline"}

// Gallery is the order shapes appear in the Shapes panel.
var Gallery = []Shape{Line, Arrow, DoubleArrow, Rect, RoundRect, Ellipse, Triangle, Diamond, Pentagon, Hexagon, Star}

// Closed reports whether a shape has an inside that can be filled.
func (k Shape) Closed() bool {
	return k != Line && k != Arrow && k != DoubleArrow && k != NoShape && k != Polyline
}

// Constrain makes b give a square box (or a 45°-snapped line) from a,
// as when Shift is held.
func Constrain(kind Shape, a, b f32.Point) f32.Point {
	d := b.Sub(a)
	if !kind.Closed() {
		ang := math.Round(math.Atan2(float64(d.Y), float64(d.X))/(math.Pi/4)) * (math.Pi / 4)
		l := float64(hypot(d))
		return a.Add(f32.Pt(float32(l*math.Cos(ang)), float32(l*math.Sin(ang))))
	}
	m := max(abs(d.X), abs(d.Y))
	sx, sy := float32(1), float32(1)
	if d.X < 0 {
		sx = -1
	}
	if d.Y < 0 {
		sy = -1
	}
	return a.Add(f32.Pt(m*sx, m*sy))
}

// arrowHead returns the two barb points of an arrow ending at b, coming from a.
func arrowHead(a, b f32.Point) (f32.Point, f32.Point, bool) {
	d := b.Sub(a)
	l := hypot(d)
	if l < 1e-3 {
		return b, b, false
	}
	u := d.Div(l)
	head := min(l*0.35, 14)
	back := b.Sub(u.Mul(head))
	n := f32.Pt(-u.Y, u.X).Mul(head * 0.55)
	return back.Add(n), back.Sub(n), true
}

// regular returns an n-gon (or a star when inner > 0) inscribed in the box.
func regular(a, b f32.Point, n int, inner float32) []f32.Point {
	c := a.Add(b).Mul(0.5)
	rx, ry := abs(b.X-a.X)/2, abs(b.Y-a.Y)/2
	steps := n
	if inner > 0 {
		steps = 2 * n
	}
	pts := make([]f32.Point, 0, steps+1)
	for i := 0; i <= steps; i++ {
		ang := -math.Pi/2 + 2*math.Pi*float64(i)/float64(steps)
		r := float32(1)
		if inner > 0 && i%2 == 1 {
			r = inner
		}
		pts = append(pts, c.Add(f32.Pt(rx*r*float32(math.Cos(ang)), ry*r*float32(math.Sin(ang)))))
	}
	return pts
}

func roundRect(a, b f32.Point) []f32.Point {
	return RoundedBox(a, b, min(abs(b.X-a.X), abs(b.Y-a.Y))*0.18)
}

// RoundedBox is the box a-b with corners rounded to radius r (0: square).
func RoundedBox(a, b f32.Point, r float32) []f32.Point {
	x0, y0, x1, y1 := min(a.X, b.X), min(a.Y, b.Y), max(a.X, b.X), max(a.Y, b.Y)
	r = max(0, min(r, (x1-x0)/2, (y1-y0)/2))
	if r < 0.05 {
		return []f32.Point{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}, {X: x0, Y: y0}}
	}
	var pts []f32.Point
	corner := func(cx, cy float32, from float64) {
		for i := 0; i <= 8; i++ {
			ang := from + math.Pi/2*float64(i)/8
			pts = append(pts, f32.Pt(cx+r*float32(math.Cos(ang)), cy+r*float32(math.Sin(ang))))
		}
	}
	corner(x1-r, y0+r, -math.Pi/2)
	corner(x1-r, y1-r, 0)
	corner(x0+r, y1-r, math.Pi/2)
	corner(x0+r, y0+r, math.Pi)
	return append(pts, pts[0])
}

// Build returns the polyline for a shape dragged from a to b.
func Build(kind Shape, a, b f32.Point) []f32.Point {
	switch kind {
	case Line:
		return []f32.Point{a, b}
	case Arrow:
		h1, h2, ok := arrowHead(a, b)
		if !ok {
			return []f32.Point{a, b}
		}
		return []f32.Point{a, b, h1, b, h2}
	case DoubleArrow:
		h1, h2, ok := arrowHead(a, b)
		t1, t2, _ := arrowHead(b, a)
		if !ok {
			return []f32.Point{a, b}
		}
		return []f32.Point{t1, a, t2, a, b, h1, b, h2}
	case RoundRect:
		return roundRect(a, b)
	case Triangle:
		x0, x1 := min(a.X, b.X), max(a.X, b.X)
		y0, y1 := min(a.Y, b.Y), max(a.Y, b.Y)
		top := f32.Pt((x0+x1)/2, y0)
		return []f32.Point{top, {X: x1, Y: y1}, {X: x0, Y: y1}, top}
	case Diamond:
		return regular(a, b, 4, 0)
	case Pentagon:
		return regular(a, b, 5, 0)
	case Hexagon:
		return regular(a, b, 6, 0)
	case Star:
		return regular(a, b, 5, 0.42)
	case Rect:
		return []f32.Point{a, {X: b.X, Y: a.Y}, b, {X: a.X, Y: b.Y}, a}
	case Ellipse:
		c := a.Add(b).Mul(0.5)
		r := b.Sub(a).Mul(0.5)
		return ellipse(c, abs(r.X), abs(r.Y))
	}
	return []f32.Point{a, b}
}

func ellipse(c f32.Point, rx, ry float32) []f32.Point {
	const n = 72
	pts := make([]f32.Point, 0, n+1)
	for i := 0; i <= n; i++ {
		t := 2 * math.Pi * float64(i) / n
		pts = append(pts, c.Add(f32.Pt(rx*float32(math.Cos(t)), ry*float32(math.Sin(t)))))
	}
	return pts
}

// recognizeArrow detects a one-stroke arrow: a straight shaft with a short
// backward hook at the tip. A pen often draws only one barb (an axis arrow
// is a tick, not a full V), so a single side is enough. Both stroke
// directions are tried (plan 38). pts is lightly smoothed by Recognize.
func recognizeArrow(pts []f32.Point, diag float32) (f32.Point, f32.Point, bool) {
	if len(pts) < 7 || diag < 8 {
		return f32.Point{}, f32.Point{}, false
	}
	if hypot(pts[len(pts)-1].Sub(pts[0])) < 0.2*diag {
		return f32.Point{}, f32.Point{}, false // a closed stroke is not an arrow
	}
	if a, b, ok := arrowTip(pts, diag); ok {
		return a, b, true
	}
	rev := make([]f32.Point, len(pts))
	for i, p := range pts {
		rev[len(pts)-1-i] = p
	}
	return arrowTip(rev, diag)
}

// arrowTip tries one drawing order: pts[0] is the shaft's tail. It scans
// every plausible tip and keeps the longest shaft that satisfies the
// straightness and hook tests, so overshooting the tip is fine.
func arrowTip(pts []f32.Point, diag float32) (f32.Point, f32.Point, bool) {
	n := len(pts)
	a := pts[0]
	var bestA, bestTip f32.Point
	bestLen := float32(-1)
	for ti := 3; ti <= n-3; ti++ {
		shaft := hypot(pts[ti].Sub(a))
		if shaft < 0.55*diag || shaft <= bestLen {
			continue
		}
		tip := pts[ti]
		u := tip.Sub(a).Div(shaft)
		var dev float32
		for _, p := range pts[:ti+1] {
			dev = max(dev, distToLine(p, a, tip))
		}
		if dev > 0.05*shaft+1 { // plan 70: the shaft must be straighter than before
			continue
		}
		var tail float32
		for i := ti + 1; i < n; i++ {
			tail += hypot(pts[i].Sub(pts[i-1]))
		}
		headMax := min(0.4*shaft, 60)
		headMin := max(4, 0.025*shaft) // plan 70: a longer hook than a jitter tail
		if tail < headMin*1.5 || tail > min(3*headMax, 0.5*shaft) {
			continue
		}
		var left, right float32
		hits := 0
		for i := ti + 1; i < n; i++ {
			v := pts[i].Sub(tip)
			d := hypot(v)
			if d < headMin || d > headMax {
				continue
			}
			dot := v.X*u.X + v.Y*u.Y
			if dot > -0.2*d {
				continue // the barb must point back towards the shaft's tail
			}
			cos := -dot / d
			if cos < 0.42 || cos > 0.94 { // plan 70: ~20°-65° off the reverse shaft
				continue
			}
			hits++
			if u.X*v.Y-u.Y*v.X > 0 {
				left = max(left, d)
			} else {
				right = max(right, d)
			}
		}
		// A real barb must have several samples along the hook and reach
		// well past a jitter tail (plan 70: hits ≥ 3, longer reach).
		if hits < 3 || max(left, right) < headMin*1.5 {
			continue
		}
		bestA, bestTip, bestLen = a, tip, shaft
	}
	return bestA, bestTip, bestLen > 0
}

// Curve3 samples a cubic Bézier from a through c1, c2 to b. Arrowheads
// follow the curve's direction at the tip, as in Curve.
func Curve3(kind Shape, a, c1, c2, b f32.Point) []f32.Point {
	const n = 32
	at := func(t float32) f32.Point {
		u := 1 - t
		return a.Mul(u * u * u).Add(c1.Mul(3 * u * u * t)).Add(c2.Mul(3 * u * t * t)).Add(b.Mul(t * t * t))
	}
	body := make([]f32.Point, 0, n+1)
	for i := 0; i <= n; i++ {
		body = append(body, at(float32(i)/n))
	}
	if kind == Line {
		return body
	}
	tip := b
	h1, h2, ok := arrowHead(tip, at(0.9))
	if !ok {
		return body
	}
	return append(append(body, h1, tip), h2)
}

// fitBend fits a smooth single-bend quadratic through an open stroke.
// The control point comes from a chord-length weighted least-squares fit;
// ok is false when the stroke does not lie on one smooth bend (a polyline,
// an S-curve, or a scribble). The returned points are a, control, b.
func fitBend(pts []f32.Point) (a, ctrl, b f32.Point, ok bool) {
	if len(pts) < 5 {
		return a, ctrl, b, false
	}
	a, b = pts[0], pts[len(pts)-1]
	chord := hypot(b.Sub(a))
	var lo, hi f32.Point
	for _, p := range pts {
		lo = f32.Pt(min(lo.X, p.X), min(lo.Y, p.Y))
		hi = f32.Pt(max(hi.X, p.X), max(hi.Y, p.Y))
	}
	diag := hypot(hi.Sub(lo))
	if chord < 0.3*diag || diag < 8 {
		return a, ctrl, b, false // an open arc, not a closed shape
	}
	ts := chordParams(pts)
	var acc f32.Point
	var wsum float32
	for i, p := range pts {
		t := ts[i]
		if t < 0.05 || t > 0.95 {
			continue
		}
		w := 2 * (1 - t) * t
		c := p.Sub(a.Mul((1 - t) * (1 - t))).Sub(b.Mul(t * t)).Div(w)
		acc = acc.Add(c.Mul(w))
		wsum += w
	}
	if wsum < 1e-4 {
		return a, ctrl, b, false
	}
	ctrl = acc.Div(wsum)
	// A real bend: the control point is off the chord midpoint.
	if d := hypot(ctrl.Sub(a.Add(b).Mul(0.5))); d < 0.015*diag {
		return a, ctrl, b, false
	}
	limit := 0.07 * max(chord, 0.5*diag)
	for i, p := range pts {
		t := ts[i]
		q := a.Mul((1 - t) * (1 - t)).Add(ctrl.Mul(2 * (1 - t) * t)).Add(b.Mul(t * t))
		if hypot(p.Sub(q)) > limit {
			return a, ctrl, b, false
		}
	}
	return a, ctrl, b, true
}

// fitBendSmooth is fitBend with a tolerant acceptance test (plan 43): the
// control point comes from the weighted least-squares fit (re-estimated
// once with closest-point parameters so a fast-drawn vertex does not bias
// it), and the residual is judged by percentile (residualStats) instead of
// a hard maximum — the hard 0.07 limit was why plan 39 failed on real
// stylus input (one jitter sample vetoed a good fit).
func fitBendSmooth(pts []f32.Point) (a, ctrl, b f32.Point, ok bool) {
	if len(pts) < 5 {
		return a, ctrl, b, false
	}
	a, b = pts[0], pts[len(pts)-1]
	chord := hypot(b.Sub(a))
	var lo, hi f32.Point
	for _, p := range pts {
		lo = f32.Pt(min(lo.X, p.X), min(lo.Y, p.Y))
		hi = f32.Pt(max(hi.X, p.X), max(hi.Y, p.Y))
	}
	diag := hypot(hi.Sub(lo))
	if chord < 0.3*diag || diag < 8 {
		return a, ctrl, b, false // an open arc, not a closed shape
	}
	// Chord-length parameters, then closest-point parameters from the first
	// fit (the curve's own arc length, not the pen's speed).
	ts := chordParams(pts)
	for pass := 0; pass < 2; pass++ {
		var acc f32.Point
		var wsum float32
		for i, p := range pts {
			t := ts[i]
			if t < 0.05 || t > 0.95 {
				continue
			}
			w := 2 * (1 - t) * t
			c := p.Sub(a.Mul((1 - t) * (1 - t))).Sub(b.Mul(t * t)).Div(w)
			acc = acc.Add(c.Mul(w))
			wsum += w
		}
		if wsum < 1e-4 {
			return a, ctrl, b, false
		}
		ctrl = acc.Div(wsum)
		if pass == 0 {
			// Re-parameterise by the nearest point on the fitted curve.
			ts = make([]float32, len(pts))
			for i, p := range pts {
				ts[i] = closestQuad(p, a, ctrl, b)
			}
		}
	}
	// A real bend: the control point is off the chord midpoint.
	if d := hypot(ctrl.Sub(a.Add(b).Mul(0.5))); d < 0.015*diag {
		return a, ctrl, b, false
	}
	ds := make([]float32, len(pts))
	for i, p := range pts {
		t := ts[i]
		q := a.Mul((1 - t) * (1 - t)).Add(ctrl.Mul(2 * (1 - t) * t)).Add(b.Mul(t * t))
		ds[i] = hypot(p.Sub(q))
	}
	// Percentile acceptance: a real smooth arc sits on its fitted parabola
	// (clean p90 ≈ 0.002×chord, noisy stylus ≈ 0.005); an angular polyline
	// (p90 ≈ 0.045) and a wavy squiggle (≈ 0.15) do not. The old hard
	// maximum of 0.07×chord was plan 39's failure: one jitter sample
	// vetoed good fits. p90 at 0.03 keeps the clean cases in and the
	// polyline out; worst is only a sanity cap.
	_, p90, worst := residualStats(ds)
	if p90 > 0.03*chord || worst > 0.10*chord {
		return a, ctrl, b, false
	}
	return a, ctrl, b, true
}

// fitParabola fits a single-bend stroke as a parabola (plan 73): three
// anchors — the start a, the end b, and the point M farthest from the chord
// ab (the middle 5–95% of the samples) — set the control point
// ctrl = 2M − (a+b)/2 (ControlFor). It then checks every sample against
// the fitted curve with the plan-43 percentile gate (p90 ≤ 0.03·chord,
// worst ≤ 0.10·chord) so an angular polyline or a wavy squiggle is still
// rejected. Output contract unchanged: (a, ctrl, b) for a Line.
func fitParabola(pts []f32.Point) (a, ctrl, b f32.Point, ok bool) {
	if len(pts) < 5 {
		return a, ctrl, b, false
	}
	a, b = pts[0], pts[len(pts)-1]
	chord := hypot(b.Sub(a))
	var lo, hi f32.Point
	for _, p := range pts {
		lo = f32.Pt(min(lo.X, p.X), min(lo.Y, p.Y))
		hi = f32.Pt(max(hi.X, p.X), max(hi.Y, p.Y))
	}
	diag := hypot(hi.Sub(lo))
	if chord < 0.3*diag || diag < 8 {
		return a, ctrl, b, false // an open arc, not a closed shape
	}
	// M: the middle 5–95% point whose distance from the chord is greatest.
	var m f32.Point
	best := float32(-1)
	n := len(pts)
	i0, i1 := n*5/100, n*95/100
	if i1 <= i0 {
		i0, i1 = 0, n
	}
	for i := i0; i < i1; i++ {
		if d := distToLine(pts[i], a, b); d > best {
			best, m = d, pts[i]
		}
	}
	if best < 0 {
		return a, ctrl, b, false
	}
	ctrl = ControlFor(a, m, b)
	// A real bend: the control point is off the chord midpoint.
	if d := hypot(ctrl.Sub(a.Add(b).Mul(0.5))); d < 0.015*diag {
		return a, ctrl, b, false
	}
	// Full-point acceptance: each sample's distance to the fitted curve.
	ds := make([]float32, n)
	for i, p := range pts {
		t := closestQuad(p, a, ctrl, b)
		u := 1 - t
		q := a.Mul(u * u).Add(ctrl.Mul(2 * u * t)).Add(b.Mul(t * t))
		ds[i] = hypot(p.Sub(q))
	}
	_, p90, worst := residualStats(ds)
	if p90 > 0.03*chord || worst > 0.10*chord {
		return a, ctrl, b, false
	}
	return a, ctrl, b, true
}

// closestQuad finds the parameter t of the nearest point on the quadratic
// Bézier (a, ctrl, b) to p: coarse sampling, three ternary refinements.
func closestQuad(p, a, ctrl, b f32.Point) float32 {
	d2 := func(t float32) float32 {
		u := 1 - t
		v := p.Sub(a.Mul(u * u).Add(ctrl.Mul(2 * u * t)).Add(b.Mul(t * t)))
		return v.X*v.X + v.Y*v.Y
	}
	best, bestD := float32(0), float32(1e30)
	for k := 0; k <= 48; k++ {
		t := float32(k) / 48
		if d := d2(t); d < bestD {
			bestD, best = d, t
		}
	}
	lo, hi := max(0, best-float32(1)/48), min(1, best+float32(1)/48)
	for k := 0; k < 8; k++ {
		m1, m2 := lo+(hi-lo)/3, hi-(hi-lo)/3
		if d2(m1) < d2(m2) {
			hi = m2
		} else {
			lo = m1
		}
	}
	return (lo + hi) / 2
}

// PolylineVerts returns the open polyline's vertices for a stroke whose
// deliberate pauses are pauses (indices into pts), or nil when the stroke
// is not a clean polyline (plan 43): every side must be straight — all its
// points within 0.07×its length of the side's chord, the straight-line
// threshold — and the vertices must be distinct. There is no 45° snapping,
// so two collinear sides make a straight angle.
func PolylineVerts(pts []f32.Point, pauses []int) []f32.Point {
	if len(pts) < 5 {
		return nil
	}
	type vtx struct {
		i int
		p f32.Point
	}
	// Candidate vertices, in order, with their indices in pts.
	raw := []vtx{{0, pts[0]}}
	for _, i := range pauses {
		if i > 0 && i < len(pts)-1 {
			raw = append(raw, vtx{i, pts[i]})
		}
	}
	raw = append(raw, vtx{len(pts) - 1, pts[len(pts)-1]})
	// Merge pauses at the same place (a pause right after the start leaves
	// the start's index), drop a last vertex that sits on the end, and bail
	// on a degenerate side.
	var verts []vtx
	for _, v := range raw {
		if len(verts) > 0 && hypot(v.p.Sub(verts[len(verts)-1].p)) < 3 {
			continue
		}
		verts = append(verts, v)
	}
	if len(verts) > 2 && hypot(verts[len(verts)-1].p.Sub(verts[len(verts)-2].p)) < 3 {
		verts = verts[:len(verts)-1]
	}
	if len(verts) < 2 {
		return nil
	}
	// Re-find each interior vertex's index in pts, not before the previous
	// one, so each side owns the points between its two vertices. The
	// pauses are already such indices; a merged duplicate may not be.
	for k := 1; k < len(verts)-1; k++ {
		from := verts[k-1].i + 1
		if verts[k].i > from {
			continue
		}
		best, bestD := -1, float32(1e9)
		for j := from; j < len(pts)-1; j++ {
			if d := hypot(pts[j].Sub(verts[k].p)); d < bestD {
				best, bestD = j, d
			}
		}
		if best < 0 {
			return nil
		}
		verts[k].i = best
	}
	for s := 0; s < len(verts)-1; s++ {
		a, b := verts[s].p, verts[s+1].p
		chord := hypot(b.Sub(a))
		if chord < 3 {
			return nil
		}
		var dev float32
		for _, p := range pts[verts[s].i : verts[s+1].i+1] {
			dev = max(dev, distToLine(p, a, b))
		}
		if dev > 0.07*chord+1 {
			return nil
		}
	}
	out := make([]f32.Point, len(verts))
	for k, v := range verts {
		out[k] = v.p
	}
	return out
}

// PolylinePoints is the polyline through verts: straight sides, no corner
// rounding, the first vertex repeated at the end only for closed shapes.
// (An open polyline is just its vertices joined in order.)
func PolylinePoints(verts []f32.Point) []f32.Point {
	return append([]f32.Point(nil), verts...)
}

// CurveChain renders an open polyline bent per side (plan 44): verts[i] to
// verts[i+1] as a quadratic Bézier through ctrls[i] (at the chord midpoint
// the side stays straight); a nil or short ctrls keeps the missing sides
// straight. Sides join at the vertices with a tangent break — the wave is
// a chain of parabolic arcs, not a sine. Returns nil for fewer than 2
// verts.
func CurveChain(verts, ctrls []f32.Point) []f32.Point {
	if len(verts) < 2 {
		return nil
	}
	const n = 32 // samples per side (matches Curve)
	var out []f32.Point
	for i := 0; i+1 < len(verts); i++ {
		a, b := verts[i], verts[i+1]
		ctl := a.Add(b).Mul(0.5)
		if i < len(ctrls) {
			ctl = ctrls[i]
		}
		for k := 0; k <= n; k++ {
			if k == 0 && i > 0 {
				continue // the side's start is the previous side's end
			}
			t := float32(k) / n
			u := 1 - t
			out = append(out, a.Mul(u*u).Add(ctl.Mul(2*u*t)).Add(b.Mul(t*t)))
		}
	}
	return out
}

// chordParams returns the normalised cumulative chord length of each point.
func chordParams(pts []f32.Point) []float32 {
	ts := make([]float32, len(pts))
	var total float32
	for i := 1; i < len(pts); i++ {
		total += hypot(pts[i].Sub(pts[i-1]))
		ts[i] = total
	}
	if total > 0 {
		for i := range ts {
			ts[i] /= total
		}
	}
	return ts
}

// fitS (plan 40) was rolled back on 2026-12-17: real stylus S-curves kept
// failing its strict inflection + cubic residual tests. The helper below is
// kept unused for a future retry; Recognize no longer calls it.
func fitS(pts []f32.Point) (a, c1, c2, b f32.Point, ok bool) {
	if len(pts) < 9 {
		return a, c1, c2, b, false
	}
	a, b = pts[0], pts[len(pts)-1]
	var lo, hi f32.Point
	for _, p := range pts {
		lo = f32.Pt(min(lo.X, p.X), min(lo.Y, p.Y))
		hi = f32.Pt(max(hi.X, p.X), max(hi.Y, p.Y))
	}
	diag := hypot(hi.Sub(lo))
	chord := hypot(b.Sub(a))
	if diag < 8 || chord < 0.3*diag {
		return a, c1, c2, b, false
	}
	if _, ok := inflectionAt(pts, diag); !ok {
		return a, c1, c2, b, false
	}
	var okFit bool
	c1, c2, okFit = fitCubic(pts, a, b)
	if !okFit {
		return a, c1, c2, b, false
	}
	limit := 0.07 * max(chord, 0.5*diag)
	for _, p := range pts {
		d := hypot(p.Sub(cubicAt(a, c1, c2, b, closestT(p, a, c1, c2, b))))
		if d > limit {
			return a, c1, c2, b, false
		}
	}
	return a, c1, c2, b, true
}

func cubicAt(a, c1, c2, b f32.Point, t float32) f32.Point {
	u := 1 - t
	return a.Mul(u * u * u).Add(c1.Mul(3 * u * u * t)).Add(c2.Mul(3 * u * t * t)).Add(b.Mul(t * t * t))
}

// fitCubic least-squares fits both control points, then re-estimates each
// sample's curve parameter by nearest point and refits. Chord-length
// parameters alone bias an S badly because its speed varies along the arc.
func fitCubic(pts []f32.Point, a, b f32.Point) (f32.Point, f32.Point, bool) {
	ts := chordParams(pts)
	var c1, c2 f32.Point
	for iter := 0; iter < 3; iter++ {
		var suu, suv, svv float32
		var ru, rv f32.Point
		for i, p := range pts {
			t := ts[i]
			u := 1 - t
			u2, v2 := 3*u*u*t, 3*u*t*t
			base := a.Mul(u * u * u).Add(b.Mul(t * t * t))
			r := p.Sub(base)
			suu += u2 * u2
			suv += u2 * v2
			svv += v2 * v2
			ru = ru.Add(r.Mul(u2))
			rv = rv.Add(r.Mul(v2))
		}
		det := suu*svv - suv*suv
		if abs(det) < 1e-6 {
			return f32.Point{}, f32.Point{}, false
		}
		c1 = ru.Mul(svv).Sub(rv.Mul(suv)).Div(det)
		c2 = rv.Mul(suu).Sub(ru.Mul(suv)).Div(det)
		for i, p := range pts {
			ts[i] = closestT(p, a, c1, c2, b)
		}
	}
	return c1, c2, true
}

// closestT finds the curve parameter nearest to p by coarse sampling and
// a few ternary-refinement steps.
func closestT(p, a, c1, c2, b f32.Point) float32 {
	d2 := func(t float32) float32 {
		v := p.Sub(cubicAt(a, c1, c2, b, t))
		return v.X*v.X + v.Y*v.Y
	}
	best, bestD := float32(0), float32(1e30)
	for k := 0; k <= 64; k++ {
		t := float32(k) / 64
		if d := d2(t); d < bestD {
			bestD, best = d, t
		}
	}
	lo, hi := max(0, best-float32(1)/64), min(1, best+float32(1)/64)
	for k := 0; k < 10; k++ {
		m1, m2 := lo+(hi-lo)/3, hi-(hi-lo)/3
		if d2(m1) < d2(m2) {
			hi = m2
		} else {
			lo = m1
		}
	}
	return (lo + hi) / 2
}

// inflectionAt returns the index of the dominant sign change of the
// cumulative turning angle, or false for a stroke that bends one way only.
func inflectionAt(pts []f32.Point, diag float32) (int, bool) {
	// One inflection means exactly two sustained runs of turning in
	// opposite directions. A polyline has the same two runs but its turn
	// is concentrated in a single sharp corner; a sine has more than two
	// runs. Both are excluded here so the cubic fit cannot claim them.
	type run struct {
		sum, peak float32
		at        int
	}
	var runs []run
	var total float32
	sign := 0
	for i := 1; i < len(pts)-1; i++ {
		v1, v2 := pts[i].Sub(pts[i-1]), pts[i+1].Sub(pts[i])
		l1, l2 := hypot(v1), hypot(v2)
		if l1 < diag*0.004 || l2 < diag*0.004 {
			continue
		}
		cross := (v1.X*v2.Y - v1.Y*v2.X) / (l1 * l2)
		dot := (v1.X*v2.X + v1.Y*v2.Y) / (l1 * l2)
		d := float32(math.Atan2(float64(cross), float64(dot)))
		if abs(d) < 0.02 {
			continue
		}
		total += abs(d)
		s := 1
		if d < 0 {
			s = -1
		}
		if s != sign {
			runs = append(runs, run{at: i})
			sign = s
		}
		r := &runs[len(runs)-1]
		r.sum += abs(d)
		r.peak = max(r.peak, abs(d))
	}
	var sig []run
	for _, r := range runs {
		if r.sum > 0.25 {
			sig = append(sig, r)
		}
	}
	if len(sig) != 2 || total < 0.5 {
		return 0, false
	}
	for _, r := range sig {
		if r.peak > 0.18*total { // a sharp corner, not a smooth bend
			return 0, false
		}
	}
	return sig[1].at, true
}

// fitControl returns the weighted least-squares quadratic control point
// for a sub-stroke with a and b as its ends.
func fitControl(pts []f32.Point) (f32.Point, bool) {
	if len(pts) < 4 {
		return f32.Point{}, false
	}
	a, b := pts[0], pts[len(pts)-1]
	ts := chordParams(pts)
	var acc f32.Point
	var wsum float32
	for i, p := range pts {
		t := ts[i]
		if t < 0.05 || t > 0.95 {
			continue
		}
		w := 2 * (1 - t) * t
		c := p.Sub(a.Mul((1 - t) * (1 - t))).Sub(b.Mul(t * t)).Div(w)
		acc = acc.Add(c.Mul(w))
		wsum += w
	}
	if wsum < 1e-4 {
		return f32.Point{}, false
	}
	return acc.Div(wsum), true
}

// Recognize tries to turn a hand-drawn stroke into a clean shape
// ("draw and hold"). It returns NoShape if nothing fits well.
func Recognize(pts []f32.Point) (Shape, []f32.Point) {
	return recognize(pts, nil)
}

// RecognizeWith is Recognize for a stroke that may have deliberate pauses
// (indices into pts, plan 43): with pauses the stroke snaps to an open
// polyline whose corners are the paused points (its straight sides
// verified), or stays hand-drawn.
//
// Plan 78 follow-up (user, 24 Dec): a paused stroke that closes on itself
// (a circle drawn with a stop mid-stroke or before lifting) is a closed
// shape, not a polyline — it goes through the same shape recognition as an
// un-paused stroke, so a circled hand lands on Ellipse (or Triangle/Rect)
// instead of staying hand-drawn.
func RecognizeWith(pts []f32.Point, pauses []int) (Shape, []f32.Point) {
	if len(pauses) > 0 {
		if isClosedStroke(pts) {
			return Recognize(pts)
		}
		verts := PolylineVerts(pts, pauses)
		if verts == nil {
			return NoShape, nil
		}
		return Polyline, verts
	}
	return Recognize(pts)
}

// isClosedStroke reports whether a stroke ends where it began after going
// around: the same closed/ open split recognize() uses (shapes.go:883).
func isClosedStroke(pts []f32.Point) bool {
	if len(pts) < 3 {
		return false
	}
	minP, maxP := pts[0], pts[0]
	var pathLen float32
	for i, p := range pts {
		minP = f32.Pt(min(minP.X, p.X), min(minP.Y, p.Y))
		maxP = f32.Pt(max(maxP.X, p.X), max(maxP.Y, p.Y))
		if i > 0 {
			pathLen += hypot(p.Sub(pts[i-1]))
		}
	}
	diag := hypot(maxP.Sub(minP))
	if diag < 8 {
		return false
	}
	chord := hypot(pts[len(pts)-1].Sub(pts[0]))
	return chord <= 0.3*diag && pathLen >= 2*diag
}

// recognize is Recognize's body; pauses (plan 43) are indices into pts.
func recognize(pts []f32.Point, pauses []int) (Shape, []f32.Point) {
	minP, maxP := pts[0], pts[0]
	var pathLen float32
	for i, p := range pts {
		minP = f32.Pt(min(minP.X, p.X), min(minP.Y, p.Y))
		maxP = f32.Pt(max(maxP.X, p.X), max(maxP.Y, p.Y))
		if i > 0 {
			pathLen += hypot(p.Sub(pts[i-1]))
		}
	}
	diag := hypot(maxP.Sub(minP))
	if diag < 8 {
		return NoShape, nil
	}
	first, last := pts[0], pts[len(pts)-1]
	chord := hypot(last.Sub(first))

	// Arrow (plan 38) is checked before a straight line: a small barb at
	// the tip must not be mistaken for a slightly wobbly line.
	fitPts := smoothForFit(pts, 2)
	if len(pauses) == 0 {
		if a, b, ok := recognizeArrow(fitPts, diag); ok {
			return Arrow, []f32.Point{a, b}
		}
	}

	// Straight line: every point close to the first-last chord.
	if chord > 0.8*diag {
		var dev float32
		for _, p := range pts {
			dev = max(dev, distToLine(p, first, last))
		}
		if dev < 0.07*chord {
			return Line, []f32.Point{first, snapAngle(first, last)}
		}
	}

	// Plans 39 (single bend) and 40 (S-curve) were rolled back on
	// 2026-12-17: real stylus curves kept failing their strict fits, so an
	// open curve stays hand-drawn until a more reliable detector exists.
	// Plan 43 brings a single smooth bend (a parabola) back with a
	// percentile-based fit that tolerates a noisy sample; fitS stays unused.
	//
	// Plan 43 runs before the open/closed split: a stroke with pauses gets
	// no curvature guess here — its pauses are polyline vertices, and
	// RecognizeWith handles them.
	if len(pauses) > 0 {
		return NoShape, nil
	}
	// Plan 73: a single bend as a parabola — three anchors (start, end, the
	// point farthest from the chord) then the plan-43 percentile gate. If
	// that does not pass, the older least-squares fit still gets a chance.
	if a, ctl, b, ok := fitParabola(fitPts); ok {
		return Line, []f32.Point{a, ctl, b}
	}
	if a, ctl, b, ok := fitBendSmooth(fitPts); ok {
		return Line, []f32.Point{a, ctl, b}
	}

	if chord > 0.3*diag || pathLen < 2*diag {
		return NoShape, nil // open curve
	}

	// Closed: count corners after simplification. rdp returns the closing
	// point as its last entry (rdp's right branch ends at the last point);
	// drop it so the corner count and the wrap-around corner are right.
	poly := rdp(pts, 0.08*diag)
	if len(poly) > 1 && hypot(poly[0].Sub(poly[len(poly)-1])) < 0.3*diag {
		poly = poly[:len(poly)-1]
	}
	switch len(poly) {
	case 3:
		return Triangle, append(poly, poly[0])
	case 4:
		if axisAligned(poly) {
			return Rect, Build(Rect, minP, maxP)
		}
		return Polygon, append(poly, poly[0])
	}

	// Five or more corners (plan 42): an irregular polygon — but only when
	// it really has corners. A circle's outline also simplifies to 8-16
	// points, so check the ellipse first and let sharp corners override it.
	c := minP.Add(maxP).Mul(0.5)
	rx, ry := (maxP.X-minP.X)/2, (maxP.Y-minP.Y)/2
	if rx >= 1 && ry >= 1 {
		var errSum float32
		var bulk int
		for _, p := range pts {
			d := p.Sub(c)
			r := float32(math.Hypot(float64(d.X/rx), float64(d.Y/ry)))
			errSum += abs(r - 1)
			if abs(r-1) > 0.12 {
				bulk++
			}
		}
		avg := errSum / float32(len(pts))
		// An ellipse: the outline stays on its fitted ellipse. A polygon can
		// have a modest average (its corners touch the ellipse) but its
		// sides, a fair share of the points, sit well inside it.
		if avg <= 0.17 && float32(bulk)/float32(len(pts)) < 0.10 && !sharpCorners(poly, minP, maxP, diag) {
			if abs(rx-ry) < 0.12*max(rx, ry) { // near circle -> circle
				r := (rx + ry) / 2
				rx, ry = r, r
			}
			return Ellipse, ellipse(c, rx, ry)
		}
	}
	// For a polygon's corners, simplify the rotated closed outline so the
	// corner count is stable (rdp's chord on the unrotated points can merge
	// corners near the start).
	cp := rdp(closedCurve(pts), 0.08*diag)
	if len(cp) > 1 && hypot(cp[0].Sub(cp[len(cp)-1])) < 0.3*diag {
		cp = cp[:len(cp)-1]
	}
	if len(poly) >= 5 && len(poly) <= 12 && len(cp) >= 5 && len(cp) <= 12 {
		return Polygon, append(poly, poly[0])
	}
	return NoShape, nil
}

// closedCurve splits a closed outline where it is farthest from its start,
// so rdp (which splits at the chord) gets two real chords instead of a
// degenerate one, and drops the repeated closing point.
func closedCurve(pts []f32.Point) []f32.Point {
	if len(pts) < 4 {
		return pts
	}
	start := pts[0]
	far, farD := 0, float32(0)
	for i, p := range pts {
		if d := hypot(p.Sub(start)); d > farD {
			far, farD = i, d
		}
	}
	if far <= 1 || far >= len(pts)-2 {
		return pts
	}
	out := append([]f32.Point(nil), pts[far:]...)
	out = append(out, pts[:far]...)
	out = append(out, pts[far]) // close it again
	return out
}

// sharpCorners separates a polygon from a smooth closed curve. A polygon
// encloses much less area than the ellipse that fits its bounding box: a
// circle fills π/4 ≈ 0.785 of its box, while a pentagon or an irregular
// quadrilateral fills well under 0.6. The outline's area over the box area
// is the ratio that tells them apart.
func sharpCorners(poly []f32.Point, minP, maxP f32.Point, diag float32) bool {
	if len(poly) < 3 {
		return false
	}
	area := float32(0)
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		area += a.X*b.Y - b.X*a.Y
	}
	area = abs(area) / 2
	box := (maxP.X - minP.X) * (maxP.Y - minP.Y)
	if box <= 0 {
		return true
	}
	return area/box < 0.62
}

// OutlineVerts returns the corner list (no repeated closing point) that a
// closed outline's simplified points describe, for Stroke.Verts. This is
// what gives a one-stroke polygon draggable vertex handles (plan 42).
func OutlineVerts(pts []f32.Point, diag float32) []f32.Point {
	if len(pts) < 3 {
		return nil
	}
	poly := rdp(pts, 0.08*diag)
	if len(poly) > 1 && hypot(poly[0].Sub(poly[len(poly)-1])) < 0.3*diag {
		poly = poly[:len(poly)-1]
	}
	var out []f32.Point
	for _, p := range poly {
		if len(out) == 0 || hypot(p.Sub(out[len(out)-1])) >= 1.5 {
			out = append(out, p)
		}
	}
	if len(out) >= 2 && hypot(out[0].Sub(out[len(out)-1])) < 1.5 {
		out = out[:len(out)-1]
	}
	if len(out) < 3 {
		return nil
	}
	return out
}

func axisAligned(poly []f32.Point) bool {
	for i := range poly {
		d := poly[(i+1)%len(poly)].Sub(poly[i])
		a := math.Abs(math.Atan2(float64(d.Y), float64(d.X))) * 180 / math.Pi
		off := math.Min(math.Mod(a, 90), 90-math.Mod(a, 90))
		if off > 18 {
			return false
		}
	}
	return true
}

// snapAngle snaps b to the nearest 45° direction from a when within 5°.
func snapAngle(a, b f32.Point) f32.Point {
	d := b.Sub(a)
	ang := math.Atan2(float64(d.Y), float64(d.X))
	snap := math.Round(ang/(math.Pi/4)) * (math.Pi / 4)
	if math.Abs(ang-snap) > 5*math.Pi/180 {
		return b
	}
	l := float64(hypot(d))
	return a.Add(f32.Pt(float32(l*math.Cos(snap)), float32(l*math.Sin(snap))))
}

func distToLine(p, a, b f32.Point) float32 {
	d := b.Sub(a)
	l := hypot(d)
	if l == 0 {
		return hypot(p.Sub(a))
	}
	return abs((p.X-a.X)*d.Y-(p.Y-a.Y)*d.X) / l
}

// rdp is Ramer–Douglas–Peucker polyline simplification.
func rdp(pts []f32.Point, eps float32) []f32.Point {
	if len(pts) < 3 {
		return pts
	}
	var dmax float32
	idx := 0
	for i := 1; i < len(pts)-1; i++ {
		if d := distToLine(pts[i], pts[0], pts[len(pts)-1]); d > dmax {
			dmax, idx = d, i
		}
	}
	// A closed stroke has first≈last, so the chord is degenerate: split at
	// the point farthest from the start instead.
	if hypot(pts[len(pts)-1].Sub(pts[0])) < eps {
		dmax = 0
		for i := 1; i < len(pts)-1; i++ {
			if d := hypot(pts[i].Sub(pts[0])); d > dmax {
				dmax, idx = d, i
			}
		}
	}
	if dmax <= eps {
		return []f32.Point{pts[0], pts[len(pts)-1]}
	}
	l := rdp(pts[:idx+1], eps)
	r := rdp(pts[idx:], eps)
	return append(l[:len(l)-1], r...)
}

func abs(v float32) float32 { return float32(math.Abs(float64(v))) }

// smoothForFit suppresses a few px of stylus noise before recognition.
// Endpoints stay put so the snapped shape starts and ends where drawn.
func smoothForFit(pts []f32.Point, passes int) []f32.Point {
	out := append([]f32.Point(nil), pts...)
	for p := 0; p < passes && len(out) >= 3; p++ {
		next := make([]f32.Point, len(out))
		next[0], next[len(out)-1] = out[0], out[len(out)-1]
		for i := 1; i < len(out)-1; i++ {
			next[i] = out[i-1].Add(out[i].Mul(2)).Add(out[i+1]).Mul(0.25)
		}
		out = next
	}
	return out
}

// residualStats returns RMS, 90th percentile and worst residual. A single
// jitter sample must not veto an otherwise straight shaft.
func residualStats(ds []float32) (rms, p90, worst float32) {
	if len(ds) == 0 {
		return 0, 0, 0
	}
	sorted := append([]float32(nil), ds...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	p90 = sorted[(len(sorted)-1)*9/10]
	var sum float32
	for _, d := range ds {
		sum += d * d
		worst = max(worst, d)
	}
	return float32(math.Sqrt(float64(sum / float32(len(ds))))), p90, worst
}

// Curve builds a line/arrow from a to b bent through control c (a
// quadratic Bézier; c at the midpoint gives a straight line). Arrowheads
// follow the curve's direction at the ends.
func Curve(kind Shape, a, c, b f32.Point) []f32.Point {
	const n = 32
	at := func(t float32) f32.Point {
		u := 1 - t
		return a.Mul(u * u).Add(c.Mul(2 * u * t)).Add(b.Mul(t * t))
	}
	var body []f32.Point
	for i := 0; i <= n; i++ {
		body = append(body, at(float32(i)/n))
	}
	if kind == Line {
		return body
	}
	head := func(tip, from f32.Point) []f32.Point {
		h1, h2, ok := arrowHead(from, tip)
		if !ok {
			return nil
		}
		return []f32.Point{h1, tip, h2}
	}
	// Direction near each end, sampled a little way in for stability.
	end := head(b, at(0.9))
	var out []f32.Point
	if kind == DoubleArrow {
		if st := head(a, at(0.1)); st != nil {
			out = append(out, st[0], st[1], st[2], a)
		}
	}
	out = append(out, body...)
	if end != nil {
		out = append(out, end[0], b, end[2])
	}
	return out
}

// MidPoint is the point on the curve at t=0.5 (where the bend handle sits).
func MidPoint(a, c, b f32.Point) f32.Point {
	return a.Mul(0.25).Add(c.Mul(0.5)).Add(b.Mul(0.25))
}

// ControlFor returns the control point that makes the curve pass through m.
func ControlFor(a, m, b f32.Point) f32.Point {
	return m.Mul(2).Sub(a.Add(b).Mul(0.5))
}

// Bendable reports whether a shape is a line or arrow (curves can bend).
func (k Shape) Bendable() bool { return k == Line || k == Arrow || k == DoubleArrow }

// ShapeByName maps ShapeNames back to shapes.
func ShapeByName(name string) Shape {
	for i, n := range ShapeNames {
		if n == name && i > 0 {
			return Shape(i)
		}
	}
	return NoShape
}

// Polygonal reports whether a shape has corners that can be rounded.
func (k Shape) Polygonal() bool {
	switch k {
	case Rect, RoundRect, Triangle, Diamond, Pentagon, Hexagon, Star, Polygon:
		return true
	}
	return false
}

// Vertices is the corners of a polygonal shape dragged from a to b (the
// outline without its closing point); nil for other shapes.
func Vertices(kind Shape, a, b f32.Point) []f32.Point {
	if !kind.Polygonal() || kind == Polygon {
		return nil
	}
	if kind == RoundRect {
		kind = Rect
	}
	pts := Build(kind, a, b)
	return append([]f32.Point(nil), pts[:len(pts)-1]...)
}

// corner is the geometry of rounding vertex i of polygon v: the unit
// directions to its neighbours, the angle between them, and the
// shorter neighbouring edge.
func corner(v []f32.Point, i int) (u1, u2 f32.Point, ang, edge float32, ok bool) {
	n := len(v)
	p, a, b := v[i], v[(i+n-1)%n], v[(i+1)%n]
	la, lb := hypot(a.Sub(p)), hypot(b.Sub(p))
	if la < 1e-4 || lb < 1e-4 {
		return u1, u2, 0, 0, false
	}
	u1, u2 = a.Sub(p).Div(la), b.Sub(p).Div(lb)
	cos := max(-1, min(1, u1.X*u2.X+u1.Y*u2.Y))
	ang = float32(math.Acos(float64(cos)))
	if ang < 1e-3 || ang > math.Pi-1e-3 { // a spike or a straight run: nothing to round
		return u1, u2, ang, 0, false
	}
	return u1, u2, ang, min(la, lb), true
}

// MaxCorner is the largest corner radius polygon v takes before its
// roundings meet along the shortest edges.
func MaxCorner(v []f32.Point) float32 {
	best := float32(math.MaxFloat32)
	for i := range v {
		if _, _, ang, edge, ok := corner(v, i); ok {
			best = min(best, edge/2*float32(math.Tan(float64(ang)/2)))
		}
	}
	if best == math.MaxFloat32 {
		return 0
	}
	return best
}

// RoundPoly is the closed outline of polygon v with each corner rounded
// to radius r (less where the edges are too short for it); r = 0 keeps
// sharp corners. Inward corners (a star's) round the other way.
func RoundPoly(v []f32.Point, r float32) []f32.Point {
	if len(v) < 3 {
		return append([]f32.Point(nil), v...)
	}
	var out []f32.Point
	for i, p := range v {
		u1, u2, ang, edge, ok := corner(v, i)
		if !ok || r < 0.05 {
			out = append(out, p)
			continue
		}
		half := float64(ang) / 2
		rr := r
		t := rr / float32(math.Tan(half)) // from the corner to where the arc starts
		if t > edge/2 {
			t = edge / 2
			rr = t * float32(math.Tan(half))
		}
		t1, t2 := p.Add(u1.Mul(t)), p.Add(u2.Mul(t))
		bis := u1.Add(u2)
		bis = bis.Div(hypot(bis))
		c := p.Add(bis.Mul(rr / float32(math.Sin(half))))
		a1 := math.Atan2(float64(t1.Y-c.Y), float64(t1.X-c.X))
		a2 := math.Atan2(float64(t2.Y-c.Y), float64(t2.X-c.X))
		sweep := math.Remainder(a2-a1, 2*math.Pi)
		steps := max(2, int(math.Ceil(math.Abs(sweep)/(math.Pi/16))))
		for k := 0; k <= steps; k++ {
			a := a1 + sweep*float64(k)/float64(steps)
			out = append(out, c.Add(f32.Pt(rr*float32(math.Cos(a)), rr*float32(math.Sin(a)))))
		}
	}
	return append(out, out[0])
}
