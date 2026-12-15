package ui

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/i18n"
)

// How the search palette looks. As it opens, its two halves slide in from
// the left and the right and meet to make the search bar; then the results
// unfold below it. It is drawn once and shown twice, each copy clipped to
// one half, so the effect costs nothing but two clips. Fading is done by
// colour, not opacity (which would need a GPU copy), and frames are asked
// for only while something moves.

const (
	paletteIn     = 260 * time.Millisecond // the halves meeting
	paletteUnfold = 0.8                    // how far in the results start to unfold
)

// palette draws the box near the top of the window, over everything.
func (a *App) palette(gtx C) {
	a.paletteClicks(gtx)
	p := &a.paletteUI
	if !p.on {
		return
	}
	if p.focus {
		p.focus = false
		gtx.Execute(key.FocusCmd{Tag: &p.field})
	}
	if p.opened.IsZero() {
		p.opened = gtx.Now
		delete(a.slides, &p.view) // the results unfold from nothing
		if !motionOff {
			if a.slides == nil {
				a.slides = map[any]slide{}
			}
			a.slides[&p.view] = slide{at: gtx.Now}
		}
	}
	in := float32(1)
	if !motionOff {
		in = clamp01(float32(gtx.Now.Sub(p.opened)) / float32(paletteIn))
		if in < 1 {
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	e := easeOut(in)

	full := gtx.Constraints.Max
	p.dimmer.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, faded(color.NRGBA{A: 0x60}, e), clip.Rect{Max: full}.Op())
		return D{Size: full}
	})
	w := min(full.X-gtx.Dp(32), gtx.Dp(600))
	if w <= 0 {
		return
	}
	top := max(gtx.Dp(16), full.Y/8)
	listMax := min(gtx.Dp(420), full.Y-top-gtx.Dp(140))
	unfolded := in >= paletteUnfold
	defer offset(gtx, (full.X-w)/2, top).Pop()

	gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, full.Y-top)}
	rule := func(gtx C) D {
		h := max(1, gtx.Dp(1))
		paint.FillShape(gtx.Ops, cBorder, clip.Rect{Max: image.Pt(w, h)}.Op())
		return D{Size: image.Pt(w, h)}
	}
	body := recordWidget(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.paletteField),
			layout.Rigid(func(gtx C) D {
				if !unfolded && !motionOff && a.slides[&p.view].w < 1 {
					return D{} // the bar alone until the halves meet
				}
				return rule(gtx)
			}),
			layout.Rigid(func(gtx C) D { return a.paletteList(gtx, w, listMax, unfolded) }),
			layout.Rigid(func(gtx C) D {
				if !unfolded && !motionOff {
					return D{}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(rule), layout.Rigid(a.paletteFooter))
			}),
		)
	})
	r, rad := image.Rectangle{Max: image.Pt(w, body.dims.Size.Y)}, gtx.Dp(14)
	panel := op.Record(gtx.Ops) // the whole panel, drawn into each half
	softShadow(gtx, r, rad)
	paint.FillShape(gtx.Ops, cSurface, clip.UniformRRect(r, rad).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cBorder, clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
	func() {
		defer clip.UniformRRect(r, rad).Push(gtx.Ops).Pop()
		body.call.Add(gtx.Ops)
	}()
	whole := panel.Stop()

	if in >= 1 {
		block(gtx, r, rad)
		whole.Add(gtx.Ops)
		return
	}
	// Two halves, coming in from each side.
	far := float32(w) * 0.32 * (1 - e)
	pad := gtx.Dp(24) // room for the shadow
	half := w / 2
	for side, dx := range []int{-int(far), int(far)} {
		func() {
			defer offset(gtx, dx, 0).Pop()
			box := image.Rect(-pad, -pad, half, r.Max.Y+pad)
			if side == 1 {
				box = image.Rect(half, -pad, w+pad, r.Max.Y+pad)
			}
			defer clip.Rect(box).Push(gtx.Ops).Pop()
			whole.Add(gtx.Ops)
		}()
	}
}

// paletteField is the search box.
func (a *App) paletteField(gtx C) D {
	p := &a.paletteUI
	return layout.Inset{Top: 14, Bottom: 14, Left: 18, Right: 16}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				sz := gtx.Dp(20)
				gSearch(gtx, sz, cMuted)
				return D{Size: image.Pt(sz, sz)}
			}),
			layout.Rigid(layout.Spacer{Width: 12}.Layout),
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				ed := material.Editor(a.th, &p.field, i18n.T("Search notebooks, pages, settings, actions…"))
				ed.Color, ed.HintColor, ed.TextSize = cText, cMuted, unit.Sp(17)
				return ed.Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 12}.Layout(gtx, func(gtx C) D { return a.paletteCap(gtx, "esc") })
			}),
		)
	})
}

// paletteList is the results, its height easing to what they need (from
// nothing, as the palette opens).
func (a *App) paletteList(gtx C, w, most int, unfolded bool) D {
	p := &a.paletteUI
	if most <= 0 {
		return D{}
	}
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = 0, most
	m := recordWidget(gtx, func(gtx C) D {
		if len(p.found) == 0 {
			return layout.Inset{Top: 24, Bottom: 24}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = w
				return layout.Center.Layout(gtx, func(gtx C) D {
					return a.text(gtx, "Nothing called “"+strings.TrimSpace(p.field.Text())+"”", cMuted, 14)
				})
			})
		}
		p.list.Axis = layout.Vertical
		return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx C) D {
			return a.scroll(&p.list).Layout(gtx, len(p.view), func(gtx C, i int) D {
				if l := p.view[i]; l.head != "" {
					return a.paletteHead(gtx, l.head)
				}
				return a.paletteRow(gtx, p.view[i].item, w)
			})
		})
	})
	target := m.dims.Size.Y
	if !unfolded && !motionOff {
		target = 0
	}
	_, h := a.slideTo(gtx, &p.view, 0, target)
	defer clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops).Pop()
	m.call.Add(gtx.Ops)
	return D{Size: image.Pt(w, h)}
}

func (a *App) paletteHead(gtx C, head string) D {
	return layout.Inset{Top: 10, Bottom: 4, Left: 20}.Layout(gtx, func(gtx C) D {
		l := material.Body2(a.th, head)
		l.Color, l.TextSize, l.Font.Weight = cMuted, unit.Sp(11.5), font.SemiBold
		return l.Layout(gtx)
	})
}

// paletteRow is one result: its icon, its name with what was typed in
// bold, where it is, and its key.
func (a *App) paletteRow(gtx C, i, w int) D {
	p := &a.paletteUI
	it := p.found[i]
	hover, _, on := a.motion(gtx, &p.rows[i], i == p.sel)
	return p.rows[i].Layout(gtx, func(gtx C) D {
		m := recordWidget(gtx, func(gtx C) D {
			return layout.Inset{Top: 9, Bottom: 9, Left: 20, Right: 20}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						sz := gtx.Dp(18)
						it.icon(gtx, sz, blend(cMuted, cText, on))
						return D{Size: image.Pt(sz, sz)}
					}),
					layout.Rigid(layout.Spacer{Width: 14}.Layout),
					layout.Flexed(1, func(gtx C) D {
						return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return a.paletteLabel(gtx, it.label) }),
							layout.Flexed(1, func(gtx C) D {
								if it.where == "" {
									return D{Size: image.Pt(gtx.Constraints.Min.X, 0)}
								}
								return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D {
									l := material.Body2(a.th, it.where)
									l.Color, l.TextSize, l.MaxLines = cMuted, unit.Sp(12), 1
									return l.Layout(gtx)
								})
							}),
						)
					}),
					layout.Rigid(func(gtx C) D {
						if it.key == "" {
							return D{}
						}
						return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D { return a.paletteCap(gtx, it.key) })
					}),
				)
			})
		})
		h := m.dims.Size.Y
		row := image.Rectangle{Min: image.Pt(gtx.Dp(8), 0), Max: image.Pt(w-gtx.Dp(8), h)}
		if t := max(on, hover*0.5); t > 0 {
			paint.FillShape(gtx.Ops, faded(withAlpha(cAccent, 0x22), t), clip.UniformRRect(row, gtx.Dp(8)).Op(gtx.Ops))
		}
		m.call.Add(gtx.Ops)
		return D{Size: image.Pt(w, h)}
	})
}

// paletteLabel is a result's name, the part matching the first word typed
// in bold.
func (a *App) paletteLabel(gtx C, label string) D {
	q := strings.Fields(strings.ToLower(a.paletteUI.field.Text()))
	part := func(s string, hit bool) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			if s == "" {
				return D{}
			}
			l := material.Body2(a.th, s)
			l.Color, l.TextSize, l.MaxLines = cText, unit.Sp(14.5), 1
			if hit {
				l.Font.Weight = font.Bold
			}
			return l.Layout(gtx)
		})
	}
	lower := strings.ToLower(label)
	if len(q) > 0 && len(lower) == len(label) {
		if at := strings.Index(lower, q[0]); at >= 0 {
			end := at + len(q[0])
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				part(label[:at], false), part(label[at:end], true), part(label[end:], false))
		}
	}
	return layout.Flex{}.Layout(gtx, part(label, false))
}

// paletteCap is a small key cap.
func (a *App) paletteCap(gtx C, s string) D {
	gtx.Constraints.Min = image.Point{}
	m := recordWidget(gtx, func(gtx C) D {
		return layout.Inset{Top: 2, Bottom: 2, Left: 7, Right: 7}.Layout(gtx, func(gtx C) D {
			if s == "↵" { // not in the font at this weight: the icon
				sz := gtx.Dp(13)
				defer offset(gtx, 0, gtx.Dp(2)).Pop()
				gReturn(gtx, sz, cMuted)
				return D{Size: image.Pt(sz, sz+gtx.Dp(4))}
			}
			l := material.Body2(a.th, s)
			l.Color, l.TextSize = cMuted, unit.Sp(11.5)
			return l.Layout(gtx)
		})
	})
	r := image.Rectangle{Max: image.Pt(max(m.dims.Size.X, m.dims.Size.Y), m.dims.Size.Y)}
	paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(r, gtx.Dp(5)).Op(gtx.Ops))
	defer offset(gtx, (r.Dx()-m.dims.Size.X)/2, 0).Pop()
	m.call.Add(gtx.Ops)
	return D{Size: r.Max}
}

// paletteFooter says how to use it.
func (a *App) paletteFooter(gtx C) D {
	hint := func(caps []string, what string) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			var ch []layout.FlexChild
			for _, c := range caps {
				ch = append(ch, layout.Rigid(func(gtx C) D {
					return layout.Inset{Right: 4}.Layout(gtx, func(gtx C) D { return a.paletteCap(gtx, c) })
				}))
			}
			ch = append(ch, layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 2, Right: 16}.Layout(gtx, func(gtx C) D { return a.text(gtx, what, cMuted, 12) })
			}))
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
		})
	}
	return layout.Inset{Top: 9, Bottom: 9, Left: 18, Right: 18}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			hint([]string{"↑", "↓"}, "move"),
			hint([]string{"↵"}, "open"),
			hint([]string{"esc"}, "close"),
		)
	})
}
