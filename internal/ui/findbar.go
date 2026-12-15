package ui

import (
	"fmt"
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/i18n"
)

// findState is the find bar: search the text of the PDF pages (⌘F).
type findState struct {
	on                bool
	field             widget.Editor
	prev, next, close widget.Clickable
}

// openFind shows the find bar, or focuses it again with its text
// selected so typing replaces it.
func (a *App) openFind(gtx C) {
	s := &a.findUI
	s.field.SingleLine, s.field.Submit = true, true
	if !s.on {
		s.on = true
		a.cv.FindOpen()
		a.cv.Find(s.field.Text()) // the last search, if any
	}
	a.showSetup, a.stickerUI.on, a.showMenu, a.showHelp = false, false, false, false
	s.field.SetCaret(s.field.Len(), 0)
	gtx.Execute(key.FocusCmd{Tag: &s.field})
}

// closeFind hides the bar and lets go of the highlights and page text.
func (a *App) closeFind(gtx C) {
	if a.findUI.on && gtx.Source.Focused(&a.findUI.field) {
		gtx.Execute(key.FocusCmd{})
	}
	a.dropFind()
}

// dropFind ends the search without a frame at hand (another notebook
// opened, or Home).
func (a *App) dropFind() {
	if a.findUI.on {
		a.findUI.on = false
		a.cv.FindClose()
	}
}

func (a *App) findClicks(gtx C) {
	s := &a.findUI
	for {
		ev, ok := s.field.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			a.cv.Find(s.field.Text())
		case widget.SubmitEvent:
			a.cv.FindNext(1)
		}
	}
	if s.next.Clicked(gtx) {
		a.cv.FindNext(1)
	}
	if s.prev.Clicked(gtx) {
		a.cv.FindNext(-1)
	}
	if s.close.Clicked(gtx) {
		a.closeFind(gtx)
	}
}

// findStatus is the count shown in the bar.
func (a *App) findStatus() (string, bool) {
	cur, total, more, searching, noText := a.cv.FindStatus()
	switch {
	case a.findUI.field.Len() == 0:
		return "", false
	case total == 0 && searching:
		return "Searching…", false
	case total == 0 && noText:
		return "No text in this PDF (scanned?)", true
	case total == 0:
		return "No matches", true
	}
	n := fmt.Sprint(total)
	if more {
		n += "+"
	} else if searching {
		n += "…"
	}
	if cur == 0 {
		return n + " matches", false
	}
	return fmt.Sprintf("%d of %s", cur, n), false
}

// findBar draws the bar at the top right, under the corner buttons.
func (a *App) findBar(gtx C) D {
	s := &a.findUI
	return pill(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 4, Right: 2}.Layout(gtx, func(gtx C) D {
					sz := gtx.Dp(18)
					gSearch(gtx, sz, cMuted)
					return D{Size: image.Pt(sz, sz)}
				})
			}),
			layout.Rigid(func(gtx C) D {
				w := gtx.Dp(200)
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
				m := op.Record(gtx.Ops)
				dims := layout.Inset{Top: 7, Bottom: 7, Left: 8, Right: 8}.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					ed := material.Editor(a.th, &s.field, i18n.T("Find in PDF"))
					ed.Color, ed.HintColor, ed.TextSize = cText, cMuted, unit.Sp(14)
					return ed.Layout(gtx)
				})
				call := m.Stop()
				paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(8)).Op(gtx.Ops))
				call.Add(gtx.Ops)
				return dims
			}),
			layout.Rigid(func(gtx C) D {
				msg, bad := a.findStatus()
				if msg == "" {
					return D{}
				}
				col := cMuted
				if bad {
					col = cDanger
				}
				return layout.Inset{Left: 8, Right: 4}.Layout(gtx, func(gtx C) D { return a.text(gtx, msg, col, 12.5) })
			}),
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &s.prev, gUp, false, "Previous  "+kb(kSC|kShift, "G").label()) }),
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &s.next, gDown, false, "Next  ↵") }),
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &s.close, gClose, false, "Close  Esc") }),
		)
	})
}
