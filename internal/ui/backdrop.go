package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// backdrop is what Notebooks, Templates and Settings lie on: a little of
// the accent's light from the top right and a fountain pen in the bottom
// corner, drawing a ribbon of ink across the page. It's faint, so what's
// over it stays readable. Without art, there's only the light.
func backdrop(gtx C, art bool) { backdropWith(gtx, art, inkRibbon) }

// backdropWith is backdrop with the ink ribbon drawn by ribbon (a tablet
// draws a picture of it: backdrop_cache.go).
func backdropWith(gtx C, art bool, ribbon func(gtx C, w, h float32, nib f32.Point)) {
	size := gtx.Constraints.Max
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, homeBG)
	w, h := float32(size.X), float32(size.Y)
	glow := float32(0.12)
	if lightTheme {
		glow = 0.05
	}
	fillGradient(gtx, clip.Rect{Max: size}.Op(), f32.Pt(w, 0), f32.Pt(w*0.6, h*0.7), blend(homeBG, cAccent, glow), homeBG)
	if !art {
		return
	}
	dp := gtx.Metric.PxPerDp
	s := dp * min(1.25, w/dp/1000, h/dp/720) // the pen's size
	nib := f32.Pt(w-285*s, h-60*s)
	ribbon(gtx, w, h, nib)
	if s >= 0.5*dp { // not in a tiny window
		fountainPen(gtx, nib, s)
	}
}

// faint is c at 22% over the page. It's worked out here, as the screen mixes
// light, rather than with an opacity layer: one the size of the window takes
// a lot of memory.
func faint(c color.NRGBA) color.NRGBA {
	const k = 0.22
	mix := func(c, under uint8) uint8 {
		lin := func(v uint8) float64 { return math.Pow(float64(v)/255, 2.2) }
		return uint8(math.Pow(lin(under)+(lin(c)-lin(under))*k, 1/2.2)*255 + 0.5)
	}
	if c.A < 0xff {
		return faded(c, k)
	}
	return color.NRGBA{mix(c.R, homeBG.R), mix(c.G, homeBG.G), mix(c.B, homeBG.B), 0xff}
}

// fillGradient fills shape with a gradient from c1 (at p1) to c2 (at p2).
func fillGradient(gtx C, shape clip.Op, p1, p2 f32.Point, c1, c2 color.NRGBA) {
	defer shape.Push(gtx.Ops).Pop()
	paint.LinearGradientOp{Stop1: p1, Color1: c1, Stop2: p2, Color2: c2}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// inkRibbon draws fine lines that sweep in from the left, twist, and meet
// at the nib.
func inkRibbon(gtx C, w, h float32, nib f32.Point) {
	from, to := ribbonColors()
	// All in one shape: each on its own would need room on the GPU for most
	// of the window.
	var p clip.Path
	p.Begin(gtx.Ops)
	for i := range ribbonLines {
		start, c1, c2 := ribbonLine(i, w, h)
		p.MoveTo(start)
		p.CubeTo(c1, c2, nib)
	}
	line := clip.Stroke{Path: p.End(), Width: ribbonWidth(gtx)}.Op()
	fillGradient(gtx, line, f32.Pt(0, 0), f32.Pt(nib.X, 0), from, to)
}

const ribbonLines = 22

// ribbonLine is where the ribbon's line i starts, and its curve's two
// control points (it ends at the nib).
func ribbonLine(i int, w, h float32) (start, c1, c2 f32.Point) {
	t := float32(i) / (ribbonLines - 1)
	return f32.Pt(-2, h*(0.56+0.36*t)), f32.Pt(w*0.30, h*(1.12-0.52*t)), f32.Pt(w*0.48, h*(0.50+0.42*t))
}

func ribbonWidth(gtx C) float32 { return max(1, 1.1*gtx.Metric.PxPerDp) }

// ribbonColors are the ribbon's colours at its left end and at the nib.
func ribbonColors() (from, to color.NRGBA) {
	from, to = withAlpha(cAccent, 0x0c), withAlpha(blend(cAccent, huePink, 0.45), 0x50)
	if lightTheme {
		from, to = withAlpha(cAccent, 0x18), withAlpha(cAccent, 0x80)
	}
	return faint(from), faint(to)
}

// fountainPen draws a pen with its nib's point at nib, leaning right; it is
// drawn lying along the x axis, then turned.
func fountainPen(gtx C, nib f32.Point, s float32) {
	turn := f32.AffineId().Scale(f32.Point{}, f32.Pt(s, s)).Rotate(f32.Point{}, -50*math.Pi/180).Offset(nib)
	defer op.Affine(turn).Push(gtx.Ops).Pop()

	body, hi, lo := cAccent, blend(cAccent, rgb(0xffffff), 0.30), blend(cAccent, rgb(0x0b0714), 0.62)
	gold, goldLo := rgb(0xf0cf86), rgb(0x9a6b2c)
	dark, darkHi := rgb(0x15131d), rgb(0x4a4658)
	for _, c := range []*color.NRGBA{&body, &hi, &lo, &gold, &goldLo, &dark, &darkHi} {
		*c = faint(*c)
	}
	// part is a piece of the pen from x0 to x1, as thick as h0 and h1 there.
	part := func(x0, x1, h0, h1 float32, c1, c2 color.NRGBA) {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(f32.Pt(x0, -h0))
		p.LineTo(f32.Pt(x1, -h1))
		p.LineTo(f32.Pt(x1, h1))
		p.LineTo(f32.Pt(x0, h0))
		p.Close()
		m := max(h0, h1)
		fillGradient(gtx, clip.Outline{Path: p.End()}.Op(), f32.Pt(0, -m), f32.Pt(0, m), c1, c2)
	}
	// The nib, its slit and its hole.
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(0, 0))
	p.CubeTo(f32.Pt(16, -3), f32.Pt(28, -14), f32.Pt(50, -11))
	p.LineTo(f32.Pt(50, 11))
	p.CubeTo(f32.Pt(28, 14), f32.Pt(16, 3), f32.Pt(0, 0))
	p.Close()
	fillGradient(gtx, clip.Outline{Path: p.End()}.Op(), f32.Pt(0, -12), f32.Pt(0, 12), gold, goldLo)
	paint.FillShape(gtx.Ops, dark, clip.Rect(image.Rect(4, 0, 34, 1)).Op())
	paint.FillShape(gtx.Ops, dark, clip.Ellipse(image.Rect(32, -2, 37, 3)).Op(gtx.Ops))

	part(48, 96, 11, 15, darkHi, dark)
	part(96, 101, 17, 17, gold, goldLo)
	part(101, 232, 17, 19, hi, lo)
	part(232, 239, 20, 20, gold, goldLo)
	part(239, 322, 19, 14, body, lo)
	// The rounded end.
	p = clip.Path{}
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(321.5, -14))
	p.CubeTo(f32.Pt(334, -13), f32.Pt(334, 13), f32.Pt(321.5, 14))
	p.Close()
	fillGradient(gtx, clip.Outline{Path: p.End()}.Op(), f32.Pt(0, -14), f32.Pt(0, 14), gold, goldLo)
	// Light along the barrel.
	shine := faint(color.NRGBA{0xff, 0xff, 0xff, 0x50})
	paint.FillShape(gtx.Ops, shine, clip.UniformRRect(image.Rect(110, -11, 224, -8), 1).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, shine, clip.UniformRRect(image.Rect(246, -10, 300, -8), 1).Op(gtx.Ops))
}
