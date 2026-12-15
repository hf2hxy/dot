package ui

import (
	"errors"
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/explorer"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/canvas"
	"dot/internal/ink"
)

// The quick bar: on a tablet (touchUI), tapping the pen or the shapes tool
// opens a slim floating bar under the tools instead of the big panel: the
// pen types (or the shapes), the colours and the thickness, with More for
// the full panel and everything else in it. It doesn't dim the page, so you
// can write with it open; tapping the tool again closes it. The desktop
// keeps its panel.

// quickColours is how many of the palette's colours the bar shows.
const quickColours = 8

// quickFor reports whether the current tool has a quick bar (and it isn't
// showing the full panel).
func (a *App) quickFor() bool {
	if !touchUI || a.styleFull {
		return false
	}
	return a.cv.Tool == canvas.Pen || a.cv.Tool == canvas.Shape
}

// quickBar lays the bar out, swiping sideways when it's wider than the
// screen.
func (a *App) quickBar(gtx C) D {
	if a.quickMore.Clicked(gtx) {
		a.styleFull = true
		a.redraw()
	}
	gtx.Constraints.Max.X -= gtx.Dp(20)
	gtx.Constraints.Min = image.Point{}
	a.quickList.Axis = layout.Horizontal
	rec := recordWidget(gtx, func(gtx C) D {
		return a.quickList.Layout(gtx, 1, func(gtx C, _ int) D { return pill(gtx, a.quickItems) })
	})
	defer clip.UniformRRect(image.Rectangle{Max: rec.dims.Size}, rec.dims.Size.Y/2).Push(gtx.Ops).Pop()
	rec.call.Add(gtx.Ops)
	return rec.dims
}

func (a *App) quickItems(gtx C) D {
	cv := a.cv
	var ch []layout.FlexChild
	gap := layout.Rigid(layout.Spacer{Width: 4}.Layout)
	if cv.Tool == canvas.Pen {
		for st := range ink.StyleNames {
			st := ink.Style(st)
			ch = append(ch, layout.Rigid(func(gtx C) D { return a.quickPenType(gtx, st) }))
		}
	} else {
		for i, k := range ink.Gallery {
			i, k := i, k
			ch = append(ch, layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.shapeTile(gtx, &a.shapeKinds[i], k, cv.ShapeKind == k) })
			}))
		}
	}
	ch = append(ch, layout.Rigid(vsep), gap)
	cur := cv.PenColor
	cur.A = 0xff
	for i, c := range penPalette[:min(quickColours, len(penPalette))] {
		i, c := i, c
		cc := c
		cc.A = 0xff
		ch = append(ch, layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.swatch(gtx, &a.colors[i], c, cc == cur) })
		}))
	}
	if cv.Tool == canvas.Pen {
		ch = append(ch, layout.Rigid(vsep), layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 6, Right: 4}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(130), gtx.Dp(130)
						return material.Slider(a.th, &a.penW).Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Left: 6}.Layout(gtx, func(gtx C) D {
							return a.text(gtx, fmt.Sprintf("%.1f", cv.PenWidth), cMuted, 12)
						})
					}),
				)
			})
		}))
	}
	ch = append(ch, layout.Rigid(vsep), layout.Rigid(func(gtx C) D {
		return a.iconBtn(gtx, &a.quickMore, iconGlyph(icons.NavigationMoreHoriz), false, "More: colours, line, feel and the rest")
	}))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
}

// quickPenType is a pen type as its nib, ringed when it's the one in use.
func (a *App) quickPenType(gtx C, st ink.Style) D {
	c := &a.penStyles[st]
	return layout.Inset{Left: 2, Right: 2}.Layout(gtx, func(gtx C) D {
		return c.Layout(gtx, func(gtx C) D {
			sz := gtx.Dp(40)
			r := image.Rectangle{Max: image.Pt(sz, sz)}
			if a.cv.PenStyle == st {
				paint.FillShape(gtx.Ops, withAlpha(cAccent, 0x50), clip.UniformRRect(r, gtx.Dp(10)).Op(gtx.Ops))
			}
			t := offset(gtx, gtx.Dp(4), gtx.Dp(4))
			drawTip(gtx, st, sz-gtx.Dp(8), cText)
			t.Pop()
			return D{Size: r.Max}
		})
	})
}

// quickState is the bar's own state, kept on App.
type quickState struct {
	quickMore widget.Clickable
	quickList widget.List
	styleFull bool // More was tapped: the full panel shows

	goHomeBtn widget.Clickable // Home, beside undo and redo (tablets and phones)

	backdropCache backdropCache // Home's backdrop, kept between frames on a tablet
}

// pickFailed is what to do when the system's file picker fails: nothing if
// the user cancelled it, or on a desktop (as always); on a tablet or phone,
// say why, so a file that won't open or save doesn't just do nothing.
func (a *App) pickFailed(err error) func() {
	if !touchUI || err == nil || errors.Is(err, explorer.ErrUserDecline) {
		return nil
	}
	return func() { a.notify("Couldn't open the file picker: " + err.Error()) }
}
