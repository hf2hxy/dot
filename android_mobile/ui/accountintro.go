package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/account"
	"dot/internal/settings"
)

// The account intro: a card on Home, shown once (the first time this
// version opens, after the first-run tour), saying how signing in with
// Google and your progress go together, so people pick their account
// with care.

func (a *App) showAccountIntro() bool {
	return !a.cfg.AccountIntroDone && account.Available() && !a.tourUI.on && !a.isPane && a.homeUI.confirmDelete == nil && a.homeUI.tagEdit.path == ""
}

// doneAccountIntro closes the card for good (saved at once, so it isn't
// shown again even if dot! quits unexpectedly).
func (a *App) doneAccountIntro() {
	a.cfg.AccountIntroDone = true
	settings.Save(a.collectSettings())
}

func (a *App) accountIntroClicks(gtx C) {
	h := &a.homeUI
	if !a.showAccountIntro() {
		return
	}
	h.introDim.Clicked(gtx) // the dimmer only keeps clicks off Home
	if h.introOK.Clicked(gtx) {
		a.doneAccountIntro()
	}
	if h.introSignIn.Clicked(gtx) {
		a.doneAccountIntro()
		a.startSignIn()
	}
}

// accountIntroList scrolls the card's text when it's taller than the screen.
var accountIntroList widget.List

func (a *App) accountIntro(gtx C) {
	h := &a.homeUI
	s, in := account.Current()
	h.introDim.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0xa0}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return D{Size: gtx.Constraints.Max}
	})
	point := func(n string, col color.NRGBA, head, body string) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx C) D {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						sz := gtx.Dp(26)
						r := image.Rectangle{Max: image.Pt(sz, sz)}
						paint.FillShape(gtx.Ops, col, clip.Ellipse(r).Op(gtx.Ops))
						a.centredText(gtx, n, cWhite, 12.5, font.Bold, 0, sz, gtx.Dp(4))
						return D{Size: r.Max}
					}),
					layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gtx.Dp(14), 0)} }),
					layout.Flexed(1, func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								l := material.Body1(a.th, head)
								l.Font.Weight, l.Color, l.TextSize = font.SemiBold, cText, unit.Sp(14.5)
								return l.Layout(gtx)
							}),
							layout.Rigid(func(gtx C) D { return a.text(gtx, body, cMuted, 13) }),
						)
					}),
				)
			})
		})
	}
	first := "The first Google account you sign in with gets all the progress you've made so far: writing time, XP, level, badges, streaks and recaps."
	if in {
		first = "You're signed in as " + displayName(s.User) + ", so the progress you made before signing in is with that account."
	}
	// On a phone the points are longer than the screen: they scroll inside
	// the card, and the buttons stay at its foot, always in reach.
	text := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			l := material.H5(a.th, "Your progress and your Google account")
			l.Font.Weight, l.Color = font.Bold, cText
			return l.Layout(gtx)
		}),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 6, Bottom: 20}.Layout(gtx, func(gtx C) D {
				return a.text(gtx, "You can now sign in with Google (optional) to join the Leaderboard and keep your progress safe on any computer. Before you do, here's how it works:", cMuted, 13.5)
			})
		}),
		point("1", hueViolet, "Your first account gets your progress", first),
		point("2", huePink, "Another account starts fresh", "Sign in with a different Google account and its dashboard starts from zero. Your first account's progress isn't lost."),
		point("3", podiumGreen, "Switching back brings it all back", "Sign in with your first account again, here or on any computer, and everything is there."),
		point("4", podiumBlue, "Signed out, you start fresh", "Without an account dot! works fully offline, with a new dashboard."),
		point("5", podiumGold, "Your notebooks stay on this computer", "Only your Analytics numbers are synced. Notebooks are never uploaded, whoever is signed in."),
		layout.Rigid(func(gtx C) D {
			if in {
				return D{}
			}
			return layout.Inset{Top: 4, Bottom: 6}.Layout(gtx, func(gtx C) D {
				return a.text(gtx, "Tip: sign in first with the Google account you want to keep your progress in.", onCard(huePink), 13.5)
			})
		}),
	}
	ok := func(gtx C) D { return a.flatButton(gtx, &h.introOK, gClose, "Got it", false) }
	signIn := func(gtx C) D {
		return a.gradientButton(gtx, &h.introSignIn, gAccount, "Sign in with Google", hueViolet, huePink)
	}
	// The buttons sit at the right, as a dialog's do.
	right := func(w layout.Widget) layout.Widget {
		return func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.E.Layout(gtx, w)
		}
	}
	buttons := func(gtx C) D {
		if in {
			return right(ok)(gtx)
		}
		if fitsInRow(gtx, gtx.Dp(10), ok, signIn) {
			return right(func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(ok), layout.Rigid(layout.Spacer{Width: 10}.Layout), layout.Rigid(signIn))
			})(gtx)
		}
		// Too narrow for both side by side: one above the other.
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(right(signIn)), layout.Rigid(layout.Spacer{Height: 8}.Layout), layout.Rigid(right(ok)))
	}
	at(gtx, layout.Center, layout.Inset{}, func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Dp(560), gtx.Constraints.Max.X-gtx.Dp(40))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Max.Y -= gtx.Dp(48) // a margin above and below
		gtx.Constraints.Min.Y = 0
		return card(gtx, func(gtx C) D {
			return layout.UniformInset(14).Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D {
						accountIntroList.Axis = layout.Vertical
						return material.List(a.th, &accountIntroList).Layout(gtx, 1, func(gtx C, _ int) D {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, text...)
						})
					}),
					layout.Rigid(func(gtx C) D { return layout.Inset{Top: 14}.Layout(gtx, buttons) }),
				)
			})
		})
	})
}
