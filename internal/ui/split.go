package ui

import (
	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/io/system"
	"image"
	"time"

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
	a.splitAt = time.Now() // the new side slides in
}

const splitInFor = 320 * time.Millisecond

// Tags for noticing which side was clicked.
var leftSide, rightSide = new(int), new(int)

// layoutWindow lays out the window: one app, or two side by side.
func (a *App) layoutWindow(gtx C) {
	defer a.reportPDFs()
	p := a.pane
	if p == nil {
		a.keysOff, a.inSplit, a.cv.SharedWindow = false, false, false
		a.wantClose = false
		if a.gone != nil { // a side just closed: this one widens over it
			a.layoutWidening(gtx)
			return
		}
		a.layout(gtx)
		return
	}
	if p.closeSide.Clicked(gtx) || p.wantClose {
		p.wantClose = false
		sideGone(gtx, p, a)
		a.toggleSplit()
		a.layoutWindow(gtx)
		return
	}
	if a.closeSide.Clicked(gtx) || a.wantClose {
		a.wantClose = false
		sideGone(gtx, a, p)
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
	// Opening: the left side narrows to its place as a window being
	// resized would, and the new side, already its own width, slides in
	// from the right edge behind the bar, fading in.
	final := int(float32(size.X)*a.splitFrac) - div/2
	left, in := final, float32(1)
	if el := gtx.Now.Sub(a.splitAt); el < splitInFor && !motionOff && !a.splitDrag {
		in = float32(ease(float64(max(0, el)) / float64(splitInFor)))
		left = int(float32(size.X)*(1-(1-a.splitFrac)*in)) - div/2
		gtx.Execute(op.InvalidateCmd{})
	}
	right := image.Rect(final+div, 0, size.X, size.Y).Add(image.Pt(left-final, 0))

	side := func(r image.Rectangle, tag *int, owner *App, alpha float32) {
		if alpha < 1 {
			defer paint.PushOpacity(gtx.Ops, alpha).Pop()
		}
		t := op.Offset(r.Min).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(r.Size())
		cl := clip.Rect{Max: r.Size()}.Push(gtx.Ops)
		// Kept as well, so that if this side closes it can fade away.
		recordSide(gtx, owner, r, func() {
			g.Ops = &owner.shot.ops[1-owner.shot.cur]
			owner.layout(g)
		}).Add(gtx.Ops)
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, tag)
		pass.Pop()
		cl.Pop()
		t.Pop()
	}
	paint.FillShape(gtx.Ops, canvas.DeskColor, clip.Rect{Min: image.Pt(left, 0), Max: size}.Op()) // behind the side coming in
	side(image.Rect(0, 0, left, size.Y), leftSide, a, 1)
	side(right, rightSide, p, in)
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

// ---- windows and sides, from the keyboard ----

// nextWindow brings dot!'s next window to the front.
func (a *App) nextWindow() {
	if w := liveWindows.after(a.w); w != nil {
		perform(w, system.ActionRaise)
	} else {
		a.notify("This is the only window")
	}
}

// closeThisSide closes the side of a split view that has the keyboard
// (this one): as its ✕ does.
func (a *App) closeThisSide() {
	switch {
	case a.pane != nil && a.paneActive: // asked of the left side, the right has the keyboard
		a.pane.wantClose = true
	case a.inSplit:
		a.wantClose = true
	default:
		a.notify("No split view to close a side of")
	}
}

// ---- a side closing: it fades back, and the other widens over it ----

const sideGoneFor = 360 * time.Millisecond

// sideShot is what a side of a split view drew last, kept so that when it
// closes its picture can fade away.
type sideShot struct {
	ops  [2]op.Ops
	cur  int
	call op.CallOp
	r    image.Rectangle // where in the window
	has  bool
}

type goneSide struct {
	call op.CallOp
	r    image.Rectangle // where the closed side was
	from image.Rectangle // and the side staying
	at   time.Time
	keep *App // whose ops the picture is in
}

// recordSide draws a side (draw, in r) into its shot, and onto the window.
func recordSide(gtx C, owner *App, r image.Rectangle, draw func()) op.CallOp {
	s := &owner.shot
	next := 1 - s.cur
	s.ops[next].Reset()
	m := op.Record(&s.ops[next])
	draw()
	s.cur, s.call, s.r, s.has = next, m.Stop(), r, true
	return s.call
}

// sideGone starts the closed side fading back while takes widens.
func sideGone(gtx C, closed, takes *App) {
	if motionOff || !closed.shot.has || !takes.shot.has {
		return
	}
	takes.gone = &goneSide{call: closed.shot.call, r: closed.shot.r, from: takes.shot.r, at: gtx.Now, keep: closed}
}

// layoutWidening draws this side growing from where it was to the whole
// window, over the closed side's last picture, which sinks back a little,
// drifts to its edge and fades.
func (a *App) layoutWidening(gtx C) {
	g := a.gone
	k := float32(gtx.Now.Sub(g.at)) / float32(sideGoneFor)
	if k >= 1 || motionOff {
		a.gone = nil
		a.layout(gtx)
		return
	}
	gtx.Execute(op.InvalidateCmd{})
	e := float32(ease(float64(max(0, k))))
	full := gtx.Constraints.Max
	paint.Fill(gtx.Ops, canvas.DeskColor)

	// The closed side, going.
	dir := float32(1) // it was on the right: it drifts right
	if g.r.Min.X < g.from.Min.X {
		dir = -1
	}
	mid := f32.Pt(float32(g.r.Min.X+g.r.Max.X)/2, float32(g.r.Min.Y+g.r.Max.Y)/2)
	s := 1 - 0.06*e
	tr := f32.AffineId().Offset(f32.Pt(float32(g.r.Min.X), float32(g.r.Min.Y))).Scale(mid, f32.Pt(s, s)).Offset(f32.Pt(dir*float32(gtx.Dp(40))*e, 0))
	o := paint.PushOpacity(gtx.Ops, 1-e)
	t := op.Affine(tr).Push(gtx.Ops)
	cl := clip.Rect{Max: g.r.Size()}.Push(gtx.Ops)
	g.call.Add(gtx.Ops)
	cl.Pop()
	t.Pop()
	o.Pop()

	// This side, widening over it.
	lerp := func(a, b int) int { return a + int(float32(b-a)*e) }
	r := image.Rect(lerp(g.from.Min.X, 0), 0, lerp(g.from.Max.X, full.X), full.Y)
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	sg := gtx
	sg.Constraints = layout.Exact(r.Size())
	defer clip.Rect{Max: r.Size()}.Push(gtx.Ops).Pop()
	a.layout(sg)
}

// perform asks a window to do something (close, come to the front) without
// waiting for it. Gio does it on the main thread and waits; while a frame
// is being drawn the main thread is waiting for that frame, so asking from
// inside one, and waiting, would hang dot! for good.
func perform(w *app.Window, act system.Action) {
	if w != nil {
		go w.Perform(act)
	}
}
