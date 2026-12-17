package ui

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/ink"
)

// boxEdit is the Select panel's size-and-position fields: the selection's
// width, height, left and top in pt. A value applies on Return or when
// its field loses focus.
type boxEdit struct {
	w, h, x, y   widget.Editor
	ratio        widget.Bool // keep proportions when one side changes
	flipH, flipV widget.Clickable
	rotL, rotR   widget.Clickable
	kinds        [11]widget.Clickable // one per ink.Gallery shape
	fillOp       widget.Float
	// The selection bar's second row, for lines and shapes.
	barW, barRound      widget.Float
	barOutOp, barFillOp widget.Float        // outline and fill opacity
	barFill             [8]widget.Clickable // one per selPalette colour
	barNoFill           widget.Clickable
	barMore             widget.Clickable // opens the full style panel
	focused             *widget.Editor   // the field that had focus last frame
	inited              bool
}

func (b *boxEdit) fields() []*widget.Editor { return []*widget.Editor{&b.w, &b.h, &b.x, &b.y} }

func (b *boxEdit) init() {
	if b.inited {
		return
	}
	b.inited, b.ratio.Value = true, false
	for _, e := range b.fields() {
		e.SingleLine, e.Submit, e.Filter = true, true, "0123456789.-"
	}
}

// typing reports whether one of the fields has the keyboard.
func (b *boxEdit) typing(gtx C) bool {
	for _, e := range b.fields() {
		if gtx.Source.Focused(e) {
			return true
		}
	}
	return false
}

func fmtPt(v float32) string {
	s := strconv.FormatFloat(float64(v), 'f', 1, 32)
	return strings.TrimSuffix(s, ".0")
}

// editShape applies the Select panel's shape controls, and keeps the
// fields showing the selection's box while none is being typed in.
func (a *App) editShape(gtx C) {
	b := &a.boxUI
	b.init()
	cv := a.cv
	box, ok := cv.SelectionBox()
	if !ok {
		b.focused = nil
		return
	}
	var focused *widget.Editor
	for _, e := range b.fields() {
		submitted := false
		for {
			ev, ok := e.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				submitted = true
			}
		}
		if gtx.Source.Focused(e) {
			focused = e
		}
		// Return, or leaving the field, applies what was typed.
		if submitted || (b.focused == e && focused != e) {
			a.applyBoxField(e, box)
			box, _ = cv.SelectionBox()
		}
	}
	b.focused = focused
	w, h := box.Max.X-box.Min.X, box.Max.Y-box.Min.Y
	for e, v := range map[*widget.Editor]float32{&b.w: w, &b.h: h, &b.x: box.Min.X, &b.y: box.Min.Y} {
		if e != focused && e.Text() != fmtPt(v) {
			e.SetText(fmtPt(v))
		}
	}
	st, _ := cv.SelectionStyle()
	for i := range b.barFill {
		if b.barFill[i].Clicked(gtx) {
			if pal := a.selPalette(); i < len(pal) {
				c := pal[i]
				c.A = 0xff
				if st.Fill.A > 0 {
					c.A = st.Fill.A // keep its fill opacity
				}
				cv.RefillSelection(c)
				a.addRecent(pal[i])
			}
		}
	}
	if b.barNoFill.Clicked(gtx) {
		cv.RefillSelection(color.NRGBA{})
	}
	if b.barMore.Clicked(gtx) {
		a.showStyle = true
	}
	if b.flipH.Clicked(gtx) {
		cv.FlipSelection(false)
	}
	if b.flipV.Clicked(gtx) {
		cv.FlipSelection(true)
	}
	if b.rotL.Clicked(gtx) {
		cv.RotateSelection(-90)
	}
	if b.rotR.Clicked(gtx) {
		cv.RotateSelection(90)
	}
	for i := range b.kinds {
		if b.kinds[i].Clicked(gtx) {
			cv.SetSelectionShape(ink.Gallery[i])
		}
	}
	if b.fillOp.Update(gtx) {
		cv.SetSelectionFillOpacity(uint8(max(0.05, b.fillOp.Value)*255), b.fillOp.Dragging())
	} else if !b.fillOp.Dragging() && st.Fill.A > 0 {
		b.fillOp.Value = float32(st.Fill.A) / 255
	}
}

// applyBoxField sets the selection's box from field e.
func (a *App) applyBoxField(e *widget.Editor, box document.Rect) {
	b := &a.boxUI
	v, err := strconv.ParseFloat(strings.TrimSpace(e.Text()), 32)
	if err != nil {
		return // left as is; the field shows the real value again
	}
	f := float32(v)
	w, h := box.Max.X-box.Min.X, box.Max.Y-box.Min.Y
	pos := box.Min
	switch e {
	case &b.w:
		if f <= 0 {
			return
		}
		if b.ratio.Value && w > 0.01 {
			h *= f / w
		}
		w = f
	case &b.h:
		if f <= 0 {
			return
		}
		if b.ratio.Value && h > 0.01 {
			w *= f / h
		}
		h = f
	case &b.x:
		pos.X = f
	case &b.y:
		pos.Y = f
	}
	a.cv.SetSelectionBox(document.Rect{Min: pos, Max: pos.Add(f32.Pt(w, h))})
}

// labelled is a short label then a number field.
func (a *App) labelled(gtx C, label string, e *widget.Editor) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Right: 5}.Layout(gtx, func(gtx C) D { return a.text(gtx, label, cMuted, 13) })
		}),
		layout.Rigid(func(gtx C) D { return a.field(gtx, e, "") }),
		layout.Rigid(layout.Spacer{Width: 12}.Layout),
	)
}

// boxSection: width, height, left and top fields, keep proportions,
// flips and quarter turns.
func (a *App) boxSection() []any {
	b := &a.boxUI
	return []any{
		func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.labelled(gtx, "W", &b.w) }),
				layout.Rigid(func(gtx C) D { return a.labelled(gtx, "H", &b.h) }),
			)
		},
		func(gtx C) D {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return a.labelled(gtx, "X", &b.x) }),
					layout.Rigid(func(gtx C) D { return a.labelled(gtx, "Y", &b.y) }),
				)
			})
		},
		func(gtx C) D { return a.toggle(gtx, &b.ratio, "Keep proportions") },
		func(gtx C) D {
			return flow(gtx,
				func(gtx C) D { return a.chip(gtx, &b.flipH, "Flip ↔", false) },
				func(gtx C) D { return a.chip(gtx, &b.flipV, "Flip ↕", false) },
				func(gtx C) D { return a.chip(gtx, &b.rotL, "↺ 90°", false) },
				func(gtx C) D { return a.chip(gtx, &b.rotR, "↻ 90°", false) },
			)
		},
		func(gtx C) D {
			return a.text(gtx, "Sizes in pt (1/72 inch). Drag a side handle to stretch one way; Shift-drag a corner to stretch freely.", cMuted, 12)
		},
	}
}

// shapeSwap: the shapes the selected ones can turn into.
func (a *App) shapeSwap(st canvas.SelStyle) layout.Widget {
	return func(gtx C) D {
		var cs []layout.Widget
		for i, k := range ink.Gallery {
			if (k.Closed() && !st.Shapes) || (k.Bendable() && !st.Lines) {
				continue
			}
			i, k := i, k
			cs = append(cs, func(gtx C) D { return a.shapeTile(gtx, &a.boxUI.kinds[i], k, false) })
		}
		return flow(gtx, cs...)
	}
}

// selFillOpacity is the fill-opacity slider for the selected shapes.
func (a *App) selFillOpacity(gtx C) D {
	return a.slider(gtx, &a.boxUI.fillOp, "Fill opacity", fmt.Sprintf("%.0f%%", a.boxUI.fillOp.Value*100))
}

// lineStyleNow is the pattern the LINE tiles show as chosen: the
// selection's with the Select tool, else the one for new lines.
func (a *App) lineStyleNow() string {
	if a.cv.Tool == canvas.Select {
		if st, ok := a.cv.SelectionStyle(); ok && st.Strokes {
			return st.Style
		}
	}
	return a.cv.LineStyle
}

// shapeSel reports whether the Shape tool has the shape just drawn
// selected: its panel's settings then change that shape too.
func (a *App) shapeSel() bool { return a.cv.Tool == canvas.Shape && a.cv.HasSelection() }

// styleDragging reports whether a slider that restyles the selection is
// mid-drag (the restyle becomes one undo step when it's let go).
func (a *App) styleDragging() bool {
	return a.selW.Dragging() || a.selRound.Dragging() || a.selOpacity.Dragging() || a.barOpacity.Dragging() ||
		a.boxUI.fillOp.Dragging() || a.boxUI.barW.Dragging() || a.boxUI.barRound.Dragging() ||
		a.boxUI.barOutOp.Dragging() || a.boxUI.barFillOp.Dragging() || a.penW.Dragging() || a.fillOpacity.Dragging() || a.shapeRound.Dragging()
}

// barSlider is a compact labelled slider for the selection bar.
func (a *App) barSlider(gtx C, f *widget.Float, label, value string) D {
	return layout.Inset{Left: 6, Right: 6}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return a.text(gtx, label, cMuted, 12) }),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(84), gtx.Dp(84)
				return layout.Inset{Left: 6, Right: 6}.Layout(gtx, func(gtx C) D {
					s := material.Slider(a.th, f)
					s.Color = cAccent
					return s.Layout(gtx)
				})
			}),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Dp(38)
				return a.text(gtx, value, cText, 12)
			}),
		)
	})
}

// shapeBar is the selection bar for lines and shapes, in rows: the
// actions, the outline colour and opacity, the fill colour and opacity,
// and the corner roundness and thickness.
func (a *App) shapeBar(gtx C, st canvas.SelStyle, actions []layout.FlexChild) D {
	b := &a.boxUI
	row := func(label string, ch ...layout.FlexChild) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append([]layout.FlexChild{
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Dp(62) // labels line up in a column
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D { return a.text(gtx, label, cMuted, 12) })
				})}, ch...)...)
		})
	}
	swatch := func(c *widget.Clickable, col color.NRGBA, active bool) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 6, Left: 2}.Layout(gtx, func(gtx C) D { return a.swatch(gtx, c, col, active) })
		})
	}
	opacity := func(f *widget.Float) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return a.barSlider(gtx, f, "Opacity", fmt.Sprintf("%.0f%%", f.Value*100))
		})
	}
	pal := a.selPalette()

	outline := st.Color
	outline.A = 0xff
	var oc []layout.FlexChild
	for i, c := range pal {
		oc = append(oc, swatch(&a.selColors[i], c, c == outline))
	}
	oc = append(oc, layout.Rigid(vsep), opacity(&b.barOutOp))

	rows := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, actions...) }),
		row("Outline", oc...),
	}
	if touchUI && a.cv.CanCleanInk() {
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 10, Top: 4}.Layout(gtx, func(gtx C) D {
				return a.actionChip(gtx, &a.selCleanInk, "Clean ink")
			})
		}))
	}
	if st.Fills {
		fill := st.Fill
		fill.A = 0xff
		fc := []layout.FlexChild{layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 6, Left: 2}.Layout(gtx, func(gtx C) D { return a.noFillSwatch(gtx, &b.barNoFill, st.Fill.A == 0) })
		})}
		for i, c := range pal {
			fc = append(fc, swatch(&b.barFill[i], c, st.Fill.A > 0 && c == fill))
		}
		if st.Fill.A > 0 {
			fc = append(fc, layout.Rigid(vsep), opacity(&b.barFillOp))
		}
		rows = append(rows, row("Fill", fc...))
	}
	var sc []layout.FlexChild
	if st.Rects {
		sc = append(sc, layout.Rigid(func(gtx C) D {
			return a.barSlider(gtx, &b.barRound, "Corners", fmt.Sprintf("%.0f%%", b.barRound.Value*100))
		}), layout.Rigid(vsep))
	}
	sc = append(sc, layout.Rigid(func(gtx C) D {
		return a.barSlider(gtx, &b.barW, "Width", fmt.Sprintf("%.1f pt", logMap(b.barW.Value, 0.2, 12)))
	}))
	rows = append(rows, layout.Rigid(func(gtx C) D {
		return layout.Inset{Top: 4, Bottom: 4, Left: 4}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, sc...)
		})
	}))
	rows = append(rows, layout.Rigid(func(gtx C) D {
		return a.panelOpacitySlider(gtx, &a.panelDrag.barOpF, &a.panelDrag.barOpacity)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// noFillSwatch is a swatch-sized "no fill" button: a circle crossed out.
func (a *App) noFillSwatch(gtx C, c *widget.Clickable, active bool) D {
	return layout.Inset{Right: 6, Bottom: 6}.Layout(gtx, func(gtx C) D {
		return c.Layout(gtx, func(gtx C) D {
			d := gtx.Dp(26)
			r := image.Rectangle{Max: image.Pt(d, d)}
			if active {
				paint.FillShape(gtx.Ops, cAccent, clip.Ellipse(r).Op(gtx.Ops))
				paint.FillShape(gtx.Ops, cSurface, clip.Ellipse(r.Inset(gtx.Dp(2))).Op(gtx.Ops))
			}
			in := r.Inset(gtx.Dp(4))
			paint.FillShape(gtx.Ops, cBorder, clip.Ellipse(in).Op(gtx.Ops))
			paint.FillShape(gtx.Ops, cSurface, clip.Ellipse(in.Inset(max(1, gtx.Dp(1.5)))).Op(gtx.Ops))
			var p clip.Path
			p.Begin(gtx.Ops)
			p.MoveTo(f32.Pt(float32(in.Max.X-gtx.Dp(3)), float32(in.Min.Y+gtx.Dp(3))))
			p.LineTo(f32.Pt(float32(in.Min.X+gtx.Dp(3)), float32(in.Max.Y-gtx.Dp(3))))
			paint.FillShape(gtx.Ops, cDanger, clip.Stroke{Path: p.End(), Width: float32(max(1, gtx.Dp(1.5)))}.Op())
			if c.Hovered() {
				a.tooltip(gtx, "No fill", image.Pt(d/2, d+gtx.Dp(4)))
			}
			return D{Size: r.Max}
		})
	})
}
