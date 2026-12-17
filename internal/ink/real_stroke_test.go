package ink

import (
	"math"
	"testing"

	"gioui.org/f32"
)

// The real stylus arrow from the 2026-12-17 investigation: sparse waypoints
// interpolated with a Catmull-Rom spline, plus the small alternating jitter
// a pen keeps reporting while it rests on the tablet. It guards the plan 38
// threshold fix: the ideal-point test alone let the arrow fail in use.
// Plans 39/40 were rolled back (see plans/INDEX.md).
func realStroke0() []f32.Point {
	path := [][2]float32{{0, 0}, {5, -2}, {16, -4}, {31, -7}, {41, -8}, {48, -8}, {51, -8}, {51, -9}, {48, -11}, {43, -11}, {38, -11}, {44, -11}, {50, -11}, {55, -11}, {53, -8}, {47, -3}, {41, 0}}
	return smoothPath(path, 4)
}

func smoothPath(path [][2]float32, per float32) []f32.Point {
	at := func(i int) [2]float32 { return path[max(0, min(len(path)-1, i))] }
	var pts []f32.Point
	for i := 0; i+1 < len(path); i++ {
		p0, p1, p2, p3 := at(i-1), at(i), at(i+1), at(i+2)
		n := max(2, int(hypot(f32.Pt(p2[0]-p1[0], p2[1]-p1[1]))/per))
		for k := 0; k < n; k++ {
			t := float32(k) / float32(n)
			t2, t3 := t*t, t*t*t
			x := float32(0.5) * (2*p1[0] + (-p0[0]+p2[0])*t + (2*p0[0]-5*p1[0]+4*p2[0]-p3[0])*t2 + (-p0[0]+3*p1[0]-3*p2[0]+p3[0])*t3)
			y := float32(0.5) * (2*p1[1] + (-p0[1]+p2[1])*t + (2*p0[1]-5*p1[1]+4*p2[1]-p3[1])*t2 + (-p0[1]+3*p1[1]-3*p2[1]+p3[1])*t3)
			jx, jy := float32((i+k)%3-1)*1.2, float32((i+k+1)%3-1)*1.2
			pts = append(pts, f32.Pt(x+jx, y+jy))
		}
	}
	last := path[len(path)-1]
	return append(pts, f32.Pt(last[0], last[1]))
}

func TestOneStrokeRealStylus(t *testing.T) {
	// Plan 38 only: a real stylus arrow with a one-sided hook must snap.
	kind, pts := Recognize(realStroke0())
	if kind != Arrow || len(pts) != 2 {
		t.Errorf("arrow with a one-sided hook: got %v with %d points, want Arrow with 2", ShapeNames[kind], len(pts))
	}
}

func TestOneStrokeRejectsSharpStrokes(t *testing.T) {
	check := append(lineTo(f32.Pt(0, 0), f32.Pt(60, 80), 20), lineTo(f32.Pt(60, 80), f32.Pt(110, 10), 20)[1:]...)
	zig := append(lineTo(f32.Pt(0, 0), f32.Pt(100, 80), 20), lineTo(f32.Pt(100, 80), f32.Pt(200, 0), 20)[1:]...)
	zig = append(zig, lineTo(f32.Pt(200, 0), f32.Pt(300, 80), 20)[1:]...)
	var wave []f32.Point
	for i := 0; i <= 60; i++ {
		x := float32(i) * 3
		wave = append(wave, f32.Pt(x, 25*float32(math.Sin(float64(x)/12))))
	}
	for _, c := range []struct {
		name string
		pts  []f32.Point
	}{
		{"checkmark", check},
		{"zigzag", zig},
		{"multi-inflection wave", wave},
	} {
		if kind, _ := Recognize(c.pts); kind != NoShape {
			t.Errorf("%s: got %v, want NoShape", c.name, ShapeNames[kind])
		}
	}
}
