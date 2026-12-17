package ink

import (
	"math"
	"testing"

	"gioui.org/f32"
)

// OpenCurve is the lenient fallback used when a real hand-drawn open curve
// did not fit the strict plan 39/40 fitters. It must turn a wobbly free
// curve into a cubic with two end handles and two control handles.
func TestOpenCurveFallback(t *testing.T) {
	// A hand-drawn arc with 25% extra wobble: too noisy for fitBend's
	// strict 90th-percentile test, but clearly an open curve.
	a, ctl, b := f32.Pt(100, 400), f32.Pt(300, 150), f32.Pt(500, 400)
	var arc []f32.Point
	for i := 0; i <= 40; i++ {
		s := float32(i) / 40
		p := a.Mul((1 - s) * (1 - s)).Add(ctl.Mul(2 * (1 - s) * s)).Add(b.Mul(s * s))
		if i%3 == 0 {
			p = p.Add(f32.Pt(0, 18*float32(math.Sin(float64(i)*1.7))))
		}
		arc = append(arc, p)
	}
	aa, c1, c2, bb, ok := OpenCurve(arc)
	if !ok {
		t.Fatal("wobbly open arc was refused by OpenCurve")
	}
	if hypot(bb.Sub(aa)) < 200 {
		t.Fatalf("open curve ends %v -> %v too close", aa, bb)
	}
	if _, _, _, _, ok := OpenCurve(arc[:len(arc)-1]); !ok {
		t.Fatal("open arc without final point refused")
	}
	_ = c1
	_ = c2
}

func TestOpenCurveRefusesClosedAndTiny(t *testing.T) {
	// A circle is closed: the shape path handles it, not OpenCurve.
	if _, _, _, _, ok := OpenCurve(circlePts(40, 80, 2)); ok {
		t.Fatal("closed circle accepted by OpenCurve")
	}
	// A tiny squiggle shorter than the minimum.
	var tiny []f32.Point
	for i := 0; i < 10; i++ {
		tiny = append(tiny, f32.Pt(float32(i)*2, float32(i%2)))
	}
	if _, _, _, _, ok := OpenCurve(tiny); ok {
		t.Fatal("tiny squiggle accepted by OpenCurve")
	}
	// A genuine hand-drawn S with extra wobble should also pass.
	a, c1, c2, b := f32.Pt(100, 300), f32.Pt(180, 120), f32.Pt(320, 480), f32.Pt(400, 300)
	var spts []f32.Point
	for i := 0; i <= 50; i++ {
		tt := float32(i) / 50
		p := cubicAt(a, c1, c2, b, tt)
		if i%4 == 0 {
			p = p.Add(f32.Pt(0, 10*float32(math.Sin(float64(i)*2.1))))
		}
		spts = append(spts, p)
	}
	t.Logf("OpenCurve S -> ok=%v", func() bool { _, _, _, _, ok := OpenCurve(spts); return ok }())
	if _, _, _, _, ok := OpenCurve(spts); !ok {
		t.Fatal("wobbly S refused by OpenCurve")
	}
}
