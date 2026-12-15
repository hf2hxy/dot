package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"dot/internal/canvas"
)

// ---- the instruments button on the tool bar ----
//
// One button on the tool bar for all the geometry instruments: it opens
// a small row under it, Ruler · Set square · Protractor. Tapping one
// brings it out on the page (and the row closes); tapping the one that's
// out puts it away. The button is lit while an instrument is out.

var instKinds = [3]canvas.InstrumentKind{canvas.Ruler, canvas.SetSquare, canvas.Protractor}

type instBarState struct {
	btn  widget.Clickable
	pick [3]widget.Clickable
	open bool
	at   image.Rectangle // the button, on screen, for the row to hang from
}

// instClicks handles the button and the row: before they are drawn, like
// every button (drawing one uses up clicks nobody has handled).
func (a *App) instClicks(gtx C) {
	s := &a.instBar
	if s.btn.Clicked(gtx) {
		s.open = !s.open
		a.showStyle = false
	}
	for i := range s.pick {
		if s.pick[i].Clicked(gtx) {
			a.cv.ShowInstrument(instKinds[i])
			s.open = false
		}
	}
}

// instButton is the tool bar's button.
func (a *App) instButton(gtx C) D {
	return layout.Inset{Left: dockGap(), Right: dockGap()}.Layout(gtx, func(gtx C) D {
		return a.dockBtn(gtx, &a.instBar.btn, gInstruments, a.cv.Instrument() != canvas.NoInstrument || a.instBar.open,
			"Ruler · set square · protractor", false)
	})
}

// instRow is the row under the button, while it's open.
func (a *App) instRow(gtx C) {
	s := &a.instBar
	if !s.open || s.at.Empty() {
		return
	}
	tips := [3]string{tip("Ruler", actRuler), tip("Set square", actSetSquare), tip("Protractor", actProtractor)}
	glyphs := [3]glyph{gRuler, gSetSquare, gProtractor}
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	dims := pill(g, func(gtx C) D {
		var ch []layout.FlexChild
		for i := range instKinds {
			ch = append(ch, layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 2, Right: 2}.Layout(gtx, func(gtx C) D {
					return a.iconBtn(gtx, &s.pick[i], glyphs[i], a.cv.Instrument() == instKinds[i], tips[i])
				})
			}))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
	})
	call := m.Stop()
	x := (s.at.Min.X+s.at.Max.X)/2 - dims.Size.X/2
	x = max(gtx.Dp(8), min(x, gtx.Constraints.Max.X-dims.Size.X-gtx.Dp(8)))
	defer op.Offset(image.Pt(x, s.at.Max.Y+gtx.Dp(8))).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

// ---- their pictograms ----

func instLine(gtx C, col color.NRGBA, w float32, pts ...f32.Point) {
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(pts[0])
	for _, q := range pts[1:] {
		p.LineTo(q)
	}
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: p.End(), Width: w}.Op())
}

// rulerGlyph: a ruler lying at a slant, with its marks.
func rulerGlyph(gtx C, sz int, col color.NRGBA) {
	s := float32(sz)
	defer op.Affine(f32.AffineId().Rotate(f32.Pt(s/2, s/2), -math.Pi/4)).Push(gtx.Ops).Pop()
	w := max(1.2, s*0.07)
	x0, x1, y0, y1 := s*0.06, s*0.94, s*0.36, s*0.64
	instLine(gtx, col, w, f32.Pt(x0, y0), f32.Pt(x1, y0), f32.Pt(x1, y1), f32.Pt(x0, y1), f32.Pt(x0, y0))
	for i := 1; i < 8; i++ {
		x := x0 + (x1-x0)*float32(i)/8
		n := s * 0.09
		if i%2 == 0 {
			n = s * 0.16
		}
		instLine(gtx, col, w*0.8, f32.Pt(x, y0), f32.Pt(x, y0+n))
	}
}

// setSquareGlyph: a right-angled triangle with a hole, as set squares have.
func setSquareGlyph(gtx C, sz int, col color.NRGBA) {
	s := float32(sz)
	w := max(1.2, s*0.07)
	a, b, c := f32.Pt(s*0.14, s*0.86), f32.Pt(s*0.86, s*0.86), f32.Pt(s*0.14, s*0.14)
	instLine(gtx, col, w, a, b, c, a)
	ia, ib, ic := f32.Pt(s*0.3, s*0.72), f32.Pt(s*0.56, s*0.72), f32.Pt(s*0.3, s*0.46)
	instLine(gtx, col, w*0.8, ia, ib, ic, ia)
}

// protractorGlyph: a half circle on its base, with a few marks.
func protractorGlyph(gtx C, sz int, col color.NRGBA) {
	s := float32(sz)
	w := max(1.2, s*0.07)
	c, r := f32.Pt(s/2, s*0.76), s*0.42
	var arc []f32.Point
	for i := 0; i <= 24; i++ {
		t := math.Pi + float64(i)/24*math.Pi
		arc = append(arc, c.Add(f32.Pt(r*float32(math.Cos(t)), r*float32(math.Sin(t)))))
	}
	instLine(gtx, col, w, append(arc, arc[0])...)
	for _, d := range []float64{30, 60, 90, 120, 150} {
		t := math.Pi + d*math.Pi/180
		u := f32.Pt(float32(math.Cos(t)), float32(math.Sin(t)))
		instLine(gtx, col, w*0.8, c.Add(u.Mul(r)), c.Add(u.Mul(r*0.74)))
	}
	instLine(gtx, col, w*0.8, c, c.Add(f32.Pt(0, -r*0.22)))
}

// instrumentsGlyph: a set square with a ruler across it, for the button
// that holds them all.
func instrumentsGlyph(gtx C, sz int, col color.NRGBA) {
	s := float32(sz)
	w := max(1.2, s*0.07)
	a, b, c := f32.Pt(s*0.1, s*0.9), f32.Pt(s*0.72, s*0.9), f32.Pt(s*0.1, s*0.28)
	instLine(gtx, col, w, a, b, c, a)
	defer op.Affine(f32.AffineId().Rotate(f32.Pt(s*0.6, s*0.4), -math.Pi/4)).Push(gtx.Ops).Pop()
	x0, x1, y0, y1 := s*0.22, s*0.98, s*0.3, s*0.5
	instLine(gtx, col, w, f32.Pt(x0, y0), f32.Pt(x1, y0), f32.Pt(x1, y1), f32.Pt(x0, y1), f32.Pt(x0, y0))
	for i := 1; i < 5; i++ {
		x := x0 + (x1-x0)*float32(i)/5
		instLine(gtx, col, w*0.8, f32.Pt(x, y0), f32.Pt(x, y0+s*0.08))
	}
}

var (
	gRuler       = glyph(rulerGlyph)
	gSetSquare   = glyph(setSquareGlyph)
	gProtractor  = glyph(protractorGlyph)
	gInstruments = glyph(instrumentsGlyph)
)
