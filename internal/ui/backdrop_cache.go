package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"golang.org/x/image/vector"
)

// On a tablet the backdrop is made once and replayed every frame, until
// the window's size, the theme or the accent changes. Its ink ribbon,
// fine lines across most of the window, is a picture there: as shapes, the
// GPU fills all of it again each frame, which made Settings and Home
// scroll at 20-30 fps on a tablet. As a picture it is drawn in one go. It
// looks the same. The desktop draws the backdrop as it always has.

type backdropCache struct {
	ops  op.Ops
	call op.CallOp
	key  backdropKey
	ok   bool
}

type backdropKey struct {
	size   image.Point
	dp     float32
	art    bool
	light  bool
	accent color.NRGBA
	homeBG color.NRGBA
}

func (b *backdropCache) draw(gtx C, art bool) {
	k := backdropKey{gtx.Constraints.Max, gtx.Metric.PxPerDp, art, lightTheme, cAccent, homeBG}
	if !b.ok || b.key != k {
		b.ops.Reset()
		g := gtx
		g.Ops = &b.ops
		m := op.Record(g.Ops)
		backdropWith(g, art, ribbonPicture)
		b.call, b.key, b.ok = m.Stop(), k, true
	}
	b.call.Add(gtx.Ops)
}

// ribbonPicture draws inkRibbon as a picture.
func ribbonPicture(gtx C, w, h float32, nib f32.Point) {
	img, at := ribbonImage(w, h, nib, ribbonWidth(gtx))
	if img == nil {
		return
	}
	defer op.Offset(at).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: img.Bounds().Size()}.Push(gtx.Ops).Pop()
	paint.NewImageOp(img).Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// ribbonImage is the ink ribbon's lines, width wide, coloured from the left
// to the nib as inkRibbon's are, and where in the window it goes.
func ribbonImage(w, h float32, nib f32.Point, width float32) (*image.RGBA, image.Point) {
	type curve struct{ p0, p1, p2, p3 f32.Point }
	var cs []curve
	lo, hi := nib, nib
	for i := range ribbonLines {
		s, c1, c2 := ribbonLine(i, w, h)
		cs = append(cs, curve{s, c1, c2, nib})
		for _, p := range []f32.Point{s, c1, c2} { // the curve stays within its points
			lo = f32.Pt(min(lo.X, p.X), min(lo.Y, p.Y))
			hi = f32.Pt(max(hi.X, p.X), max(hi.Y, p.Y))
		}
	}
	pad := width + 2
	r := image.Rect(int(math.Floor(float64(lo.X-pad))), int(math.Floor(float64(lo.Y-pad))), int(math.Ceil(float64(hi.X+pad))), int(math.Ceil(float64(hi.Y+pad))))
	r = r.Intersect(image.Rect(0, 0, int(math.Ceil(float64(w))), int(math.Ceil(float64(h)))))
	if r.Empty() {
		return nil, image.Point{}
	}
	z := vector.NewRasterizer(r.Dx(), r.Dy())
	org := f32.Pt(float32(r.Min.X), float32(r.Min.Y))
	hw := width / 2
	for _, c := range cs {
		// The line as a thin outline: along one side, back along the other.
		n := int(max(32, (abs32(c.p3.X-c.p0.X)+abs32(c.p3.Y-c.p0.Y))/4))
		pts := make([]f32.Point, n+1)
		for k := range pts {
			t := float32(k) / float32(n)
			u := 1 - t
			pts[k] = c.p0.Mul(u * u * u).Add(c.p1.Mul(3 * u * u * t)).Add(c.p2.Mul(3 * u * t * t)).Add(c.p3.Mul(t * t * t)).Sub(org)
		}
		side := make([]f32.Point, len(pts))
		for k := range pts {
			d := pts[min(k+1, n)].Sub(pts[max(k-1, 0)])
			l := float32(math.Hypot(float64(d.X), float64(d.Y)))
			if l == 0 {
				continue
			}
			side[k] = f32.Pt(-d.Y/l*hw, d.X/l*hw)
		}
		z.MoveTo(pts[0].X+side[0].X, pts[0].Y+side[0].Y)
		for k := 1; k <= n; k++ {
			z.LineTo(pts[k].X+side[k].X, pts[k].Y+side[k].Y)
		}
		for k := n; k >= 0; k-- {
			z.LineTo(pts[k].X-side[k].X, pts[k].Y-side[k].Y)
		}
		z.ClosePath()
	}
	mask := image.NewAlpha(image.Rect(0, 0, r.Dx(), r.Dy()))
	z.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})

	// The colour at each column: from the left edge to the nib, as Gio's
	// gradient, then as it is past the nib.
	from, to := ribbonColors()
	col := make([][4]float32, r.Dx())
	for x := range col {
		t := (float32(r.Min.X+x) + 0.5) / max(nib.X, 1)
		t = min(1, max(0, t))
		col[x] = mixLinear(from, to, t)
	}
	// Stored as the GPU reads a picture: each colour is its light times
	// its opacity, in sRGB (as Gio's own NRGBAToRGBA).
	var enc [256 * 16]uint8 // linear light 0-1, in 4096 steps, as sRGB
	for i := range enc {
		enc[i] = uint8(srgbOf(float64(i)/float64(len(enc)-1))*255 + 0.5)
	}
	img := image.NewRGBA(mask.Rect)
	for y := 0; y < r.Dy(); y++ {
		row := mask.Pix[y*mask.Stride : y*mask.Stride+r.Dx()]
		out := img.Pix[y*img.Stride:]
		for x, a := range row {
			if a == 0 {
				continue
			}
			c := col[x]
			cov := float32(a) / 255
			for i := range 3 {
				out[4*x+i] = enc[int(c[i]*cov*float32(len(enc)-1)+0.5)]
			}
			out[4*x+3] = uint8(c[3]*cov*255 + 0.5)
		}
	}
	return img, r.Min
}

// mixLinear is a and b mixed t of the way as the GPU mixes them: in
// linear light, premultiplied by opacity (red, green, blue, opacity).
func mixLinear(a, b color.NRGBA, t float32) [4]float32 {
	pa, pb := premulLinear(a), premulLinear(b)
	var out [4]float32
	for i := range out {
		out[i] = pa[i] + (pb[i]-pa[i])*t
	}
	return out
}

func premulLinear(c color.NRGBA) [4]float32 {
	al := float32(c.A) / 255
	return [4]float32{linearOf(c.R) * al, linearOf(c.G) * al, linearOf(c.B) * al, al}
}

func linearOf(v uint8) float32 {
	c := float64(v) / 255
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func srgbOf(l float64) float64 {
	if l <= 0.0031308 {
		return l * 12.92
	}
	return 1.055*math.Pow(l, 1/2.4) - 0.055
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
