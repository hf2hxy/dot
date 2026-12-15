package ui

import (
	"image"
	"image/color"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/i18n"
	"dot/internal/settings"
)

// ---- the customisable tool bar ----
//
// The tool bar's tools come in the order kept in the settings, without
// the ones hidden there. Settings › Customise tool bar opens a panel to
// drag them into order and switch them on or off. Hidden tools still work
// from their shortcuts and the Tools menu. The colour button and the
// favourite pens stay at the end.

// dockIDs are the tool bar's tools, in their first order.
var dockIDs = []string{"lasso", "objects", "pen", "highlighter", "eraser", "shapes", "fill", "text", "laser", "pan", "instruments"}

type dockItem struct {
	id, name string
	click    *widget.Clickable
	g        glyph
	tip      string
	active   bool
	tool     bool // a tool: the sliding accent marks it when it's in hand
}

// dockItem is one of the tool bar's tools by its id.
func (a *App) dockItem(id string) dockItem {
	arrow := a.arrowSel && a.cv.Tool == canvas.Select
	tool := func(i int, name string, g glyph, act action) dockItem {
		t := tip(name, act)
		if act == actHand {
			t += " · hold Space"
		}
		return dockItem{id: id, name: name, click: &a.tools[i], g: g, tip: t, active: a.toolActive(toolOrder[i]) && !(i == 0 && arrow), tool: true}
	}
	switch id {
	case "lasso":
		return tool(0, "Select (lasso)", gSelect, actSelect)
	case "objects":
		return dockItem{id: id, name: "Select objects", click: &a.arrowBtn, g: gArrow, tip: tip("Select objects", actArrow), active: arrow, tool: true}
	case "pen":
		return tool(1, "Pen", gPen, actPen)
	case "highlighter":
		return tool(2, "Highlighter", gHighlight, actHighlighter)
	case "eraser":
		return tool(3, "Eraser", gEraser, actEraser)
	case "shapes":
		return tool(4, "Shapes", gShape, actShapes)
	case "fill":
		return tool(5, "Fill", gFill, actFill)
	case "text":
		return tool(6, "Text", gText, actText)
	case "laser":
		return tool(7, "Laser pointer", gLaser, actLaser)
	case "pan":
		return tool(8, "Pan", gHand, actHand)
	}
	return dockItem{id: "instruments", name: "Ruler · set square · protractor", click: &a.instBar.btn, g: gInstruments,
		tip: "Ruler · set square · protractor", active: a.cv.Instrument() != canvas.NoInstrument || a.instBar.open}
}

// dockOrder is every tool's id in the order the settings keep (any the
// settings don't know, from a newer dot!, after the ones they do).
func dockOrder(s settings.Settings) []string {
	var out []string
	for _, id := range s.ToolbarOrder {
		if slices.Contains(dockIDs, id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for _, id := range dockIDs {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// dockShown is the tools on the tool bar, in order.
func (a *App) dockShown() []dockItem {
	var out []dockItem
	for _, id := range dockOrder(a.cfg) {
		if !slices.Contains(a.cfg.ToolbarHidden, id) {
			out = append(out, a.dockItem(id))
		}
	}
	return out
}

// ---- the Customise tool bar panel ----

type barState struct {
	on, open    bool
	show        map[string]*widget.Bool
	reset, done widget.Clickable
	edit        widget.Clickable // the Settings row's Customise… button (handled with Settings' own)
	drag        int              // the row being dragged, or -1
	grabY       float32          // where in its row it was picked up
	atY         float32          // the pointer, in the list
	list        int              // the list's tag
}

const barRow = 44 // dp

func (a *App) openBarPanel() {
	s := &a.barUI
	if s.show == nil {
		s.show = map[string]*widget.Bool{}
		for _, id := range dockIDs {
			s.show[id] = new(widget.Bool)
		}
	}
	s.on, s.drag = true, -1
}

func (a *App) saveBar() { settings.Save(a.collectSettings()) }

// showTool puts tool id on the tool bar or takes it off. It refuses (and
// reports false) to take the last one off.
func (a *App) showTool(id string, show bool) bool {
	hidden := slices.Contains(a.cfg.ToolbarHidden, id)
	switch {
	case show && hidden:
		a.cfg.ToolbarHidden = slices.DeleteFunc(a.cfg.ToolbarHidden, func(h string) bool { return h == id })
	case !show && !hidden:
		if len(a.dockShown()) <= 1 {
			return false
		}
		a.cfg.ToolbarHidden = append(a.cfg.ToolbarHidden, id)
	}
	return true
}

// barClicks handles the panel (and the Settings row's button), before
// they're drawn.
func (a *App) barClicks(gtx C) {
	s := &a.barUI
	if !s.on {
		return
	}
	if s.done.Clicked(gtx) {
		s.on = false
	}
	if s.reset.Clicked(gtx) {
		a.cfg.ToolbarOrder, a.cfg.ToolbarHidden = nil, nil
		a.saveBar()
	}
	for _, id := range dockIDs {
		b := s.show[id]
		if b == nil || !b.Update(gtx) {
			if b != nil {
				b.Value = !slices.Contains(a.cfg.ToolbarHidden, id)
			}
			continue
		}
		if !a.showTool(id, b.Value) {
			b.Value = true
			a.notify("Keep one tool on the tool bar at least")
		}
		a.saveBar()
	}
	// Dragging a row into its new place.
	row := float32(gtx.Dp(barRow))
	order := dockOrder(a.cfg)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &s.list, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			i := int(e.Position.Y / row)
			if i >= 0 && i < len(order) {
				s.drag, s.grabY, s.atY = i, e.Position.Y-float32(i)*row, e.Position.Y
			}
		case pointer.Drag:
			if s.drag < 0 {
				continue
			}
			s.atY = e.Position.Y
			to := max(0, min(len(order)-1, int((s.atY-s.grabY+row/2)/row)))
			if to != s.drag {
				id := order[s.drag]
				order = slices.Delete(order, s.drag, s.drag+1)
				order = slices.Insert(order, to, id)
				a.cfg.ToolbarOrder, s.drag = order, to
			}
		default:
			if s.drag >= 0 {
				s.drag = -1
				a.saveBar()
			}
		}
	}
}

func (a *App) barPanel(gtx C) {
	a.barClicks(gtx)
	a.pop(gtx, &a.barUI, popOpen(&a.barUI.on), popDialog(gtx), a.barBody)
}

func (a *App) barBody(gtx C) {
	s := &a.barUI
	paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x70}, clip.Rect{Max: gtx.Constraints.Max}.Op())
	block(gtx, image.Rectangle{Max: gtx.Constraints.Max}, 0)
	at(gtx, layout.Center, layout.Inset{}, func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(380))
		gtx.Constraints.Min = image.Point{}
		return card(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					l := material.H6(a.th, i18n.T("Customise tool bar"))
					l.Color = cText
					return layout.Inset{Bottom: 4}.Layout(gtx, l.Layout)
				}),
				layout.Rigid(func(gtx C) D {
					return a.text(gtx, "Drag the tools into the order you like; switch off the ones you don't use. Their shortcuts still work.", cMuted, 13)
				}),
				layout.Rigid(func(gtx C) D { return layout.Inset{Top: 10}.Layout(gtx, a.barList) }),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 12}.Layout(gtx, func(gtx C) D {
						return layout.Flex{}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.reset, "Reset", false) }),
							layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
							layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.done, "Done", true) }),
						)
					})
				}),
			)
		})
	})
}

// barList is the tools, one a row: a handle to drag, the tool, its name
// and its switch. The row being dragged follows the pointer.
func (a *App) barList(gtx C) D {
	s := &a.barUI
	order := dockOrder(a.cfg)
	w, row := gtx.Constraints.Max.X, gtx.Dp(barRow)
	size := image.Pt(w, row*len(order))
	// The list takes the drags (the switches, on top, take their own taps).
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &s.list)
	pointer.CursorGrab.Add(gtx.Ops)
	area.Pop()
	drawRow := func(i int, y int, lifted bool) {
		it := a.dockItem(order[i])
		t := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		r := image.Rect(0, 2, w, row-2)
		bg := cSurface2
		if lifted {
			bg = cBorder
			paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x40}, clip.UniformRRect(r.Add(image.Pt(0, gtx.Dp(3))), gtx.Dp(10)).Op(gtx.Ops))
		}
		paint.FillShape(gtx.Ops, bg, clip.UniformRRect(r, gtx.Dp(10)).Op(gtx.Ops))
		// The handle: three short lines.
		for k := range 3 {
			y := row/2 - gtx.Dp(5) + k*gtx.Dp(5)
			paint.FillShape(gtx.Ops, cMuted, clip.Rect{Min: image.Pt(gtx.Dp(12), y), Max: image.Pt(gtx.Dp(26), y+gtx.Dp(1.6))}.Op())
		}
		hidden := slices.Contains(a.cfg.ToolbarHidden, it.id)
		col := cText
		if hidden {
			col = cMuted
		}
		isz := gtx.Dp(20)
		gt := op.Offset(image.Pt(gtx.Dp(38), (row-isz)/2)).Push(gtx.Ops)
		it.g(gtx, isz, col)
		gt.Pop()
		lt := op.Offset(image.Pt(gtx.Dp(70), (row-gtx.Dp(20))/2)).Push(gtx.Ops)
		lg := gtx
		lg.Constraints.Min = image.Point{}
		lg.Constraints.Max.X = w - gtx.Dp(140)
		a.text(lg, it.name, col, 14)
		lt.Pop()
		st := op.Offset(image.Pt(w-gtx.Dp(62), (row-gtx.Dp(26))/2)).Push(gtx.Ops)
		a.onOff(gtx, s.show[it.id], it.name+" on the tool bar")
		st.Pop()
		t.Pop()
	}
	for i := range order {
		if i != s.drag {
			drawRow(i, i*row, false)
		}
	}
	if s.drag >= 0 && s.drag < len(order) { // the lifted row, under the pointer, on top
		y := int(s.atY - s.grabY)
		drawRow(s.drag, max(0, min(size.Y-row, y)), true)
	}
	return D{Size: size}
}

// instAt is where the instruments button is on the tool bar (dock), for
// its row to hang from; empty if it's hidden.
func (a *App) instAt(gtx C, dock image.Rectangle) image.Rectangle {
	px, _ := dockPad()
	slot := gtx.Dp(dockSize()) + 2*gtx.Dp(dockGap())
	for i, it := range a.dockShown() {
		if it.id == "instruments" {
			x := dock.Min.X + gtx.Dp(px) + i*slot + gtx.Dp(dockGap())
			mid := (dock.Min.Y + dock.Max.Y) / 2
			h := gtx.Dp(dockSize())
			return image.Rect(x, mid-h/2, x+h, mid+h/2)
		}
	}
	return image.Rectangle{}
}
