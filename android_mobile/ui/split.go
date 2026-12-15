package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/canvas"
)

// Split view: the window divides in two, and the right side is a whole
// second dot! (it starts on Home, to open or start any notebook). Drag the
// bar in the middle to share the width. The side clicked last has the
// keyboard.

// closeLeftSide saves the left side's notebook and lets the right side
// have the whole window (undo history, tools and all).
func (a *App) closeLeftSide() {
	p := a.pane
	if p == nil {
		return
	}
	if a.doc.Dirty {
		a.saveNow(a.savePath())
	}
	p.isPane, p.keysOff = false, false
	a.pane, a.promote = nil, p
	p.updateTitle()
}

// swapSides puts the left notebook on the right and the right on the
// left. The left side owns the window, so the right one takes it over (as
// when the left side closes) with the left one as its pane; each keeps
// its width and whether it has the keyboard.
func (a *App) swapSides() {
	p := a.pane
	if p == nil {
		return
	}
	a.pane, a.isPane = nil, true
	p.pane, p.isPane = a, false
	p.splitFrac, p.paneActive = 1-a.splitFrac, !a.paneActive
	p.splitHover, a.splitHover = a.splitHover, false
	a.promote = p
	p.updateTitle()
}

// toggleSplit opens the right side on Home, or closes it (saving it).
func (a *App) toggleSplit() {
	if a.pane != nil {
		if p := a.pane; p.doc.Dirty {
			p.saveNow(p.savePath())
		}
		a.pane, a.paneActive = nil, false
		return
	}
	p := newApp(a.w, a.th, a.exp, a.in, a.opts)
	p.isPane = true
	p.home = true
	p.scanNotes()
	a.pane, a.paneActive = p, true
	if a.splitFrac == 0 {
		a.splitFrac = 0.5
	}
}

// Tags for noticing which side was clicked.
var leftSide, rightSide = new(int), new(int)

// layoutWindow lays out the window: one app, or two side by side.
func (a *App) layoutWindow(gtx C) {
	defer a.reportPDFs()
	p := a.pane
	if p == nil {
		a.keysOff, a.inSplit, a.cv.SharedWindow = false, false, false
		a.layout(gtx)
		return
	}
	if p.closeSide.Clicked(gtx) {
		a.toggleSplit()
		a.layoutWindow(gtx)
		return
	}
	if a.closeSide.Clicked(gtx) {
		a.closeLeftSide()
		a.promote.layoutWindow(gtx)
		return
	}
	if a.swapBtn.Clicked(gtx) {
		a.swapSides()
		a.promote.layoutWindow(gtx)
		return
	}
	size := gtx.Constraints.Max
	div := gtx.Dp(10)

	// Which side was clicked last gets the keyboard.
	for _, side := range []*int{leftSide, rightSide} {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: side, Kinds: pointer.Press})
			if !ok {
				break
			}
			if _, ok := ev.(pointer.Event); ok {
				a.paneActive = side == rightSide
			}
		}
	}
	// Dragging the middle bar.
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &a.splitFrac, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			switch e.Kind {
			case pointer.Press:
				a.splitDrag = true
			case pointer.Drag:
				a.splitFrac = max(0.2, min(0.8, e.Position.X/float32(size.X)))
			default:
				a.splitDrag = false
			}
		}
	}
	a.keysOff, p.keysOff = a.paneActive, !a.paneActive
	a.inSplit, p.inSplit = true, true
	a.cv.SharedWindow, p.cv.SharedWindow = true, true
	left := int(float32(size.X)*a.splitFrac) - div/2
	right := image.Rect(left+div, 0, size.X, size.Y)

	side := func(r image.Rectangle, tag *int, draw func(C)) {
		t := op.Offset(r.Min).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(r.Size())
		cl := clip.Rect{Max: r.Size()}.Push(gtx.Ops)
		draw(g)
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, tag)
		pass.Pop()
		cl.Pop()
		t.Pop()
	}
	side(image.Rect(0, 0, left, size.Y), leftSide, a.layout)
	side(right, rightSide, p.layout)
	// A ✕ in each side's top-left corner closes that side (below the
	// toolbar when the toolbar reaches the corner).
	closeBtn := func(x int, app *App) {
		if app.home { // Home has it in its header
			return
		}
		y := gtx.Dp(10)
		if d := app.lastDock; !app.home && d.Dx() > 0 && d.Min.X < gtx.Dp(64) {
			y = d.Max.Y + gtx.Dp(8)
		}
		t := op.Offset(image.Pt(x+gtx.Dp(10), y)).Push(gtx.Ops)
		pill(gtx, func(gtx C) D { return a.iconBtn(gtx, &app.closeSide, gClose, false, "Close this side") })
		t.Pop()
	}
	closeBtn(0, a)
	closeBtn(right.Min.X, p)

	// The middle bar, with a grip; the active side's edge is lit.
	bar := image.Rect(left, 0, left+div, size.Y)
	paint.FillShape(gtx.Ops, canvas.DeskColor, clip.Rect(bar).Op())
	col := cBorder
	if a.splitDrag {
		col = cAccent
	}
	paint.FillShape(gtx.Ops, col, clip.Rect{Min: image.Pt(bar.Min.X+div/2-1, 0), Max: image.Pt(bar.Min.X+div/2+1, size.Y)}.Op())
	grip := image.Rect(bar.Min.X+2, size.Y/2-gtx.Dp(22), bar.Max.X-2, size.Y/2+gtx.Dp(22))
	paint.FillShape(gtx.Ops, col, clip.UniformRRect(grip, gtx.Dp(3)).Op(gtx.Ops))
	edge := image.Rect(0, 0, left, gtx.Dp(2))
	if a.paneActive {
		edge = image.Rect(right.Min.X, 0, right.Max.X, gtx.Dp(2))
	}
	paint.FillShape(gtx.Ops, cAccent, clip.Rect(edge).Op())
	area := clip.Rect(bar.Inset(-gtx.Dp(2))).Push(gtx.Ops)
	event.Op(gtx.Ops, &a.splitFrac)
	pointer.CursorColResize.Add(gtx.Ops)
	area.Pop()

	// Hovering the bar shows a ⇄ above the grip that swaps the sides.
	m := op.Record(gtx.Ops)
	dims := pill(gtx, func(gtx C) D { return a.iconBtn(gtx, &a.swapBtn, gSwap, false, "Swap sides") })
	swap := m.Stop()
	at := image.Pt(bar.Min.X+div/2-dims.Size.X/2, grip.Min.Y-gtx.Dp(10)-dims.Size.Y)
	btn := image.Rectangle{Min: at, Max: at.Add(dims.Size)}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &a.splitHover, Kinds: pointer.Enter | pointer.Leave | pointer.Move})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			a.splitHover = e.Kind != pointer.Leave
		}
	}
	hover := clip.Rect(bar.Inset(-gtx.Dp(4)).Union(btn)).Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.splitHover)
	pass.Pop()
	hover.Pop()
	if (a.splitHover || a.swapBtn.Hovered()) && !a.splitDrag {
		t := op.Offset(at).Push(gtx.Ops)
		swap.Add(gtx.Ops)
		t.Pop()
	}
}
