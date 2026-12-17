package ui

import (
	"fmt"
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
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/account"
	"dot/internal/stats"
)

// Small parts of Home: today's numbers, the profile picture and its menu,
// section titles with a coloured mark.

// onCard is a badge colour as text on a card: lighter on the dark theme,
// darker on the light one, so it reads on both.
func onCard(c color.NRGBA) color.NRGBA {
	if !lightTheme {
		return lighten(c)
	}
	d := func(v uint8) uint8 { return uint8(int(v) * 62 / 100) }
	return color.NRGBA{d(c.R), d(c.G), d(c.B), c.A}
}

// homeChips are today's minutes, the streak and the badges (and what's
// new) as small chips that open Analytics.
func (a *App) homeChips() []layout.Widget {
	h := &a.homeUI
	chip := func(c *widget.Clickable, g glyph, hue color.NRGBA, label string) layout.Widget {
		return func(gtx C) D {
			return c.Layout(gtx, func(gtx C) D {
				m := recordWidget(gtx, func(gtx C) D {
					return layout.Inset{Top: 4, Bottom: 4, Left: 5, Right: 11}.Layout(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								sz := gtx.Dp(22)
								r := image.Rectangle{Max: image.Pt(sz, sz)}
								paint.FillShape(gtx.Ops, withAlpha(hue, 0x30), clip.Ellipse(r).Op(gtx.Ops))
								isz := gtx.Dp(14)
								t := offset(gtx, (sz-isz)/2, (sz-isz)/2)
								g(gtx, isz, hue)
								t.Pop()
								return D{Size: r.Max}
							}),
							layout.Rigid(func(gtx C) D {
								return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D { return a.text(gtx, label, cText, 12.5) })
							}),
						)
					})
				})
				r := image.Rectangle{Max: m.dims.Size}
				bg, line := cardBG, cardLine
				if c.Hovered() {
					bg, line = cardHover, withAlpha(hue, 0x90)
				}
				paint.FillShape(gtx.Ops, bg, clip.UniformRRect(r, r.Dy()/2).Op(gtx.Ops))
				paint.FillShape(gtx.Ops, line, clip.Stroke{Path: clip.UniformRRect(r, r.Dy()/2).Path(gtx.Ops), Width: 1}.Op())
				m.call.Add(gtx.Ops)
				return m.dims
			})
		}
	}
	s := h.sum
	streak := fmt.Sprintf("%d-day streak", s.Streak)
	if s.Streak == 0 {
		streak = "Start a streak"
	}
	chips := []layout.Widget{
		chip(&h.chipToday, iconGlyph(icons.DeviceAccessTime), hueViolet, fmtDur(s.Today)+" today"),
		chip(&h.chipStreak, iconGlyph(icons.ImageFlashOn), hueOrange, streak),
		chip(&h.chipBadges, iconGlyph(icons.ActionStars), huePink, fmt.Sprintf("%d %s", h.badges, plural2(h.badges, "badge", "badges"))),
	}
	if h.news.Any() {
		chips = append(chips, a.newsChip)
	}
	return chips
}

// sectionTitle is a small heading with a coloured mark before it.
func (a *App) sectionTitle(gtx C, s string, c1, c2 color.NRGBA) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			r := image.Rectangle{Max: image.Pt(gtx.Dp(4), gtx.Dp(16))}
			gradient(gtx, r, c1, c2, clip.UniformRRect(r, gtx.Dp(2)).Op(gtx.Ops))
			return D{Size: r.Max}
		}),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 9}.Layout(gtx, func(gtx C) D {
				l := material.Body2(a.th, s)
				l.Font.Weight, l.Color, l.TextSize = font.SemiBold, cText, unit.Sp(14)
				return l.Layout(gtx)
			})
		}),
	)
}

// homeAvatar is the profile picture with its level ring; clicking it
// opens a small menu.
func (a *App) homeAvatar(gtx C, lv levelState, sz int) D {
	h := &a.homeUI
	d := h.avatarBtn.Layout(gtx, func(gtx C) D { return a.avatarRing(gtx, sz, lv, h.avatarBtn.Hovered()) })
	if h.avatarBtn.Hovered() && !h.avatarMenu {
		a.tipRight(gtx, "Your picture · level ring", image.Pt(0, -gtx.Dp(32)))
	}
	if !h.avatarMenu {
		return d
	}
	_, _, has := avatarImage()
	macro := op.Record(gtx.Ops)
	big := image.Rect(-gtx.Dp(4000), -gtx.Dp(4000), gtx.Dp(4000), gtx.Dp(4000))
	area := clip.Rect(big).Push(gtx.Ops)
	h.avatarAway.Layout(gtx, func(gtx C) D { return D{Size: big.Max} })
	area.Pop()
	lg := gtx
	lg.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(280), gtx.Dp(420))}
	list := recordWidget(lg, func(gtx C) D {
		return layout.UniformInset(4).Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Dp(200)
			item := func(c *widget.Clickable, g glyph, label string) layout.FlexChild {
				return layout.Rigid(func(gtx C) D { return a.menuRow(gtx, c, g, label, "") })
			}
			ch := []layout.FlexChild{item(&h.avChange, iconGlyph(icons.ImageCameraAlt), "Change picture…")}
			switch _, in := account.Current(); {
			case in && customPicture():
				ch = append(ch, item(&h.avRemove, iconGlyph(icons.ActionAccountCircle), "Use profile picture"))
			case has && !in:
				ch = append(ch, item(&h.avRemove, gDelete, "Remove picture"))
			}
			if who := a.accountItems(); len(who) > 0 {
				ch = append(ch, layout.Rigid(func(gtx C) D { // a line between picture and account
					return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx C) D {
						sz := image.Pt(gtx.Constraints.Min.X, max(1, gtx.Dp(1)))
						paint.FillShape(gtx.Ops, cBorder, clip.Rect{Max: sz}.Op())
						return D{Size: sz}
					})
				}))
				ch = append(ch, who...)
			}
			ch = append(ch, a.profileItems()...)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
		})
	})
	t := offset(gtx, 0, -list.dims.Size.Y-gtx.Dp(8)) // upwards: it's at the bottom of the window
	r := image.Rectangle{Max: list.dims.Size}
	paint.FillShape(gtx.Ops, cShadow, clip.UniformRRect(r.Add(image.Pt(0, gtx.Dp(3))), gtx.Dp(10)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cSurface, clip.UniformRRect(r, gtx.Dp(10)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cBorder, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(10)).Path(gtx.Ops), Width: 1}.Op())
	list.call.Add(gtx.Ops)
	t.Pop()
	op.Defer(gtx.Ops, macro.Stop())
	return d
}

// newsText says what's waiting: "2 new badges · a new level · 1 new recap".
func newsText(n stats.News) string {
	var parts []string
	if n.Badges > 0 {
		parts = append(parts, fmt.Sprintf("%d new %s", n.Badges, plural2(n.Badges, "badge", "badges")))
	}
	if n.Levels == 1 {
		parts = append(parts, "a new level")
	} else if n.Levels > 1 {
		parts = append(parts, fmt.Sprintf("%d new levels", n.Levels))
	}
	if n.Recaps > 0 {
		parts = append(parts, fmt.Sprintf("%d new %s", n.Recaps, plural2(n.Recaps, "recap", "recaps")))
	}
	return strings.Join(parts, " · ")
}

// newsChip is a bright chip in the greeting: what's new in Analytics.
func (a *App) newsChip(gtx C) D {
	h := &a.homeUI
	return h.chipNews.Layout(gtx, func(gtx C) D {
		m := recordWidget(gtx, func(gtx C) D {
			return layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 14}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						sz := gtx.Dp(8)
						paint.FillShape(gtx.Ops, cWhite, clip.Ellipse(image.Rectangle{Max: image.Pt(sz, sz)}).Op(gtx.Ops))
						return D{Size: image.Pt(sz, sz)}
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D {
							l := material.Body2(a.th, newsText(h.news)+" · see them")
							l.Color, l.TextSize, l.Font.Weight = cWhite, unit.Sp(13), font.SemiBold
							return l.Layout(gtx)
						})
					}),
				)
			})
		})
		r := image.Rectangle{Max: m.dims.Size}
		c1, c2 := hueViolet, huePink
		if h.chipNews.Hovered() {
			c1, c2 = lighten(c1), lighten(c2)
		}
		paint.FillShape(gtx.Ops, withAlpha(c2, 0x38), clip.UniformRRect(r.Inset(-gtx.Dp(3)), r.Dy()/2+gtx.Dp(3)).Op(gtx.Ops))
		gradient(gtx, r, c1, c2, clip.UniformRRect(r, r.Dy()/2).Op(gtx.Ops))
		m.call.Add(gtx.Ops)
		return m.dims
	})
}

// refreshHomeStats reads the numbers Home shows (the greeting, what's new
// in Analytics) every few seconds, before anything on Home is drawn.
func (a *App) refreshHomeStats(now time.Time) {
	h := &a.homeUI
	if now.Sub(h.sumAt) > 5*time.Second {
		d := stats.Snapshot()
		h.sum, h.badges, h.sumAt = stats.Summarise(d, now), len(d.Badges), now
		h.news = stats.Unseen(d, now)
	}
}
