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

// Plan 43 brings a single smooth bend (a parabola) back: an open smooth
// arc snaps to a Line whose middle bend handle sits at the fitted control
// point. Plan 40's S-curve stays rolled back: an S stroke is not a Line.
// An angular polyline and a wavy squiggle must still not be bent into a
// curve.
func TestRecognizeBend(t *testing.T) {
	a, ctl, b := f32.Pt(0, 0), f32.Pt(100, -80), f32.Pt(200, 0)
	var arc []f32.Point
	for i := 0; i <= 50; i++ {
		s := float32(i) / 50
		arc = append(arc, a.Mul((1-s)*(1-s)).Add(ctl.Mul(2*(1-s)*s)).Add(b.Mul(s*s)))
	}
	kind, pts := Recognize(arc)
	if kind != Line || len(pts) != 3 {
		t.Fatalf("smooth arc: got %v with %d points, want a Line with a/ctrl/b", ShapeNames[kind], len(pts))
	}
	if d := hypot(pts[1].Sub(ctl)); d > 8 {
		t.Errorf("arc control point %v is %v from the drawn curve's %v", pts[1], d, ctl)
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

// Plan 73: fitParabola takes three anchors (start, end, farthest-from-chord
// point) to set the control point, accepts a clean single-bend parabola
// (even with ±1px jitter) within 2%·chord of the theoretical control point,
// and rejects an angular polyline, a wave and a wide semicircle.
func TestFitParabola73(t *testing.T) {
	a, ctl, b := f32.Pt(0, 0), f32.Pt(100, -80), f32.Pt(200, 0)
	var arc []f32.Point
	for i := 0; i <= 50; i++ {
		s := float32(i) / 50
		arc = append(arc, a.Mul((1-s)*(1-s)).Add(ctl.Mul(2*(1-s)*s)).Add(b.Mul(s*s)))
	}
	ga, gc, gb, ok := fitParabola(arc)
	if !ok {
		t.Fatal("clean parabola rejected")
	}
	if hypot(gc.Sub(ctl)) > 0.02*hypot(b.Sub(a)) {
		t.Errorf("control %v is >2%%·chord from theoretical %v", gc, ctl)
	}
	if hypot(gb.Sub(b)) > 1e-3 || hypot(ga.Sub(a)) > 1e-3 {
		t.Errorf("endpoints moved: %v, %v", ga, gb)
	}
	// ±1px deterministic jitter still fits.
	var jarc []f32.Point
	for i, p := range arc {
		j := float32(1)
		if i%2 == 1 {
			j = -1
		}
		jarc = append(jarc, f32.Pt(p.X, p.Y+j))
	}
	if _, _, _, ok := fitParabola(jarc); !ok {
		t.Error("parabola with ±1px jitter rejected")
	}
	// An angular polyline and a wave must not pass.
	poly := append(lineTo(f32.Pt(0, 0), f32.Pt(100, 80), 25), lineTo(f32.Pt(100, 80), f32.Pt(200, 0), 25)[1:]...)
	if _, _, _, ok := fitParabola(poly); ok {
		t.Error("polyline fitted as a parabola")
	}
	var wave []f32.Point
	for i := 0; i < 60; i++ {
		wave = append(wave, f32.Pt(float32(i)*3, 25*float32(math.Sin(float64(i)/3))))
	}
	if _, _, _, ok := fitParabola(wave); ok {
		t.Error("sine wave fitted as a parabola")
	}
	// A wide semicircle (chord ≈ diameter, 0.3·diag gate admits it) should
	// fail the percentile gate.
	var semi []f32.Point
	for i := 0; i <= 60; i++ {
		th := math.Pi * float64(i) / 60
		semi = append(semi, f32.Pt(100+100*float32(math.Cos(th)), 100-100*float32(math.Sin(th))))
	}
	if _, _, _, ok := fitParabola(semi); ok {
		t.Error("semicircle fitted as a parabola")
	}
}

func TestRecognizeS(t *testing.T) {
	a, c1, c2, b := f32.Pt(0, 0), f32.Pt(60, -100), f32.Pt(140, 100), f32.Pt(200, 0)
	pts := Curve3(Line, a, c1, c2, b)
	if kind, got := Recognize(pts); kind == Line {
		t.Fatalf("S stroke: plan 40 rolled back, but got Line with %d points", len(got))
	}
	// Plan 43 flipped the one-bend arc: it now snaps to a parabola (a Line
	// with the bend handle at the control point).
	arc := Curve(Line, a, f32.Pt(100, -80), b)
	if k, p := Recognize(arc); k != Line || len(p) != 3 {
		t.Errorf("one-bend arc: got %v with %d points, want a Line with a/ctrl/b", ShapeNames[k], len(p))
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

// Plan 43: a deliberate mid-stroke pause (Pauses index) makes the stroke
// an open polyline whose corners are the paused points — a V, a straight
// angle (collinear sides), or several sides. Each side must be straight.
func TestRecognizePausedPolyline(t *testing.T) {
	// A V: two straight sides meeting at (100, 80).
	side1 := lineTo(f32.Pt(0, 0), f32.Pt(100, 80), 25)
	side2 := lineTo(f32.Pt(100, 80), f32.Pt(200, 0), 25)
	v := append(append([]f32.Point{}, side1...), side2[1:]...)
	pauseV := len(side1) - 1 // the vertex
	if kind, pts := RecognizeWith(v, []int{pauseV}); kind != Polyline || len(pts) != 3 {
		t.Fatalf("V with pause: got %v with %d points, want Polyline with 3 vertices", ShapeNames[kind], len(pts))
	} else if d := hypot(pts[1].Sub(f32.Pt(100, 80))); d > 0.5 {
		t.Errorf("V vertex %v, want the paused point (100,80)", pts[1])
	}
	// The same V without a pause is not auto-classified (no pauses here
	// means the parabola test runs; a V is not bent into a parabola).
	if kind, pts := RecognizeWith(v, nil); kind == Polyline {
		t.Fatalf("V without pause: got Polyline %v — pauses are the only source of corners", pts)
	} else if kind == Line {
		t.Fatalf("V without pause: got a Line %v, want hand-drawn / NoShape", pts)
	}
	if kind, _ := Recognize(v); kind == Polyline {
		t.Fatal("Recognize (no pauses) must never return Polyline")
	}
	// A straight angle: two collinear sides; the vertex stays, so drawing
	// a straight angle is possible.
	col1 := lineTo(f32.Pt(0, 0), f32.Pt(100, 0), 21)
	col2 := lineTo(f32.Pt(100, 0), f32.Pt(200, 0), 21)
	col := append(append([]f32.Point{}, col1...), col2[1:]...)
	if kind, pts := RecognizeWith(col, []int{len(col1) - 1}); kind != Polyline || len(pts) != 3 {
		t.Fatalf("straight angle: got %v with %d points, want Polyline with 3 vertices", ShapeNames[kind], len(pts))
	}
	// Three pauses: a four-side zigzag (W-like).
	w1 := lineTo(f32.Pt(0, 0), f32.Pt(60, 60), 13)
	w2 := lineTo(f32.Pt(60, 60), f32.Pt(120, 0), 13)
	w3 := lineTo(f32.Pt(120, 0), f32.Pt(180, 60), 13)
	w4 := lineTo(f32.Pt(180, 60), f32.Pt(240, 0), 13)
	zz := append(append(append(append([]f32.Point{}, w1...), w2[1:]...), w3[1:]...), w4[1:]...)
	pauses := []int{len(w1) - 1, len(w1) + len(w2) - 2, len(w1) + len(w2) + len(w3) - 3}
	if kind, pts := RecognizeWith(zz, pauses); kind != Polyline || len(pts) != 5 {
		t.Fatalf("3 pauses: got %v with %d points, want Polyline with 5 vertices", ShapeNames[kind], len(pts))
	} else {
		for _, want := range []f32.Point{zz[pauses[0]], zz[pauses[1]], zz[pauses[2]]} {
			found := false
			for _, p := range pts {
				if hypot(p.Sub(want)) < 0.5 {
					found = true
				}
			}
			if !found {
				t.Errorf("vertex %v missing from %v", want, pts)
			}
		}
	}
	// A pause on a curved stroke: sides are not straight → NoShape, and
	// the stroke stays hand-drawn (no fallback to a parabola).
	var arc []f32.Point
	for i := 0; i <= 50; i++ {
		s := float32(i) / 50
		arc = append(arc, f32.Pt(200*s, -160*s*(1-s)))
	}
	if kind, _ := RecognizeWith(arc, []int{25}); kind != NoShape {
		t.Fatalf("pause on an arc: got %v, want NoShape (sides not straight)", ShapeNames[kind])
	}
}

// Plan 43: the engine records a pause when a sample arrives pauseMark or
// more after the previous one, at the last recorded point.
func TestEngineRecordsPauses(t *testing.T) {
	old := PauseMark
	PauseMark = 100 * time.Millisecond
	defer func() { PauseMark = old }()
	var e Engine
	e.Cfg = DefaultConfig()
	e.Begin(f32.Pt(0, 0), 0.5, false, 0)
	t0 := time.Duration(0)
	// Side 1: 10 samples 16 ms apart.
	for i := 1; i <= 10; i++ {
		t0 += 16 * time.Millisecond
		e.Add(f32.Pt(float32(i)*10, 0), 0.5, 0.1, t0)
	}
	// Pause 200 ms, then side 2.
	t0 += 200 * time.Millisecond
	e.Add(f32.Pt(100, 10), 0.5, 0.1, t0)
	for i := 1; i <= 5; i++ {
		t0 += 16 * time.Millisecond
		e.Add(f32.Pt(100, float32(10+i*10)), 0.5, 0.1, t0)
	}
	if len(e.Pauses) != 1 {
		t.Fatalf("pauses: %v, want one", e.Pauses)
	}
	i := e.Pauses[0]
	if i <= 0 || i >= len(e.Points)-1 {
		t.Fatalf("pause index %d out of range (points %d)", i, len(e.Points))
	}
	// The ink trail lags the pen slightly (stabiliser); the pause is
	// recorded at the last recorded sample, just short of the pen position.
	if d := hypot(e.Points[i].Sub(f32.Pt(100, 0))); d > 8 {
		t.Fatalf("pause point %v, want near the side-1 end (100,0)", e.Points[i])
	}
	// A new stroke starts with no pauses.
	e.Begin(f32.Pt(0, 0), 0.5, false, 0)
	if len(e.Pauses) != 0 {
		t.Fatalf("new stroke kept pauses: %v", e.Pauses)
	}
}

// Plan 44: a polyline's sides bend independently — a straight side when its
// control is the chord midpoint, an arc when the control slips off it.
func TestCurveChain(t *testing.T) {
	v := []f32.Point{{X: 0, Y: 0}, {X: 100, Y: 100}, {X: 200, Y: 0}}
	// Nil controls: both sides straight through the chord midpoints.
	pts := CurveChain(v, nil)
	if len(pts) != 65 {
		t.Fatalf("2 straight sides: %d points, want 65", len(pts))
	}
	if d := hypot(pts[0].Sub(v[0])); d > 0.01 {
		t.Fatalf("start %v, want the first vertex", pts[0])
	}
	if d := hypot(pts[len(pts)-1].Sub(v[2])); d > 0.01 {
		t.Fatalf("end %v, want the last vertex", pts[len(pts)-1])
	}
	for _, p := range pts {
		if distToLine(p, v[0], v[1]) > 0.01 && distToLine(p, v[1], v[2]) > 0.01 {
			t.Fatalf("straight chain point %v is off both chords", p)
		}
	}
	// Bend only side 0: its control moves past the chord; side 1 is intact.
	cs := []f32.Point{{X: 50, Y: -60}, {X: 150, Y: 50}} // side 0 control off the chord (up), side 1 straight
	arc := CurveChain(v, cs)
	highest := float32(1e9)
	for _, p := range arc {
		highest = min(highest, p.Y)
	}
	if highest > -1 {
		t.Fatalf("bent side 0: highest point y=%v, want an arc above the chord", highest)
	}
	// The arc passes near the dragged point (the curve midpoint): the
	// quadratic (0,0)-(50,-60)-(100,100) at t=0.5 is ControlFor's inverse.
	m := MidPoint(v[0], cs[0], v[1])
	best := float32(1e9)
	for _, p := range arc[:33] {
		best = min(best, hypot(p.Sub(m)))
	}
	if best > 0.5 {
		t.Fatalf("bent side misses its midpoint %v by %v", m, best)
	}
	// Side 1 stays straight: its samples lie on the chord v[1]-v[2].
	for _, p := range arc[32:] {
		if distToLine(p, v[1], v[2]) > 0.01 {
			t.Fatalf("side 1 moved while only side 0 was bent: %v", p)
		}
	}
	if CurveChain(v[:1], nil) != nil {
		t.Fatal("one vertex is not a chain")
	}
}

// Plan 70: the arrow fitter is less sensitive. A straight shaft whose pen
// just wiggles at the end (a two-sample hook) must NOT be an arrow any
// more, while a real drawn barb (several samples along a real hook) still is.
func TestArrowTipSensitivityPlan70(t *testing.T) {
	// Negative: shaft 300 long, the last two samples wiggle 45° back.
	shaft := lineTo(f32.Pt(0, 0), f32.Pt(300, 0), 40)
	tail := append(append([]f32.Point{}, shaft...),
		f32.Pt(296, 4), f32.Pt(292, 8))
	if kind, _ := Recognize(tail); kind == Arrow {
		t.Error("a straight line with a two-sample end wiggle is still an Arrow (want less sensitivity)")
	}
	// Positive: a genuine one-sided barb drawn with several samples snaps.
	barb := append(append([]f32.Point{}, shaft...), lineTo(f32.Pt(300, 0), f32.Pt(285, -15), 6)[1:]...)
	kind, pts := Recognize(barb)
	if kind != Arrow || len(pts) != 2 {
		t.Errorf("real arrow: got %v with %d points, want Arrow with 2", ShapeNames[kind], len(pts))
	}
}

// Plan 78 follow-up (user, 24 Dec): a paused stroke that closes on itself
// goes through full shape recognition — a circle drawn with a stop lands
// on Ellipse instead of staying hand-drawn; a paused open V is still a
// Polyline.
func TestRecognizePausedClosedCircle(t *testing.T) {
	// A circle with a pause half way round (the pen stopped and went on).
	circ := circlePts(50, 60, 1.5)
	pause := len(circ) / 2
	if kind, _ := RecognizeWith(circ, []int{pause}); kind != Ellipse {
		t.Fatalf("paused circle: got %v, want Ellipse", ShapeNames[kind])
	}
	// The same with a pause near the end (resting before lifting).
	if kind, _ := RecognizeWith(circ, []int{len(circ) - 6}); kind != Ellipse {
		t.Fatalf("paused-before-lift circle: got %v, want Ellipse", ShapeNames[kind])
	}
	// A closed triangle drawn with a pause also comes out as a shape.
	tri := append([]f32.Point{}, lineTo(f32.Pt(0, 100), f32.Pt(50, 0), 20)...)
	tri = append(tri, lineTo(f32.Pt(50, 0), f32.Pt(100, 100), 20)[1:]...)
	tri = append(tri, lineTo(f32.Pt(100, 100), f32.Pt(2, 99), 20)[1:]...)
	if kind, _ := RecognizeWith(tri, []int{20}); kind != Triangle {
		t.Fatalf("paused closed triangle: got %v, want Triangle", ShapeNames[kind])
	}
	// An open paused V stays a Polyline (unchanged behaviour).
	side1 := lineTo(f32.Pt(0, 0), f32.Pt(100, 80), 25)
	side2 := lineTo(f32.Pt(100, 80), f32.Pt(200, 0), 25)
	v := append(append([]f32.Point{}, side1...), side2[1:]...)
	if kind, pts := RecognizeWith(v, []int{len(side1) - 1}); kind != Polyline || len(pts) != 3 {
		t.Fatalf("paused open V: got %v with %d points, want Polyline", ShapeNames[kind], len(pts))
	}
}
