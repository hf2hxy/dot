package document

import (
	"math"

	"gioui.org/f32"
)

// sketchPieces draws a stroke hand-drawn style, like Excalidraw: the line
// traced twice, each pass wandering a little off the true path. The
// wobble is seeded from the stroke's position, so it looks the same every
// time it is drawn (screen, thumbnails, PDF) and only changes when the
// stroke moves.
func (s *Stroke) sketchPieces() []Piece {
	seed := uint32(int32(s.Points[0].X*7+s.Points[0].Y*13)) ^ uint32(len(s.Points))*2654435761
	if out := s.sketchEdges(seed); out != nil {
		return out
	}
	amp := min(1.8+s.Width*0.4, 3.5)
	var out []Piece
	for pass := range 2 {
		rnd := rng(seed + uint32(pass)*0x9e3779b9)
		// Smooth noise: random offsets at knots ~40 pt apart, eased between.
		const knot = 40
		k0, k1 := rnd()*amp, rnd()*amp
		next := float32(knot)
		var pts []f32.Point
		var dist float32
		for i := 1; i < len(s.Points); i++ {
			a, b := s.Points[i-1], s.Points[i]
			d := b.Sub(a)
			l := float32(math.Hypot(float64(d.X), float64(d.Y)))
			if l < 1e-4 {
				continue
			}
			n := f32.Pt(-d.Y/l, d.X/l)
			steps := max(1, int(l/5))
			for j := 0; j <= steps; j++ {
				if j == 0 && len(pts) > 0 {
					continue
				}
				t := float32(j) / float32(steps)
				at := dist + l*t
				for at > next {
					k0, k1, next = k1, rnd()*amp, next+knot
				}
				u := 1 - (next-at)/knot
				u = u * u * (3 - 2*u)
				off := k0 + (k1-k0)*u
				pts = append(pts, a.Add(d.Mul(t)).Add(n.Mul(off)))
			}
			dist += l
		}
		if len(pts) < 2 {
			continue
		}
		ws := make([]float32, len(pts))
		for i := range ws {
			ws[i] = s.Width * 0.85
		}
		out = append(out, Piece{Points: pts, Widths: ws})
	}
	if len(out) == 0 { // no length to wobble: a dot
		ws := make([]float32, len(s.Points))
		for i := range ws {
			ws[i] = s.Width
		}
		return []Piece{{Points: s.Points, Widths: ws}}
	}
	return out
}

// sketchEdges draws a shape made of long straight edges (boxes, triangles,
// diamonds) the way a pencil does: each edge a separate, slightly bowed
// stroke that overshoots or falls short at the corners. Curvy strokes
// (many short segments) return nil.
func (s *Stroke) sketchEdges(seed uint32) []Piece {
	if len(s.Points) > 12 {
		return nil
	}
	for i := 1; i < len(s.Points); i++ {
		if d := s.Points[i].Sub(s.Points[i-1]); d.X*d.X+d.Y*d.Y < 12*12 {
			return nil
		}
	}
	w := s.Width * 0.85
	var out []Piece
	for pass := range 2 {
		rnd := rng(seed + uint32(pass)*0x9e3779b9)
		for i := 1; i < len(s.Points); i++ {
			a, b := s.Points[i-1], s.Points[i]
			d := b.Sub(a)
			l := float32(math.Hypot(float64(d.X), float64(d.Y)))
			u := d.Div(l)
			n := f32.Pt(-u.Y, u.X)
			// Overshoot (or stop short) at each end, start a touch off the line, bow the middle.
			a = a.Sub(u.Mul(1 + rnd()*2.5)).Add(n.Mul(rnd() * 1.2))
			b = b.Add(u.Mul(1 + rnd()*2.5)).Add(n.Mul(rnd() * 1.2))
			bow := rnd() * min(3.5, 0.5+l*0.012)
			steps := max(4, int(l/6))
			pts := make([]f32.Point, 0, steps+1)
			ws := make([]float32, 0, steps+1)
			for j := 0; j <= steps; j++ {
				t := float32(j) / float32(steps)
				pts = append(pts, a.Add(b.Sub(a).Mul(t)).Add(n.Mul(bow*float32(math.Sin(math.Pi*float64(t))))))
				ws = append(ws, w)
			}
			out = append(out, Piece{Points: pts, Widths: ws})
		}
	}
	return out
}

// rng is a tiny deterministic generator returning values in [-1, 1).
func rng(seed uint32) func() float32 {
	x := seed | 1
	return func() float32 {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		return float32(x)/float32(1<<31) - 1
	}
}
