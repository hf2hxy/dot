package ui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"slices"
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

// Home's sidebar holds everything that isn't a notebook: making and
// opening them, the folders, the other pages and you. It stays put while
// the notebooks scroll. In a narrow window (a split view's side) it's a
// rail of icons with their names in tooltips.

const (
	sideW, railW = unit.Dp(228), unit.Dp(56)
	sidePad      = unit.Dp(10)
)

// sidePart is one thing in the sidebar; a key names it for the tour.
type sidePart struct {
	key string
	w   layout.Widget
}

// sideColumn stacks parts and returns where the named ones are in it.
func sideColumn(gtx C, parts []sidePart) (D, map[string]image.Rectangle) {
	at := map[string]image.Rectangle{}
	var size image.Point
	for _, p := range parts {
		t := offset(gtx, 0, size.Y)
		d := p.w(gtx)
		t.Pop()
		if p.key != "" {
			at[p.key] = image.Rectangle{Max: d.Size}.Add(image.Pt(0, size.Y))
		}
		size = image.Pt(max(size.X, d.Size.X), size.Y+d.Size.Y)
	}
	return D{Size: size}, at
}

func vgap(dp unit.Dp) sidePart {
	return sidePart{w: func(gtx C) D { return D{Size: image.Pt(0, gtx.Dp(dp))} }}
}

func (a *App) homeSidebar(gtx C, rail bool) D {
	h := &a.homeUI
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, previewWell, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, cardLine, clip.Rect{Min: image.Pt(size.X-max(1, gtx.Dp(1)), 0), Max: size}.Op())

	pad := gtx.Dp(sidePad)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	defer offset(gtx, pad, 0).Pop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(size.X-2*pad, size.Y)}
	note := func(at map[string]image.Rectangle, y int) {
		for k, r := range at {
			h.geo[k] = r.Add(image.Pt(pad, y))
		}
	}

	var top, bottom recorded
	var topAt, bottomAt map[string]image.Rectangle
	top = recordWidget(gtx, func(gtx C) (d D) { d, topAt = sideColumn(gtx, a.sideTop(rail)); return })
	bottom = recordWidget(gtx, func(gtx C) (d D) { d, bottomAt = sideColumn(gtx, a.sideBottom(rail)); return })
	topH, bottomH := top.dims.Size.Y, bottom.dims.Size.Y

	h.sideList.Axis = layout.Vertical
	if a.tourUI.on && a.tourUI.home {
		h.sideList.Position = layout.Position{}
	}
	folders := func(gtx C) D { return D{} }
	if !rail {
		folders = a.sideFolders
	}
	room := size.Y - topH - bottomH
	if room < gtx.Dp(70) { // a short window: all of it scrolls
		var mid D
		d := h.sideList.Layout(gtx, 1, func(gtx C, _ int) D {
			top.call.Add(gtx.Ops)
			t := offset(gtx, 0, topH)
			mid = folders(gtx)
			t.Pop()
			t = offset(gtx, 0, topH+mid.Size.Y)
			bottom.call.Add(gtx.Ops)
			t.Pop()
			return D{Size: image.Pt(gtx.Constraints.Max.X, topH+mid.Size.Y+bottomH)}
		})
		y := -h.sideList.Position.Offset
		note(topAt, y)
		note(bottomAt, y+topH+mid.Size.Y)
		return d
	}
	top.call.Add(gtx.Ops)
	note(topAt, 0)
	t := offset(gtx, 0, topH)
	fg := gtx
	fg.Constraints.Max.Y = room
	h.sideList.Layout(fg, 1, func(gtx C, _ int) D { return folders(gtx) })
	t.Pop()
	t = offset(gtx, 0, size.Y-bottomH)
	bottom.call.Add(gtx.Ops)
	t.Pop()
	note(bottomAt, size.Y-bottomH)
	return D{Size: size}
}

// sideTop: dot!, starting or opening something, and the pages.
func (a *App) sideTop(rail bool) []sidePart {
	h := &a.homeUI
	row := func(key string, c *widget.Clickable, g glyph, label string, look sideLook) sidePart {
		return sidePart{key, func(gtx C) D { return a.sideRow(gtx, c, g, label, rail, look) }}
	}
	parts := []sidePart{
		{w: func(gtx C) D { return a.sideBrand(gtx, rail) }},
		{"new", func(gtx C) D { return a.sideNew(gtx, rail) }},
		vgap(6),
		row("pdf", &h.pdfBtn, gPDF, "Annotate PDF", sideLook{}),
		row("open", &h.openBtn, iconGlyph(iconsFolder), "Open…", sideLook{}),
		row("", &a.liveUI.create, gLive, "Create room", a.roomLook()),
		row("", &a.liveUI.joinRoom, gPeople, "Join room", sideLook{}),
	}
	if a.path != "" || !isEmpty(a.doc) {
		parts = append(parts, row("", &h.backBtn, gUndo, "Back to "+a.baseName(), sideLook{}))
	}
	if a.inSplit {
		parts = append(parts, row("", &a.closeSide, gClose, "Close this side", sideLook{}))
	}
	page := a.homePage()
	news := sideLook{on: page == "analytics", news: h.news.Badges + h.news.Levels + h.news.Recaps}
	if h.news.Any() {
		news.tip = newsText(h.news)
	}
	dir := filepath.Clean(a.cfg.Dir())
	label := shortPath(dir)
	if len([]rune(label)) > 22 { // long: the folder's name, full path in the tooltip
		label = "…/" + filepath.Base(dir)
	}
	parts = append(parts, sidePart{w: a.sideLine},
		row("", &h.navNotes, gSetup, "Notebooks", sideLook{on: page == "notebooks"}),
		row("templates", &h.navTemplates, iconGlyph(icons.ActionDashboard), "Templates", sideLook{on: page == "templates"}),
		row("", &h.statsBtn, gAnalytics, "Analytics", news),
		row("", &h.boardBtn, gTrophy, "Leaderboard", sideLook{on: page == "leaderboard"}),
		row("", &h.navSettings, gSettings, "Settings", sideLook{on: page == "settings"}),
		sidePart{w: a.sideLine},
	)
	if touchUI { // a tablet: the notebooks live in the app, with no folder to show or choose
		if !rail && len(h.folders) > 0 {
			parts = append(parts, sidePart{w: a.sideFoldersHeading})
		}
		return parts
	}
	if !rail {
		parts = append(parts, sidePart{w: a.sideFoldersHeading})
	}
	return append(parts, row("folder", &h.folderBtn, iconGlyph(iconsFolder), label, sideLook{tip: shortPath(dir) + " · click to choose another folder"}))
}

// sideNew is New notebook and, at its end, the kind of file it makes:
// clicking that switches between .dott and .xopp.
func (a *App) sideNew(gtx C, rail bool) D {
	h := &a.homeUI
	look := sideLook{c1: cAccent, c2: cAccent}
	if rail {
		return a.sideRow(gtx, &h.newBtn, gAdd, "New notebook", true, look)
	}
	kind, other, c := ".dott", ".xopp", &h.fmtXopp
	if a.cfg.NewFormat == "xopp" {
		kind, other, c = other, kind, &h.fmtInk
	}
	w, end, gap := gtx.Constraints.Max.X, gtx.Dp(52), gtx.Dp(2)
	ng := gtx
	ng.Constraints.Max.X = w - end - gap
	d := a.sideRow(ng, &h.newBtn, gAdd, "New notebook", false, look)
	defer offset(gtx, w-end, 0).Pop()
	size := image.Pt(end, d.Size.Y)
	c.Layout(gtx, func(gtx C) D {
		hover, press, _ := a.motion(gtx, c, false)
		defer pressed(gtx, size, press).Pop()
		bg := blend(sideTint(0x38, 0.22), sideTint(0x60, 0.34), hover)
		paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(7)).Op(gtx.Ops))
		lg := gtx
		lg.Constraints = layout.Constraints{Max: size}
		m := recordWidget(lg, func(gtx C) D { return a.text(gtx, kind, cText, 12) })
		defer offset(gtx, (size.X-m.dims.Size.X)/2, (size.Y-m.dims.Size.Y)/2).Pop()
		m.call.Add(gtx.Ops)
		return D{Size: size}
	})
	if c.Hovered() {
		a.tipRight(gtx, "New notebooks are "+kind+" files · click for "+other, image.Pt(size.X+gtx.Dp(6), gtx.Dp(3)))
	}
	return D{Size: image.Pt(w, size.Y)}
}

// sideFolders: the folders in the open one.
func (a *App) sideFolders(gtx C) D {
	h := &a.homeUI
	var parts []sidePart
	// Plan 80: inside a sub-folder, an "up one level" row at the top of the
	// column so you go back where you came in — no trip to the right pane.
	if len(a.homeCrumbs()) > 1 {
		parts = append(parts, sidePart{w: func(gtx C) D {
			return a.sideRow(gtx, &h.sideUpBtn, gUndo, "Up one level", false, sideLook{})
		}})
	}
	if h.folderNaming { // plan 75: the inline name box, here too when the sidebar shows the folders
		parts = append(parts, sidePart{w: func(gtx C) D { return a.sideFolderNameField(gtx) }})
	}
	for _, f := range h.folders {
		parts = append(parts, sidePart{w: func(gtx C) D {
			look := sideLook{tip: folderMeta(f)}
			if f.notes > 0 {
				look.count = fmt.Sprint(f.notes)
			}
			return a.sideRow(gtx, &f.click, gFolder, f.name, false, look)
		}})
	}
	d, _ := sideColumn(gtx, parts)
	return d
}

// sideFolderNameField is the new-folder name box in a sidebar row (plan 75):
// the same editor as the rail's folderNameField, sized to the sidebar.
func (a *App) sideFolderNameField(gtx C) D {
	dims := a.folderNameField(gtx, gtx.Constraints.Max.X)
	return dims
}

// updateGreen fills the "Update to …" row, so a new version is hard to miss.
var updateGreen = color.NRGBA{0x1f, 0x9d, 0x55, 0xff}

// sideBottom: an update, settings, and you.
func (a *App) sideBottom(rail bool) []sidePart {
	h := &a.homeUI
	theme, themeLabel := gSun, "Light theme"
	if lightTheme {
		theme, themeLabel = gMoon, "Dark theme"
	}
	items := []sideIcon{
		{&h.themeBtn, theme, themeLabel}, {&h.keysBtn, gKeyboard, "Keyboard shortcuts"}, {&h.githubBtn, githubGlyph, "GitHub"},
	}
	if touchUI { // a tablet: no keyboard
		items = slices.Delete(items, 1, 2)
	}
	var parts []sidePart
	row := func(c *widget.Clickable, g glyph, label string, look sideLook) {
		parts = append(parts, sidePart{w: func(gtx C) D { return a.sideRow(gtx, c, g, label, rail, look) }})
	}
	if rel, ok := newerRelease(); ok {
		parts = append(parts, sidePart{w: func(gtx C) D {
			look := sideLook{c1: updateGreen, c2: updateGreen, tip: updateTip(rel)}
			look.fill, look.bar = updateProgress(gtx)
			return a.sideRow(gtx, &h.updateBtn, updateGlyph(rel), updateLabel(rel, "Update to "+rel.Version+updateSize(rel)), rail, look)
		}})
	}
	c, g, who := a.accountAction()
	if _, in := account.Current(); in && a.signCancel == nil {
		items = append(items, sideIcon{c, g, who})
	} else {
		row(c, g, who, sideLook{})
	}
	parts = append(parts, sidePart{w: a.sideLine}, sidePart{w: func(gtx C) D { return a.sidePerson(gtx, rail) }})
	if rail {
		var rows []sidePart
		for i, it := range items {
			key := ""
			if i == 1 {
				key = "keys"
			}
			rows = append(rows, sidePart{key, func(gtx C) D { return a.sideRow(gtx, it.c, it.g, it.label, true, sideLook{}) }})
		}
		return append(rows, parts...)
	}
	return append(parts,
		sidePart{w: a.sideStats},
		sidePart{"icons", func(gtx C) D { return a.sideIcons(gtx, items) }},
		vgap(8))
}

type sideIcon struct {
	c     *widget.Clickable
	g     glyph
	label string
}

// sideIcons is a row of small buttons, named in tooltips.
func (a *App) sideIcons(gtx C, items []sideIcon) D {
	w, height := gtx.Constraints.Max.X/4, gtx.Dp(30)
	for i, it := range items {
		t := offset(gtx, i*w, 0)
		it.c.Layout(gtx, func(gtx C) D {
			size := image.Pt(w, height)
			hover, press, _ := a.motion(gtx, it.c, false)
			defer pressed(gtx, size, press*2).Pop()
			col := blend(cMuted, cText, hover)
			if hover > 0 {
				paint.FillShape(gtx.Ops, faded(withAlpha(cText, 0x12), hover), clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(7)).Op(gtx.Ops))
			}
			isz := gtx.Dp(16)
			defer offset(gtx, (size.X-isz)/2, (size.Y-isz)/2).Pop()
			it.g(gtx, isz, col)
			return D{Size: size}
		})
		if it.c.Hovered() {
			a.tipRight(gtx, it.label, image.Pt(0, -gtx.Dp(30)))
		}
		t.Pop()
	}
	return D{Size: image.Pt(gtx.Constraints.Max.X, height)}
}

// sideStats: today's minutes, the streak and the badges; each opens
// Analytics.
func (a *App) sideStats(gtx C) D {
	h := &a.homeUI
	stat := func(c *widget.Clickable, g glyph, hue color.NRGBA, value, tip string) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			d := c.Layout(gtx, func(gtx C) D {
				return layout.Inset{Top: 4, Bottom: 4, Left: 4, Right: 4}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							sz := gtx.Dp(14)
							g(gtx, sz, hue)
							return D{Size: image.Pt(sz, sz)}
						}),
						layout.Rigid(layout.Spacer{Width: 5}.Layout),
						layout.Rigid(func(gtx C) D {
							col := cMuted
							if c.Hovered() {
								col = cText
							}
							return a.text(gtx, value, col, 12)
						}),
					)
				})
			})
			if c.Hovered() {
				a.tipRight(gtx, tip, image.Pt(0, -gtx.Dp(30)))
			}
			return d
		})
	}
	s := h.sum
	return layout.Inset{Left: 4, Right: 4, Bottom: 4}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Spacing: layout.SpaceBetween}.Layout(gtx,
			stat(&h.chipToday, iconGlyph(icons.DeviceAccessTime), hueViolet, fmtDur(s.Today), "Written today"),
			stat(&h.chipStreak, iconGlyph(icons.ImageFlashOn), hueOrange, fmt.Sprint(s.Streak), fmt.Sprintf("%d-day streak", s.Streak)),
			stat(&h.chipBadges, iconGlyph(icons.ActionStars), huePink, fmt.Sprint(h.badges), fmt.Sprintf("%d %s", h.badges, plural2(h.badges, "badge", "badges"))),
		)
	})
}

func (a *App) sideBrand(gtx C, rail bool) D {
	in := layout.Inset{Top: 14, Bottom: 12, Left: 8}
	if rail {
		in.Left = 4
	}
	return in.Layout(gtx, func(gtx C) D {
		ch := []layout.FlexChild{layout.Rigid(func(gtx C) D { return logoMark(gtx, gtx.Dp(28)) })}
		if !rail {
			word := func(s string, col color.NRGBA) layout.FlexChild {
				return layout.Rigid(func(gtx C) D {
					l := material.H6(a.th, s)
					l.Font.Weight, l.Color = font.Bold, col
					return l.Layout(gtx)
				})
			}
			ch = append(ch, layout.Rigid(layout.Spacer{Width: 9}.Layout), word("xy", cText), word("note", cAccent))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
	})
}

func (a *App) sideHeading(gtx C, s string) D {
	return layout.Inset{Top: 4, Bottom: 4, Left: 10}.Layout(gtx, func(gtx C) D {
		l := material.Body2(a.th, s)
		l.Color, l.TextSize, l.Font.Weight = cMuted, unit.Sp(11.5), font.SemiBold
		return l.Layout(gtx)
	})
}

// sideFoldersHeading is the sidebar's "Folders" heading with a + that makes
// a new folder (plan 75 follow-up): the wide window shows the folders here
// (sideFolders), not in homeFolders, so the + belongs here too.
func (a *App) sideFoldersHeading(gtx C) D {
	h := &a.homeUI
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D { return a.sideHeading(gtx, "Folders") }),
		layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &h.addFolderBtn, gAdd, false, "New folder") }),
	)
}

func (a *App) sideLine(gtx C) D {
	return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx C) D {
		sz := image.Pt(gtx.Constraints.Max.X, max(1, gtx.Dp(1)))
		paint.FillShape(gtx.Ops, cardLine, clip.Rect{Max: sz}.Op())
		return D{Size: sz}
	})
}

// sideLook is how a sidebar row differs from a plain one.
type sideLook struct {
	c1, c2 color.NRGBA // a filled row
	icon   color.NRGBA // a coloured icon
	tip    string      // a tooltip
	count  string      // a quiet number at the end
	news   int         // a bright one
	on     bool        // the page that's showing
	fill   float32     // with c1: a progress bar, filled this far (0 to 1) from the left; -1 for none
	bar    bool        // fill is used
}

// sideRow is an icon and a label; on a rail, just the icon.
func (a *App) sideRow(gtx C, c *widget.Clickable, g glyph, label string, rail bool, look sideLook) D {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(32))
	filled := look.c1.A > 0
	d := c.Layout(gtx, func(gtx C) D {
		r := image.Rectangle{Max: size}
		rad := gtx.Dp(7)
		shape := clip.UniformRRect(r, rad).Op(gtx.Ops)
		hover, press, on := a.motion(gtx, c, look.on)
		defer pressed(gtx, size, press*0.6).Pop()
		iconCol, textCol := blend(blend(cMuted, cText, hover), cAccent, on), cText
		if look.bar {
			// An empty box in the colour's shade, filled from the left.
			paint.FillShape(gtx.Ops, withAlpha(look.c1, 0x30), shape)
			paint.FillShape(gtx.Ops, withAlpha(look.c1, 0x90), clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: 1}.Op())
			if w := int(float32(size.X)*min(max(look.fill, 0), 1) + 0.5); w > 0 {
				cl := clip.Rect{Max: image.Pt(w, size.Y)}.Push(gtx.Ops)
				paint.FillShape(gtx.Ops, look.c1, shape)
				cl.Pop()
			}
			iconCol, textCol = cWhite, cWhite
		} else if filled {
			gradient(gtx, r, blend(look.c1, lighten(look.c1), hover), blend(look.c2, lighten(look.c2), hover), shape)
			iconCol, textCol = cWhite, cWhite
		} else if hover > 0 || on > 0 {
			paint.FillShape(gtx.Ops, blend(faded(withAlpha(cText, 0x12), hover), sideTint(0x2c, 0.2), on), shape)
		}
		if look.icon.A > 0 {
			iconCol = look.icon
		}
		isz := gtx.Dp(16)
		x := gtx.Dp(10)
		t := offset(gtx, x, (size.Y-isz)/2)
		g(gtx, isz, iconCol)
		t.Pop()
		end := size.X - gtx.Dp(10)
		if look.news > 0 {
			n := fmt.Sprint(look.news)
			if look.news > 9 {
				n = "9+"
			}
			lg := gtx
			lg.Constraints.Min = image.Point{}
			m := recordWidget(lg, func(gtx C) D {
				l := material.Body2(a.th, n)
				l.Color, l.TextSize, l.Font.Weight = cWhite, unit.Sp(10.5), font.Bold
				return layout.Inset{Left: 5, Right: 5}.Layout(gtx, l.Layout)
			})
			bw := max(m.dims.Size.X, m.dims.Size.Y)
			at := image.Pt(end-bw, (size.Y-m.dims.Size.Y)/2)
			if rail {
				at = image.Pt(size.X-bw, 0)
			}
			b := image.Rectangle{Min: at, Max: at.Add(image.Pt(bw, m.dims.Size.Y))}
			paint.FillShape(gtx.Ops, hueRed, clip.UniformRRect(b, b.Dy()/2).Op(gtx.Ops))
			t := offset(gtx, at.X+(bw-m.dims.Size.X)/2, at.Y)
			m.call.Add(gtx.Ops)
			t.Pop()
			end = at.X - gtx.Dp(6)
		}
		if rail {
			return D{Size: size}
		}
		lg := gtx
		lg.Constraints.Min = image.Point{}
		if look.count != "" {
			m := recordWidget(lg, func(gtx C) D { return a.text(gtx, look.count, cMuted, 11.5) })
			t := offset(gtx, end-m.dims.Size.X, (size.Y-m.dims.Size.Y)/2)
			m.call.Add(gtx.Ops)
			t.Pop()
			end -= m.dims.Size.X + gtx.Dp(6)
		}
		x += isz + gtx.Dp(10)
		lg.Constraints.Max.X = max(0, end-x)
		m := recordWidget(lg, func(gtx C) D {
			l := material.Body2(a.th, label)
			l.Color, l.TextSize, l.MaxLines = textCol, unit.Sp(13), 1
			if filled {
				l.Font.Weight = font.SemiBold
			}
			return l.Layout(gtx)
		})
		t = offset(gtx, x, (size.Y-m.dims.Size.Y)/2)
		m.call.Add(gtx.Ops)
		t.Pop()
		return D{Size: size}
	})
	tip := look.tip
	if rail && tip == "" {
		tip = label
	}
	if tip != "" && c.Hovered() {
		a.tipRight(gtx, tip, image.Pt(size.X+gtx.Dp(6), gtx.Dp(3)))
	}
	return d
}

// sideTint is the accent washed over the sidebar. A see-through wash turns
// grey on the pale sidebar of the light theme, so there it's mixed in.
func sideTint(alpha uint8, mix float32) color.NRGBA {
	if lightTheme {
		return blend(previewWell, cAccent, mix)
	}
	return withAlpha(cAccent, alpha)
}

// tipRight is a tooltip that starts at p rather than being centred on it.
func (a *App) tipRight(gtx C, s string, p image.Point) {
	gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(420), gtx.Dp(60))}
	m := op.Record(gtx.Ops) // measured, not drawn
	d := layout.UniformInset(6).Layout(gtx, func(gtx C) D { return a.text(gtx, s, cText, 12) })
	m.Stop()
	a.tooltip(gtx, s, p.Add(image.Pt(d.Size.X/2, 0)))
}

// sidePerson: your picture with its level ring, the greeting and how far
// the next level is.
func (a *App) sidePerson(gtx C, rail bool) D {
	lv := a.currentLevel(time.Now())
	if rail {
		return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx C) D { return a.homeAvatar(gtx, lv, gtx.Dp(36)) })
	}
	return layout.Inset{Top: 2, Bottom: 6, Left: 4}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return a.homeAvatar(gtx, lv, gtx.Dp(46)) }),
			layout.Rigid(layout.Spacer{Width: 10}.Layout),
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						l := material.Body2(a.th, greeting()+".")
						l.Font.Weight, l.Color, l.TextSize, l.MaxLines = font.SemiBold, cText, unit.Sp(13), 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D {
						return a.text(gtx, fmt.Sprintf("Level %d · %s", lv.level, stats.LevelName(lv.level)), cMuted, 11.5)
					}),
					layout.Rigid(func(gtx C) D {
						return a.text(gtx, fmt.Sprintf("%s XP to Level %d", stats.Commas(lv.span-lv.into), lv.level+1), cMuted, 11.5)
					}),
				)
			}),
		)
	})
}
