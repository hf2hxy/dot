package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/i18n"
	"dot/internal/settings"
)

// The search intro: a card on Home, shown once (the first time a version
// with the search palette opens, after the tours and the account card),
// saying that ⌘P (Ctrl+P elsewhere) finds anything in the app.

func (a *App) showSearchIntro() bool {
	return !a.cfg.SearchIntroDone && a.cfg.HomeTourDone && keyLabel(actPalette) != "" && !a.showAccountIntro() &&
		!a.tourUI.on && !a.isPane && !a.paletteUI.on && a.homeUI.confirmDelete == nil && a.homeUI.tagEdit.path == ""
}

// doneSearchIntro closes the card for good (saved at once, so it isn't
// shown again even if dot! quits unexpectedly).
func (a *App) doneSearchIntro() {
	a.cfg.SearchIntroDone = true
	settings.Save(a.collectSettings())
}

func (a *App) searchIntroClicks(gtx C) {
	h := &a.homeUI
	if !a.showSearchIntro() {
		return
	}
	h.searchDim.Clicked(gtx) // the dimmer only keeps clicks off Home
	if h.searchOK.Clicked(gtx) {
		a.doneSearchIntro()
	}
	if h.searchTry.Clicked(gtx) {
		a.doneSearchIntro()
		a.openPalette()
	}
}

func (a *App) searchIntro(gtx C) {
	h := &a.homeUI
	h.searchDim.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0xa0}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return D{Size: gtx.Constraints.Max}
	})
	keyCap := func(gtx C) D {
		m := recordWidget(gtx, func(gtx C) D {
			return layout.Inset{Top: 8, Bottom: 8, Left: 14, Right: 14}.Layout(gtx, func(gtx C) D {
				l := material.Body1(a.th, keyLabel(actPalette))
				l.Font.Weight, l.Color, l.TextSize = font.Bold, cWhite, unit.Sp(22)
				return l.Layout(gtx)
			})
		})
		r := image.Rectangle{Max: image.Pt(max(m.dims.Size.X, gtx.Dp(52)), m.dims.Size.Y)}
		gradient(gtx, r, hueViolet, huePink, clip.UniformRRect(r, gtx.Dp(10)).Op(gtx.Ops))
		defer offset(gtx, (r.Dx()-m.dims.Size.X)/2, 0).Pop()
		m.call.Add(gtx.Ops)
		return D{Size: r.Max}
	}
	at(gtx, layout.Center, layout.Inset{}, func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Dp(480), gtx.Constraints.Max.X-gtx.Dp(40))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return card(gtx, func(gtx C) D {
			return layout.UniformInset(14).Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(keyCap),
							layout.Rigid(func(gtx C) D {
								return layout.Inset{Left: 16}.Layout(gtx, func(gtx C) D {
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx C) D { return a.text(gtx, "NEW", onCard(huePink), 12) }),
										layout.Rigid(func(gtx C) D {
											l := material.H5(a.th, i18n.T("Search everything"))
											l.Font.Weight, l.Color = font.Bold, cText
											return l.Layout(gtx)
										}),
									)
								})
							}),
						)
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Top: 14, Bottom: 8}.Layout(gtx, func(gtx C) D {
							return a.text(gtx, "Press "+keyLabel(actPalette)+" anywhere, on Home or in a notebook, to find a notebook, a page like Analytics or Leaderboard, any setting, or anything a shortcut does.", cText, 14)
						})
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Bottom: 20}.Layout(gtx, func(gtx C) D {
							return a.text(gtx, "Try “dark mode”, “autosave” or a notebook's name.", cMuted, 13)
						})
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
							layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &h.searchOK, gClose, "Got it", false) }),
							layout.Rigid(func(gtx C) D {
								return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D {
									return a.gradientButton(gtx, &h.searchTry, gSearch, "Try it", hueViolet, huePink)
								})
							}),
						)
					}),
				)
			})
		})
	})
}
