package ui

import (
	"context"
	"errors"
	"image"
	"image/color"
	"sync"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/i18n"
	"dot/internal/settings"
	"dot/internal/update"
)

// What's new: the first time a new version of dot! opens on Home, a card
// shows what changed in it, read from its release notes on GitHub. OK
// closes it for good for that version. A first install doesn't see it (the
// tours are shown instead), and it waits for the other intro cards.

// whatsNew holds this version's notes, fetched once for every window.
var whatsNew struct {
	sync.Mutex
	fetching bool
	got      bool // notes is filled in
	notes    update.Notes
}

// whatsNewUI is the card's own state.
type whatsNewUI struct {
	ok, dim widget.Clickable
	list    widget.List
}

func (a *App) showWhatsNew() bool {
	if !update.Released() || a.cfg.NotesSeen == update.Version || !a.cfg.HomeTourDone || a.tourUI.on || a.isPane ||
		a.paletteUI.on || a.homeUI.confirmDelete != nil || a.homeUI.tagEdit.path != "" ||
		a.showAccountIntro() || a.showSearchIntro() {
		return false
	}
	whatsNew.Lock()
	got, fetching := whatsNew.got, whatsNew.fetching
	if !got && !fetching {
		whatsNew.fetching = true
	}
	whatsNew.Unlock()
	if !got && !fetching {
		a.fetchWhatsNew()
	}
	return got
}

// fetchWhatsNew reads this version's notes. Offline, it tries again the next
// time dot! starts; a version GitHub has no release for (a build of your
// own) is marked as seen.
func (a *App) fetchWhatsNew() {
	a.async(func() func() {
		n, err := update.NotesFor(context.Background(), update.Version)
		whatsNew.Lock()
		whatsNew.fetching = false
		if err == nil && len(n.Sections) > 0 {
			whatsNew.got, whatsNew.notes = true, n
		}
		whatsNew.Unlock()
		return func() {
			if errors.Is(err, update.ErrNoRelease) || err == nil && len(n.Sections) == 0 {
				a.doneWhatsNew()
			}
		}
	})
}

// doneWhatsNew closes the card for this version, saved at once.
func (a *App) doneWhatsNew() {
	a.cfg.NotesSeen = update.Version
	settings.Save(a.collectSettings())
}

func (a *App) whatsNewClicks(gtx C) {
	w := &a.homeUI.whatsNew
	if !a.showWhatsNew() {
		return
	}
	w.dim.Clicked(gtx) // the dimmer only keeps clicks off Home
	if w.ok.Clicked(gtx) {
		a.doneWhatsNew()
	}
}

func (a *App) whatsNewCard(gtx C) {
	w := &a.homeUI.whatsNew
	whatsNew.Lock()
	n := whatsNew.notes
	whatsNew.Unlock()
	w.dim.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0xa0}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return D{Size: gtx.Constraints.Max}
	})

	// The notes: the intro, then each section's heading and points.
	var rows []layout.Widget
	if n.Intro != "" {
		rows = append(rows, func(gtx C) D {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx C) D { return a.text(gtx, n.Intro, cText, 14) })
		})
	}
	for _, s := range n.Sections {
		rows = append(rows, func(gtx C) D {
			return layout.Inset{Top: 12, Bottom: 4}.Layout(gtx, func(gtx C) D {
				l := material.Body1(a.th, s.Title)
				l.Font.Weight, l.Color, l.TextSize = font.Bold, onCard(huePink), unit.Sp(13)
				return l.Layout(gtx)
			})
		})
		for _, p := range s.Points {
			rows = append(rows, func(gtx C) D {
				return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx C) D {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							sz := gtx.Dp(6)
							defer offset(gtx, 0, gtx.Dp(7)).Pop()
							paint.FillShape(gtx.Ops, onCard(hueViolet), clip.Ellipse{Max: image.Pt(sz, sz)}.Op(gtx.Ops))
							return D{Size: image.Pt(gtx.Dp(16), sz)}
						}),
						layout.Flexed(1, func(gtx C) D { return a.text(gtx, p, cText, 13.5) }),
					)
				})
			})
		}
	}

	at(gtx, layout.Center, layout.Inset{}, func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Dp(520), gtx.Constraints.Max.X-gtx.Dp(40))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		maxH := gtx.Constraints.Max.Y - gtx.Dp(80)
		return card(gtx, func(gtx C) D {
			return layout.UniformInset(14).Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return a.text(gtx, "UPDATED", onCard(huePink), 12) }),
							layout.Rigid(func(gtx C) D {
								l := material.H5(a.th, i18n.T("What's new in xynote ")+update.Version)
								l.Font.Weight, l.Color = font.Bold, cText
								return l.Layout(gtx)
							}),
						)
					}),
					layout.Rigid(func(gtx C) D {
						// The notes scroll if they're longer than the window has room for.
						gtx.Constraints.Max.Y = max(gtx.Dp(120), maxH-gtx.Dp(150))
						gtx.Constraints.Min.Y = 0
						w.list.Axis = layout.Vertical
						return layout.Inset{Top: 10, Bottom: 18}.Layout(gtx, func(gtx C) D {
							return material.List(a.th, &w.list).Layout(gtx, len(rows), func(gtx C, i int) D { return rows[i](gtx) })
						})
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
							layout.Rigid(func(gtx C) D { return a.gradientButton(gtx, &w.ok, gDone, "OK", hueViolet, huePink) }),
						)
					}),
				)
			})
		})
	})
}
