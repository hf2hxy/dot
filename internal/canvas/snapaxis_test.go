package canvas

import (
	"math"
	"testing"

	"gioui.org/f32"

	"dot/internal/ink"
)

// Plan 48: an arrow is only snapped to level (within ±10° of the x axis) or
// upright (80°–100°); any other angle stays as drawn. Tail a is fixed and
// the tip keeps its direction (sign) and main-component length.
func TestSnapAxisBands(t *testing.T) {
	const R = float32(200)
	at := func(deg float32) (f32.Point, f32.Point) {
		a := f32.Pt(100, 100)
		rad := float64(deg) * math.Pi / 180
		b := a.Add(f32.Pt(R*float32(math.Cos(rad)), R*float32(math.Sin(rad))))
		return a, b
	}
	// 5°: level → same y, same x (direction kept).
	_, b := at(5)
	a := f32.Pt(100, 100)
	_, got := snapAxis(a, b)
	if got.Y != a.Y || got.X != b.X {
		t.Fatalf("5°: %v, want level %v", got, f32.Pt(b.X, a.Y))
	}
	// 85°: upright → same x, same y.
	_, b = at(85)
	_, got = snapAxis(a, b)
	if got.X != a.X || got.Y != b.Y {
		t.Fatalf("85°: %v, want upright %v", got, f32.Pt(a.X, b.Y))
	}
	// Boundary 10°/80°: inside snaps, outside does not.
	for _, c := range []struct {
		deg     float32
		wantSnap string
	}{
		{9.9, "h"}, {10.1, ""}, {79.9, ""}, {80.1, "v"},
		{-9.9, "h"}, {-10.1, ""}, {-80.1, "v"}, {-79.9, ""},
	} {
		_, b := at(c.deg)
		_, got := snapAxis(a, b)
		switch c.wantSnap {
		case "h":
			if got.Y != a.Y {
				t.Errorf("%.1f°: y=%v, want level (y=%v)", c.deg, got.Y, a.Y)
			}
		case "v":
			if got.X != a.X {
				t.Errorf("%.1f°: x=%v, want upright (x=%v)", c.deg, got.X, a.X)
			}
		default:
			if got != b {
				t.Errorf("%.1f°: %v, want untouched %v", c.deg, got, b)
			}
		}
	}
	// 30°: untouched.
	_, b = at(30)
	if _, got := snapAxis(a, b); got != b {
		t.Errorf("30°: %v, want untouched %v", got, b)
	}
	// Reversed stroke (right to left, nearly level): level, direction kept.
	a2, b2 := f32.Pt(500, 100), f32.Pt(300, 105)
	_, got = snapAxis(a2, b2)
	if got.Y != a2.Y || got.X != b2.X {
		t.Errorf("reversed level: %v, want %v", got, f32.Pt(b2.X, a2.Y))
	}
}

// Plan 48 end to end: a held-still one-stroke arrow drawn slightly tilted
// (3°) snaps to level (its two ends share a y); a 30° one keeps its slant.
func TestSnappedArrowSnapsNearAxisOnly(t *testing.T) {
	// nearly level arrow: (180,300) → (440,314) ≈ 3.1°, with a small barb
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	pts := linePts(f32.Pt(180, 300), f32.Pt(440, 314))
	pts = append(pts, linePts(f32.Pt(440, 314), f32.Pt(426, 306))[1:]...)
	pts = append(pts, linePts(f32.Pt(426, 306), f32.Pt(426, 322))[1:]...)
	s := penSnap(t, c, frame, pts)
	if s.Shape != ink.ShapeNames[ink.Arrow] || len(s.Ctrl) != 3 {
		t.Fatalf("arrow: shape %q ctrl %d", s.Shape, len(s.Ctrl))
	}
	if s.Ctrl[0].Y != s.Ctrl[2].Y {
		t.Fatalf("3° arrow: ends y %v and %v, want level", s.Ctrl[0].Y, s.Ctrl[2].Y)
	}

	// 30° arrow: stays slanted.
	c2, frame2 := addPageCanvas(t)
	c2.Doc.Pages[0].TopLayer().Items = nil
	dx, dy := float32(240), float32(240*0.577)
	start := f32.Pt(180, 300)
	end := start.Add(f32.Pt(dx, dy))
	pts2 := linePts(start, end)
	pts2 = append(pts2, linePts(end, end.Add(f32.Pt(-18, -8)))[1:]...)
	pts2 = append(pts2, linePts(end.Add(f32.Pt(-18, -8)), end.Add(f32.Pt(-10, 10)))[1:]...)
	s2 := penSnap(t, c2, frame2, pts2)
	if s2.Shape != ink.ShapeNames[ink.Arrow] || len(s2.Ctrl) != 3 {
		t.Fatalf("30° arrow: shape %q ctrl %d", s2.Shape, len(s2.Ctrl))
	}
	if s2.Ctrl[0].Y == s2.Ctrl[2].Y || s2.Ctrl[0].X == s2.Ctrl[2].X {
		t.Fatalf("30° arrow was snapped: %v → %v", s2.Ctrl[0], s2.Ctrl[2])
	}
}
