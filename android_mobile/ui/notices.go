package ui

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/stats"
)

// Notices come in at the bottom right: short messages ("Saved"), and above
// them badges, level-ups, recaps and updates. Each slides in, waits, and
// fades away. They take no input: writing carries on under them.

const (
	noticeIn  = 260 * time.Millisecond
	noticeOut = 220 * time.Millisecond
	toastFor  = 2500 * time.Millisecond
	popHold   = 3600 * time.Millisecond
)

var (
	gDone = iconGlyph(icons.ActionCheckCircle)
	gInfo = iconGlyph(icons.ActionInfoOutline)
	gWarn = iconGlyph(icons.AlertErrorOutline)
)

// toastLook is a message's icon and colour, from how it begins.
func toastLook(msg string) (glyph, color.NRGBA) {
	for _, p := range []string{"Couldn't", "Can't", "Export failed", "A name can't", "A notebook called", "No ", "Nothing ", "Every chosen"} {
		if strings.HasPrefix(msg, p) {
			return gWarn, hueOrange
		}
	}
	for _, p := range []string{"Saved", "Exported", "Renamed", "Opened", "New ", "Page ", "Moved", "Copied", "Signed in"} {
		if strings.HasPrefix(msg, p) {
			return gDone, hueGreen
		}
	}
	return gInfo, cAccent
}

// inView is how much of a notice is in view (0–1), el after it came; it
// stays for hold once it's in.
func inView(el, hold time.Duration) float32 {
	if motionOff {
		return 1
	}
	switch {
	case el < noticeIn:
		return float32(ease(float64(max(0, el)) / float64(noticeIn)))
	case el < noticeIn+hold:
		return 1
	}
	return 1 - float32(ease(float64(el-noticeIn-hold)/float64(noticeOut)))
}

func (a *App) notices(gtx C) {
	edge := gtx.Dp(20)
	y := gtx.Constraints.Max.Y - edge
	if !a.home && !a.focus {
		y -= gtx.Dp(48) // clear of the zoom bar
	}
	if compactWidth(gtx) { // a phone: above the bottom bar, or the tools and their buttons
		if a.home {
			y = gtx.Constraints.Max.Y - gtx.Dp(64) - gtx.Dp(12)
		} else if a.lastDock.Dy() > 0 {
			y = a.lastDock.Min.Y - gtx.Dp(72)
		}
	}
	place := func(k float32, w layout.Widget) {
		gc := gtx
		gc.Constraints = layout.Constraints{Max: image.Pt(max(0, min(gtx.Dp(360), gtx.Constraints.Max.X-2*edge)), gtx.Constraints.Max.Y)}
		m := recordWidget(gc, w)
		y -= m.dims.Size.Y
		t := offset(gtx, gtx.Constraints.Max.X-edge-m.dims.Size.X+int(float32(gtx.Dp(40))*(1-k)), y)
		o := paint.PushOpacity(gtx.Ops, k)
		m.call.Add(gtx.Ops)
		o.Pop()
		t.Pop()
		y -= gtx.Dp(10)
	}

	came := a.toastUntil.Add(-toastFor)
	if el := gtx.Now.Sub(came); a.toast != "" && el < toastFor+noticeOut {
		k := inView(el, toastFor-noticeIn)
		if el < noticeIn || el > toastFor {
			gtx.Execute(op.InvalidateCmd{})
		} else {
			gtx.Execute(op.InvalidateCmd{At: a.toastUntil})
		}
		place(k, a.toastCard)
	}

	if len(a.pops) == 0 {
		return
	}
	if a.focus && !a.home { // focus mode: they wait, and come once it ends
		a.popAt = gtx.Now
		return
	}
	el := gtx.Now.Sub(a.popAt)
	if el >= noticeIn+popHold+noticeOut {
		a.pops = a.pops[1:]
		a.popAt, el = gtx.Now, 0
		if len(a.pops) == 0 {
			return
		}
	}
	gtx.Execute(op.InvalidateCmd{}) // the line along the bottom runs down
	left := 1 - float32(max(0, el-noticeIn))/float32(popHold)
	place(inView(el, popHold), func(gtx C) D { return a.popCard(gtx, a.pops[0], max(0, left)) })
}

// noticeCard puts w on a floating card.
func noticeCard(gtx C, w layout.Widget) D {
	gtx.Constraints.Min = image.Point{}
	m := recordWidget(gtx, w)
	r := image.Rectangle{Max: m.dims.Size}
	rad := gtx.Dp(12)
	softShadow(gtx, r, rad)
	paint.FillShape(gtx.Ops, cSurface, clip.UniformRRect(r, rad).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cBorder, clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: 1}.Op())
	m.call.Add(gtx.Ops)
	return m.dims
}

func (a *App) toastCard(gtx C) D {
	g, col := toastLook(a.toast)
	return noticeCard(gtx, func(gtx C) D {
		return layout.Inset{Top: 11, Bottom: 11, Left: 13, Right: 16}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					sz := gtx.Dp(18)
					g(gtx, sz, col)
					return D{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(func(gtx C) D { return a.text(gtx, a.toast, cText, 13) }),
			)
		})
	})
}

// popCard is a badge, level-up, recap or update; left of its time is a
// line along the bottom.
func (a *App) popCard(gtx C, b stats.Badge, left float32) D {
	title := "Badge unlocked"
	switch b.Kind {
	case "level":
		title = "Level up"
	case "recap":
		title = "Recap ready"
	case "update":
		title = "Update available"
	}
	c1, c2 := hues(b.Kind)
	return noticeCard(gtx, func(gtx C) D {
		w := min(gtx.Dp(320), gtx.Constraints.Max.X)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		d := layout.Inset{Top: 14, Bottom: 16, Left: 14, Right: 16}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return medal(gtx, b, gtx.Dp(40), true) }),
				layout.Rigid(layout.Spacer{Width: 14}.Layout),
				layout.Flexed(1, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.text(gtx, title, onCard(c1), 11.5) }),
						layout.Rigid(func(gtx C) D {
							l := material.Body1(a.th, b.Name)
							l.Font.Weight, l.Color, l.TextSize = font.SemiBold, cText, unit.Sp(14.5)
							return l.Layout(gtx)
						}),
						layout.Rigid(func(gtx C) D { return a.text(gtx, b.Desc, cMuted, 12) }),
					)
				}),
			)
		})
		h, in := gtx.Dp(3), gtx.Dp(14)
		bar := image.Rect(in, d.Size.Y-gtx.Dp(7), in+int(float32(w-2*in)*left), d.Size.Y-gtx.Dp(7)+h)
		if bar.Dx() > h {
			gradient(gtx, bar, c1, c2, clip.UniformRRect(bar, h/2).Op(gtx.Ops))
		}
		return d
	})
}
