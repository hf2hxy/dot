package ui

import (
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/document"
	"dot/internal/i18n"
)

// The focus-mode hint: whenever a notebook opens in the editor (a new
// one, a template, a PDF, or one from Home), "Press F for focus mode"
// shows at the bottom for a few seconds. Focus mode hides the panels,
// and badges, level-ups and other pop-ups wait until it ends.

const (
	focusHintFor  = 4 * time.Second
	focusHintFade = 400 * time.Millisecond
)

type focusHint struct {
	doc   *document.Document // the notebook it was last shown for
	until time.Time
}

// focusHintView shows the hint the first
// frames a notebook is on screen.
func (a *App) focusHintView(gtx C) {
	if touchUI { // a tablet: no key to press for it
		return
	}
	h := &a.focusHint
	if a.doc != h.doc {
		h.doc = a.doc
		h.until = time.Time{}
		if !a.focus && a.doc != nil && !a.cfg.NoFocusHint {
			h.until = gtx.Now.Add(focusHintFor)
		}
	}
	if a.focus || !gtx.Now.Before(h.until) {
		return
	}
	left := h.until.Sub(gtx.Now)
	alpha := uint8(255)
	if left < focusHintFade {
		alpha = uint8(255 * float64(left) / float64(focusHintFade))
		gtx.Execute(op.InvalidateCmd{})
	} else {
		gtx.Execute(op.InvalidateCmd{At: h.until.Add(-focusHintFade)})
	}
	at(gtx, layout.S, layout.Inset{Bottom: 18}, func(gtx C) D {
		m := op.Record(gtx.Ops)
		d := a.focusHintCard(gtx)
		call := m.Stop()
		if alpha < 255 {
			defer paint.PushOpacity(gtx.Ops, float32(alpha)/255).Pop()
		}
		call.Add(gtx.Ops)
		return d
	})
}

// focusHintCard: a key cap with the focus key, then "Press F for focus
// mode" in bold and what it does below, on a card with an accent border.
func (a *App) focusHintCard(gtx C) D {
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	d := layout.Inset{Top: 14, Bottom: 14, Left: 16, Right: 24}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { // the key cap
				sz := gtx.Dp(42)
				r := image.Rectangle{Max: image.Pt(sz, sz)}
				paint.FillShape(gtx.Ops, cAccent, clip.UniformRRect(r, gtx.Dp(10)).Op(gtx.Ops))
				lg := gtx
				lg.Constraints = layout.Exact(r.Max)
				layout.Center.Layout(lg, func(gtx C) D {
					l := material.Body1(a.th, keyLabel(actFocus))
					l.Font.Weight, l.Color, l.TextSize = font.Bold, cWhite, unit.Sp(20)
					return l.Layout(gtx)
				})
				return D{Size: r.Max}
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 16}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							l := material.Body1(a.th, i18n.T("Press ")+keyLabel(actFocus)+" for focus mode")
							l.Font.Weight, l.Color, l.TextSize = font.Bold, cText, unit.Sp(18)
							return l.Layout(gtx)
						}),
						layout.Rigid(func(gtx C) D {
							return layout.Inset{Top: 2}.Layout(gtx, func(gtx C) D {
								return a.text(gtx, "No badges or pop-ups while you write", cMuted, 14)
							})
						}),
					)
				})
			}),
		)
	})
	body := m.Stop()
	r := image.Rectangle{Max: d.Size}
	rad := gtx.Dp(16)
	paint.FillShape(gtx.Ops, cShadow, clip.UniformRRect(r.Add(image.Pt(0, gtx.Dp(4))), rad).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cSurface, clip.UniformRRect(r, rad).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cAccent, clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: float32(gtx.Dp(2))}.Op())
	body.Add(gtx.Ops)
	return d
}
