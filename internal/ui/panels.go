package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strconv"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/i18n"
	"dot/internal/ink"
	"dot/internal/plot"
	"dot/internal/update"
)

// at places w inside the current area, aligned by dir, inset by in.
func at(gtx C, dir layout.Direction, in layout.Inset, w layout.Widget) {
	gtx.Constraints.Min = gtx.Constraints.Max
	in.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = gtx.Constraints.Max
		return dir.Layout(gtx, w)
	})
}

// dockAt places the tool bar along the top edge, centred on the bar's
// middle share (morph.center, plan 72) clamped so the bar stays in the
// window. off is the top inset in dp. Returns the bar's rectangle.
func (a *App) dockAt(gtx C, off unit.Dp) image.Rectangle {
	winW := gtx.Constraints.Max.X
	// Measure: draw the bar into a scratch ops (discarded) to learn its size.
	mg := gtx
	mg.Constraints = layout.Constraints{Max: image.Pt(winW, 1<<20)}
	mg.Ops = new(op.Ops)
	a.morph.measuring = true
	sz := a.dock(mg).Size
	a.morph.measuring = false
	w := sz.X
	// place works out the bar's spot for the current center.
	place := func() image.Rectangle {
		cx := int(a.centerFrac()*float32(winW) + 0.5)
		lo, hi := w/2, winW-w/2
		if hi < lo {
			hi = lo
		}
		cx = max(lo, min(hi, cx))
		return image.Rectangle{Min: image.Pt(cx-w/2, gtx.Dp(off)), Max: image.Pt(cx-w/2+sz.X, gtx.Dp(off)+sz.Y)}
	}
	draw := func(r image.Rectangle) {
		mg := gtx
		mg.Constraints = layout.Constraints{Max: image.Pt(winW, 1<<20)}
		t := op.Offset(r.Min).Push(gtx.Ops)
		a.dock(mg)
		t.Pop()
	}
	// Draw for real at the spot.
	r := place()
	draw(r)
	// Plan 72 drag fix: the grab handle's events are read after the bar's
	// ops are in the frame (Gio only sees an event region once it is part
	// of the frame). The drag now moves from the press point (not
	// accumulated) and is the only frame source while dragging — see
	// dockGrabEvents / motion.go.
	a.dockGrabEvents(gtx)
	return r
}

// atRect is at, and also returns where w landed (the tour spotlights it).
func atRect(gtx C, dir layout.Direction, in layout.Inset, w layout.Widget) image.Rectangle {
	var r image.Rectangle
	at(gtx, dir, in, func(gtx C) D {
		d := w(gtx)
		r.Max = d.Size
		return d
	})
	l, t := gtx.Dp(in.Left), gtx.Dp(in.Top)
	bounds := gtx.Constraints.Max.Sub(image.Pt(l+gtx.Dp(in.Right), t+gtx.Dp(in.Bottom)))
	return r.Add(dir.Position(r.Max, bounds)).Add(image.Pt(l, t))
}

func fill(gtx C, col color.NRGBA) D {
	paint.FillShape(gtx.Ops, col, clip.Rect{Max: gtx.Constraints.Max}.Op())
	return D{Size: gtx.Constraints.Max}
}

// selPalette is the selection bar's quick colours: recent ones first.
func (a *App) selPalette() []color.NRGBA {
	p := penPalette
	out := []color.NRGBA{}
	seen := map[color.NRGBA]bool{}
	for _, c := range append(append([]color.NRGBA{}, a.recentColors...), p[0], p[1], p[3], p[4], p[6], p[8], p[9], p[12]) {
		if !seen[c] && len(out) < len(a.selColors) {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// colorSection: palette, recent colours, and a custom colour wheel.
func (a *App) colorSection(gtx C, pal []color.NRGBA, cur color.NRGBA) D {
	cur.A = 0xff
	tool := a.cv.Tool
	if tool != canvas.Select {
		a.penPicker.Sync(cur)
	}
	var sw []layout.Widget
	for i, c := range pal {
		i, c := i, c
		cc := c
		cc.A = 0xff
		sw = append(sw, func(gtx C) D { return a.swatch(gtx, &a.colors[i], c, cc == cur) })
	}
	sw = append(sw, func(gtx C) D { return a.wheelButton(gtx, &a.customPen, a.showPenPicker) })
	sw = append(sw, func(gtx C) D {
		return layout.Inset{Right: 6, Bottom: 6}.Layout(gtx, func(gtx C) D {
			return a.dropper.Layout(gtx, func(gtx C) D {
				d := gtx.Dp(26)
				r := image.Rectangle{Max: image.Pt(d, d)}
				bg := cSurface2
				if a.dropper.Hovered() || a.cv.Picking() {
					bg = cBorder
				}
				paint.FillShape(gtx.Ops, bg, clip.Ellipse(r).Op(gtx.Ops))
				t := op.Offset(image.Pt(gtx.Dp(5), gtx.Dp(5))).Push(gtx.Ops)
				gDropper(gtx, d-gtx.Dp(10), cText)
				t.Pop()
				if a.dropper.Hovered() {
					a.tooltip(gtx, tip("Pick a colour from the page", actEyedropper), image.Pt(d/2, d+gtx.Dp(4)))
				}
				return D{Size: r.Max}
			})
		})
	})
	ch := []layout.FlexChild{layout.Rigid(func(gtx C) D { return flow(gtx, sw...) })}
	if len(a.recentColors) > 0 {
		ch = append(ch,
			layout.Rigid(func(gtx C) D { return a.title(gtx, "RECENT") }),
			layout.Rigid(func(gtx C) D {
				var rs []layout.Widget
				for i, c := range a.recentColors {
					i, c := i, c
					rs = append(rs, func(gtx C) D { return a.swatch(gtx, &a.recentClicks[i], c, c == cur) })
				}
				return flow(gtx, rs...)
			}))
	}
	if a.showPenPicker {
		ch = append(ch, layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx C) D {
				d := a.penPicker.Layout(gtx, a.th, false)
				if a.penPicker.Changed || a.penPicker.Committed {
					a.applyToolColor(a.penPicker.Color(), a.penPicker.Committed)
				}
				return d
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
}

var (
	miniWheel     paint.ImageOp
	miniWheelSize int
)

// wheelButton is a small colour wheel that opens the custom picker.
func (a *App) wheelButton(gtx C, c *widget.Clickable, open bool) D {
	return layout.Inset{Right: 6, Bottom: 6}.Layout(gtx, func(gtx C) D {
		return c.Layout(gtx, func(gtx C) D {
			d := gtx.Dp(26)
			r := image.Rectangle{Max: image.Pt(d, d)}
			if open {
				paint.FillShape(gtx.Ops, cAccent, clip.Ellipse(r).Op(gtx.Ops))
				paint.FillShape(gtx.Ops, cSurface, clip.Ellipse(r.Inset(gtx.Dp(2))).Op(gtx.Ops))
			}
			in := gtx.Dp(4)
			sz := d - 2*in
			if miniWheelSize != sz {
				miniWheel, miniWheelSize = paint.NewImageOp(wheelImage(sz, 1)), sz
			}
			t := op.Offset(image.Pt(in, in)).Push(gtx.Ops)
			miniWheel.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			t.Pop()
			if c.Hovered() {
				a.tooltip(gtx, "Custom colour", image.Pt(d/2, d+gtx.Dp(4)))
			}
			return D{Size: r.Max}
		})
	})
}

// ---- top controls (floating) ----

func (a *App) titlePill(gtx C) D {
	return pill(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.menuBtn, gMenu, a.showMenu, "Menu") }),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 8, Right: 10}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							l := material.Body1(a.th, i18n.T("xy"))
							l.Font.Weight, l.Color = font.Bold, cText
							return l.Layout(gtx)
						}),
						layout.Rigid(func(gtx C) D {
							l := material.Body1(a.th, i18n.T("note"))
							l.Font.Weight, l.Color = font.Bold, cAccent
							return l.Layout(gtx)
						}),
						layout.Rigid(func(gtx C) D {
							return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D {
								gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(220))
								l := material.Body2(a.th, a.baseName())
								l.Color, l.MaxLines = cText, 1
								return l.Layout(gtx)
							})
						}),
						layout.Rigid(func(gtx C) D {
							status := "Saved"
							if a.doc.Dirty {
								status = "Edited"
							}
							return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D { return a.text(gtx, status, cMuted, 12) })
						}),
					)
				})
			}),
		)
	})
}

func (a *App) actionsPill(gtx C) D {
	return pill(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(a.undoButtons),
			layout.Rigid(vsep),
			layout.Rigid(a.pageButtons),
		)
	})
}

// undoButtons are undo and redo: the start of the actions pill, or on a
// tablet a pill of their own at the left of the top bar.
func (a *App) undoButtons(gtx C) D { return a.undoButtonsOn(gtx, layout.Horizontal) }

func (a *App) undoButtonsOn(gtx C, axis layout.Axis) D {
	if a.goHomeBtn.Clicked(gtx) {
		a.goHome()
	}
	return layout.Flex{Axis: axis, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { // a tablet's way home (a desktop has the menu and a key)
			if !touchUI {
				return D{}
			}
			return a.iconBtn(gtx, &a.goHomeBtn, gHome, false, "Home · all notebooks")
		}),
		layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.undoBtn, gUndo, false, tip("Undo", actUndo)) }),
		layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.redoBtn, gRedo, false, tip("Redo", actRedo)) }),
	)
}

// pageButtons are the rest of the actions pill (pages, setup, zoom window,
// stickers, split view, help): on a tablet, at the right of the top bar.
func (a *App) pageButtons(gtx C) D { return a.pageButtonsOn(gtx, layout.Horizontal) }

func (a *App) pageButtonsOn(gtx C, axis layout.Axis) D {
	return layout.Flex{Axis: axis, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.pagesBtn, gPages, a.showPages, "Pages") }),
		layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.setupBtn, gSetup, a.showSetup, "Page setup") }),
		layout.Rigid(func(gtx C) D {
			return a.iconBtn(gtx, &a.zoomBtn, gZoomWin, a.cv.ZoomWindowOn(), tip("Zoom writing window", actZoomWin))
		}),
		layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.stickersBtn, gStickers, a.stickerUI.on, "Stickers") }),
		layout.Rigid(a.liveButton),
		layout.Rigid(func(gtx C) D {
			if a.isPane {
				return D{}
			}
			tip := "Split view: a second notebook on the right"
			if a.pane != nil {
				tip = "Close the right side"
			}
			return a.iconBtn(gtx, &a.splitBtn, gSplit, a.pane != nil, tip)
		}),
		layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.helpBtn, gHelp, a.showHelp, tip("Shortcuts", actHelp)) }),
	)
}

// tabletTopBar is a tablet's top row when its buttons show: undo and redo
// at the left edge, the tools in the middle, the page's actions at the
// right edge, all on one line so nothing hangs over the page (as in the
// docked toolbars of tablet note apps). It reports false, drawing nothing,
// when they don't fit side by side (a narrow, portrait screen): then the
// usual layout takes over.
func (a *App) tabletTopBar(gtx C, edge unit.Dp) (dock, actions image.Rectangle, ok bool) {
	g := gtx
	g.Constraints.Min = image.Point{}
	undo := recordWidget(g, func(gtx C) D { return pill(gtx, a.undoButtons) })
	more := recordWidget(g, func(gtx C) D { return pill(gtx, a.pageButtons) })
	tools := recordWidget(g, a.dock)
	w, e, gap := gtx.Constraints.Max.X, gtx.Dp(edge), gtx.Dp(12)
	// Room is kept for the whole bar, open, so nothing moves as it morphs.
	uw, mw, dw := undo.dims.Size.X, more.dims.Size.X, max(a.morph.fullW, tools.dims.Size.X)
	if uw+dw+mw+2*gap+2*e > w {
		return dock, actions, false
	}
	dh := tools.dims.Size.Y
	place := func(r recorded, x int) image.Rectangle {
		y := e + (dh-r.dims.Size.Y)/2 // centred on the tools' row
		t := offset(gtx, x, y)
		r.call.Add(gtx.Ops)
		t.Pop()
		return image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x, y).Add(r.dims.Size)}
	}
	place(undo, e)
	actions = place(more, w-e-mw)
	// The tools in the middle of the window, or as near it as the groups
	// at the sides allow.
	x := min(max((w-dw)/2, e+uw+gap), w-e-mw-gap-dw)
	dock = place(tools, x+(dw-tools.dims.Size.X)/2)
	return dock, actions, true
}

// ---- canvas area with floating controls ----

func (a *App) canvasArea(gtx C) D {
	size := gtx.Constraints.Max
	a.liveClicks(gtx)                              // before the buttons are drawn: drawing a button uses up its clicks
	a.cv.Layout(scaled(gtx, 100/float32(uiScale))) // the page keeps its own size
	a.liveCursors(gtx)                             // where the others are
	a.updateMorph(gtx)                             // the tool bar: open, or the orb while writing

	if touchUI && !a.showStyle {
		a.styleFull = false // closed: next time the quick bar again
	}
	if !a.showStyle { // a dragged style panel goes back to its place next time
		a.panelDrag.style, a.panelDrag.styleOn = f32.Point{}, false
	}
	if a.showStyle && !a.quickFor() { // the quick bar leaves the page to write on
		a.backdrop.Layout(gtx, func(gtx C) D { return D{Size: gtx.Constraints.Max} })
	}
	const edge = 10
	var top unit.Dp = 64 // panels start below the floating top row
	// When the window (or a split view's side) is too narrow for the
	// toolbar and the top-right buttons side by side, the buttons go just
	// under the toolbar, and the panels below them.
	actionsTop := unit.Dp(edge)
	actionsW := a.actionsW
	if actionsW == 0 {
		actionsW = gtx.Dp(300)
	}
	if dw := max(a.morph.fullW, a.lastDock.Dx()); dw > 0 && (size.X+dw)/2+gtx.Dp(12) > size.X-gtx.Dp(edge)-actionsW {
		actionsTop = unit.Dp(float32(a.lastDock.Max.Y)/gtx.Metric.PxPerDp) + 8
		top = actionsTop + 54
	}
	// Corners show their controls only while the pointer is near them (or
	// a panel they control is open), keeping the page uncluttered.
	topRight := a.cfg.KeepButtons || !touchUI && a.hoverNear(gtx, "tr", image.Rect(size.X-gtx.Dp(400), 0, size.X, gtx.Dp(actionsTop)+gtx.Dp(100))) ||
		a.showPages || a.showSetup || a.showHelp || a.tourUI.on || a.stickerUI.on
	bottomLeft := a.cfg.KeepButtons || !touchUI && a.hoverNear(gtx, "bl", image.Rect(0, size.Y-gtx.Dp(110), gtx.Dp(380), size.Y)) || a.showMenu
	// The zoom buttons, bottom right, likewise: there when the pointer is.
	bottomRight := a.cfg.KeepButtons || a.tourUI.on || !touchUI && a.hoverNear(gtx, "br", image.Rect(size.X-gtx.Dp(420), size.Y-gtx.Dp(110), size.X, size.Y))
	// A tablet puts its top buttons on one row with the tools, when they fit.
	oneRow, dockRect := false, image.Rectangle{}
	if touchUI && topRight && !a.focus {
		if d, act, ok := a.tabletTopBar(gtx, edge); ok {
			oneRow, dockRect, top = true, d, 64
			a.tourUI.actions, a.actionsW = act, act.Dx()
		}
	}
	rightPanels := unit.Dp(edge) // where panels on the right stand off the edge
	fv := a.focusShown(gtx)      // focus mode slides the corner buttons away (statusfx.go)
	if fv > 0 {
		done := focusSlide(gtx, fv, -1)
		if topRight && !oneRow && touchUI {
			// A tablet without room for one row: a slim column at the right.
			rail := atRect(gtx, layout.NE, layout.Inset{Top: actionsTop, Right: edge}, a.tabletRail)
			a.tourUI.actions = rail
			rightPanels += unit.Dp(float32(rail.Dx())/gtx.Metric.PxPerDp) + 8
		} else if topRight && !oneRow {
			a.tourUI.actions = atRect(gtx, layout.NE, layout.Inset{Top: actionsTop, Right: edge}, a.actionsPill)
			a.actionsW = a.tourUI.actions.Dx()
		}
		// Plan 57: the pages panel auto-hides; the pointer near the left edge
		// brings it out (and a click on Pages pins it open).
		a.pagesAutoShow(gtx, size, top)
		// Plan 61: the page-setup panel does the same on the right edge —
		// the pointer near it summons it, and it hides when the pointer leaves.
		a.setupAutoShow(gtx, size, top, rightPanels)
		a.pop(gtx, &a.showPages, popOpen(&a.showPages), popSlide(gtx, -28, 0), func(gtx C) {
			at(gtx, layout.W, layout.Inset{Left: 0, Top: top, Bottom: 70}, a.pagesPanel)
		})
		a.pop(gtx, &a.showSetup, popOpen(&a.showSetup), popSlide(gtx, 28, 0), func(gtx C) {
			at(gtx, layout.E, layout.Inset{Right: rightPanels, Top: top, Bottom: 70}, a.setupPanel)
		})
		a.pop(gtx, &a.stickerUI, func() bool { return !a.showSetup && a.stickerUI.on }, popSlide(gtx, 28, 0), func(gtx C) {
			at(gtx, layout.E, layout.Inset{Right: rightPanels, Top: top, Bottom: 70}, a.stickerPanel)
		})
		done()
	}
	dock := dockRect
	if !oneRow {
		dock = a.dockAt(gtx, edge)
	}
	a.tourUI.dock, a.lastDock = dock, dock
	// The colour & thickness button comes just before the favourites.
	padX, _ := dockPad()
	sx := dock.Max.X - gtx.Dp(padX) - a.favRowW
	a.tourUI.style = image.Rect(sx-gtx.Dp(dockSize()), dock.Min.Y+gtx.Dp(4), sx, dock.Max.Y-gtx.Dp(4))
	a.tourUI.favs = image.Rect(sx, dock.Min.Y+gtx.Dp(4), max(sx+gtx.Dp(40), dock.Max.X-gtx.Dp(6)), dock.Max.Y-gtx.Dp(4))
	// The instruments button is just before the colour button, a separator
	// between: its row of instruments hangs under it.
	a.instBar.at = a.instAt(gtx, dock)
	a.instRow(gtx)
	quick := a.quickFor()
	a.pop(gtx, "quickbar", func() bool { return a.showStyle && quick }, popSlide(gtx, 0, -10), func(gtx C) {
		at(gtx, layout.N, layout.Inset{Top: top}, a.quickBar)
	})
	a.pop(gtx, &a.showStyle, func() bool { return a.showStyle && !quick }, popSlide(gtx, 0, -10), func(gtx C) {
		a.atShift(gtx, layout.N, layout.Inset{Top: top}, a.panelDrag.style, a.panelDrag.alpha(true), a.stylePanel)
	})
	a.findClicks(gtx)
	a.pop(gtx, &a.liveUI, popOpen(&a.liveUI.on), popSlide(gtx, 28, 0), func(gtx C) {
		at(gtx, layout.E, layout.Inset{Right: rightPanels, Top: top, Bottom: 70}, a.livePanel)
	})
	a.pop(gtx, &a.findUI, popOpen(&a.findUI.on), popSlide(gtx, 0, -14), func(gtx C) {
		at(gtx, layout.NE, layout.Inset{Top: top, Right: edge}, a.findBar)
	})
	a.selectionBar(gtx)
	a.pipLayout(gtx) // plan 78: the floating snapshot window, in the viewport
	a.zoomBar(gtx)
	if fv > 0 {
		done := focusSlide(gtx, fv, 1)
		a.tourUI.menu = atRect(gtx, layout.SW, layout.UniformInset(edge), func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(a.menuPill),
				layout.Rigid(func(gtx C) D {
					if !touchUI {
						return D{}
					}
					return layout.Inset{Left: 8}.Layout(gtx, a.cornersPill)
				}),
				layout.Rigid(func(gtx C) D {
					if !bottomLeft || touchUI { // a tablet has them in the eye's pill
						return D{}
					}
					return layout.Inset{Left: 8}.Layout(gtx, a.pagePill)
				}),
			)
		})
		if bottomRight { // a tablet shows zoom with the rest, from the eye button
			a.tourUI.zoom = atRect(gtx, layout.SE, layout.UniformInset(edge), a.zoomPill)
		}
		done()
	}
	a.focusHintView(gtx)
	return D{Size: size}
}

// dockContent is the tool bar's buttons, without its capsule (see dock,
// in dockmorph.go, which shapes it).
func (a *App) dockContent(gtx C) D {
	items := a.dockShown() // in the order chosen, without the hidden ones
	// The chosen tool's accent is one marker, sliding from tool to tool.
	bsz := gtx.Dp(dockSize())
	slot, chosen := bsz+2*gtx.Dp(dockGap()), -1
	for i, it := range items {
		if it.tool && it.active {
			chosen = i
			break
		}
	}
	if chosen >= 0 {
		// The grab handle sits before the first tool with no slot gap, so
		// the marker has to skip its width too (plan 72 follow-up: it was
		// drawn 16dp to the left of the chosen tool).
		x, _ := a.slideTo(gtx, &a.tools, gtx.Dp(grabW)+chosen*slot+gtx.Dp(dockGap()), bsz)
		r := image.Rect(x, 0, x+bsz, bsz)
		paint.FillShape(gtx.Ops, cAccent, dockShape(gtx, r))
	}
	var children []layout.FlexChild
	children = append(children, layout.Rigid(func(gtx C) D { return a.dockGrab(gtx) })) // plan 72: drag the bar
	for _, it := range items {
		children = append(children, layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: dockGap(), Right: dockGap()}.Layout(gtx, func(gtx C) D {
				return a.dockBtn(gtx, it.click, it.g, it.active, it.tip, it.tool)
			})
		}))
	}
	children = append(children, layout.Rigid(dockSep), layout.Rigid(a.styleButton), layout.Rigid(a.favRow))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// zoomBar is the zoom window's buttons, on the top edge of its panel.
func (a *App) zoomBar(gtx C) {
	r, ok := a.cv.ZoomPanel()
	if !ok {
		return
	}
	glyphs := []glyph{gLeft, gRight, gReturn, gMinus, gZoomIn, gClose}
	tips := []string{"Move back", "Move along", "Next line", "Magnify less", "Magnify more", tip("Close", actZoomWin)}
	m := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	dims := pill(cgtx, func(gtx C) D {
		var ch []layout.FlexChild
		for i := range a.zoomCtl {
			ch = append(ch, layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.zoomCtl[i], glyphs[i], false, tips[i]) }))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
	})
	call := m.Stop()
	defer op.Offset(image.Pt(r.Max.X-dims.Size.X-gtx.Dp(10), r.Min.Y-dims.Size.Y/2)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

// opacityBar is the selection bar's compact opacity slider.
func (a *App) opacityBar(gtx C) D {
	return layout.Inset{Left: 6, Right: 6}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return a.text(gtx, "Opacity", cMuted, 12) }),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(96), gtx.Dp(96)
				return layout.Inset{Left: 6, Right: 6}.Layout(gtx, func(gtx C) D {
					s := material.Slider(a.th, &a.barOpacity)
					s.Color = cAccent
					return s.Layout(gtx)
				})
			}),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Dp(34)
				return a.text(gtx, fmt.Sprintf("%.0f%%", (0.1+a.barOpacity.Value*0.9)*100), cText, 12)
			}),
		)
	})
}

// styleButton previews the current colour and thickness.
func (a *App) styleButton(gtx C) D {
	cv := a.cv
	col, w := cv.PenColor, cv.PenWidth
	switch cv.Tool {
	case canvas.Highlighter:
		col, w = cv.HighlighterColor, cv.HighlighterWidth/4
	case canvas.Eraser:
		col, w = cMuted, cv.EraserRadius/3
	}
	col.A = 0xff
	return a.styleBtn.Layout(gtx, func(gtx C) D {
		sz := gtx.Dp(dockSize())
		r := image.Rectangle{Max: image.Pt(sz, sz)}
		bg := cSurface2
		if a.showStyle {
			bg = cBorder
		}
		paint.FillShape(gtx.Ops, bg, dockShape(gtx, r))
		d := int(clamp(float32(gtx.Dp(5))+w*float32(gtx.Dp(2)), float32(gtx.Dp(5)), float32(sz-gtx.Dp(10))))
		c := image.Rect((sz-d)/2, (sz-d)/2, (sz+d)/2, (sz+d)/2)
		paint.FillShape(gtx.Ops, cBorder, clip.Ellipse(c.Inset(-1)).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, col, clip.Ellipse(c).Op(gtx.Ops))
		if a.styleBtn.Hovered() {
			a.tooltip(gtx, "Colour & thickness", image.Pt(sz/2, sz+gtx.Dp(6)))
		}
		return D{Size: r.Max}
	})
}

func (a *App) stylePanel(gtx C) D {
	// The panel's own size (plan 17): a saved width/height in dp, or the
	// compact default — 380dp wide, height fitted to the content (capped).
	win := gtx.Constraints.Max
	maxW, maxH := win.X-gtx.Dp(20), win.Y-gtx.Dp(60)
	w := gtx.Dp(380)
	if a.panelDrag.styleW > 0 {
		w = gtx.Dp(unit.Dp(a.panelDrag.styleW))
	}
	w = max(gtx.Dp(260), min(w, maxW))
	gtx.Constraints.Max.X = w
	gtx.Constraints.Min.X = w
	gtx.Constraints.Max.Y = max(gtx.Dp(160), maxH)
	cv := a.cv
	// add takes section titles (strings, each starting a new section) and
	// the widgets under them.
	var sections [][]layout.Widget
	add := func(items ...any) {
		for _, it := range items {
			var w layout.Widget
			switch it := it.(type) {
			case string:
				s := it
				sections = append(sections, []layout.Widget{func(gtx C) D { return a.title(gtx, s) }})
				continue
			case layout.Widget:
				w = it
			case func(C) D:
				w = it
			}
			if len(sections) == 0 {
				sections = append(sections, nil)
			}
			sections[len(sections)-1] = append(sections[len(sections)-1], w)
		}
	}
	colors := func(pal []color.NRGBA, cur color.NRGBA) layout.Widget {
		return func(gtx C) D { return a.colorSection(gtx, pal, cur) }
	}

	switch cv.Tool {
	case canvas.Pen:
		add("PEN", a.penPreview, "COLOUR", colors(penPalette, cv.PenColor),
			func(gtx C) D { return a.slider(gtx, &a.penW, "Thickness", fmt.Sprintf("%.1f pt", cv.PenWidth)) },
			"LINE", a.lineStyleRow,
			"FEEL",
			func(gtx C) D {
				return a.slider(gtx, &a.sensF, "Pressure sensitivity", sensLabel(cv.Ink.Sensitivity))
			},
			func(gtx C) D {
				return a.slider(gtx, &a.smoothF, "Stabiliser", fmt.Sprintf("%.0f%%", cv.Ink.Smoothing*100))
			},
			func(gtx C) D { return a.toggle(gtx, &a.taperB, "Tapered ends") },
			func(gtx C) D { return a.toggle(gtx, &a.snapB, "Draw & hold to make shapes") },
			func(gtx C) D { return a.text(gtx, "Input: "+a.in.Mode(), cMuted, 12) },
			"PEN TYPE", a.penCards, // last: it fills the right-hand column
		)
	case canvas.Highlighter:
		add("HIGHLIGHTER", colors(hiPalette, cv.HighlighterColor),
			func(gtx C) D {
				return a.slider(gtx, &a.hiW, "Thickness", fmt.Sprintf("%.0f pt", cv.HighlighterWidth))
			},
			func(gtx C) D { return a.toggle(gtx, &a.snapB, "Hold to straighten") },
			func(gtx C) D { return a.toggle(gtx, &a.hlSnapB, "Snap to text") },
			func(gtx C) D {
				return a.text(gtx, "Snap to text: highlight along a line and it straightens to fit the words under it.", cMuted, 12)
			},
		)
	case canvas.Eraser:
		add("ERASER",
			func(gtx C) D {
				return flow(gtx,
					func(gtx C) D {
						return a.chip(gtx, &a.eraseModes[0], "Whole strokes", cv.EraserMode == canvas.EraseStroke)
					},
					func(gtx C) D {
						return a.chip(gtx, &a.eraseModes[1], "Precise", cv.EraserMode == canvas.ErasePartial)
					},
				)
			},
			func(gtx C) D { return a.slider(gtx, &a.erW, "Size", fmt.Sprintf("%.0f pt", cv.EraserRadius*2)) },
			// Plan 69: auto cancel after erasing — back to the tool used
			// before the eraser, whether a stroke or a text box was erased.
			func(gtx C) D { return a.toggle(gtx, &a.erRevertB, "Auto cancel after erasing") },
			func(gtx C) D {
				return a.text(gtx, "After erasing a stroke or a text, back to the tool before the eraser.", cMuted, 12)
			},
		)
	case canvas.Shape:
		add("SHAPE",
			func(gtx C) D {
				var cs []layout.Widget
				for i, k := range ink.Gallery {
					i, k := i, k
					cs = append(cs, func(gtx C) D { return a.shapeTile(gtx, &a.shapeKinds[i], k, a.cv.ShapeKind == k) })
				}
				return flow(gtx, cs...)
			},
			"OUTLINE", colors(penPalette, cv.PenColor),
			"FILL", a.fillSection,
			"LINE", a.lineStyleRow,
			func(gtx C) D { return a.slider(gtx, &a.penW, "Thickness", fmt.Sprintf("%.1f pt", cv.PenWidth)) },
		)
		if cv.ShapeKind.Polygonal() {
			add(func(gtx C) D {
				return a.slider(gtx, &a.shapeRound, "Corner roundness", fmt.Sprintf("%.0f%%", a.shapeRound.Value*100))
			})
		}
		add(func(gtx C) D { return a.toggle(gtx, &a.sketchB, "Hand-drawn look") },
			func(gtx C) D {
				return a.text(gtx, "The shape you just drew stays selected: these settings change it too, and its handles resize it. Shift = perfect square/circle. Double-click a shape to type inside it. Lines and arrows: drag the middle dot to bend.", cMuted, 12)
			},
		)
		if cv.HasSelection() {
			add("SIZE & POSITION")
			add(a.boxSection()...)
		}
	case canvas.Fill:
		add("FILL COLOUR", a.fillSection,
			func(gtx C) D {
				return a.text(gtx, "Tap inside any shape or closed loop — even hand-drawn — to fill it. Choose None to remove a fill.", cMuted, 12)
			},
		)
	case canvas.Text:
		add("FONT", a.fontRow(&a.panelFont, &a.boldBtn, &a.italicBtn),
			"COLOUR", colors(penPalette, cv.PenColor), "SIZE",
			func(gtx C) D {
				var cs []layout.Widget
				for i, s := range textSizes {
					i, s := i, s
					cs = append(cs, func(gtx C) D {
						_, _, _, cur, _ := cv.TextStyle()
						return a.chip(gtx, &a.textSizeBtns[i], strconv.Itoa(int(s)), cur == s)
					})
				}
				return flow(gtx, cs...)
			},
			func(gtx C) D {
				return a.text(gtx, "Click the page to type. Click existing text to edit it. Esc to finish.", cMuted, 12)
			},
		)
	case canvas.Select:
		st, hasSel := cv.SelectionStyle()
		if hasSel {
			add("STYLE")
			if st.Strokes {
				add(func(gtx C) D {
					return a.slider(gtx, &a.selW, "Thickness", fmt.Sprintf("%.1f pt", logMap(a.selW.Value, 0.2, 12)))
				})
			}
			if st.Rects {
				add(func(gtx C) D {
					return a.slider(gtx, &a.selRound, "Corner roundness", fmt.Sprintf("%.0f%%", a.selRound.Value*100))
				})
			}
			add(func(gtx C) D {
				return a.slider(gtx, &a.selOpacity, "Opacity", fmt.Sprintf("%.0f%%", (0.1+a.selOpacity.Value*0.9)*100))
			})
			if st.Strokes {
				add(func(gtx C) D { return a.toggle(gtx, &a.selSketchB, "Hand-drawn look") })
			}
			add(func(gtx C) D {
				label := tip("Group", actGroup)
				if cv.SelectionGrouped() {
					label = tip("Ungroup", actUngroup)
				}
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx C) D { return a.chip(gtx, &a.selGroup, label, cv.SelectionGrouped()) })
			})
			add("SIZE & POSITION")
			add(a.boxSection()...)
			if st.Shapes || st.Lines {
				add("CHANGE SHAPE", a.shapeSwap(st))
			}
			if st.Strokes {
				add("LINE", a.lineStyleRow)
			}
		}
		if n := cv.LockedCount(); n > 0 {
			add("LOCKED", func(gtx C) D {
				return a.chip(gtx, &a.unlockAll, fmt.Sprintf("Unlock all on this page (%d)", n), false)
			}, func(gtx C) D {
				return a.text(gtx, "Locked things can't be selected, moved, erased or edited. Tap one to unlock just that one.", cMuted, 12)
			})
		}
		outline := color.NRGBA{}
		if st.Strokes {
			outline = st.Color
		}
		add("OUTLINE COLOUR", colors(penPalette, outline),
			"FILL", a.fillSection, "SELECT",
			func(gtx C) D {
				how := "Draw around ink to select it, or tap one stroke."
				if a.arrowSel {
					how = "Click an object to select it, or drag a box around several."
				}
				return a.text(gtx, how+" Drag to move, corners to resize, sides to stretch.", cMuted, 12)
			},
			func(gtx C) D {
				return layout.Inset{Top: 8}.Layout(gtx, func(gtx C) D { return a.chip(gtx, &a.selectAll, "Select all on page  "+kb(kSC, "A").label(), false) })
			},
		)
	case canvas.Laser:
		add("LASER COLOUR", a.laserColourSection,
			"BEAM", a.laserBeamSection,
			"TRAIL", a.laserTrailSection,
			"PREVIEW", a.laserPreview,
			func(gtx C) D {
				return a.text(gtx, "Point things out while presenting or screen sharing. The trail fades away and is never saved.", cMuted, 12)
			})
	default:
		add("PAN", func(gtx C) D {
			return a.text(gtx, "Drag to move around. Hold Space with any tool to pan; "+modName()+"-scroll to zoom.", cMuted, 12)
		})
	}
	dims := card(gtx, func(gtx C) D {
		// Header heights are fixed; measure the sections to fit the height.
		headH := gtx.Dp(handleH) + gtx.Dp(34) // drag band + opacity row (approx; real height comes from layout)
		maxH := gtx.Constraints.Max.Y
		// Measure the content (sections) once to choose the panel height.
		rec := op.Record(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Constraints{Max: image.Pt(w, maxH)}
		cd := a.columns(cg, sections)
		rec.Stop()
		contentH := cd.Size.Y
		// Height: saved dp, or header + content (capped at 520dp), at
		// least 160dp.
		h := headH + contentH
		if a.panelDrag.styleH > 0 {
			h = gtx.Dp(unit.Dp(a.panelDrag.styleH))
		} else {
			h = min(h, gtx.Dp(520))
		}
		h = max(gtx.Dp(160), min(h, maxH))
		// Lay out with the chosen height: header rows fixed, then the
		// scrollable sections filling the rest.
		gtx.Constraints.Max.Y = h
		gtx.Constraints.Min.Y = h
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return a.styleHandle(gtx, gtx.Constraints.Max.X) }),
			layout.Rigid(func(gtx C) D { return a.panelOpacitySlider(gtx, &a.panelDrag.styleOpF, &a.panelDrag.styleOpacity) }),
			layout.Flexed(1, func(gtx C) D {
				return material.List(a.th, &a.styleList).Layout(gtx, 1, func(gtx C, _ int) D {
					return a.columns(gtx, sections)
				})
			}),
		)
	})
	return dims
}

// columns lays out panel sections in two columns, splitting them (in
// order, never inside a section) where the columns come out most even.
// A narrow panel keeps one column.
func (a *App) columns(gtx C, sections [][]layout.Widget) D {
	gap := gtx.Dp(22)
	cols := 2
	if gtx.Constraints.Max.X < gtx.Dp(520) || len(sections) < 2 {
		cols = 1
	}
	colW := (gtx.Constraints.Max.X - (cols-1)*gap) / cols
	type laid struct {
		call op.CallOp
		h    int
	}
	var ls []laid
	total := 0
	for _, sec := range sections {
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Max: image.Pt(colW, gtx.Constraints.Max.Y)}
		cgtx.Constraints.Min.X = colW
		m := op.Record(gtx.Ops)
		var ch []layout.FlexChild
		for _, w := range sec {
			ch = append(ch, layout.Rigid(func(gtx C) D { return layout.Inset{Bottom: 4}.Layout(gtx, w) }))
		}
		d := layout.Flex{Axis: layout.Vertical}.Layout(cgtx, ch...)
		ls = append(ls, laid{m.Stop(), d.Size.Y})
		total += d.Size.Y
	}
	split := len(ls)
	if cols == 2 {
		best, run := total, 0
		for k := 1; k < len(ls); k++ {
			run += ls[k-1].h
			if tall := max(run, total-run); tall < best {
				best, split = tall, k
			}
		}
	}
	place := func(from, to, x int) int {
		y := 0
		for _, l := range ls[from:to] {
			t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			l.call.Add(gtx.Ops)
			t.Pop()
			y += l.h
		}
		return y
	}
	h := place(0, split, 0)
	h = max(h, place(split, len(ls), colW+gap))
	return D{Size: image.Pt(gtx.Constraints.Max.X, h)}
}

// feedZoneLabel was removed in plan 67 together with the 25% auto feed zone
// slider: the feed now scans fixed 5% rows from the bottom edge.

func sensLabel(v float32) string {
	switch {
	case v < 0.3:
		return "Firm"
	case v < 0.7:
		return "Medium"
	}
	return "Light touch"
}

// penPreview draws a sample stroke with the current pen, pressure curve
// and style, using a pressure swell from light to firm and back.
func (a *App) penPreview(gtx C) D {
	w, h := gtx.Constraints.Max.X, gtx.Dp(64)
	paper := a.doc.Pages[a.cv.Current()].Background.Color
	paint.FillShape(gtx.Ops, paper, clip.UniformRRect(image.Rectangle{Max: image.Pt(w, h)}, gtx.Dp(10)).Op(gtx.Ops))
	e := ink.Engine{Cfg: a.cv.Ink, Style: a.cv.PenStyle, Base: a.cv.PenWidth}
	s := gtx.Metric.PxPerDp * 1.6 // pt -> px for the preview
	span := float32(w)/s - 24
	n := 60
	pt := func(i int) f32.Point {
		t := float64(i) / float64(n)
		return f32.Pt(12+span*float32(t), float32(h)/s/2+float32(9*math.Sin(t*2*math.Pi*1.5)))
	}
	press := func(i int) float32 {
		return float32(0.05 + 0.95*math.Pow(math.Sin(math.Pi*float64(i)/float64(n)), 1.2))
	}
	e.Begin(pt(0), press(0), true, 0)
	for i := 1; i <= n; i++ {
		e.Add(pt(i), press(i), 0.1, 0)
	}
	pts, ws := e.Finish(pt(n))
	col := a.cv.PenColor
	if document.IsDark(paper) == document.IsDark(col) {
		col = penPalette[map[bool]int{true: 1, false: 0}[document.IsDark(paper)]]
	}
	t := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(s, s))).Push(gtx.Ops)
	canvas.DrawStroke(gtx.Ops, &document.Stroke{Color: col, Width: a.cv.PenWidth, Points: pts, Widths: ws, Rainbow: a.cv.PenStyle == ink.Rainbow, Glitter: a.cv.PenStyle == ink.Glitter})
	t.Pop()
	return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx C) D { return D{Size: image.Pt(w, h)} })
}

func (a *App) selectionBar(gtx C) {
	if r, ok := a.cv.EditingRect(); ok {
		a.floatBar(gtx, r, a.formatBar)
		return
	}
	if r, ok := a.cv.CropRect(); ok {
		a.floatBar(gtx, r, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx C) D { return a.text(gtx, "Drag the handles to crop", cMuted, 13) })
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.chip(gtx, &a.cropCancel, "Cancel  Esc", false) })
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.chip(gtx, &a.cropDone, "Done  ↵", true) })
				}),
			)
		})
		return
	}
	if r, ok := a.cv.LockHintRect(); ok { // a locked object was tapped
		a.floatBar(gtx, r, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 6, Right: 4}.Layout(gtx, func(gtx C) D {
						sz := gtx.Dp(18)
						gLock(gtx, sz, cMuted)
						return D{Size: image.Pt(sz, sz)}
					})
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Right: 10}.Layout(gtx, func(gtx C) D { return a.text(gtx, "Locked", cMuted, 13) })
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.chip(gtx, &a.unlockOne, "Unlock", true) })
				}),
			)
		})
		return
	}
	r, ok := a.cv.SelectionBarRect()
	if !ok {
		a.selExporting = false
		a.panelDrag.bar, a.panelDrag.barOn = f32.Point{}, false
		return
	}
	// Plan 78: a Shift-dragged rectangle with nothing selected offers only
	// "Float window"; with a selection the bar is the usual one plus it.
	if a.cv.LassoRectOn() && !a.cv.HasSelection() {
		a.floatBar(gtx, r, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.selFloat, gFloat, false, "Float window") }),
			)
		})
		return
	}
	if a.selExporting {
		a.floatBar(gtx, r, func(gtx C) D {
			ch := []layout.FlexChild{
					layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.selExportBack, gLeft, false, "Back") }),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 4, Right: 8}.Layout(gtx, func(gtx C) D { return a.text(gtx, "Export selection", cMuted, 13) })
				}),
			}
			if clipboardImages {
				ch = append(ch, layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.chip(gtx, &a.selCopyPNG, "Copy as picture", true) })
				}))
			}
			ch = append(ch,
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.chip(gtx, &a.selPNG, "Save PNG…", !clipboardImages) })
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.chip(gtx, &a.selSVG, "Save SVG…", false) })
				}),
			)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
		})
		return
	}
	a.floatBar(gtx, r, func(gtx C) D {
		var ch []layout.FlexChild
		if a.cv.LassoRectOn() { // plan 78: pin exactly the rectangle drawn
			ch = append(ch, layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.selFloat, gFloat, false, "Float window") }))
		}
		if ok, header := a.cv.TableSelected(); ok { // a table: rows, columns, header
			chip := func(c *widget.Clickable, label string, on bool) layout.FlexChild {
				return layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.chip(gtx, c, label, on) })
				})
			}
			ch = append(ch, chip(&a.tblAddRow, "+ Row", false), chip(&a.tblAddCol, "+ Column", false),
				chip(&a.tblDelRow, "− Row", false), chip(&a.tblDelCol, "− Column", false),
				chip(&a.tblHeader, "Header", header), layout.Rigid(vsep))
		}
		if a.cv.SelectionAttr(plot.SpecAttr) != "" { // a graph: change its formulas
			ch = append(ch, layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.chip(gtx, &a.graphUI.edit, "Edit graph", true) })
			}), layout.Rigid(vsep))
		}
		ch = append(ch,
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.selDelete, gDelete, false, "Delete  Del") }),
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.selDup, gCopy, false, tip("Duplicate", actDuplicate)) }))
		if a.cv.CanCrop() {
			ch = append(ch, layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.selCrop, gCrop, false, "Crop image") }))
		}
		if a.cv.CanComfort() { // plan 76: eye-comfort veil on this picture
			ch = append(ch, layout.Rigid(func(gtx C) D {
				return a.iconBtn(gtx, &a.selComfort, gComfort, a.cv.ImageComfort(), "Eye comfort veil")
			}))
		}
		ch = append(ch, layout.Rigid(vsep),
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.selFront, gFront, false, tip("Bring to front", actFront)) }),
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.selBack, gBack, false, tip("Send to back", actBack)) }),
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.selLock, gLock, false, tip("Lock in place", actLock)) }),
			layout.Rigid(func(gtx C) D {
				return a.iconBtn(gtx, &a.selLink, gLink, a.cv.SelectionLink() != "", tip("Link", actLink))
			}),
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.selSticker, gStar, false, "Save as sticker") }),
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.selExport, gExport, false, "Export selection: PNG or SVG") }))
		st, _ := a.cv.SelectionStyle()
		if st.Strokes {
			// Lines and shapes: actions, then a row each for the outline,
			// the fill, and the corners & thickness.
			ch = append(ch, layout.Rigid(vsep), layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.chip(gtx, &a.boxUI.barMore, "More…", false) })
			}))
			return a.shapeBar(gtx, st, ch)
		}
		ch = append(ch, layout.Rigid(vsep))
		for i, c := range a.selPalette() {
			i, c := i, c
			ch = append(ch, layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 6, Left: 2}.Layout(gtx, func(gtx C) D { return a.swatch(gtx, &a.selColors[i], c, false) })
			}))
		}
		ch = append(ch, layout.Rigid(vsep), layout.Rigid(a.opacityBar))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
	})
}

// floatBar shows a pill just above r (or below it near the top edge).
// Its left end has a grab dot; dragging it moves the bar by a.panelDrag.bar.
// The bar is drawn a little see-through (a.panelDrag.barOpacity).
func (a *App) floatBar(gtx C, r image.Rectangle, w layout.Widget) {
	content := func(gtx C) D {
		return pill(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.handleBarDrag(gtx) }),
				layout.Rigid(w),
			)
		})
	}
	// Measure first, then draw it at the placed spot (so the pointer
	// handlers inside see their own frame).
	rec := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	dims := content(cgtx)
	rec.Stop()
	win := gtx.Constraints.Max
	// Where the bar would sit without a drag.
	bx := (r.Min.X+r.Max.X)/2 - dims.Size.X/2
	by := r.Min.Y - dims.Size.Y - gtx.Dp(10)
	if by < gtx.Dp(64) {
		by = r.Max.Y + gtx.Dp(44) // below, clear of the rotate knob and the + handle
	}
	bx = max(gtx.Dp(8), min(bx, win.X-dims.Size.X-gtx.Dp(8)))
	by = max(gtx.Dp(8), min(by, win.Y-dims.Size.Y-gtx.Dp(70)))
	// A dragged bar keeps its offset, kept inside the window.
	off := clampOffset(a.panelDrag.bar, f32.Pt(float32(bx), float32(by)), dims.Size, win)
	a.panelDrag.bar = off
	x, y := bx+int(off.X), by+int(off.Y)
	a.panelDrag.barRect = image.Rect(x, y, x+dims.Size.X, y+dims.Size.Y)
	a.panelDrag.barPos = image.Pt(x, y)
	t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	if al := a.panelDrag.alpha(false); al > 0 && al < 1 {
		o := paint.PushOpacity(gtx.Ops, al)
		content(gtx)
		o.Pop()
	} else {
		content(gtx)
	}
	t.Pop()
}

func (a *App) pagePill(gtx C) D { return pill(gtx, a.pageNav) }

// pageNav is the page pill's buttons: previous, which page, next, add.
func (a *App) pageNav(gtx C) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.pagePrev, gUp, false, "Previous page  PgUp") }),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 4, Right: 4}.Layout(gtx, func(gtx C) D {
				return a.text(gtx, fmt.Sprintf("%d / %d", a.cv.Current()+1, len(a.doc.Pages)), cText, 13)
			})
		}),
		layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.pageNext, gDown, false, "Next page  PgDn") }),
		layout.Rigid(vsep),
		layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.addPage, gAdd, false, "Add page") }),
	)
}

func (a *App) zoomPill(gtx C) D {
	return pill(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				col := cMuted
				if a.in.PressureSeen {
					col = cAccent
				}
				return layout.Inset{Left: 8, Right: 6}.Layout(gtx, func(gtx C) D { return a.text(gtx, a.in.Mode(), col, 12) })
			}),
			layout.Rigid(vsep),
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.zoomOut, gZoomOut, false, "Zoom out  "+kb(kSC, "-").label()) }),
			layout.Rigid(func(gtx C) D {
				return a.zoomPct.Layout(gtx, func(gtx C) D {
					d := layout.Inset{Left: 4, Right: 4, Top: 4, Bottom: 4}.Layout(gtx, func(gtx C) D {
						return a.text(gtx, fmt.Sprintf("%d%%", int(a.cv.Zoom*100+0.5)), cText, 13)
					})
					if a.zoomPct.Hovered() {
						a.tooltip(gtx, "Double-click: zoom 100→300%", image.Pt(d.Size.X/2, d.Size.Y+gtx.Dp(6)))
					}
					return d
				})
			}),
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.zoomIn, gZoomIn, false, "Zoom in  "+kb(kSC, "+").label()) }),
			layout.Rigid(func(gtx C) D {
				return a.iconBtn(gtx, &a.fit, gFit, false, tip("Fit width", actFitWidth)+" · "+kb(kSC, "0").label())
			}),
		)
	})
}

// ---- pages panel ----

// floating sizes a side panel to width w (dp) and the full available
// height, on a rounded surface.
func floating(gtx C, w unit.Dp) C {
	sz := image.Pt(gtx.Dp(w), gtx.Constraints.Max.Y)
	gtx.Constraints = layout.Exact(sz)
	surface(gtx, image.Rectangle{Max: sz}, gtx.Dp(14))
	return gtx
}

func (a *App) pagesPanel(gtx C) D {
	gtx = floating(gtx, 184)
	a.pageDragEvents(gtx)
	if len(a.thumbClicks) != len(a.doc.Pages) {
		a.thumbClicks = make([]widget.Clickable, len(a.doc.Pages))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 6, Left: 14, Right: 6, Bottom: 2}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return a.title(gtx, fmt.Sprintf("PAGES · %d", len(a.doc.Pages))) }),
					layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.pinPages, gPin, a.pagesPin, "Pin") }),
					layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.addPage, gAdd, false, "Add page") }),
					layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.closePages, gClose, false, "Close") }),
				)
			})
		}),
		layout.Flexed(1, func(gtx C) D {
			return material.List(a.th, &a.thumbs).Layout(gtx, len(a.doc.Pages), a.thumb)
		}),
	)
}

func (a *App) thumbBody(gtx C, i int) D {
	p := a.doc.Pages[i]
	current := i == a.cv.Current()
	// Every page's thumbnail is flush with the panel's edges: the 16/6 px
	// inset belongs to the card's padding, and its colour is the white the
	// user sees around a see-through minimap / the white margin around an
	// ordinary page's thumbnail (user, 18 Dec: "对所有尺寸都生效"). The inset
	// is kept only at the bottom (6 px) for the footer row (page number /
	// buttons).
	padX, padY := 0, 0 // the insets (plan 50: click -> page pt)
	inset := layout.Inset{Top: 0, Bottom: 6, Left: 0, Right: 0}
	return inset.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return a.thumbClicks[i].Layout(gtx, func(gtx C) D {
					b := gtx.Dp(3)
					tw := float32(gtx.Constraints.Max.X - 2*b)
					area := document.Rect{Max: f32.Pt(p.Width, p.Height)}
					if p.Infinite {
						// Plan 64: frame tight around the ink, but draw the page
						// opaque like every other size. The old 0.60 opacity let the
						// ring colour (cAccent = purple in the dark theme) show
						// through the whole thumbnail, tinting it purple. The panel
						// auto-hides now, so an opaque minimap no longer blocks ink.
						if cb, ok := p.ContentBounds(); ok {
							area = cb.Expand(0) // tight around the ink
						} else {
							area = document.Rect{Min: f32.Pt(p.Width/2-40, p.Height/2-40), Max: f32.Pt(p.Width/2+40, p.Height/2+40)}
						}
					}
					aw, ah := area.Max.X-area.Min.X, area.Max.Y-area.Min.Y
					s := tw / aw
					size := image.Pt(int(tw)+2*b, int(ah*s)+2*b)
					// Plan 50: remember what this thumbnail shows, so a click on
					// it can jump the page to that spot.
					if i < len(a.pageDrag.geom) {
						a.pageDrag.geom[i] = thumbGeom{area: area, scale: s, border: b, padX: padX, padY: padY}
					}
					ring := cBorder
					if current {
						ring = cAccent
					} else if a.thumbClicks[i].Hovered() {
						ring = cMuted
					}
					// Fill the box with the border colour first, then the page on
					// top of it inset by b: a thin outline around opaque paper —
					// never a solid white card showing around the minimap. Plan 64:
					// no PushOpacity layer, so the ring/outline colour can't bleed
					// through a see-through page and tint the whole thumbnail.
					paint.FillShape(gtx.Ops, ring, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(6)).Op(gtx.Ops))
					t := op.Affine(f32.AffineId().Offset(area.Min.Mul(-1)).Scale(f32.Point{}, f32.Pt(s, s)).Offset(f32.Pt(float32(b), float32(b)))).Push(gtx.Ops)
					cl := clip.Rect{Min: image.Pt(int(area.Min.X), int(area.Min.Y)), Max: image.Pt(int(area.Max.X), int(area.Max.Y))}.Push(gtx.Ops)
					a.cv.PageOps(p).Add(gtx.Ops)
					cl.Pop()
					t.Pop()
					// Plan 57 follow-up (19 Dec 14:58, static 20 Dec): the
					// current page's thumbnail carries a glow dot at the view
					// centre while the Pages minimap is out — where on the page
					// you are looking. It used to pulse (bright→dim, 2 s cycle)
					// and asked for a frame every 66 ms to keep animating; that
					// was the only steady power drain in the app. 20 Dec: draw
					// it statically at full brightness (v=1) and drop the
					// InvalidateCmd — the marker stays just as visible, now
					// zero extra frames. minimapPulseAt stays for its tests.
					if current && a.showPages {
						if _, pt, ok := a.cv.ViewCenter(); ok {
							if at, ok2 := minimapMarkerAt(thumbGeom{area: area, scale: s, border: b}, pt); ok2 {
								drawMinimapMarker(gtx, at, 1) // static, brightest
							}
						}
					}
					return D{Size: size}
				})
			}),
			layout.Rigid(func(gtx C) D {
				if !current {
					return layout.Inset{Top: 4}.Layout(gtx, func(gtx C) D { return a.text(gtx, strconv.Itoa(i+1), cMuted, 12) })
				}
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.smallBtn(gtx, &a.pageUp, gUp, "Move up") }),
						layout.Rigid(func(gtx C) D { return a.smallBtn(gtx, &a.pageDown, gDown, "Move down") }),
						layout.Rigid(func(gtx C) D { return a.smallBtn(gtx, &a.pageDup, gCopy, "Duplicate") }),
						layout.Rigid(func(gtx C) D { return a.smallBtn(gtx, &a.pageDel, gDelete, "Delete page") }),
					)
				})
			}),
		)
	})
}

func (a *App) smallBtn(gtx C, c *widget.Clickable, g glyph, tip string) D {
	return c.Layout(gtx, func(gtx C) D {
		sz := gtx.Dp(28)
		if c.Hovered() {
			paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: image.Pt(sz, sz)}, gtx.Dp(7)).Op(gtx.Ops))
			a.tooltip(gtx, tip, image.Pt(sz/2, sz+gtx.Dp(4)))
		}
		isz := gtx.Dp(16)
		t := op.Offset(image.Pt((sz-isz)/2, (sz-isz)/2)).Push(gtx.Ops)
		g(gtx, isz, cMuted)
		t.Pop()
		return D{Size: image.Pt(sz, sz)}
	})
}

// ---- page setup ----

func (a *App) setupPanel(gtx C) D {
	gtx = floating(gtx, 300)
	cur := a.doc.Pages[a.cv.Current()]
	title := func(s string) layout.Widget { return func(gtx C) D { return a.title(gtx, s) } }
	ws := []layout.Widget{
		func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					l := material.H6(a.th, i18n.T("Page setup"))
					l.Color = cText
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.pinSetup, gPin, a.setupPin, "Pin") }),
				layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.closeSetup, gClose, false, "Close") }),
			)
		},
		title("APPLY TO"),
		func(gtx C) D {
			return flow(gtx,
				func(gtx C) D { return a.chip(gtx, &a.scope[0], "This page", !a.allPages) },
				func(gtx C) D { return a.chip(gtx, &a.scope[1], "All pages", a.allPages) },
			)
		},
		title("PAPER"),
		func(gtx C) D {
			var tiles []layout.Widget
			for i, s := range document.Styles {
				i, s := i, s
				tiles = append(tiles, func(gtx C) D { return a.paperTile(gtx, &a.paperStyles[i], s, cur) })
			}
			return flow(gtx, tiles...)
		},
		title("BACKGROUND IMAGE"),
		func(gtx C) D {
			ws := []layout.Widget{func(gtx C) D { return a.chip(gtx, &a.bgImageBtn, "Choose image…", false) }}
			if cur.Background.Type == "pixmap" {
				ws = append(ws, func(gtx C) D { return a.chip(gtx, &a.bgRemoveBtn, "Remove", false) })
			}
			return flow(gtx, ws...)
		},
		func(gtx C) D {
			if cur.Background.Type != "pixmap" {
				return a.text(gtx, "Put a photo or design behind your writing. Set it as default below to use it for every new notebook.", cMuted, 12)
			}
			return a.slider(gtx, &a.softenF, "Soften", fmt.Sprintf("%.0f%%", cur.Background.Soften*100))
		},
		title("PAPER COLOUR"),
		func(gtx C) D {
			var cs []layout.Widget
			for i, pc := range paperPresets {
				i, pc := i, pc
				cs = append(cs, func(gtx C) D {
					d := a.swatch(gtx, &a.paperPresetBtns[i], pc.c, cur.Background.Color == pc.c)
					if a.paperPresetBtns[i].Hovered() {
						a.tooltip(gtx, pc.name, image.Pt(d.Size.X/2-gtx.Dp(3), d.Size.Y))
					}
					return d
				})
			}
			cs = append(cs, func(gtx C) D { return a.wheelButton(gtx, &a.customPaper, a.showPaperPicker) })
			return flow(gtx, cs...)
		},
		func(gtx C) D {
			if !a.showPaperPicker {
				return D{}
			}
			if a.paperOld == nil {
				a.paperPicker.Sync(cur.Background.Color)
			}
			return layout.Inset{Top: 4, Bottom: 8}.Layout(gtx, func(gtx C) D {
				d := a.paperPicker.Layout(gtx, a.th, false)
				if a.paperPicker.Changed || a.paperPicker.Committed {
					a.setPaperColor(a.paperPicker.Color(), a.paperPicker.Committed)
				}
				return d
			})
		},
		title("SIZE"),
		func(gtx C) D {
			var cs []layout.Widget
			for i, s := range document.PaperSizes {
				i, s := i, s
				active := (cur.Width == s.W && cur.Height == s.H) || (cur.Width == s.H && cur.Height == s.W)
				cs = append(cs, func(gtx C) D { return a.chip(gtx, &a.paperSizes[i], s.Name, active && !cur.Infinite) })
			}
			cs = append(cs, func(gtx C) D { return a.chip(gtx, &a.unlimitedBtn, "∞ Unlimited", cur.Infinite && !cur.Scroll) })
			// Plan 47: the long-scroll ("↕ Scroll") chip is off — the mode is
			// retired; existing scroll pages still open and draw (as an
			// unlimited page with its A4 dividers).
			return flow(gtx, cs...)
		},
		func(gtx C) D { // scroll pages (legacy): the A4 divider lines toggle
			if !cur.Scroll {
				return D{}
			}
			changed := a.scrollDivCk.Update(gtx)
			a.scrollDivCk.Value = a.cv.ShowDividers
			dims := a.toggle(gtx, &a.scrollDivCk, "A4 dividers")
			if changed {
				a.cv.ShowDividers = !a.cv.ShowDividers
				a.saveSettings()
			}
			return dims
		},
		func(gtx C) D { // PDF-only: note margin on both sides, 0–100% of the PDF's width
			if cur.Background.Type != "pdf" {
				return D{}
			}
			return a.slider(gtx, &a.pdfMarginF, "Note margin", fmt.Sprintf("%.0f%%", cur.Background.PDFMargin*100))
		},
		func(gtx C) D { // PDF-only: eye-comfort veil strength (plan 76)
			if cur.Background.Type != "pdf" {
				return D{}
			}
			return a.slider(gtx, &a.comfortStrengthF, "Eye comfort strength", fmt.Sprintf("%.0f%%", a.cfg.ComfortStrengthFrac()*100))
		},
		func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.field(gtx, &a.customW, "W") }),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 4, Right: 4}.Layout(gtx, func(gtx C) D { return a.text(gtx, "×", cMuted, 13) })
				}),
				layout.Rigid(func(gtx C) D { return a.field(gtx, &a.customH, "H") }),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 6, Right: 8}.Layout(gtx, func(gtx C) D { return a.text(gtx, "mm", cMuted, 13) })
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.chip(gtx, &a.customApply, "Apply", false) })
				}),
			)
		},
		title("ORIENTATION"),
		func(gtx C) D {
			land := cur.Width > cur.Height
			return flow(gtx,
				func(gtx C) D { return a.chip(gtx, &a.orient[0], "Portrait", !land) },
				func(gtx C) D { return a.chip(gtx, &a.orient[1], "Landscape", land) },
			)
		},
		func(gtx C) D {
			return layout.Inset{Top: 10}.Layout(gtx, func(gtx C) D {
				if cur.Scroll {
					return a.text(gtx, "Current: continuous scroll. A4 width, grows downwards; exports as A4 pages.", cMuted, 12)
				}
				if cur.Infinite {
					return a.text(gtx, "Current: unlimited canvas. It grows as you draw; export crops to what's drawn.", cMuted, 12)
				}
				return a.text(gtx, fmt.Sprintf("Current: %.0f × %.0f mm. New pages copy the current page.", cur.Width*25.4/72, cur.Height*25.4/72), cMuted, 12)
			})
		},
		title("NEW NOTEBOOKS"),
		func(gtx C) D { return a.text(gtx, "Default page: "+a.defaultSummary(), cText, 13) },
		func(gtx C) D {
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx C) D {
				return flow(gtx,
					func(gtx C) D { return a.chip(gtx, &a.setDefault, "Use this page as default", false) },
					func(gtx C) D { return a.chip(gtx, &a.resetDefault, "Reset", false) },
				)
			})
		},
		func(gtx C) D {
			return a.text(gtx, "xynote opens with this page whenever you start without a document (and for "+keyLabel(actNew)+").", cMuted, 12)
		},
	}
	return layout.Inset{Top: 8, Left: 16, Right: 12, Bottom: 12}.Layout(gtx, func(gtx C) D {
		return material.List(a.th, &a.setupList).Layout(gtx, len(ws), func(gtx C, i int) D { return ws[i](gtx) })
	})
}

func (a *App) field(gtx C, e *widget.Editor, hint string) D {
	w := gtx.Dp(56)
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 6, Bottom: 6, Left: 8, Right: 8}.Layout(gtx, func(gtx C) D {
		ed := material.Editor(a.th, e, hint)
		ed.Color, ed.HintColor, ed.TextSize = cText, cMuted, unit.Sp(13)
		return ed.Layout(gtx)
	})
	call := m.Stop()
	paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(7)).Op(gtx.Ops))
	call.Add(gtx.Ops)
	return dims
}

// paperTile is a mini preview of a ruling style.
func (a *App) paperTile(gtx C, c *widget.Clickable, s document.Style, cur *document.Page) D {
	return layout.Inset{Right: 8, Bottom: 8}.Layout(gtx, func(gtx C) D {
		return c.Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					tw, th := gtx.Dp(44), gtx.Dp(58)
					r := image.Rectangle{Max: image.Pt(tw, th)}
					ring := cBorder
					if cur.Background.Style == s && cur.Preset() == "" {
						ring = cAccent
					} else if c.Hovered() {
						ring = cMuted
					}
					paint.FillShape(gtx.Ops, ring, clip.UniformRRect(r, gtx.Dp(6)).Op(gtx.Ops))
					in := r.Inset(gtx.Dp(2))
					paper := cur.Background.Color
					paint.FillShape(gtx.Ops, paper, clip.UniformRRect(in, gtx.Dp(4)).Op(gtx.Ops))
					// Plan 51: Ruled/Lined previews use the same soft grey as the page.
					line := color.NRGBA{0xbd, 0xbd, 0xbd, 0xb0}
					if document.IsDark(paper) {
						line = color.NRGBA{0x6a, 0x6a, 0x6e, 0xb0}
					}
					step := gtx.Dp(6)
					px := max(1, gtx.Dp(0.75))
					switch s {
					case document.StyleRuled, document.StyleLined:
						for y := in.Min.Y + step*2; y < in.Max.Y-2; y += step {
							paint.FillShape(gtx.Ops, line, clip.Rect{Min: image.Pt(in.Min.X+2, y), Max: image.Pt(in.Max.X-2, y+px)}.Op())
						}
						if s == document.StyleLined {
							x := in.Min.X + gtx.Dp(8)
							paint.FillShape(gtx.Ops, document.MarginColor, clip.Rect{Min: image.Pt(x, in.Min.Y+2), Max: image.Pt(x+px, in.Max.Y-2)}.Op())
						}
					case document.StyleGraph:
						for y := in.Min.Y + step; y < in.Max.Y-1; y += step {
							paint.FillShape(gtx.Ops, line, clip.Rect{Min: image.Pt(in.Min.X+1, y), Max: image.Pt(in.Max.X-1, y+px)}.Op())
						}
						for x := in.Min.X + step; x < in.Max.X-1; x += step {
							paint.FillShape(gtx.Ops, line, clip.Rect{Min: image.Pt(x, in.Min.Y+1), Max: image.Pt(x+px, in.Max.Y-1)}.Op())
						}
					case document.StyleDotted:
						d := max(2, gtx.Dp(1.6))
						for y := in.Min.Y + step; y < in.Max.Y-1; y += step {
							for x := in.Min.X + step; x < in.Max.X-1; x += step {
								paint.FillShape(gtx.Ops, line, clip.Ellipse(image.Rect(x-d/2, y-d/2, x+d/2+1, y+d/2+1)).Op(gtx.Ops))
							}
						}
					}
					return D{Size: r.Max}
				}),
				layout.Rigid(func(gtx C) D {
					names := map[document.Style]string{document.StylePlain: "Plain", document.StyleRuled: "Ruled",
						document.StyleLined: "Lined", document.StyleGraph: "Grid", document.StyleDotted: "Dots"}
					return layout.Inset{Top: 3}.Layout(gtx, func(gtx C) D { return a.text(gtx, names[s], cMuted, 11) })
				}),
			)
		})
	})
}

// ---- menu & help ----

func (a *App) overlayBackdrop(gtx C, dim bool) {
	a.backdrop.Layout(gtx, func(gtx C) D {
		if dim {
			paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x70}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		}
		return D{Size: gtx.Constraints.Max}
	})
}

func (a *App) menu(gtx C) {
	a.overlayBackdrop(gtx, false)
	full := gtx.Constraints.Max
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = gtx.Dp(300)
	gtx.Constraints.Max.Y = full.Y - gtx.Dp(80)
	// Measure, then place the menu just above the ☰ button (bottom-left).
	m := op.Record(gtx.Ops)
	dims := a.menuCard(gtx)
	call := m.Stop()
	y := full.Y - dims.Size.Y - gtx.Dp(62)
	if a.home {
		y = gtx.Dp(70)
	}
	defer op.Offset(image.Pt(gtx.Dp(10), max(gtx.Dp(10), y))).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func (a *App) menuCard(gtx C) D {
	items := []struct {
		g          glyph
		label, key string
	}{
		{gHome, "Home · all notebooks", keyLabel(actHome)}, {gAdd, "New notebook", keyLabel(actNew)}, {gWindow, "New window", keyLabel(actNewWindow)}, {gAccount, "New window for another account", ""}, {iconGlyph(iconsFolder), "Open…", keyLabel(actOpen)}, {gPDF, "Annotate a PDF…", ""}, {iconGlyph(iconsSave), "Save", keyLabel(actSave)},
		{iconGlyph(iconsSave), "Save as…", keyLabel(actSaveAs)}, {gImage, "Insert image…", pasteHint()},
		{gPDF, "Insert PDF pages after this one…", ""}, {gImage, "Insert picture as a new page…", ""}, {gExport, "Export as PDF…", keyLabel(actExport)},
		{gExport, "Export page as PNG…", ""}, {gHelp, "Keyboard shortcuts", keyLabel(actHelp)}, {gHelp, "Take the tour", ""},
		{gSearch, "Search everything…", keyLabel(actPalette)},
	}
	return card(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		ch := []layout.FlexChild{}
		for i, it := range items {
			i, it := i, it
			if !menuItemShown(i) {
				continue
			}
			ch = append(ch, layout.Rigid(func(gtx C) D { return a.menuRow(gtx, &a.menuItems[i], it.g, it.label, it.key) }))
		}
		ch = append(ch,
			layout.Rigid(func(gtx C) D { return a.menuRow(gtx, &a.menuSettings, gSettings, "Settings", keyLabel(actSettings)) }),
			layout.Rigid(func(gtx C) D {
				if touchUI { // a tablet: the notebooks are kept in the app, no folder to show
					return D{}
				}
				return layout.Inset{Left: 8, Top: 6}.Layout(gtx, func(gtx C) D { return a.title(gtx, "SAVE FOLDER") })
			}),
			layout.Rigid(func(gtx C) D {
				if touchUI {
					return D{}
				}
				return a.menuRow(gtx, &a.saveFolderBtn, iconGlyph(iconsFolder), shortPath(a.cfg.Dir()), "Change…")
			}),
			layout.Rigid(func(gtx C) D {
				if touchUI {
					return D{}
				}
				return a.menuRow(gtx, &a.revealFolderBtn, gWindow, "Show save folder", "")
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 8, Top: 6}.Layout(gtx, func(gtx C) D { return a.title(gtx, "DOT! "+update.Version) })
			}),
			layout.Rigid(func(gtx C) D {
				if rel, ok := newerRelease(); ok {
					return a.menuRow(gtx, &a.getUpdBtn, updateGlyph(rel), updateLabel(rel, "Get xynote "+rel.Version+updateSize(rel)), "new")
				}
				return a.menuRow(gtx, &a.checkUpdBtn, iconGlyph(icons.ActionAutorenew), "Check for updates", "")
			}),
			layout.Rigid(func(gtx C) D {
				state := "On"
				if a.cfg.NoUpdateCheck {
					state = "Off"
				}
				return a.menuRow(gtx, &a.autoUpdBtn, gSetup, "Check automatically, daily", state)
			}),
		)
		if len(a.cfg.Recent) > 0 {
			ch = append(ch, layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 8, Top: 6}.Layout(gtx, func(gtx C) D { return a.title(gtx, "RECENT") })
			}))
			for i, p := range a.cfg.Recent {
				if i >= 5 { // plan 75 follow-up (20 Dec): was 4
					break
				}
				i, p := i, p
				ch = append(ch, layout.Rigid(func(gtx C) D {
					return a.menuRow(gtx, &a.recent[i], gPages, filepath.Base(p), "")
				}))
			}
		}
		// The list may be taller than the screen (recent list + all the
		// items): it always scrolls, on a tablet or a desktop window, and
		// shows a slim scrollbar (plan 59).
		a.menuList.Axis = layout.Vertical
		return a.scroll(&a.menuList).Layout(gtx, 1, func(gtx C, _ int) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
		})
	})
}

func (a *App) menuRow(gtx C, c *widget.Clickable, g glyph, label, key string) D {
	return c.Layout(gtx, func(gtx C) D {
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					sz := gtx.Dp(18)
					g(gtx, sz, cMuted)
					return D{Size: image.Pt(sz, sz)}
				}),
				layout.Flexed(1, func(gtx C) D {
					return layout.Inset{Left: 12}.Layout(gtx, func(gtx C) D { return a.text(gtx, label, cText, 14) })
				}),
				layout.Rigid(func(gtx C) D { return a.text(gtx, key, cMuted, 12) }),
			)
		})
		call := m.Stop()
		if c.Hovered() {
			paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(8)).Op(gtx.Ops))
		}
		call.Add(gtx.Ops)
		return dims
	})
}

func (a *App) defaultSummary() string {
	dp := a.cfg.DefaultPage
	if dp.W == 0 {
		return "A4 · Lined · White"
	}
	if dp.ImagePath != "" {
		dp.Style = "image"
	}
	size := fmt.Sprintf("%.0f×%.0f mm", dp.W*25.4/72, dp.H*25.4/72)
	if dp.Infinite {
		size = "Unlimited"
	}
	if dp.Scroll {
		size = "Scroll"
	}
	for _, ps := range document.PaperSizes {
		if (ps.W == dp.W && ps.H == dp.H) || (ps.W == dp.H && ps.H == dp.W) {
			size = ps.Name
		}
	}
	if dp.W > dp.H {
		size += " landscape"
	}
	col := hexString(color.NRGBA{dp.Color[0], dp.Color[1], dp.Color[2], 0xff})
	for _, pp := range paperPresets {
		if pp.c == (color.NRGBA{dp.Color[0], dp.Color[1], dp.Color[2], dp.Color[3]}) {
			col = pp.name
		}
	}
	style := dp.Style
	if style != "" {
		style = string(style[0]-32) + style[1:]
	}
	return size + " · " + style + " · " + col
}

// fontDrop is a font-family dropdown.
type fontDrop struct {
	btn   widget.Clickable
	open  bool
	items [16]widget.Clickable
	list  widget.List
}

// fontRow: a font dropdown (each font previewed in itself) and B / I.
func (a *App) fontRow(dd *fontDrop, bold, italic *widget.Clickable) layout.Widget {
	return func(gtx C) D {
		fam, b, i, _, _ := a.cv.TextStyle()
		ws := []layout.Widget{func(gtx C) D { return a.fontDropdown(gtx, dd, fam) }}
		ws = append(ws,
			func(gtx C) D { return a.fontChip(gtx, bold, "B", canvas.GioFont(fam, true, false), b) },
			func(gtx C) D { return a.fontChip(gtx, italic, "I", canvas.GioFont(fam, false, true), i) },
		)
		return flow(gtx, ws...)
	}
}

// fontChip is a chip whose label is drawn in the font it stands for.
func (a *App) fontChip(gtx C, c *widget.Clickable, label string, f font.Font, active bool) D {
	return layout.Inset{Right: 6, Bottom: 6}.Layout(gtx, func(gtx C) D {
		return c.Layout(gtx, func(gtx C) D {
			l := material.Body2(a.th, label)
			l.Font, l.TextSize, l.Color = f, unit.Sp(15), cText
			bg := cSurface2
			if active {
				bg, l.Color = cAccent, cWhite
			} else if c.Hovered() {
				bg = cBorder
			}
			m := op.Record(gtx.Ops)
			gtx.Constraints.Min = image.Point{}
			dims := layout.Inset{Top: 4, Bottom: 4, Left: 11, Right: 11}.Layout(gtx, l.Layout)
			call := m.Stop()
			paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(8)).Op(gtx.Ops))
			call.Add(gtx.Ops)
			return dims
		})
	})
}

// formatBar floats above the text being typed: font, bold, italic, size,
// colour — everything one click away while writing.
func (a *App) formatBar(gtx C) D {
	_, _, _, size, col := a.cv.TextStyle()
	ch := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 6, Left: 4}.Layout(gtx, a.fontRow(&a.fmtFont, &a.fmtBold, &a.fmtItalic))
		}),
		layout.Rigid(vsep),
		layout.Rigid(func(gtx C) D {
			return a.iconBtn(gtx, &a.fmtList, gBullets, false, "Bullet list  (- at a line's start)")
		}),
		layout.Rigid(func(gtx C) D {
			return a.iconBtn(gtx, &a.fmtTask, gTasks, false, "Checklist  ([ ] at a line's start; tap a box to tick it)")
		}),
		layout.Rigid(vsep),
		layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.fmtSmaller, gZoomOut, false, "Smaller") }),
		layout.Rigid(func(gtx C) D { return a.text(gtx, strconv.Itoa(int(size)), cText, 13) }),
		layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &a.fmtBigger, gZoomIn, false, "Bigger") }),
		layout.Rigid(vsep),
	}
	for i, c := range a.selPalette()[:len(a.fmtColors)] {
		i, c := i, c
		ch = append(ch, layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 6, Left: 2}.Layout(gtx, func(gtx C) D { return a.swatch(gtx, &a.fmtColors[i], c, c == col) })
		}))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
}

// shapeTile is a gallery button that previews the shape it makes.
func (a *App) shapeTile(gtx C, c *widget.Clickable, k ink.Shape, active bool) D {
	return layout.Inset{Right: 6, Bottom: 6}.Layout(gtx, func(gtx C) D {
		return c.Layout(gtx, func(gtx C) D {
			sz := gtx.Dp(40)
			r := image.Rectangle{Max: image.Pt(sz, sz)}
			bg := cSurface2
			if active {
				bg = cAccent
			} else if c.Hovered() {
				bg = cBorder
			}
			paint.FillShape(gtx.Ops, bg, clip.UniformRRect(r, gtx.Dp(8)).Op(gtx.Ops))
			m := float32(gtx.Dp(9))
			col := cText
			if active {
				col = cWhite
			}
			st := &document.Stroke{Color: col, Width: float32(gtx.Dp(1.6)),
				Points: ink.Build(k, f32.Pt(m, m), f32.Pt(float32(sz)-m, float32(sz)-m))}
			if k.Closed() && a.cv.FillColor.A > 0 {
				st.Fill = a.cv.FillColor
			}
			canvas.DrawStroke(gtx.Ops, st)
			if c.Hovered() {
				a.tooltip(gtx, ink.ShapeNames[k], image.Pt(sz/2, sz+gtx.Dp(4)))
			}
			return D{Size: r.Max}
		})
	})
}

var lineStyles = []struct{ name, style string }{{"Solid", ""}, {"Dashed", "dash"}, {"Dotted", "dot"}, {"Dash-dot", "dashdot"}}

// lineStyleRow: tiles that show each pattern.
func (a *App) lineStyleRow(gtx C) D {
	var ws []layout.Widget
	for i, ls := range lineStyles {
		i, ls := i, ls
		ws = append(ws, func(gtx C) D {
			return layout.Inset{Right: 6, Bottom: 6}.Layout(gtx, func(gtx C) D {
				return a.lineStyles[i].Layout(gtx, func(gtx C) D {
					w, h := gtx.Dp(62), gtx.Dp(30)
					r := image.Rectangle{Max: image.Pt(w, h)}
					active := a.lineStyleNow() == ls.style
					bg, col := cSurface2, cText
					if active {
						bg, col = cAccent, cWhite
					} else if a.lineStyles[i].Hovered() {
						bg = cBorder
					}
					paint.FillShape(gtx.Ops, bg, clip.UniformRRect(r, gtx.Dp(8)).Op(gtx.Ops))
					y, m := float32(h)/2, float32(gtx.Dp(10))
					canvas.DrawStroke(gtx.Ops, &document.Stroke{Color: col, Width: float32(gtx.Dp(2)), Style: ls.style,
						Points: []f32.Point{f32.Pt(m, y), f32.Pt(float32(w)-m, y)}})
					if a.lineStyles[i].Hovered() {
						a.tooltip(gtx, ls.name, image.Pt(w/2, h+gtx.Dp(4)))
					}
					return D{Size: r.Max}
				})
			})
		})
	}
	return flow(gtx, ws...)
}

// fillSection: None, palette, colour wheel and opacity for fills. With
// the Select tool it fills the selected shapes; otherwise it sets the
// fill for new shapes and the Fill tool.
func (a *App) fillSection(gtx C) D {
	cur := a.cv.FillColor
	sel := a.cv.Tool == canvas.Select
	// known: what's showing is the real fill (with the Select tool, that
	// of the selected shapes, if any have an inside).
	known := !sel
	if sel {
		st, _ := a.cv.SelectionStyle()
		cur, known = st.Fill, st.Fills
	}
	solid := cur
	solid.A = 0xff
	if known && cur.A > 0 {
		a.fillPicker.Sync(solid)
	}
	ws := []layout.Widget{func(gtx C) D { return a.chip(gtx, &a.fillNone, "None", known && cur.A == 0) }}
	for i, c := range penPalette {
		i, c := i, c
		ws = append(ws, func(gtx C) D { return a.swatch(gtx, &a.fillColors[i], c, known && cur.A > 0 && c == solid) })
	}
	ws = append(ws, func(gtx C) D { return a.wheelButton(gtx, &a.customFill, a.showFillPicker) })
	ch := []layout.FlexChild{layout.Rigid(func(gtx C) D { return flow(gtx, ws...) })}
	if known && cur.A > 0 {
		ch = append(ch, layout.Rigid(func(gtx C) D {
			if sel {
				return a.selFillOpacity(gtx)
			}
			return a.slider(gtx, &a.fillOpacity, "Fill opacity", fmt.Sprintf("%.0f%%", float32(cur.A)/2.55))
		}))
	}
	if a.showFillPicker {
		ch = append(ch, layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx C) D {
				d := a.fillPicker.Layout(gtx, a.th, false)
				if a.fillPicker.Changed || a.fillPicker.Committed {
					a.applyFill(a.fillPicker.Color(), a.fillPicker.Committed)
				}
				return d
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
}

// menuPill: the dot! logo, bottom-left, with no background; it opens
// the menu.
func (a *App) menuPill(gtx C) D {
	return a.menuBtn.Layout(gtx, func(gtx C) D {
		sz := gtx.Dp(40)
		if a.menuBtn.Hovered() || a.showMenu {
			sz = gtx.Dp(44) // a gentle grow instead of a backdrop
		}
		box := gtx.Dp(44)
		t := op.Offset(image.Pt((box-sz)/2, (box-sz)/2)).Push(gtx.Ops)
		logoMarkOutlined(gtx, sz)
		t.Pop()
		if a.menuBtn.Hovered() && !a.showMenu {
			a.tooltip(gtx, "Menu", image.Pt(box/2, -gtx.Dp(30)))
		}
		a.savePulse(gtx, image.Pt(box-gtx.Dp(5), gtx.Dp(5))) // just saved
		return D{Size: image.Pt(box, box)}
	})
}

// fontDropdown shows the current font; clicking opens a menu of every
// font, each written in its own typeface. The menu is drawn on top of
// everything (op.Defer) so it can overflow its bar.
func (a *App) fontDropdown(gtx C, dd *fontDrop, cur string) D {
	d := layout.Inset{Right: 6, Bottom: 6}.Layout(gtx, func(gtx C) D {
		return dd.btn.Layout(gtx, func(gtx C) D {
			m := op.Record(gtx.Ops)
			dims := layout.Inset{Top: 4, Bottom: 4, Left: 12, Right: 8}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Dp(104)
						gtx.Constraints.Max.X = gtx.Dp(130)
						l := material.Body2(a.th, cur)
						l.Font, l.TextSize, l.Color, l.MaxLines = canvas.GioFont(cur, false, false), unit.Sp(15), cText, 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D {
						sz := gtx.Dp(18)
						gChevron(gtx, sz, cMuted)
						return D{Size: image.Pt(sz, sz)}
					}),
				)
			})
			call := m.Stop()
			bg := cSurface2
			if dd.open || dd.btn.Hovered() {
				bg = cBorder
			}
			paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(8)).Op(gtx.Ops))
			call.Add(gtx.Ops)
			return dims
		})
	})
	if dd.open {
		m := op.Record(gtx.Ops)
		t := op.Offset(image.Pt(0, d.Size.Y)).Push(gtx.Ops)
		a.fontMenu(gtx, dd, cur)
		t.Pop()
		op.Defer(gtx.Ops, m.Stop())
	}
	return d
}

func (a *App) fontMenu(gtx C, dd *fontDrop, cur string) D {
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = gtx.Dp(290)
	return card(gtx, func(gtx C) D {
		var rows []layout.FlexChild
		for k, f := range canvas.Families {
			k, f := k, f
			if k == 3 { // built-ins, then handwriting
				rows = append(rows, layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 4, Left: 8}.Layout(gtx, func(gtx C) D { return a.title(gtx, "HANDWRITING") })
				}))
			}
			rows = append(rows, layout.Rigid(func(gtx C) D {
				return dd.items[k].Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					m := op.Record(gtx.Ops)
					dims := layout.Inset{Top: 6, Bottom: 6, Left: 10, Right: 10}.Layout(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D {
								l := material.Body1(a.th, f.Name)
								l.Font, l.TextSize, l.Color = canvas.GioFont(f.Name, false, false), unit.Sp(19), cText
								return l.Layout(gtx)
							}),
							layout.Rigid(func(gtx C) D { return a.text(gtx, f.Hint, cMuted, 11) }),
						)
					})
					call := m.Stop()
					r := image.Rectangle{Max: dims.Size}
					switch {
					case f.Name == cur:
						paint.FillShape(gtx.Ops, color.NRGBA{cAccent.R, cAccent.G, cAccent.B, 0x55}, clip.UniformRRect(r, gtx.Dp(8)).Op(gtx.Ops))
					case dd.items[k].Hovered():
						paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(r, gtx.Dp(8)).Op(gtx.Ops))
					}
					call.Add(gtx.Ops)
					return dims
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

// menuItemShown: whether the ☰ menu has its item i (see menuCard). A tablet
// has no windows or keyboard, and the last item (search) is only on a
// tablet, where there's no menu bar to find things in.
func menuItemShown(i int) bool {
	switch i {
	case 2, 3, 13: // new window, new window for another account, keyboard shortcuts
		return !touchUI
	case 15: // search everything
		return touchUI
	}
	return true
}

// pasteHint is the ☰ menu's reminder that an image can be pasted (none on
// a tablet: no keyboard).
func pasteHint() string {
	if touchUI {
		return ""
	}
	return "or " + kb(kSC, "V").label()
}

// cornersPill is a tablet's show / hide button for the buttons in a
// notebook's corners (the page, zoom and actions): on a desktop they come
// up when the pointer is near, but a tablet has no hover. Hidden, the page
// is clear for writing; the choice is kept (Keep buttons in view).
func (a *App) cornersPill(gtx C) D {
	g, tipText := iconGlyph(icons.ActionVisibility), "Show the page, zoom and undo buttons"
	if a.cfg.KeepButtons {
		g, tipText = iconGlyph(icons.ActionVisibilityOff), "Hide the buttons"
	}
	eye := func(gtx C) D { return a.iconBtn(gtx, &a.cornersBtn, g, false, tipText) }
	if !a.cfg.KeepButtons {
		return pill(gtx, eye)
	}
	// Shown: the page buttons join it, one pill instead of two.
	return pill(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(eye), layout.Rigid(vsep), layout.Rigid(a.pageNav))
	})
}

// tabletRail is a tablet's top buttons when they don't fit beside the tools
// (portrait): a slim column at the right edge, undo and redo first, then
// the page's actions, covering only the page's margin.
func (a *App) tabletRail(gtx C) D {
	return pill(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return a.undoButtonsOn(gtx, layout.Vertical) }),
			layout.Rigid(hsep),
			layout.Rigid(func(gtx C) D { return a.pageButtonsOn(gtx, layout.Vertical) }),
		)
	})
}

// setLaserPreset applies the i-th laser preset and saves it. It only ever
// writes cv.LaserColor — never the pen colour.
func (a *App) setLaserPreset(i int) {
	if i < 0 || i >= len(laserPalette) {
		return
	}
	a.cv.LaserColor = laserPalette[i]
	a.saveSettings()
}

// laserColourSection: the six presets, a custom wheel (its own picker, so it
// never writes to the pen colour) and the custom colour while open.
func (a *App) laserColourSection(gtx C) D {
	if a.laserPicker == nil { // tests build App without New
		a.laserPicker = newColorPicker()
	}
	cur := a.cv.LaserColor
	if cur.A == 0 {
		cur = laserPalette[0]
	}
	cur.A = 0xff
	a.laserPicker.Sync(cur)
	var sw []layout.Widget
	for i, c := range laserPalette {
		i, c := i, c
		cc := c
		cc.A = 0xff
		sw = append(sw, func(gtx C) D {
			return a.swatch(gtx, &a.laserColors[i], c, cc == cur)
		})
	}
	sw = append(sw, func(gtx C) D { return a.wheelButton(gtx, &a.laserCustom, a.showLaserPicker) })
	for i := range laserPalette {
		if a.laserColors[i].Clicked(gtx) {
			a.setLaserPreset(i)
		}
	}
	if a.laserCustom.Clicked(gtx) {
		a.showLaserPicker = !a.showLaserPicker
	}
	ch := []layout.FlexChild{layout.Rigid(func(gtx C) D { return flow(gtx, sw...) })}
	if a.showLaserPicker {
		ch = append(ch, layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx C) D {
				d := a.laserPicker.Layout(gtx, a.th, false)
				if a.laserPicker.Changed || a.laserPicker.Committed {
					a.cv.LaserColor = a.laserPicker.Color()
					if a.laserPicker.Committed {
						a.saveSettings()
					}
				}
				return d
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
}

// laserBeamSection: core width (1–8 pt) and glow strength (0–150%). The
// sliders' values are synced to the canvas in handleClicks (like penW).
func (a *App) laserBeamSection(gtx C) D {
	width, glow := a.cv.LaserWidth, a.cv.LaserGlow
	if width <= 0 {
		width = 3
	}
	if glow <= 0 {
		glow = 1
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return a.slider(gtx, &a.laserWidth, "Core width", fmt.Sprintf("%.1f pt", width))
		}),
		layout.Rigid(func(gtx C) D {
			return a.slider(gtx, &a.laserGlow, "Glow", fmt.Sprintf("%.0f%%", glow*100))
		}),
	)
}

// laserTrailPresets are the three trail lengths: short, medium, long.
var laserTrailPresets = [...]struct {
	hold, fade time.Duration
	label      string
}{
	{200 * time.Millisecond, 300 * time.Millisecond, "Short"},
	{500 * time.Millisecond, 700 * time.Millisecond, "Medium"},
	{1000 * time.Millisecond, 900 * time.Millisecond, "Long"},
}

// laserTrailSection: three trail-length presets as chips.
func (a *App) laserTrailSection(gtx C) D {
	hold, fade := a.cv.LaserHold, a.cv.LaserFade
	if hold <= 0 {
		hold, fade = 500*time.Millisecond, 700*time.Millisecond
	}
	if fade <= 0 {
		fade = 700 * time.Millisecond
	}
	active := -1
	for i, p := range laserTrailPresets {
		if p.hold == hold && p.fade == fade {
			active = i
		}
	}
	if a.laserTrailSet != active {
		a.laserTrailSet = active
	}
	ws := make([]layout.Widget, 0, len(laserTrailPresets))
	for i := range laserTrailPresets {
		i := i
		ws = append(ws, func(gtx C) D {
			return a.chip(gtx, &a.laserTrail[i], laserTrailPresets[i].label, active == i)
		})
	}
	for i := range laserTrailPresets {
		if a.laserTrail[i].Clicked(gtx) {
			a.cv.LaserHold, a.cv.LaserFade = laserTrailPresets[i].hold, laserTrailPresets[i].fade
			a.saveSettings()
		}
	}
	return flow(gtx, ws...)
}

// laserPreview draws a short sample beam using the live look (same colours
// the canvas uses), so a change is visible at once.
func (a *App) laserPreview(gtx C) D {
	base := a.cv.LaserColor
	if base.A == 0 {
		base = laserPalette[0]
	}
	base.A = 0xff
	core := base
	if c := canvas.LaserCoreColor(base); c.A != 0 {
		core = c
	}
	w := a.cv.LaserWidth
	if w <= 0 {
		w = 3
	}
	g := a.cv.LaserGlow
	if g <= 0 {
		g = 1
	}
	s := float32(gtx.Dp(1))
	width := gtx.Dp(160)
	height := gtx.Dp(46)
	r := image.Rectangle{Max: image.Pt(width, height)}
	paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(r, gtx.Dp(10)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cBorder, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(10)).Path(gtx.Ops), Width: s}.Op())
	// A curved stroke across the box.
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(f32.Pt(float32(gtx.Dp(16)), float32(height)/2+float32(gtx.Dp(6))))
	path.CubeTo(
		f32.Pt(float32(width)*0.35, float32(gtx.Dp(4))),
		f32.Pt(float32(width)*0.65, float32(height)-float32(gtx.Dp(4))),
		f32.Pt(float32(width-gtx.Dp(16)), float32(height)/2-float32(gtx.Dp(8))),
	)
	p := path.End()
	px := float32(w)
	glowW := px * 4.7
	if glowW < 1 {
		glowW = 1
	}
	ga := uint8(math.Max(0, math.Min(1, float64(g)))) * 90
	paint.FillShape(gtx.Ops, color.NRGBA{base.R, base.G, base.B, ga}, clip.Stroke{Path: p, Width: glowW}.Op())
	paint.FillShape(gtx.Ops, color.NRGBA{core.R, core.G, core.B, 0xff}, clip.Stroke{Path: p, Width: max(1, px)}.Op())
	return D{Size: image.Pt(width, height)}
}

// ---- pages panel auto-hide (plan 57) ----

// pagesHot is the strip at the left edge of the window whose hover brings
// the pages panel out. Plan 57 follow-up (user, 19 Dec 14:33): lowered the
// sensitivity — the strip is now a thin sliver at the very edge, so the
// pointer has to reach the edge of the window before the panel comes out
// (was 48 dp, which popped out too eagerly).
const pagesHot = unit.Dp(4)

// pagesLinger is how long the panel stays after the pointer left the hot
// strip and the panel.
const pagesLinger = 600 * time.Millisecond

// pagesPanelRect is where the pages panel lands on screen (its card): from
// the left edge, below the top row, down to 70 px above the bottom.
func pagesPanelRect(gtx C, top unit.Dp) image.Rectangle {
	return image.Rect(0, gtx.Dp(top), gtx.Dp(184), gtx.Constraints.Max.Y-gtx.Dp(70))
}

// pagesAutoShow decides whether the pages panel shows this frame: pinned
// open by the user (the pin on the panel, plan 57 follow-up), or the
// pointer is near the left edge or on the panel (with pagesLinger of grace
// on the way out).
func (a *App) pagesAutoShow(gtx C, size image.Point, top unit.Dp) {
	if a.pagesPin {
		a.showPages = true
		return
	}
	// (0,0) is the zero value before any pointer event: don't treat it as
	// the pointer sitting in the hot corner.
	known := a.pointerAt != image.Pt(0, 0)
	hot := image.Rect(0, 0, gtx.Dp(pagesHot), size.Y)
	panel := pagesPanelRect(gtx, top)
	if known && (a.pointerAt.In(hot) || (a.showPages && a.pointerAt.In(panel))) {
		a.showPages = true
		a.pagesShownAt = gtx.Now
		return
	}
	if a.showPages {
		until := a.pagesShownAt.Add(pagesLinger)
		if gtx.Now.Before(until) {
			gtx.Execute(op.InvalidateCmd{At: until})
			return
		}
		a.showPages = false
	}
}

// ---- page-setup panel auto-hide (plan 61) ----

// setupHot is the strip at the right edge of the window whose hover brings
// the page-setup panel out. Mirrors pagesHot on the left — and shares its
// lowered sensitivity (plan 61 follow-up, 19 Dec 14:33): only at the very
// edge does the pointer bring the panel out.
const setupHot = unit.Dp(4)

// setupLinger is how long the panel stays after the pointer left the hot
// strip and the panel; same grace as the pages panel.
const setupLinger = pagesLinger

// setupPanelRect is where the page-setup panel lands (its card): 300 dp
// wide, standing off the right edge by rightPanels, below the top row and
// down to 70 px above the bottom — the same box setupPanel is placed in.
func setupPanelRect(gtx C, size image.Point, top, rightPanels unit.Dp) image.Rectangle {
	w := gtx.Dp(300)
	r := gtx.Dp(rightPanels)
	return image.Rect(size.X-r-w, gtx.Dp(top), size.X-r, size.Y-gtx.Dp(70))
}

// setupAutoShow decides whether the page-setup panel shows this frame:
// pinned open by its pin (plan 57 follow-up), or the pointer is near the
// right edge or on the panel (with setupLinger of grace on the way out).
// The setup button only summons the panel right now; the pin keeps it open.
func (a *App) setupAutoShow(gtx C, size image.Point, top, rightPanels unit.Dp) {
	if a.setupPin {
		a.showSetup = true
		return
	}
	// (0,0) is the zero value before any pointer event; don't treat it as
	// the pointer sitting in the hot corner.
	known := a.pointerAt != image.Pt(0, 0)
	hot := image.Rect(size.X-gtx.Dp(setupHot), 0, size.X, size.Y)
	panel := setupPanelRect(gtx, size, top, rightPanels)
	if known && (a.pointerAt.In(hot) || (a.showSetup && a.pointerAt.In(panel))) {
		a.showSetup = true
		a.setupShownAt = gtx.Now
		return
	}
	if a.showSetup {
		until := a.setupShownAt.Add(setupLinger)
		if gtx.Now.Before(until) {
			gtx.Execute(op.InvalidateCmd{At: until})
			return
		}
		a.showSetup = false
	}
}
