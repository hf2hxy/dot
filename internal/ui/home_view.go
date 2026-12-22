package ui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/document"
	"dot/internal/i18n"
	"dot/internal/marks"
)

// A calm, flat palette for Home.
var (
	homeBG      = color.NRGBA{0x14, 0x15, 0x19, 0xff}
	cardBG      = color.NRGBA{0x1c, 0x1d, 0x23, 0xff}
	cardHover   = color.NRGBA{0x21, 0x22, 0x29, 0xff}
	cardLine    = color.NRGBA{0x2a, 0x2b, 0x33, 0xff}
	cardLineHi  = color.NRGBA{0x4a, 0x4b, 0x58, 0xff}
	previewWell = color.NRGBA{0x17, 0x18, 0x1d, 0xff}
	danger      = color.NRGBA{0xe5, 0x48, 0x4d, 0xff}
)

func (a *App) homeView(gtx C) D {
	h := &a.homeUI
	h.list.Axis = layout.Vertical
	h.search.SingleLine = true
	h.renameEd.SingleLine, h.renameEd.Submit = true, true
	h.folderName.SingleLine, h.folderName.Submit = true, true
	paint.Fill(gtx.Ops, homeBG)
	a.refreshHomeStats(time.Now())
	a.watchFolder(gtx)

	// The open folder's files; while searching, matches from every folder.
	query := strings.ToLower(strings.TrimSpace(h.search.Text()))
	var shown []*noteInfo
	shown, h.pinned = a.notesToShow(query)
	a.watchOrder(gtx, shown)

	// The sidebar; then, beside it, a bar that stays and the rest scrolling.
	rail := gtx.Constraints.Max.X < gtx.Dp(820)
	side := gtx.Dp(sideW)
	if rail {
		side = gtx.Dp(railW)
	}
	h.geo = map[string]image.Rectangle{}
	size := gtx.Constraints.Max
	mg := gtx
	mg.Constraints = layout.Exact(image.Pt(max(0, size.X-side), size.Y))
	t := offset(gtx, side, 0)
	a.homeShow(mg, shown, query, rail)
	t.Pop()
	for k, r := range h.geo { // drawn beside the sidebar
		h.geo[k] = r.Add(image.Pt(side, 0))
	}
	sg := gtx
	sg.Constraints = layout.Exact(image.Pt(side, size.Y))
	a.homeSidebar(sg, rail)
	a.pop(gtx, &h.confirmDelete, func() bool { return h.confirmDelete != nil }, popDialog(gtx), a.deleteDialog)
	a.pop(gtx, &h.tagEdit, func() bool { return h.confirmDelete == nil && h.tagEdit.path != "" }, popDialog(gtx), a.tagDialog)
	a.pop(gtx, &h.noteMenu, func() bool {
		return h.confirmDelete == nil && h.tagEdit.path == "" && h.noteMenu.path != "" && a.homePage() == "notebooks"
	}, popFrom(h.noteMenu.at), a.noteMenuView)
	// Plan 75: the "Move to folder…" target picker.
	a.pop(gtx, &h.moveEdit, func() bool { return h.moveEdit.path != "" && a.homePage() == "notebooks" }, popDialog(gtx), a.moveDialog)
	// A pass-through layer sees where the pointer is pressed, for the menu.
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &h.pressAt)
	area.Pop()
	pass.Pop()
	if a.homePage() == "notebooks" && a.showAccountIntro() {
		a.accountIntro(gtx)
	} else if a.homePage() == "notebooks" && a.showSearchIntro() {
		a.searchIntro(gtx)
	} else if a.homePage() == "notebooks" && a.showWhatsNew() {
		a.whatsNewCard(gtx)
	}
	return D{Size: size}
}

// homeShow draws the page beside the sidebar; a new one eases in.
func (a *App) homeShow(gtx C, shown []*noteInfo, query string, rail bool) {
	h := &a.homeUI
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	page := a.homePage()
	switch page {
	case "notebooks", "templates", "settings":
		if touchUI { // the same, kept from frame to frame (backdrop_cache.go)
			a.backdropCache.draw(gtx, !a.cfg.NoPenArt)
		} else {
			backdrop(gtx, !a.cfg.NoPenArt) // stays put while pages change
		}
	}
	if key := page + a.homeDir(); key != h.page {
		if h.page != "" {
			h.pageAt = gtx.Now
		}
		h.page = key
	}
	if el := gtx.Now.Sub(h.pageAt); el < pageFor && !motionOff {
		k := float32(ease(float64(max(0, el)) / float64(pageFor)))
		gtx.Execute(op.InvalidateCmd{})
		defer offset(gtx, 0, int(float32(gtx.Dp(12))*(1-k))).Pop()
		defer paint.PushOpacity(gtx.Ops, k).Pop()
	}
	switch page {
	case "leaderboard":
		a.boardView(gtx)
	case "analytics":
		a.statsView(gtx)
	case "settings":
		a.settingsView(gtx)
	default:
		a.homeMain(gtx, shown, query, rail)
	}
}

// homeMain is Home beside the sidebar: where you are and the search in a
// bar that stays, then the notebooks (or the templates).
func (a *App) homeMain(gtx C, shown []*noteInfo, query string, rail bool) {
	h := &a.homeUI
	size := gtx.Constraints.Max
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	gallery := h.gallery && query == ""
	padDp := unit.Dp(28)
	if rail {
		padDp = 16
	}
	bg := gtx
	bg.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*gtx.Dp(padDp)), size.Y)}
	t := offset(gtx, gtx.Dp(padDp), gtx.Dp(14))
	y := gtx.Dp(14) + a.homeBar(bg, query, gallery).Size.Y + gtx.Dp(10)
	t.Pop()
	h.geo["search"] = h.geo["search"].Add(image.Pt(gtx.Dp(padDp), gtx.Dp(14)))

	if a.tourUI.on && a.tourUI.home {
		h.list.Position = layout.Position{} // the tour points at the top part
	}
	parts := []layout.Widget{}
	browse := -1 // the part with the notebooks
	if rail {    // what doesn't fit on the rail
		parts = append(parts, func(gtx C) D {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx C) D { return flowGap(gtx, 6, append(a.homeChips(), a.formatSwitch)...) })
		})
	}
	if gallery {
		parts = append(parts, a.homeGallery)
	} else {
		if tags := a.libraryTags(); len(tags) > 0 {
			parts = append(parts, func(gtx C) D { return a.tagRow(gtx, tags, query) })
		}
		browse = len(parts)
		parts = append(parts, func(gtx C) D { return a.homeBrowse(gtx, shown, query, rail) })
	}
	parts = append(parts, func(gtx C) D { return D{Size: image.Pt(0, gtx.Dp(24))} })
	defer offset(gtx, 0, y).Pop()
	gtx.Constraints = layout.Exact(image.Pt(size.X, max(0, size.Y-y)))
	a.scroll(&h.list).Layout(gtx, len(parts), func(gtx C, i int) D {
		return layout.Inset{Left: padDp, Right: padDp}.Layout(gtx, parts[i])
	})
	if browse >= 0 && h.sel.show {
		a.showSel(gtx, browse, gtx.Constraints.Max.Y)
		gtx.Execute(op.InvalidateCmd{})
	}
}

// homeBar: where you are on the left, search and sorting on the right; on
// two rows if they don't fit.
func (a *App) homeBar(gtx C, query string, gallery bool) D {
	h := &a.homeUI
	title := func(s, sub string) layout.Widget {
		return func(gtx C) D {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					l := material.Body1(a.th, s)
					l.Font.Weight, l.Color, l.TextSize, l.MaxLines = font.SemiBold, cText, unit.Sp(20), 1
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D { return a.text(gtx, sub, cMuted, 12.5) })
				}),
			)
		}
	}
	left := a.homePath
	switch {
	case query != "":
		left = title("Search results", "in all folders")
	case gallery:
		left = title("Templates", "click one to start a notebook")
	}
	var searchSz image.Point
	search := func(gtx C) D { d := a.searchBox(gtx); searchSz = d.Size; return d }
	right := []layout.FlexChild{layout.Rigid(search)}
	if !gallery {
		right = append(right, layout.Rigid(layout.Spacer{Width: 10}.Layout), layout.Rigid(func(gtx C) D {
			return segmented(gtx, a, []segment{{&h.sortRecent, "Recent", !h.byName}, {&h.sortName, "A–Z", h.byName}})
		}))
	}
	w := gtx.Constraints.Max.X
	l := recordWidget(gtx, left)
	r := recordWidget(gtx, func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, right...) })
	lh, rh := l.dims.Size.Y, r.dims.Size.Y
	if l.dims.Size.X+gtx.Dp(16)+r.dims.Size.X > w {
		l.call.Add(gtx.Ops)
		t := offset(gtx, 0, lh+gtx.Dp(10))
		r.call.Add(gtx.Ops)
		t.Pop()
		h.geo["search"] = image.Rectangle{Max: searchSz}.Add(image.Pt(0, lh+gtx.Dp(10)+(rh-searchSz.Y)/2))
		return D{Size: image.Pt(w, lh+gtx.Dp(10)+rh)}
	}
	height := max(lh, rh)
	t := offset(gtx, 0, (height-lh)/2)
	l.call.Add(gtx.Ops)
	t.Pop()
	t = offset(gtx, w-r.dims.Size.X, (height-rh)/2)
	r.call.Add(gtx.Ops)
	t.Pop()
	h.geo["search"] = image.Rectangle{Max: searchSz}.Add(image.Pt(w-r.dims.Size.X, (height-searchSz.Y)/2))
	return D{Size: image.Pt(w, height)}
}

type segment struct {
	c     *widget.Clickable
	label string
	on    bool
}

// segmented is a small two-or-more-way switch; its marker slides to the
// choice.
func segmented(gtx C, a *App, segs []segment) D {
	gtx.Constraints.Min = image.Point{}
	pad := gtx.Dp(3)
	x, height := pad, 0
	var calls []op.CallOp
	mark := image.Rectangle{}
	for _, s := range segs {
		m := op.Record(gtx.Ops)
		t := offset(gtx, x, pad)
		d := s.c.Layout(gtx, func(gtx C) D {
			return layout.Inset{Top: 5, Bottom: 5, Left: 11, Right: 11}.Layout(gtx, func(gtx C) D {
				hover, _, on := a.motion(gtx, s.c, s.on)
				return a.text(gtx, i18n.T(s.label), blend(cMuted, cText, max(hover*0.6, on)), 13)
			})
		})
		t.Pop()
		calls = append(calls, m.Stop())
		if s.on {
			mark = image.Rect(x, pad, x+d.Size.X, pad+d.Size.Y)
		}
		x += d.Size.X
		height = max(height, d.Size.Y)
	}
	size := image.Pt(x+pad, height+2*pad)
	paint.FillShape(gtx.Ops, trackBG, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(8)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cardLine, clip.Stroke{Path: clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(8)).Path(gtx.Ops), Width: 1}.Op())
	if !mark.Empty() {
		mx, mw := a.slideTo(gtx, segs[0].c, mark.Min.X, mark.Dx())
		mark.Min.X, mark.Max.X = mx, mx+mw
		if lightTheme { // raised, not just another shade
			paint.FillShape(gtx.Ops, cShadow, clip.UniformRRect(mark.Add(image.Pt(0, max(1, gtx.Dp(1)))), gtx.Dp(6)).Op(gtx.Ops))
		}
		paint.FillShape(gtx.Ops, markBG, clip.UniformRRect(mark, gtx.Dp(6)).Op(gtx.Ops))
	}
	for _, c := range calls {
		c.Add(gtx.Ops)
	}
	return D{Size: size}
}

// formatSwitch picks the file type for new notebooks.
func (a *App) formatSwitch(gtx C) D {
	h := &a.homeUI
	dott := a.cfg.NewFormat != "xopp"
	return segmented(gtx, a, []segment{{&h.fmtInk, ".dott", dott}, {&h.fmtXopp, ".xopp", !dott}})
}

func (a *App) homeEmpty(gtx C, query string) D {
	msg, sub := "No notebooks yet", "Click New notebook, or pick one of the Templates, to start writing."
	if query != "" {
		msg, sub = "Nothing matches “"+query+"”", "Try a different name or #tag."
	}
	return layout.Inset{Top: 20}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				// A soft, coloured notebook mark.
				sz := gtx.Dp(72)
				r := image.Rectangle{Max: image.Pt(sz, sz)}
				paint.FillShape(gtx.Ops, withAlpha(hueViolet, 0x22), clip.Ellipse(r.Inset(-gtx.Dp(8))).Op(gtx.Ops))
				gradient(gtx, r, hueViolet, huePink, clip.Ellipse(r).Op(gtx.Ops))
				isz := gtx.Dp(34)
				t := offset(gtx, (sz-isz)/2, (sz-isz)/2)
				g := gSetup
				if query != "" {
					g = gSearch
				}
				g(gtx, isz, cWhite)
				t.Pop()
				return layout.Inset{Bottom: 18}.Layout(gtx, func(gtx C) D { return D{Size: r.Max} })
			}),
			layout.Rigid(func(gtx C) D {
				l := material.Body1(a.th, msg)
				l.Font.Weight, l.Color, l.TextSize, l.Alignment = font.SemiBold, cText, unit.Sp(17), text.Middle
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D {
					l := material.Body2(a.th, sub)
					l.Color, l.TextSize, l.Alignment = cMuted, unit.Sp(13), text.Middle
					return l.Layout(gtx)
				})
			}),
		)
	})
}

func greeting() string {
	switch h := time.Now().Hour(); {
	case h < 5:
		return "Working late"
	case h < 12:
		return "Good morning"
	case h < 17:
		return "Good afternoon"
	}
	return "Good evening"
}

func (a *App) searchBox(gtx C) D {
	w := min(gtx.Dp(240), gtx.Constraints.Max.X*3/5)
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 7, Bottom: 7, Left: 12, Right: 12}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				sz := gtx.Dp(16)
				gSearch(gtx, sz, cMuted)
				return D{Size: image.Pt(sz, sz)}
			}),
			layout.Flexed(1, func(gtx C) D {
				return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D {
					ed := material.Editor(a.th, &a.homeUI.search, i18n.T("Search names or #tags"))
					ed.Color, ed.HintColor, ed.TextSize = cText, cMuted, unit.Sp(13)
					return ed.Layout(gtx)
				})
			}),
		)
	})
	call := m.Stop()
	r := image.Rectangle{Max: dims.Size}
	paint.FillShape(gtx.Ops, buttonBG, clip.UniformRRect(r, gtx.Dp(8)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, buttonLine, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(8)).Path(gtx.Ops), Width: 1}.Op())
	call.Add(gtx.Ops)
	if h := &a.homeUI; h.searchFocus {
		gtx.Execute(key.FocusCmd{Tag: &h.search})
		h.search.SetCaret(h.search.Len(), 0) // select the old query so typing replaces it
		h.searchFocus = false
	}
	return dims
}

// flatButton: solid accent for the main action, quiet outline otherwise.
func (a *App) flatButton(gtx C, c *widget.Clickable, g glyph, label string, primary bool) D {
	var fill color.NRGBA
	if primary {
		fill = cAccent
	}
	return a.filledButton(gtx, c, g, label, fill)
}

// filledButton is flatButton in a solid colour (white icon and label), or the
// quiet outlined look when fill is transparent.
func (a *App) filledButton(gtx C, c *widget.Clickable, g glyph, label string, fill color.NRGBA) D {
	primary := fill.A > 0
	return c.Layout(gtx, func(gtx C) D {
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 14}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					sz := gtx.Dp(16)
					col := cMuted
					if primary {
						col = cWhite
					}
					g(gtx, sz, col)
					return D{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(func(gtx C) D {
					col := cText
					if primary {
						col = cWhite
					}
					return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D { return a.text(gtx, i18n.T(label), col, 13.5) })
				}),
			)
		})
		call := m.Stop()
		r := image.Rectangle{Max: dims.Size}
		rad := gtx.Dp(8)
		hover, press, _ := a.motion(gtx, c, false)
		defer pressed(gtx, dims.Size, press).Pop()
		if primary {
			paint.FillShape(gtx.Ops, blend(fill, lighten(fill), hover), clip.UniformRRect(r, rad).Op(gtx.Ops))
		} else {
			paint.FillShape(gtx.Ops, blend(buttonBG, cardHover, hover), clip.UniformRRect(r, rad).Op(gtx.Ops))
			paint.FillShape(gtx.Ops, blend(buttonLine, cardLineHi, hover), clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: 1}.Op())
		}
		call.Add(gtx.Ops)
		return dims
	})
}

// homeButton is kept for other callers; same look as flatButton.
func (a *App) homeButton(gtx C, c *widget.Clickable, g glyph, label string, accent bool) D {
	return a.flatButton(gtx, c, g, label, accent)
}

// thumbHeight keeps cards roughly page-shaped.
func thumbHeight(w int) int { return w * 13 / 10 }

func (a *App) noteCard(gtx C, n *noteInfo, w int) D {
	if !n.dying.IsZero() {
		return a.shatterCard(gtx, n, w) // moved to the Trash
	}
	h := &a.homeUI
	th := thumbHeight(w)
	total := th + gtx.Dp(50)
	mark := marks.Of(n.path)
	// The whole card, with the buttons over it, for right clicks.
	edge := gtx.Dp(4)
	reach := total
	if len(mark.Tags) > 0 {
		reach += tagLineH(gtx)
	}
	defer clip.Rect{Min: image.Pt(-edge, -edge), Max: image.Pt(w+edge, reach+edge)}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &n.area)
	renaming := h.renaming == n
	hover := n.hovered()

	body := func(gtx C) D {
		r := image.Rect(0, 0, w, total)
		rad := gtx.Dp(8)
		// The first page fills the tile, from its top; a wide page is shown
		// whole, in the middle.
		in, press, _ := a.motion(gtx, &n.click, false)
		defer pressed(gtx, image.Pt(w, th), press*0.6).Pop()
		pic := image.Rect(0, 0, w, th)
		cl := clip.UniformRRect(pic, rad).Push(gtx.Ops)
		paint.Fill(gtx.Ops, cardBG)
		if n.thumbSize.X > 0 {
			sx, sy := float32(w)/float32(n.thumbSize.X), float32(th)/float32(n.thumbSize.Y)
			s, pos := max(sx, sy), f32.Point{}
			if n.thumbSize.X > n.thumbSize.Y {
				s = min(sx, sy)
				pos.Y = (float32(th) - float32(n.thumbSize.Y)*s) / 2
			} else {
				pos.X = (float32(w) - float32(n.thumbSize.X)*s) / 2
			}
			z := 1 + 0.03*in // hovered: a touch closer
			t := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(s, s)).Offset(pos).Scale(f32.Pt(float32(w)/2, float32(th)/2), f32.Pt(z, z))).Push(gtx.Ops)
			n.thumb.Filter = paint.FilterLinear
			n.thumb.Add(gtx.Ops)
			if k := a.thumbIn(gtx, n); k < 1 { // just arrived: fades in
				o := paint.PushOpacity(gtx.Ops, k)
				paint.PaintOp{}.Add(gtx.Ops)
				o.Pop()
			} else {
				paint.PaintOp{}.Add(gtx.Ops)
			}
			t.Pop()
		}
		cl.Pop()
		line, lw := blend(withAlpha(cText, 0x20), withAlpha(cText, 0x80), in), float32(gtx.Dp(1))*(1+in)
		if n.path == a.path {
			line, lw = cAccent, float32(gtx.Dp(2))
		}
		paint.FillShape(gtx.Ops, line, clip.Stroke{Path: clip.UniformRRect(pic, rad).Path(gtx.Ops), Width: lw}.Op())
		if kind := noteKind(n); kind != "" && !a.cfg.NoFileLabels { // a small tag: what isn't dot!'s own
			lg := gtx
			lg.Constraints = layout.Constraints{Max: image.Pt(w, th)}
			m := recordWidget(lg, func(gtx C) D {
				return layout.Inset{Top: 2, Bottom: 2, Left: 6, Right: 6}.Layout(gtx, func(gtx C) D {
					return a.text(gtx, kind, darkPalette.text, 10.5)
				})
			})
			at := image.Pt(gtx.Dp(6), th-m.dims.Size.Y-gtx.Dp(6))
			t := op.Offset(at).Push(gtx.Ops)
			paint.FillShape(gtx.Ops, color.NRGBA{0x0d, 0x0e, 0x12, 0xc8}, clip.UniformRRect(image.Rectangle{Max: m.dims.Size}, gtx.Dp(4)).Op(gtx.Ops))
			m.call.Add(gtx.Ops)
			t.Pop()
		}
		if renaming {
			return D{Size: r.Max} // the name field is laid out on top
		}
		t := op.Offset(image.Pt(gtx.Dp(2), th+gtx.Dp(8))).Push(gtx.Ops)
		tg := gtx
		tg.Constraints.Min = image.Point{}
		tg.Constraints.Max.X = w - gtx.Dp(4)
		layout.Flex{Axis: layout.Vertical}.Layout(tg,
			layout.Rigid(func(gtx C) D {
				l := material.Body2(a.th, n.name)
				l.Font.Weight, l.Color, l.MaxLines, l.TextSize = font.Medium, cText, 1, unit.Sp(13.5)
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 1}.Layout(gtx, func(gtx C) D {
					l := material.Body2(a.th, noteMeta(n))
					l.Color, l.TextSize, l.MaxLines = cMuted, unit.Sp(12), 1
					return l.Layout(gtx)
				})
			}),
		)
		t.Pop()
		return D{Size: r.Max}
	}

	var dims D
	if renaming {
		dims = body(gtx)
		a.renameField(gtx, w, th)
	} else {
		dims = n.click.Layout(gtx, body)
	}
	if !renaming && len(mark.Tags) > 0 {
		t := offset(gtx, gtx.Dp(2), total-gtx.Dp(4))
		a.cardTags(gtx, n, mark.Tags, w-gtx.Dp(4))
		t.Pop()
	}
	if h.sel.keys && h.sel.path == n.path {
		selRing(gtx, w, th)
	}
	if mark.Pinned && !hover {
		pinBadge(gtx)
	}
	// Pin, tags, rename and delete appear on hover, laid out as siblings above the card
	// so their clicks don't open the notebook.
	if hover && !renaming {
		pin := "Pin to the top"
		if mark.Pinned {
			pin = "Unpin"
		}
		acts := []struct {
			c   *widget.Clickable
			g   glyph
			tip string
		}{{&n.pinBtn, gPin, tip(pin, actNotePin)}, {&n.tagBtn, gTag, tip("Tags", actNoteTags)}, {&n.renameBtn, gRename, tip("Rename", actNoteRename)}, {&n.deleteBtn, gDelete, tip("Move to Trash", actNoteTrash)}}
		sz, edge := gtx.Dp(30), gtx.Dp(6)
		gap := max(0, min(gtx.Dp(6), (w-2*edge-len(acts)*sz)/(len(acts)-1)))
		x := w - edge - len(acts)*sz - (len(acts)-1)*gap
		for i, act := range acts {
			t := offset(gtx, x+i*(sz+gap), edge)
			a.cardAction(gtx, act.c, act.g, act.tip, act.c == &n.deleteBtn)
			t.Pop()
		}
	}
	return dims
}

// noteKind names a notebook that isn't a plain dot! one.
func noteKind(n *noteInfo) string {
	switch {
	case strings.EqualFold(filepath.Ext(n.path), ".pdf"):
		return "PDF"
	case n.pdf:
		return "PDF notes"
	case !document.IsDott(n.path):
		return "Xournal++"
	}
	return ""
}

func noteMeta(n *noteInfo) string {
	meta := ago(n.mod)
	if n.pages > 1 {
		meta += fmt.Sprintf(" · %d pages", n.pages)
	}
	return meta
}

// cardAction is a small round icon button shown over a card.
func (a *App) cardAction(gtx C, c *widget.Clickable, g glyph, tip string, destructive bool) D {
	return c.Layout(gtx, func(gtx C) D {
		sz := gtx.Dp(30)
		r := image.Rectangle{Max: image.Pt(sz, sz)}
		col := darkPalette.text // over the preview, dark in both themes
		hover, press, _ := a.motion(gtx, c, false)
		defer pressed(gtx, r.Max, press*2).Pop()
		to := cAccent
		if destructive {
			to = danger
		}
		bg := blend(color.NRGBA{0x0d, 0x0e, 0x12, 0xd8}, to, hover)
		col = blend(col, cWhite, hover)
		paint.FillShape(gtx.Ops, bg, clip.Ellipse(r).Op(gtx.Ops))
		isz := gtx.Dp(16)
		t := op.Offset(image.Pt((sz-isz)/2, (sz-isz)/2)).Push(gtx.Ops)
		g(gtx, isz, col)
		t.Pop()
		if c.Hovered() {
			a.tooltip(gtx, tip, image.Pt(sz/2, sz+gtx.Dp(4)))
		}
		return D{Size: r.Max}
	})
}

// renameField edits a card's name in place. Enter saves, Esc cancels.
func (a *App) renameField(gtx C, w, th int) {
	h := &a.homeUI
	t := op.Offset(image.Pt(0, th+gtx.Dp(6))).Push(gtx.Ops)
	defer t.Pop()
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = w
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 7, Bottom: 7, Left: 8, Right: 8}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		ed := material.Editor(a.th, &h.renameEd, i18n.T("Name"))
		ed.Color, ed.HintColor, ed.TextSize = cText, cMuted, unit.Sp(14)
		ed.SelectionColor = color.NRGBA{cAccent.R, cAccent.G, cAccent.B, 0x70}
		return ed.Layout(gtx)
	})
	call := m.Stop()
	r := image.Rectangle{Max: dims.Size}
	paint.FillShape(gtx.Ops, previewWell, clip.UniformRRect(r, gtx.Dp(6)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cAccent, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(6)).Path(gtx.Ops), Width: 1.5}.Op())
	call.Add(gtx.Ops)
	if h.renameFocus {
		gtx.Execute(key.FocusCmd{Tag: &h.renameEd})
		h.renameFocus = false
	}
}

// deleteDialog asks before moving a notebook to the Trash.
func (a *App) deleteDialog(gtx C) {
	h := &a.homeUI
	n := h.confirmDelete
	h.dimmer.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x90}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return D{Size: gtx.Constraints.Max}
	})
	at(gtx, layout.Center, layout.Inset{}, func(gtx C) D {
		gtx.Constraints.Max.X = gtx.Dp(400)
		return card(gtx, func(gtx C) D {
			return layout.Inset{Top: 4, Bottom: 2, Left: 6, Right: 6}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						l := material.Body1(a.th, i18n.T("Move “")+n.name+"” to the Trash?")
						l.Font.Weight, l.Color = font.SemiBold, cText
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Top: 6, Bottom: 18}.Layout(gtx, func(gtx C) D {
							return a.text(gtx, "You can put it back from the Trash later.", cMuted, 13)
						})
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Flex{}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
							layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &h.confirmNo, gClose, "Cancel", false) }),
							layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gtx.Dp(8), 0)} }),
							layout.Rigid(func(gtx C) D { return a.dangerButton(gtx, &h.confirmYes, "Move to Trash") }),
						)
					}),
				)
			})
		})
	})
}

func (a *App) dangerButton(gtx C, c *widget.Clickable, label string) D {
	return c.Layout(gtx, func(gtx C) D {
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Top: 8, Bottom: 8, Left: 14, Right: 14}.Layout(gtx, func(gtx C) D {
			return a.text(gtx, label, cWhite, 13.5)
		})
		call := m.Stop()
		hover, press, _ := a.motion(gtx, c, false)
		defer pressed(gtx, dims.Size, press).Pop()
		bg := blend(danger, color.NRGBA{0xf0, 0x5a, 0x5f, 0xff}, hover)
		paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(8)).Op(gtx.Ops))
		call.Add(gtx.Ops)
		return dims
	})
}
