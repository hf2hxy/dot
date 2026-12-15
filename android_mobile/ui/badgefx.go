package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/stats"
)

// Colour for Analytics and badges: each kind of badge has its own
// two-colour gradient, so the page and the badges read at a glance.

var (
	hueViolet = color.NRGBA{0x8b, 0x5c, 0xff, 0xff}
	hueIndigo = color.NRGBA{0x5b, 0x6b, 0xff, 0xff}
	hueBlue   = color.NRGBA{0x2f, 0x9b, 0xff, 0xff}
	hueTeal   = color.NRGBA{0x14, 0xc8, 0xb4, 0xff}
	hueGreen  = color.NRGBA{0x3d, 0xd6, 0x6b, 0xff}
	hueYellow = color.NRGBA{0xff, 0xc4, 0x2e, 0xff}
	hueOrange = color.NRGBA{0xff, 0x86, 0x3d, 0xff}
	hueRed    = color.NRGBA{0xff, 0x4f, 0x6a, 0xff}
	huePink   = color.NRGBA{0xff, 0x5c, 0xc0, 0xff}
)

// kindHues: a badge kind's gradient, from top-left to bottom-right.
var kindHues = map[string][2]color.NRGBA{
	"time": {hueViolet, hueBlue}, "streak": {hueOrange, hueRed}, "day": {hueYellow, hueOrange},
	"night": {hueIndigo, hueViolet}, "morning": {hueYellow, hueOrange}, "ink": {hueTeal, hueBlue},
	"pen": {hueBlue, hueViolet}, "rainbow": {huePink, hueOrange}, "calligraphy": {hueViolet, huePink},
	"brush": {hueTeal, hueGreen}, "highlight": {hueYellow, hueGreen}, "shape": {hueBlue, hueTeal},
	"text": {hueViolet, hueBlue}, "erase": {huePink, hueRed}, "lasso": {hueTeal, hueViolet},
	"laser": {hueRed, huePink}, "page": {hueGreen, hueTeal}, "notebook": {hueOrange, hueYellow},
	"pdf": {hueRed, hueOrange}, "export": {hueBlue, hueTeal},
	"calendar": {hueBlue, hueViolet}, "fill": {hueTeal, hueBlue},
	"level": {hueViolet, huePink}, "recap": {huePink, hueOrange}, "update": {hueTeal, hueGreen},
}

func hues(kind string) (color.NRGBA, color.NRGBA) {
	if h, ok := kindHues[kind]; ok {
		return h[0], h[1]
	}
	return hueViolet, huePink
}

// gradient paints shape with a diagonal gradient across r.
func gradient(gtx C, r image.Rectangle, c1, c2 color.NRGBA, shape clip.Op) {
	defer shape.Push(gtx.Ops).Pop()
	paint.LinearGradientOp{
		Stop1: f32.Pt(float32(r.Min.X), float32(r.Min.Y)), Color1: c1,
		Stop2: f32.Pt(float32(r.Max.X), float32(r.Max.Y)), Color2: c2,
	}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// tint mixes c into the card colour by t (0–1): a faint wash of colour.
func tint(c color.NRGBA, t float32) color.NRGBA {
	l := func(a, b uint8) uint8 { return uint8(float32(a) + (float32(b)-float32(a))*t) }
	return color.NRGBA{l(cardBG.R, c.R), l(cardBG.G, c.G), l(cardBG.B, c.B), 0xff}
}

func withAlpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

// medal draws a badge's round icon of size sz: the kind's gradient with a
// soft glow when earned, plain grey when not.
func medal(gtx C, b stats.Badge, sz int, earned bool) D {
	r := image.Rectangle{Max: image.Pt(sz, sz)}
	if earned {
		c1, c2 := hues(b.Kind)
		glow := r.Inset(-sz / 8)
		paint.FillShape(gtx.Ops, withAlpha(c2, 0x30), clip.Ellipse(glow).Op(gtx.Ops))
		gradient(gtx, r, c1, c2, clip.Ellipse(r).Op(gtx.Ops))
	} else {
		c1, _ := hues(b.Kind)
		paint.FillShape(gtx.Ops, withAlpha(c1, 0x24), clip.Ellipse(r).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, withAlpha(c1, 0x50), clip.Stroke{Path: clip.Ellipse(r.Inset(1)).Path(gtx.Ops), Width: 1}.Op())
	}
	if g := badgeGlyphs[b.Kind]; g != nil {
		isz := sz / 2
		t := op.Offset(image.Pt((sz-isz)/2, (sz-isz)/2)).Push(gtx.Ops)
		c1, _ := hues(b.Kind)
		col := withAlpha(c1, 0xc8)
		if earned {
			col = cWhite
		}
		g(gtx, isz, col)
		t.Pop()
	}
	return D{Size: r.Max}
}

// gradientButton is a bright call-to-action button (Analytics on Home).
func (a *App) gradientButton(gtx C, c *widget.Clickable, g glyph, label string, c1, c2 color.NRGBA) D {
	return c.Layout(gtx, func(gtx C) D {
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 14}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					sz := gtx.Dp(16)
					g(gtx, sz, cWhite)
					return D{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D {
						l := material.Body2(a.th, label)
						l.Color, l.TextSize, l.Font.Weight = cWhite, unit.Sp(13.5), font.SemiBold
						return l.Layout(gtx)
					})
				}),
			)
		})
		call := m.Stop()
		r := image.Rectangle{Max: dims.Size}
		rad := gtx.Dp(8)
		hover, press, _ := a.motion(gtx, c, false)
		defer pressed(gtx, dims.Size, press).Pop()
		c1, c2 := blend(c1, lighten(c1), hover), blend(c2, lighten(c2), hover)
		glow := r.Inset(-gtx.Dp(3))
		paint.FillShape(gtx.Ops, withAlpha(c2, 0x38), clip.UniformRRect(glow, rad+gtx.Dp(3)).Op(gtx.Ops))
		gradient(gtx, r, c1, c2, clip.UniformRRect(r, rad).Op(gtx.Ops))
		call.Add(gtx.Ops)
		return dims
	})
}

func lighten(c color.NRGBA) color.NRGBA {
	l := func(v uint8) uint8 { return uint8(min(255, int(v)+28)) }
	return color.NRGBA{l(c.R), l(c.G), l(c.B), c.A}
}

func ease(t float64) float64 { // ease-out cubic, 0..1
	t = max(0, min(1, t))
	return 1 - math.Pow(1-t, 3)
}

// ---- a badge, large (clicked on the Analytics page) ----

// blurred draws page (a recording of the whole Analytics page) softly
// blurred: copies shifted around two rings, averaged. Each copy is drawn
// over the ones before at 1/(n+1) opacity, which gives an even average.
func blurred(gtx C, page op.CallOp) {
	page.Add(gtx.Ops)
	n := 1
	for _, ring := range []struct {
		r     float64
		count int
	}{{3, 6}, {7, 10}} {
		rad := float64(gtx.Dp(unit.Dp(ring.r)))
		for k := range ring.count {
			ang := 2 * math.Pi * float64(k) / float64(ring.count)
			off := image.Pt(int(math.Round(rad*math.Cos(ang))), int(math.Round(rad*math.Sin(ang))))
			n++
			o := paint.PushOpacity(gtx.Ops, 1/float32(n))
			t := op.Offset(off).Push(gtx.Ops)
			page.Add(gtx.Ops)
			t.Pop()
			o.Pop()
		}
	}
}

// badgeModal shows badge b large in the middle, over the blurred page.
func (a *App) badgeModal(gtx C, b stats.Badge) {
	s := &a.statsUI
	when, earned := s.data.Badges[b.ID]
	v := b.Value(s.data, s.sum)
	k := ease(float64(gtx.Now.Sub(s.openAt)) / float64(220*time.Millisecond))
	if k < 1 {
		gtx.Execute(op.InvalidateCmd{})
	}
	c1, c2 := hues(b.Kind)

	// The dimmer closes it on a click anywhere outside the card.
	s.closeAll.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, color.NRGBA{0x08, 0x08, 0x0c, uint8(0x90 * k)}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return D{Size: gtx.Constraints.Max}
	})

	m := op.Record(gtx.Ops)
	gc := gtx
	gc.Constraints = layout.Exact(image.Pt(gtx.Dp(440), gtx.Constraints.Max.Y))
	gc.Constraints.Min.Y = 0
	inner := op.Record(gc.Ops)
	cd := layout.UniformInset(28).Layout(gc, func(gtx C) D {
		center := func(w layout.Widget) layout.FlexChild {
			return layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Center.Layout(gtx, w)
			})
		}
		centered := func(s string, col color.NRGBA, size float32, weight font.Weight) layout.Widget {
			return func(gtx C) D {
				l := material.Body1(a.th, s)
				l.Color, l.TextSize, l.Font.Weight, l.Alignment = col, unit.Sp(size), weight, text.Middle
				return l.Layout(gtx)
			}
		}
		status := func(gtx C) D {
			if earned {
				if t, err := time.Parse("2006-01-02", when); err == nil {
					when = t.Format("2 January 2006")
				}
				pm := op.Record(gtx.Ops)
				pd := layout.Inset{Top: 7, Bottom: 7, Left: 16, Right: 16}.Layout(gtx, centered("Earned on "+when, cWhite, 13.5, font.SemiBold))
				pc := pm.Stop()
				r := image.Rectangle{Max: pd.Size}
				gradient(gtx, r, c1, c2, clip.UniformRRect(r, pd.Size.Y/2).Op(gtx.Ops))
				pc.Add(gtx.Ops)
				return pd
			}
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					w, h := gtx.Constraints.Max.X, gtx.Dp(10)
					r := image.Rectangle{Max: image.Pt(w, h)}
					paint.FillShape(gtx.Ops, cardLine, clip.UniformRRect(r, h/2).Op(gtx.Ops))
					if v > 0 {
						r.Max.X = max(h, int(float64(w)*float64(min(v, b.Goal))/float64(b.Goal)*k))
						gradient(gtx, r, c1, c2, clip.UniformRRect(r, h/2).Op(gtx.Ops))
					}
					return D{Size: image.Pt(w, h)}
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 10}.Layout(gtx, centered(stats.Progress(b, v), cText, 14, font.SemiBold))
				}),
				layout.Rigid(func(gtx C) D {
					left := b.Goal - min(v, b.Goal)
					msg := "Locked · " + stats.Commas(left) + " more to go"
					if b.Unit != "" {
						msg = "Locked · " + stats.Commas(left) + " " + b.Unit + " to go"
					}
					return layout.Inset{Top: 4}.Layout(gtx, centered(msg, cMuted, 12.5, font.Normal))
				}),
			)
		}
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			center(func(gtx C) D {
				return layout.Inset{Bottom: 8}.Layout(gtx, centered(strings.ToUpper(kindLabel(b.Kind)), onCard(c1), 11.5, font.Bold))
			}),
			center(func(gtx C) D {
				return layout.UniformInset(18).Layout(gtx, func(gtx C) D { return medal(gtx, b, gtx.Dp(132), earned) })
			}),
			center(func(gtx C) D {
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx C) D {
					l := material.H4(a.th, b.Name)
					l.Font.Weight, l.Color, l.Alignment = font.Bold, cText, text.Middle
					return l.Layout(gtx)
				})
			}),
			center(func(gtx C) D {
				return layout.Inset{Top: 6, Bottom: 22}.Layout(gtx, centered(b.Desc, cMuted, 15, font.Normal))
			}),
			center(status),
			center(func(gtx C) D {
				return layout.Inset{Top: 24}.Layout(gtx, func(gtx C) D { return a.flatButton(gtx, &s.closeBtn, gClose, "Close", false) })
			}),
		)
	})
	body := inner.Stop()
	r := image.Rectangle{Max: cd.Size}
	rad := gtx.Dp(20)
	// The card: dark, with a wash of the badge's colour at the top.
	paint.FillShape(gtx.Ops, cardBG, clip.UniformRRect(r, rad).Op(gtx.Ops))
	top := image.Rect(0, 0, cd.Size.X, cd.Size.Y/2)
	func() {
		defer clip.UniformRRect(r, rad).Push(gtx.Ops).Pop()
		paint.LinearGradientOp{Stop1: f32.Pt(0, 0), Color1: withAlpha(c1, 0x40), Stop2: f32.Pt(0, float32(top.Max.Y)), Color2: withAlpha(c2, 0)}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
	}()
	paint.FillShape(gtx.Ops, withAlpha(c1, 0x60), clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: 1}.Op())
	body.Add(gtx.Ops)
	card := m.Stop()

	// Pop in: from 92% size, fading up.
	x, y := (gtx.Constraints.Max.X-cd.Size.X)/2, max(gtx.Dp(20), (gtx.Constraints.Max.Y-cd.Size.Y)/2)
	sc := float32(0.92 + 0.08*k)
	mid := f32.Pt(float32(cd.Size.X)/2, float32(cd.Size.Y)/2)
	t := op.Affine(f32.AffineId().Scale(mid, f32.Pt(sc, sc)).Offset(f32.Pt(float32(x), float32(y)))).Push(gtx.Ops)
	o := paint.PushOpacity(gtx.Ops, float32(k))
	// The card swallows clicks so they don't reach the dimmer.
	s.cardBlock.Layout(gtx, func(gtx C) D { return D{Size: cd.Size} })
	card.Add(gtx.Ops)
	o.Pop()
	t.Pop()
}

func kindLabel(k string) string {
	switch k {
	case "time":
		return "Time"
	case "streak":
		return "Streak"
	case "day":
		return "Big day"
	case "night", "morning":
		return "Habit"
	case "ink":
		return "Ink"
	case "pen", "rainbow", "calligraphy", "brush":
		return "Pens"
	case "page", "notebook":
		return "Pages"
	case "pdf":
		return "PDF"
	case "export":
		return "Sharing"
	case "calendar":
		return "Habit"
	}
	return "Tools"
}

// ---- badges earned while writing ----

// queueBadges takes newly earned badges for their cards (see notices).
func (a *App) queueBadges(now time.Time) {
	var news []stats.Badge
	for _, l := range stats.TakeLevelUps() {
		news = append(news, stats.Badge{ID: "level", Kind: "level",
			Name: fmt.Sprintf("Level %d · %s", l, stats.LevelName(l)), Desc: "Keep writing to fill the next ring"})
	}
	for _, b := range append(news, stats.TakeEarned()...) {
		if a.cfg.NoBadgePops { // turned off in Settings
			continue
		}
		if len(a.pops) == 0 {
			a.popAt = now
		}
		a.pops = append(a.pops, b)
	}
}
