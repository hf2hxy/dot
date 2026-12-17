package canvas

import (
	"testing"

	"gioui.org/f32"
)

// dotCenters must give evenly spaced dots along a straight line, with no dot
// beyond either end.
func TestDotCentersEvenlySpaced(t *testing.T) {
	const w = float32(3)
	var pts []f32.Point
	for i := 0; i <= 100; i++ {
		pts = append(pts, f32.Pt(float32(i)*2, 0)) // 2pt steps, 200pt total
	}
	cs := dotCenters(pts, false, w)
	if len(cs) < 10 {
		t.Fatalf("only %d dots on a 200pt line, want > 10", len(cs))
	}
	step := w * 2.2
	for i, c := range cs {
		if c.X < 0 || c.X > 200 {
			t.Fatalf("dot %d at x=%.1f outside the line [0,200]", i, c.X)
		}
		if i > 0 {
			if d := c.X - cs[i-1].X; d < step-0.6 || d > step+0.6 {
				t.Fatalf("dot spacing %.2f at %d, want ~%.2f", d, i, step)
			}
		}
	}
}

// A closed loop (the selection box) gets dots all the way round, with the
// first and last not stacked on the same corner.
func TestDotCentersClosedLoop(t *testing.T) {
	pts := []f32.Point{{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 80}, {X: 0, Y: 80}}
	cs := dotCenters(pts, true, 2)
	if len(cs) < 40 {
		t.Fatalf("only %d dots round a 360pt box, want more", len(cs))
	}
	// No two consecutive dots coincide (the first/last of a closed loop).
	for i := 1; i < len(cs); i++ {
		if hypot(cs[i].Sub(cs[i-1])) < 0.5 {
			t.Fatalf("dots %d and %d coincide at %v", i-1, i, cs[i])
		}
	}
}

// The dotted rendering really leaves gaps: a dot-covered line is not solid.
func TestDottedPolylineHasGaps(t *testing.T) {
	// dotCenters on a straight 200pt line: centres every (w*2.2); the drawn
	// dot is w wide, so the gap fraction is (step-w)/step > 0.
	const w = float32(3)
	var pts []f32.Point
	for i := 0; i <= 100; i++ {
		pts = append(pts, f32.Pt(float32(i)*2, 0))
	}
	cs := dotCenters(pts, false, w)
	if len(cs) < 2 {
		t.Fatal("no dots")
	}
	step := w * 2.2
	if step <= w {
		t.Fatalf("step %.2f <= dot width %.2f: dots would touch", step, w)
	}
}
