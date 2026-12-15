package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// settingsOver is Settings in a panel over the notebook, which stays open
// behind it. Esc, ✕ or a click outside closes it.
func (a *App) settingsOver(gtx C) {
	a.pop(gtx, &a.settingsUI, popOpen(&a.settingsUI.over), popDialog(gtx), a.settingsOverBody)
}

func (a *App) settingsOverBody(gtx C) {
	s := &a.settingsUI
	full := gtx.Constraints.Max
	s.dimmer.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x70}, clip.Rect{Max: full}.Op())
		return D{Size: full}
	})
	size := image.Pt(min(full.X-gtx.Dp(24), gtx.Dp(930)), min(full.Y-gtx.Dp(136), gtx.Dp(680)))
	if size.Y < gtx.Dp(300) { // a short window: all of it
		size.Y = full.Y - gtx.Dp(24)
	}
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	defer offset(gtx, (full.X-size.X)/2, (full.Y-size.Y)/2).Pop()
	r, rad := image.Rectangle{Max: size}, gtx.Dp(14)
	surface(gtx, r, rad)
	defer clip.UniformRRect(r.Inset(1), rad).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, homeBG)
	gtx.Constraints = layout.Exact(size)
	a.settingsView(gtx)
}
