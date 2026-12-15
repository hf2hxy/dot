package ui

import (
	"fmt"
	"image"
	"image/color"
	"regexp"
	"strconv"
	"strings"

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

// linkState is the Link dialog: link the selection to a web address or to
// a page of the notebook.
type linkState struct {
	on                   bool
	field                widget.Editor
	save, remove, cancel widget.Clickable
	had                  bool // the selection already had a link
	problem              string
}

var pageRef = regexp.MustCompile(`^(?i:(?:#|p\.?|page)\s*)?(\d+)$`)

// openLinkDialog starts editing the selection's link (⌘K).
func (a *App) openLinkDialog(gtx C) {
	if !a.cv.HasSelection() {
		a.notify("Select something to link first")
		return
	}
	s := &a.linkUI
	s.field.SingleLine, s.field.Submit = true, true
	cur := a.cv.SelectionLink()
	s.had, s.problem = cur != "", ""
	switch label := a.cv.LinkTargetLabel(cur); {
	case cur == "":
		s.field.SetText("")
	case strings.HasPrefix(label, "Page "):
		s.field.SetText(strings.TrimPrefix(label, "Page "))
	default:
		s.field.SetText(cur)
	}
	s.on = true
	a.showMenu, a.showHelp, a.showStyle = false, false, false
	gtx.Execute(key.FocusCmd{Tag: &s.field})
}

// saveLink applies what was typed: a page number jumps to that page,
// anything else is a web address (https:// added when missing).
func (a *App) saveLink() {
	s := &a.linkUI
	in := strings.TrimSpace(s.field.Text())
	if in == "" {
		a.cv.SetSelectionLink("")
		s.on = false
		return
	}
	link := in
	if m := pageRef.FindStringSubmatch(in); m != nil {
		n, _ := strconv.Atoi(m[1])
		l, ok := a.cv.LinkToPage(n)
		if !ok {
			s.problem = fmt.Sprintf("This notebook has pages 1 to %d", len(a.doc.Pages))
			return
		}
		link = l
	} else if !strings.Contains(in, "://") && !strings.HasPrefix(in, "mailto:") {
		if strings.Contains(in, "@") && !strings.Contains(in, "/") {
			link = "mailto:" + in
		} else {
			link = "https://" + in
		}
	}
	a.cv.SetSelectionLink(link)
	s.on = false
	a.notify("Linked to " + a.cv.LinkTargetLabel(link) + " · " + modName() + "-click or click its badge to open")
}

func (a *App) linkClicks(gtx C) {
	s := &a.linkUI
	if !s.on { // closed (it may still be fading): its buttons do nothing
		return
	}
	for {
		ev, ok := s.field.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			a.saveLink()
		}
	}
	if s.save.Clicked(gtx) {
		a.saveLink()
	}
	if s.remove.Clicked(gtx) {
		a.cv.SetSelectionLink("")
		s.on = false
		a.notify("Link removed")
	}
	if s.cancel.Clicked(gtx) {
		s.on = false
	}
}

func (a *App) linkDialog(gtx C) {
	a.linkClicks(gtx)
	a.pop(gtx, &a.linkUI, popOpen(&a.linkUI.on), popDialog(gtx), a.linkBody)
}

func (a *App) linkBody(gtx C) {
	s := &a.linkUI
	paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x70}, clip.Rect{Max: gtx.Constraints.Max}.Op())
	block(gtx, image.Rectangle{Max: gtx.Constraints.Max}, 0)
	at(gtx, layout.Center, layout.Inset{}, func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(440))
		gtx.Constraints.Min = image.Point{}
		return card(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					l := material.H6(a.th, i18n.T("Link"))
					l.Color = cText
					return layout.Inset{Bottom: 6}.Layout(gtx, l.Layout)
				}),
				layout.Rigid(func(gtx C) D {
					return a.text(gtx, fmt.Sprintf("A web address, or a page number (1–%d) to jump to.", len(a.doc.Pages)), cMuted, 13)
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 10, Bottom: 4}.Layout(gtx, func(gtx C) D {
						m := op.Record(gtx.Ops)
						dims := layout.Inset{Top: 9, Bottom: 9, Left: 10, Right: 10}.Layout(gtx, func(gtx C) D {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							ed := material.Editor(a.th, &s.field, i18n.T("example.com  or  12"))
							ed.Color, ed.HintColor, ed.TextSize = cText, cMuted, unit.Sp(14)
							return ed.Layout(gtx)
						})
						call := m.Stop()
						paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(8)).Op(gtx.Ops))
						call.Add(gtx.Ops)
						return dims
					})
				}),
				layout.Rigid(func(gtx C) D {
					if s.problem == "" {
						return a.text(gtx, "In exported PDFs the object becomes clickable too.", cMuted, 12)
					}
					return a.text(gtx, s.problem, cDanger, 12)
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 14}.Layout(gtx, func(gtx C) D {
						ch := []layout.FlexChild{}
						if s.had {
							ch = append(ch, layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.remove, "Remove link", false) }))
						}
						ch = append(ch,
							layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
							layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.cancel, "Cancel", false) }),
							layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.save, "Save  ↵", true) }),
						)
						return layout.Flex{}.Layout(gtx, ch...)
					})
				}),
			)
		})
	})
}
