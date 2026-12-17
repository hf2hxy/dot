package ink

import (
	"math"
	"testing"
	"time"

	"gioui.org/f32"
)

func TestCurveSensitivity(t *testing.T) {
	soft := Config{Sensitivity: 1}
	firm := Config{Sensitivity: 0}
	if !(soft.Curve(0.3) > 0.5 && firm.Curve(0.3) < 0.1) {
		t.Fatalf("curve not monotone in sensitivity: soft=%v firm=%v", soft.Curve(0.3), firm.Curve(0.3))
	}
	if soft.Curve(1) != 1 || firm.Curve(0) != 0 {
		t.Fatal("curve endpoints must be fixed")
	}
}

func TestPressureChangesWidth(t *testing.T) {
	e := Engine{Cfg: Config{Sensitivity: 0.5}, Base: 2}
	e.Begin(f32.Pt(0, 0), 0.1, true, 0)
	for i := 1; i < 40; i++ {
		e.Add(f32.Pt(float32(i), 0), 1, 0.1, 0)
	}
	if e.Widths[len(e.Widths)-1] < 3*e.Widths[0] {
		t.Fatalf("pressure 0.1 -> 1 should widen a lot: %v -> %v", e.Widths[0], e.Widths[len(e.Widths)-1])
	}
}

func circlePts(n int, r float32, wobble float32) []f32.Point {
	var pts []f32.Point
	for i := 0; i <= n; i++ {
		a := 2 * math.Pi * float64(i) / float64(n)
		rr := r + wobble*float32(math.Sin(a*5))
		pts = append(pts, f32.Pt(100+rr*float32(math.Cos(a)), 100+rr*float32(math.Sin(a))))
	}
	return pts
}

func TestRecognize(t *testing.T) {
	var line []f32.Point
	for i := 0; i <= 50; i++ {
		line = append(line, f32.Pt(float32(i)*2, float32(i)*0.05+float32(i%3)*0.3))
	}
	var rect []f32.Point
	for _, c := range [][2]f32.Point{{f32.Pt(0, 0), f32.Pt(100, 0)}, {f32.Pt(100, 0), f32.Pt(100, 60)}, {f32.Pt(100, 60), f32.Pt(0, 60)}, {f32.Pt(0, 60), f32.Pt(0, 2)}} {
		for i := 0; i < 20; i++ {
			rect = append(rect, c[0].Add(c[1].Sub(c[0]).Mul(float32(i)/20)))
		}
	}
	tri := []f32.Point{}
	for _, c := range [][2]f32.Point{{f32.Pt(0, 100), f32.Pt(50, 0)}, {f32.Pt(50, 0), f32.Pt(100, 100)}, {f32.Pt(100, 100), f32.Pt(2, 99)}} {
		for i := 0; i < 20; i++ {
			tri = append(tri, c[0].Add(c[1].Sub(c[0]).Mul(float32(i)/20)))
		}
	}
	var squiggle []f32.Point
	for i := 0; i < 60; i++ {
		squiggle = append(squiggle, f32.Pt(float32(i)*3, 20*float32(math.Sin(float64(i)/3))))
	}
	cases := []struct {
		name string
		pts  []f32.Point
		want Shape
	}{
		{"line", line, Line},
		{"circle", circlePts(60, 40, 2), Ellipse},
		{"rect", rect, Rect},
		{"triangle", tri, Triangle},
		{"squiggle", squiggle, NoShape},
	}
	for _, c := range cases {
		if got, _ := Recognize(c.pts); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, ShapeNames[got], ShapeNames[c.want])
		}
	}
}

func lineTo(a, b f32.Point, n int) []f32.Point {
	pts := make([]f32.Point, 0, n)
	for i := 0; i < n; i++ {
		pts = append(pts, a.Add(b.Sub(a).Mul(float32(i)/float32(n-1))))
	}
	return pts
}

func TestRecognizeArrow(t *testing.T) {
	shaft := lineTo(f32.Pt(0, 0), f32.Pt(200, 0), 40)
	barb := func(tip, p f32.Point) []f32.Point { return lineTo(tip, p, 5)[1:] }
	arrow := append(append([]f32.Point{}, shaft...), barb(f32.Pt(200, 0), f32.Pt(186, -9))...)
	arrow = append(arrow, barb(f32.Pt(186, -9), f32.Pt(186, 9))...)
	reversed := make([]f32.Point, len(arrow))
	for i, p := range arrow {
		reversed[len(arrow)-1-i] = p
	}
	check := append(lineTo(f32.Pt(0, 0), f32.Pt(60, 80), 20), lineTo(f32.Pt(60, 80), f32.Pt(110, 10), 20)[1:]...)
	zig := append(lineTo(f32.Pt(0, 0), f32.Pt(100, 80), 20), lineTo(f32.Pt(100, 80), f32.Pt(200, 0), 20)[1:]...)
	zig = append(zig, lineTo(f32.Pt(200, 0), f32.Pt(300, 80), 20)[1:]...)
	cases := []struct {
		name string
		pts  []f32.Point
		want Shape
	}{
		{"arrow", arrow, Arrow},
		{"barb first", reversed, Arrow},
		{"plain line", lineTo(f32.Pt(0, 0), f32.Pt(200, 0), 40), Line},
		{"checkmark", check, NoShape},
		{"zigzag", zig, NoShape},
	}
	for _, c := range cases {
		got, pts := Recognize(c.pts)
		if got != c.want {
			t.Errorf("%s: got %v want %v", c.name, ShapeNames[got], ShapeNames[c.want])
		}
		if got == Arrow && len(pts) != 2 {
			t.Errorf("%s: arrow returned %d points, want shaft ends", c.name, len(pts))
		}
	}
}

// Plans 39 (single bend) and 40 (S-curve) were rolled back on 2026-12-17.
// Their detectors could not be made reliable on real stylus input, so an
// open hand-drawn curve is expected to stay hand-drawn (NoShape). These
// tests pin that behavior: an arc and an S must NOT be snapped into Line.
func TestRecognizeBend(t *testing.T) {
	a, ctl, b := f32.Pt(0, 0), f32.Pt(100, -80), f32.Pt(200, 0)
	var arc []f32.Point
	for i := 0; i <= 50; i++ {
		s := float32(i) / 50
		arc = append(arc, a.Mul((1-s)*(1-s)).Add(ctl.Mul(2*(1-s)*s)).Add(b.Mul(s*s)))
	}
	if kind, pts := Recognize(arc); kind == Line {
		t.Fatalf("smooth arc: plan 39 rolled back, but got Line with %d points", len(pts))
	}
	// An angular polyline and a wavy squiggle must not be bent into a curve.
	poly := append(lineTo(f32.Pt(0, 0), f32.Pt(100, 80), 25), lineTo(f32.Pt(100, 80), f32.Pt(200, 0), 25)[1:]...)
	if k, _ := Recognize(poly); k == Line {
		t.Errorf("polyline was bent into a Line")
	}
	var wave []f32.Point
	for i := 0; i < 60; i++ {
		wave = append(wave, f32.Pt(float32(i)*3, 25*float32(math.Sin(float64(i)/3))))
	}
	if k, _ := Recognize(wave); k == Line {
		t.Errorf("sine wave was bent into a Line")
	}
}

func TestRecognizeS(t *testing.T) {
	a, c1, c2, b := f32.Pt(0, 0), f32.Pt(60, -100), f32.Pt(140, 100), f32.Pt(200, 0)
	pts := Curve3(Line, a, c1, c2, b)
	if kind, got := Recognize(pts); kind == Line {
		t.Fatalf("S stroke: plan 40 rolled back, but got Line with %d points", len(got))
	}
	// One-bend arcs stay hand-drawn as well.
	arc := Curve(Line, a, f32.Pt(100, -80), b)
	if k, p := Recognize(arc); k == Line {
		t.Errorf("arc: got %v with %d points, want hand-drawn", ShapeNames[k], len(p))
	}
	var wave []f32.Point
	for i := 0; i <= 60; i++ {
		x := float32(i) * 3
		wave = append(wave, f32.Pt(x, 25*float32(math.Sin(float64(x)/12))))
	}
	if k, wp := Recognize(wave); k == Line {
		t.Errorf("multi-inflection wave was snapped to a line with %d points: %v", len(wp), wp)
	}
	if len(Curve3(Arrow, a, c1, c2, b)) < 30 {
		t.Fatal("cubic arrow has too few samples")
	}
}

func TestResampleSmooth(t *testing.T) {
	pts := []f32.Point{{X: 0, Y: 0}, {X: 10, Y: 0}, {X: 10, Y: 10}}
	out, ws := Resample(pts, []float32{1, 1, 1}, 1)
	if len(out) < 15 || len(out) != len(ws) {
		t.Fatalf("expected subdivided output, got %d points", len(out))
	}
	if out[len(out)-1] != pts[2] {
		t.Fatal("resample must end on the last point")
	}
}

// The live preview must match the final stroke (no jump on pen lift).
func TestLiveMatchesFinish(t *testing.T) {
	e := Engine{Cfg: Config{Sensitivity: 0.5, Smoothing: 0.3}, Base: 2, Style: Ballpoint}
	e.Begin(f32.Pt(0, 0), 0.5, true, 0)
	var last f32.Point
	for i := 1; i < 50; i++ {
		last = f32.Pt(float32(i)*3, 20*float32(math.Sin(float64(i)/4)))
		e.Add(last, 0.5, 0.1, 0)
		e.Live(last)
	}
	live, _ := e.Live(e.Points[len(e.Points)-1])
	final, _ := Resample(e.Points, e.Widths, liveSpacing)
	if len(live) != len(final) {
		t.Fatalf("live has %d points, final %d", len(live), len(final))
	}
	for i := range live {
		if d := live[i].Sub(final[i]); d.X*d.X+d.Y*d.Y > 1e-6 {
			t.Fatalf("point %d differs: %v vs %v", i, live[i], final[i])
		}
	}
}

func TestBuildShapes(t *testing.T) {
	for _, k := range Gallery {
		pts := Build(k, f32.Pt(10, 10), f32.Pt(110, 70))
		if len(pts) < 2 {
			t.Fatalf("%s: no points", ShapeNames[k])
		}
		if k.Closed() && pts[0] != pts[len(pts)-1] {
			t.Fatalf("%s should be closed", ShapeNames[k])
		}
	}
	if b := Constrain(Rect, f32.Pt(0, 0), f32.Pt(50, 20)); b != f32.Pt(50, 50) {
		t.Fatalf("shift should make a square, got %v", b)
	}
}

func TestCurve(t *testing.T) {
	a, b := f32.Pt(0, 0), f32.Pt(100, 0)
	m := f32.Pt(50, 40)
	c := ControlFor(a, m, b)
	if got := MidPoint(a, c, b); got.Sub(m).X > 0.01 || got.Sub(m).Y > 0.01 {
		t.Fatalf("curve should pass through the bend handle: %v", got)
	}
	pts := Curve(Arrow, a, c, b)
	if pts[0] != a || len(pts) < 30 {
		t.Fatalf("bad arrow curve: %d points", len(pts))
	}
}

// The same movement sampled at 60 Hz (coalesced) or 240 Hz (every pen
// sample) must give the same ink: smoothing and speed go by time.
func TestSampleRateDoesNotChangeInk(t *testing.T) {
	draw := func(hz int) (f32.Point, float32) {
		e := Engine{Cfg: Config{Sensitivity: 0.5, Smoothing: 0.4}, Base: 2, Style: Signature}
		e.Begin(f32.Pt(0, 0), 0.5, true, time.Second)
		const speed = 120 // pt/s
		n := hz / 2       // half a second
		for i := 1; i <= n; i++ {
			at := time.Second + time.Duration(i)*time.Second/time.Duration(hz)
			x := float32(speed) * float32(i) / float32(hz)
			e.Add(f32.Pt(x, 3*float32(math.Sin(float64(x)/9))), 0.5, 0.05, at)
		}
		return e.pos, e.Widths[len(e.Widths)-1]
	}
	p60, w60 := draw(60)
	p240, w240 := draw(240)
	if d := p60.Sub(p240); math.Hypot(float64(d.X), float64(d.Y)) > 0.6 {
		t.Fatalf("stabiliser lags differently: %v at 60 Hz, %v at 240 Hz", p60, p240)
	}
	if r := w240 / w60; r < 0.9 || r > 1.1 {
		t.Fatalf("signature width %v at 60 Hz, %v at 240 Hz", w60, w240)
	}
}

// Plan 42: a five-cornered closed stroke is an irregular polygon with its
// corners kept for vertex handles; a circle stays a circle.
func TestRecognizePolygon5(t *testing.T) {
	// A rough pentagon traced with straight edges (resampled)
	vs := []f32.Point{{X: 100, Y: 60}, {X: 200, Y: 90}, {X: 230, Y: 180}, {X: 150, Y: 230}, {X: 70, Y: 170}}
	var pts []f32.Point
	for i := range vs {
		a, b := vs[i], vs[(i+1)%len(vs)]
		for k := 0; k < 10; k++ {
			pts = append(pts, a.Add(b.Sub(a).Mul(float32(k)/10)))
		}
	}
	pts = append(pts, vs[0])
	kind, got := Recognize(pts)
	if kind != Polygon {
		t.Fatalf("pentagon: got %v, want Polygon", ShapeNames[kind])
	}
	v := OutlineVerts(got, 200)
	if len(v) != 5 {
		t.Fatalf("OutlineVerts: %d corners %v, want 5", len(v), v)
	}
	// A circle must still be an ellipse
	if k, _ := Recognize(circlePts(40, 60, 0)); k != Ellipse {
		t.Fatalf("circle: got %v, want Ellipse", ShapeNames[k])
	}
	if k, _ := Recognize(circlePts(40, 60, 2)); k != Ellipse {
		t.Fatalf("wobbly circle: got %v, want Ellipse", ShapeNames[k])
	}
}

func TestQuarterPointsAndBend(t *testing.T) {
	a, b := f32.Pt(0, 0), f32.Pt(120, 0)
	ctrl := []f32.Point{a, a.Add(b).Mul(0.5), b}
	q1, q2, q3 := QuarterPoints(ctrl)
	if hypot(q1.Sub(f32.Pt(30, 0))) > 0.01 || hypot(q2.Sub(f32.Pt(60, 0))) > 0.01 || hypot(q3.Sub(f32.Pt(90, 0))) > 0.01 {
		t.Fatalf("quarter points on a straight line: %v %v %v", q1, q2, q3)
	}
	m := f32.Pt(30, -60)
	got := BendQuadThrough(ctrl, 0.25, m)
	if len(got) != 4 {
		t.Fatalf("BendQuadThrough gave %d controls, want 4", len(got))
	}
	// The cubic must pass through m near t = 1/4.
	best := float32(1e9)
	for i := 0; i <= 100; i++ {
		tt := float32(i) / 100
		p := cubicAt(got[0], got[1], got[2], got[3], tt)
		best = min(best, hypot(p.Sub(m)))
	}
	if best > 1 {
		t.Fatalf("bent curve misses the quarter point by %v", best)
	}
	if d := hypot(got[0].Sub(a)); d > 0 { // the ends stay put
		t.Fatalf("start moved: %v", got[0])
	}
}

func TestBendCubicThrough(t *testing.T) {
	base := []f32.Point{{X: 0, Y: 0}, {X: 40, Y: 0}, {X: 80, Y: 0}, {X: 120, Y: 0}}
	m := f32.Pt(60, -50)
	got := BendCubicThrough(base, 0.5, m)
	if len(got) != 4 {
		t.Fatalf("got %d controls", len(got))
	}
	best := float32(1e9)
	for i := 0; i <= 100; i++ {
		tt := float32(i) / 100
		p := cubicAt(got[0], got[1], got[2], got[3], tt)
		best = min(best, hypot(p.Sub(m)))
	}
	if best > 1 {
		t.Fatalf("cubic bend misses m by %v", best)
	}
}
