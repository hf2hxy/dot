package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

// This package is a copy of internal/ui for dot! on Android phones
// (android_mobile); the desktop and tablet apps use internal/ui and never
// see this file.
//
// Phones: an Android screen less than 600 dp wide, or less than 480 dp
// tall (a phone on its side), gets a phone's layout: Material's "compact"
// window, which puts navigation in a bar at the bottom. Tablets, and every
// desktop, never do.
//
// In a notebook, the tools sit in a bar at the bottom, in reach of a thumb,
// and swipe sideways when there are more than fit (as in Samsung Notes and
// Obsidian's mobile toolbar). The top keeps one slim row: the menu, undo
// and redo at the left, the eye at the right. With the eye on, the page's
// actions are a column at the right edge, and the page and zoom buttons
// share one pill just above the tools.
//
// On Home, a bottom navigation bar takes the sidebar's place (Notebooks,
// Templates, Analytics, Leaderboard, More); More opens the whole sidebar
// as a drawer, so nothing in it is lost. A round + makes a notebook.

// compactWidth reports whether gtx (drawn at the interface size) is a
// phone's: under 600 dp wide, or under 480 dp tall, on the device itself.
// (Where gtx is part of a scrolling list its height is unbounded, and only
// the width counts.)
func compactWidth(gtx C) bool {
	if !touchUI || gtx.Metric.PxPerDp == 0 {
		return false
	}
	k := float32(uiScale) / 100 / gtx.Metric.PxPerDp
	w, h := float32(gtx.Constraints.Max.X)*k, float32(gtx.Constraints.Max.Y)*k
	return w < 600 || h < 480
}

// phoneUI is a phone's own state.
type phoneUI struct {
	dockList   widget.List // the tools, swiping sideways
	nav        [5]widget.Clickable
	fab        widget.Clickable
	drawer     bool // Home's sidebar is open over the page
	drawerAway widget.Clickable
	drawerPage string // the page it opened on: going elsewhere closes it
}

// phoneCanvasArea is a notebook on a phone (see the top of this file).
func (a *App) phoneCanvasArea(gtx C) D {
	size := gtx.Constraints.Max
	p := &a.phone
	const edge = 8
	e := gtx.Dp(edge)
	if a.showStyle && !a.quickFor() { // the quick bar leaves the page to write on
		a.backdrop.Layout(gtx, func(gtx C) D { return D{Size: gtx.Constraints.Max} })
	}

	// The tools, at the bottom, swiping sideways.
	p.dockList.Axis = layout.Horizontal
	dg := gtx
	dg.Constraints = layout.Constraints{Max: image.Pt(size.X-2*e, size.Y)}
	rec := recordWidget(dg, func(gtx C) D {
		return p.dockList.Layout(gtx, 1, func(gtx C, _ int) D { return a.dock(gtx) })
	})
	dh, dw := rec.dims.Size.Y, rec.dims.Size.X
	x := (size.X - dw) / 2 // centred when it fits; edge to edge, swiping, when not
	dock := image.Rectangle{Min: image.Pt(x, size.Y-e-dh), Max: image.Pt(x+dw, size.Y-e)}
	if !a.focus {
		t := offset(gtx, dock.Min.X, dock.Min.Y)
		cl := clip.UniformRRect(image.Rectangle{Max: rec.dims.Size}, dh/2).Push(gtx.Ops) // round ends while it scrolls
		rec.call.Add(gtx.Ops)
		cl.Pop()
		t.Pop()
	}
	a.tourUI.dock, a.lastDock = dock, dock
	sx := dock.Max.X - gtx.Dp(6) - a.favRowW
	a.tourUI.style = image.Rect(sx-gtx.Dp(36), dock.Min.Y+gtx.Dp(4), sx, dock.Max.Y-gtx.Dp(4))
	a.tourUI.favs = image.Rect(sx, dock.Min.Y+gtx.Dp(4), max(sx+gtx.Dp(40), dock.Max.X-gtx.Dp(6)), dock.Max.Y-gtx.Dp(4))
	above := unit.Dp(float32(size.Y-dock.Min.Y)/gtx.Metric.PxPerDp) + 8 // just above the tools

	var top unit.Dp = 64 // panels start below the top row
	shown := a.cfg.KeepButtons || a.showPages || a.showSetup || a.showHelp || a.tourUI.on || a.stickerUI.on
	if !a.focus {
		// The top row: the menu, undo and redo; the eye at the right.
		a.tourUI.menu = atRect(gtx, layout.NW, layout.UniformInset(edge), func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(a.menuPill),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D { return pill(gtx, a.undoButtons) })
				}),
			)
		})
		eye := atRect(gtx, layout.NE, layout.UniformInset(edge), a.eyePill)
		landscape := size.X > size.Y
		if shown && landscape {
			// On its side there's room across: the page's actions on the top
			// row, beside the eye.
			a.tourUI.actions = atRect(gtx, layout.NE, layout.Inset{Top: edge, Right: unit.Dp(float32(size.X-eye.Min.X)/gtx.Metric.PxPerDp) + 6}, func(gtx C) D {
				return pill(gtx, a.pageButtons)
			})
		} else if shown {
			// The page's actions, down the right edge under the eye.
			a.tourUI.actions = atRect(gtx, layout.NE, layout.Inset{Top: top, Right: edge}, func(gtx C) D {
				return pill(gtx, func(gtx C) D { return a.pageButtonsOn(gtx, layout.Vertical) })
			})
		}
		if shown { // the page and zoom buttons, in one pill above the tools
			a.tourUI.zoom = atRect(gtx, layout.S, layout.Inset{Bottom: above}, a.phonePageZoom)
		}
		right := unit.Dp(edge)
		if shown && !landscape {
			right += unit.Dp(float32(a.tourUI.actions.Dx())/gtx.Metric.PxPerDp) + 6
		}
		if a.showPages {
			at(gtx, layout.W, layout.Inset{Left: edge, Top: top, Bottom: above + 56}, a.pagesPanel)
		}
		if a.showSetup {
			at(gtx, layout.E, layout.Inset{Right: right, Top: top, Bottom: above + 56}, a.setupPanel)
		} else if a.stickerUI.on {
			at(gtx, layout.E, layout.Inset{Right: right, Top: top, Bottom: above + 56}, a.stickerPanel)
		}
	}
	if a.showStyle && a.quickFor() { // the floating bar, just above the tools that opened it
		at(gtx, layout.S, layout.Inset{Bottom: above}, a.quickBar)
	} else if a.showStyle { // the full panel (More)
		at(gtx, layout.S, layout.Inset{Bottom: above}, a.stylePanel)
	}
	a.findClicks(gtx)
	if a.findUI.on {
		at(gtx, layout.N, layout.Inset{Top: top}, a.findBar)
	}
	a.selectionBar(gtx)
	a.zoomBar(gtx)
	return D{Size: size}
}

// eyePill is the eye on its own: a phone keeps the page buttons elsewhere.
func (a *App) eyePill(gtx C) D {
	g := iconGlyph(icons.ActionVisibility)
	if a.cfg.KeepButtons {
		g = iconGlyph(icons.ActionVisibilityOff)
	}
	return pill(gtx, func(gtx C) D { return a.iconBtn(gtx, &a.cornersBtn, g, false, "Show or hide the page's buttons") })
}

// phonePageZoom is a phone's page and zoom buttons in one pill: previous,
// which page, next, add | zoom out, how far, zoom in, fit.
func (a *App) phonePageZoom(gtx C) D {
	return pill(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(a.pageNav),
			layout.Rigid(vsep),
			layout.Rigid(a.zoomButtons),
		)
	})
}

// phoneHome is Home on a phone: the page, a bottom navigation bar, the +
// for a new notebook, and the sidebar as a drawer from More.
func (a *App) phoneHome(gtx C, shown []*noteInfo, query string) {
	h := &a.homeUI
	p := &a.phone
	size := gtx.Constraints.Max
	page := a.homePage()
	if p.drawer && (page != p.drawerPage || !a.home) {
		p.drawer = false // a choice in it took us elsewhere
	}

	// The bottom bar, measured first: the page goes above it.
	navs := []struct {
		g     glyph
		label string
		page  string
		go_   *widget.Clickable // the sidebar's own button for it
	}{
		{gSetup, "Notebooks", "notebooks", &h.navNotes},
		{iconGlyph(icons.ActionDashboard), "Templates", "templates", &h.navTemplates},
		{gAnalytics, "Analytics", "analytics", &h.statsBtn},
		{gTrophy, "Leaderboard", "leaderboard", &h.boardBtn},
		{gMenu, "More", "", nil},
	}
	for i, n := range navs {
		if p.nav[i].Clicked(gtx) {
			if n.go_ == nil {
				p.drawer, p.drawerPage = true, page
			} else {
				n.go_.Click() // as if its sidebar button were pressed
			}
			a.redraw()
		}
	}
	if p.fab.Clicked(gtx) {
		h.newBtn.Click()
		a.redraw()
	}
	barH := gtx.Dp(64)
	mg := gtx
	mg.Constraints = layout.Exact(image.Pt(size.X, size.Y-barH))
	a.homeShow(mg, shown, query, true)

	// The bar.
	t := offset(gtx, 0, size.Y-barH)
	paint.FillShape(gtx.Ops, previewWell, clip.Rect{Max: image.Pt(size.X, barH)}.Op()) // the sidebar's colour
	paint.FillShape(gtx.Ops, cardLine, clip.Rect{Max: image.Pt(size.X, gtx.Dp(1))}.Op())
	w := size.X / len(navs)
	for i, n := range navs {
		on := n.page != "" && n.page == page || n.go_ == nil && p.drawer
		ti := offset(gtx, i*w, 0)
		ng := gtx
		ng.Constraints = layout.Exact(image.Pt(w, barH))
		p.nav[i].Layout(ng, func(gtx C) D {
			return layout.Center.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						// Material's "active indicator": a pill behind the icon.
						r := image.Rectangle{Max: image.Pt(gtx.Dp(56), gtx.Dp(30))}
						if on {
							paint.FillShape(gtx.Ops, withAlpha(cAccent, 0x40), clip.UniformRRect(r, r.Dy()/2).Op(gtx.Ops))
						}
						col := cMuted
						if on {
							col = cText
						}
						sz := gtx.Dp(20)
						tg := offset(gtx, (r.Dx()-sz)/2, (r.Dy()-sz)/2)
						n.g(gtx, sz, col)
						tg.Pop()
						return D{Size: r.Max}
					}),
					layout.Rigid(func(gtx C) D {
						col := cMuted
						if on {
							col = cText
						}
						return layout.Inset{Top: 3}.Layout(gtx, func(gtx C) D { return a.text(gtx, n.label, col, 11) })
					}),
				)
			})
		})
		ti.Pop()
	}
	t.Pop()

	// The + for a new notebook, above the bar at the right (on Notebooks).
	if page == "notebooks" && !p.drawer {
		fs := gtx.Dp(56)
		tf := offset(gtx, size.X-fs-gtx.Dp(16), size.Y-barH-fs-gtx.Dp(16))
		fg := gtx
		fg.Constraints = layout.Exact(image.Pt(fs, fs))
		p.fab.Layout(fg, func(gtx C) D {
			r := image.Rectangle{Max: image.Pt(fs, fs)}
			paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x50}, clip.UniformRRect(r.Add(image.Pt(0, gtx.Dp(3))), gtx.Dp(16)).Op(gtx.Ops))
			paint.FillShape(gtx.Ops, cAccent, clip.UniformRRect(r, gtx.Dp(16)).Op(gtx.Ops))
			is := gtx.Dp(26)
			ti := offset(gtx, (fs-is)/2, (fs-is)/2)
			gAdd(gtx, is, cWhite)
			ti.Pop()
			return D{Size: r.Max}
		})
		tf.Pop()
	}

	// More: the whole sidebar, as a drawer from the left.
	if p.drawer {
		p.drawerAway.Layout(gtx, func(gtx C) D {
			paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x90}, clip.Rect{Max: size}.Op())
			return D{Size: size}
		})
		if p.drawerAway.Clicked(gtx) {
			p.drawer = false
		}
		dw := min(gtx.Dp(sideW)+gtx.Dp(40), size.X*85/100)
		sg := gtx
		sg.Constraints = layout.Exact(image.Pt(dw, size.Y))
		a.homeSidebar(sg, false)
	}
}
