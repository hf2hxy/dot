package document

import (
	"image/color"
	"math"

	"gioui.org/f32"
)

// Sparkle is one fleck of glitter: a filled polygon in its own colour.
type Sparkle struct {
	Poly  []f32.Point
	Color color.NRGBA
}

// GlitterBase is the colour a glitter stroke's ink is drawn in: a little
// deeper than the chosen colour, so the sparkles stand out on it.
func (s *Stroke) GlitterBase() color.NRGBA {
	c := s.Color
	return color.NRGBA{uint8(float32(c.R) * 0.78), uint8(float32(c.G) * 0.78), uint8(float32(c.B) * 0.78), c.A}
}

// Sparkles scatters glitter inside a glitter stroke: light flecks of the
// ink's colour and white, with an occasional four-point star. They are
// seeded from the stroke itself, so they stay put between redraws (on
// screen, in thumbnails and in PDF).
func (s *Stroke) Sparkles() []Sparkle {
	if len(s.Points) < 2 {
		return nil
	}
	rnd := rng(uint32(int32(s.Points[0].X*31+s.Points[0].Y*17)) | 1)
	var out []Sparkle
	var next float32
	for i := 1; i < len(s.Points); i++ {
		a, b := s.Points[i-1], s.Points[i]
		d := b.Sub(a)
		l := float32(math.Hypot(float64(d.X), float64(d.Y)))
		if l < 1e-4 {
			continue
		}
		u := d.Div(l)
		n := f32.Pt(-u.Y, u.X)
		w := s.WidthAt(i)
		step := max(0.35, w*0.42)
		t := next
		for ; t < l; t += step {
			at := a.Add(u.Mul(t)).Add(n.Mul(rnd() * w * 0.36))
			mix := 0.35 + 0.65*(rnd()+1)/2 // how close to white
			c := s.Color
			c.R = uint8(float32(c.R) + (255-float32(c.R))*mix)
			c.G = uint8(float32(c.G) + (255-float32(c.G))*mix)
			c.B = uint8(float32(c.B) + (255-float32(c.B))*mix)
			r := w * (0.07 + 0.11*(rnd()+1)/2)
			if rnd() > 0.82 { // now and then a star that catches the light
				c = color.NRGBA{255, 255, 255, s.Color.A}
				out = append(out, Sparkle{Poly: star(at, r*2.6, r*0.55), Color: c})
				continue
			}
			c.A = uint8(float32(s.Color.A) * (0.75 + 0.25*(rnd()+1)/2))
			out = append(out, Sparkle{Poly: star(at, r, r*0.8), Color: c})
		}
		next = t - l // carry the spacing on into the next segment
	}
	return out
}

// star is a four-point star (inner == outer gives a little diamond-ish dot).
func star(c f32.Point, outer, inner float32) []f32.Point {
	pts := make([]f32.Point, 0, 8)
	for k := range 8 {
		r := outer
		if k%2 == 1 {
			r = inner
		}
		ang := float64(k) * math.Pi / 4
		pts = append(pts, c.Add(f32.Pt(r*float32(math.Cos(ang)), r*float32(math.Sin(ang)))))
	}
	return pts
}
