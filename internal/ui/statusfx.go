package ui

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// Small signs of things happening: a ring that turns while something
// loads or exports, a dot by the menu that pulses once when the notebook
// saves itself, and a tick that draws itself when an update has arrived.

// spinner is a turning ring, sz across, in col.
func spinner(gtx C, sz int, col color.NRGBA) D {
	gtx.Execute(op.InvalidateCmd{})
	r := float32(sz)/2 - float32(gtx.Dp(2))
	mid := f32.Pt(float32(sz)/2, float32(sz)/2)
	w := float32(max(2, gtx.Dp(2)))
	// The faint whole ring, then the bright arc going round it.
	var p clip.Path
	p.Begin(gtx.Ops)
	arcPath(&p, mid, r, 0, 2*math.Pi)
	paint.FillShape(gtx.Ops, withAlpha(col, 0x30), clip.Stroke{Path: p.End(), Width: w}.Op())
	t := float64(gtx.Now.UnixNano()%int64(time.Second)) / float64(time.Second)
	start := t * 2 * math.Pi
	sweep := math.Pi * (0.6 + 0.5*math.Sin(t*2*math.Pi)) // breathes as it turns
	if motionOff {
		start, sweep = 0, math.Pi*1.2
	}
	p.Begin(gtx.Ops)
	arcPath(&p, mid, r, start, sweep)
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: p.End(), Width: w}.Op())
	return D{Size: image.Pt(sz, sz)}
}

// arcPath adds an arc of a circle (radians from 3 o'clock, clockwise).
func arcPath(p *clip.Path, mid f32.Point, r float32, from, sweep float64) {
	const steps = 40
	n := max(2, int(steps*sweep/(2*math.Pi)))
	for i := 0; i <= n; i++ {
		a := from + sweep*float64(i)/float64(n)
		pt := mid.Add(f32.Pt(r*float32(math.Cos(a)), r*float32(math.Sin(a))))
		if i == 0 {
			p.MoveTo(pt)
		} else {
			p.LineTo(pt)
		}
	}
}

const savePulseFor = 900 * time.Millisecond

// savePulse draws the dot that pulses once after an autosave, centred on
// at; nothing otherwise.
func (a *App) savePulse(gtx C, at image.Point) {
	el := gtx.Now.Sub(a.savedAt)
	if a.savedAt.IsZero() || el >= savePulseFor || motionOff {
		return
	}
	gtx.Execute(op.InvalidateCmd{})
	k := float32(el) / float32(savePulseFor)
	e := float32(ease(float64(k)))
	mid := f32.Pt(float32(at.X), float32(at.Y))
	// A ring that grows and fades, around a dot that fades after it.
	var p clip.Path
	r := float32(gtx.Dp(3)) + float32(gtx.Dp(7))*e
	p.Begin(gtx.Ops)
	arcPath(&p, mid, r, 0, 2*math.Pi)
	paint.FillShape(gtx.Ops, withAlpha(updateGreen, uint8(200*(1-e))), clip.Stroke{Path: p.End(), Width: float32(max(1, gtx.Dp(1)))}.Op())
	dot := float32(gtx.Dp(3))
	alpha := uint8(255 * min(1, 2*(1-k)))
	paint.FillShape(gtx.Ops, withAlpha(updateGreen, alpha), clip.Ellipse(image.Rect(int(mid.X-dot), int(mid.Y-dot), int(mid.X+dot), int(mid.Y+dot))).Op(gtx.Ops))
}

const tickFor = 450 * time.Millisecond

// tickGlyph is a tick drawn k of the way (0 to 1), as a glyph.
func tickGlyph(k float32) glyph {
	return func(gtx C, sz int, col color.NRGBA) {
		pts := []f32.Point{{X: 0.18, Y: 0.52}, {X: 0.42, Y: 0.76}, {X: 0.84, Y: 0.26}}
		l1 := float32(math.Hypot(0.24, 0.24))
		l2 := float32(math.Hypot(0.42, 0.5))
		reach := (l1 + l2) * min(1, max(0, k))
		s := float32(sz)
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(pts[0].Mul(s))
		if reach <= l1 {
			p.LineTo(pts[0].Add(pts[1].Sub(pts[0]).Mul(reach / l1)).Mul(s))
		} else {
			p.LineTo(pts[1].Mul(s))
			p.LineTo(pts[1].Add(pts[2].Sub(pts[1]).Mul((reach - l1) / l2)).Mul(s))
		}
		paint.FillShape(gtx.Ops, col, clip.Stroke{Path: p.End(), Width: s * 0.13}.Op())
	}
}

// ---- focus mode: the corner buttons slide away and back ----

const focusFor = 220 * time.Millisecond

// focusShown is how much the corner buttons show, 0 (focus mode) to 1.
func (a *App) focusShown(gtx C) float32 {
	target := float32(1)
	if a.focus {
		target = 0
	}
	first := a.focusT.IsZero() // the editor's first frame: as it is, no fading in
	dt := max(0, min(gtx.Now.Sub(a.focusT), maxStep))
	a.focusT = gtx.Now
	if motionOff || first {
		a.focusV = target
		return target
	}
	d := float32(dt) / float32(focusFor)
	if a.focusV < target {
		a.focusV = min(target, a.focusV+d)
	} else {
		a.focusV = max(target, a.focusV-d)
	}
	if a.focusV != target {
		gtx.Execute(op.InvalidateCmd{})
	}
	return a.focusV
}

// focusSlide moves what's drawn next off by dir (up -1, down 1) as v goes
// to 0, fading it; the func returned ends it.
func focusSlide(gtx C, v float32, dir int) func() {
	if v >= 1 {
		return func() {}
	}
	e := float32(ease(float64(v)))
	o := paint.PushOpacity(gtx.Ops, e)
	t := op.Offset(image.Pt(0, int(float32(dir*gtx.Dp(70))*(1-e)))).Push(gtx.Ops)
	return func() { t.Pop(); o.Pop() }
}
