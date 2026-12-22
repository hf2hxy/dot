package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"dot/internal/canvas"
)

// ---- the morphing tool bar ----
//
// While you write, the tool bar melts down into a single circle (the
// orb) showing the tool in your hand, leaving the page clear. Move the
// pointer up to it (or tap it on a tablet) and it flows back out into the
// full bar: the circle stretches sideways like a drop of liquid,
// springing a little past its size before it settles, squashing slightly
// as it stretches, and the tools fade in as there's room for them.
// It stays open while its panels are (colour, instruments) and during the
// tour; with reduce motion, it simply switches.

// morphFor is how long the bar takes to open or close.
const morphFor = 460 * time.Millisecond

type dockMorph struct {
	closed bool      // heading for the orb (the zero value is open)
	from   float32   // how open it was when it set off
	at     time.Time // when it set off
	orb    widget.Clickable
	fullW  int // px: the whole bar, open; what the layout round it goes by

	// Plan 72: the top bar can be dragged sideways along the top edge. The
	// grab handle (dockContent) is tagged dragTag; center is where the bar's
	// middle sits as a share of the window width (0–1, 0 means 0.5).
	dragTag  struct{}
	dragOn   bool
	dragID   pointer.ID
	dragFrom f32.Point
	center   float32
	// Plan 72 drag fix: the center at the press, so each drag frame is
	// computed from the press point (not accumulated) and a clamp at an
	// edge never swallows the pointer's travel.
	startCenter float32


	// measuring is true while dockAt lays the bar out once to learn its
	// width: the grab handle must not read pointer events (that would eat
	// the drag before the real draw) nor should motion/slideTo state advance.
	measuring bool
}

// toolbarOpacity is the capsule's opacity, 0–1, from the setting (plan 72).
func (a *App) toolbarOpacity() float32 {
	return float32(a.cfg.ToolbarOpacityPct()) / 100
}

// progress is how open the bar is now, 0 (the orb) to 1 (the full bar),
// overshooting a little while opening; raw is how far through the change.
func (m *dockMorph) progress(now time.Time) (k, raw float32) {
	if m.at.IsZero() || motionOff {
		if m.closed {
			return 0, 1
		}
		return 1, 1
	}
	raw = clamp01(float32(now.Sub(m.at)) / float32(morphFor))
	if m.closed {
		return m.from * (1 - easeOut(raw)), raw
	}
	return m.from + (1-m.from)*springOut(raw), raw
}

// set turns the bar towards open or closed, from wherever it is now.
func (m *dockMorph) set(open bool, now time.Time) {
	if open != m.closed {
		return // already heading there
	}
	k, _ := m.progress(now)
	m.from, m.at, m.closed = clamp01(k), now, !open
}

// updateMorph decides, each frame, whether the bar should be open.
func (a *App) updateMorph(gtx C) {
	m := &a.morph
	if plainDock { // the normal bar stays as it is
		m.set(true, gtx.Now)
		m.at = time.Time{}
		return
	}
	switch {
	case a.tourUI.on || a.showStyle || a.instBar.open || a.showHelp:
		m.set(true, gtx.Now) // its own panels are open: it stays
	case a.cv.Drawing():
		m.set(false, gtx.Now) // writing: out of the way
	case !touchUI && m.closed && a.hoverNear(gtx, "dock", a.dockZone(gtx)):
		m.set(true, gtx.Now) // the pointer came up to it
	}
	if k, raw := m.progress(gtx.Now); raw < 1 || k > 1 {
		gtx.Execute(op.InvalidateCmd{}) // still moving
	}
}

// dockZone is where the pointer opens the bar: over the orb, or where the
// bar would be, a little below it too.
func (a *App) dockZone(gtx C) image.Rectangle {
	d := a.lastDock
	if d.Empty() {
		return image.Rectangle{}
	}
	cx, half := (d.Min.X+d.Max.X)/2, max(a.morph.fullW, d.Dx())/2+gtx.Dp(16)
	return image.Rect(cx-half, 0, cx+half, d.Max.Y+gtx.Dp(28))
}

// morphClicks handles the orb: tapping it opens the bar. Like every
// button, before it's drawn.
func (a *App) morphClicks(gtx C) {
	if a.morph.orb.Clicked(gtx) {
		a.morph.set(true, gtx.Now)
	}
}

// dock is the tool bar: its buttons in a capsule that morphs between the
// full bar and the orb.
func (a *App) dock(gtx C) D {
	m := &a.morph
	k, raw := m.progress(gtx.Now)
	g := gtx
	g.Constraints.Min = image.Point{}
	cm := op.Record(gtx.Ops)
	px, py := dockPad()
	cd := layout.Inset{Top: py, Bottom: py, Left: px, Right: px}.Layout(g, a.dockContent)
	content := cm.Stop()
	W, H := cd.Size.X, cd.Size.Y
	m.fullW = W
	if k >= 1 && raw >= 1 { // open and still: the plain bar
		surfaceAlpha(gtx, image.Rectangle{Max: cd.Size}, min(H/2, gtx.Dp(24)), a.toolbarOpacity())
		content.Add(gtx.Ops)
		return cd
	}

	// The capsule: from a circle as tall as the bar to the bar's width,
	// squashing a little at the height of the stretch, like a drop.
	w := max(H, int(float32(H)+float32(W-H)*k))
	squash := float32(0)
	if raw < 1 {
		squash = 0.1 * float32(math.Sin(math.Pi*float64(raw)))
	}
	h := int(float32(H) * (1 - squash))
	body := image.Rect(0, (H-h)/2, w, (H-h)/2+h)
	surfaceAlpha(gtx, body, h/2, a.toolbarOpacity())

	// The tools, centred in it, appearing as it opens (and only where it
	// is: the clip keeps the hidden ones from being clicked).
	if alpha := clamp01((k - 0.35) / 0.5); alpha > 0 {
		cl := clip.UniformRRect(body, h/2).Push(gtx.Ops)
		o := paint.PushOpacity(gtx.Ops, alpha)
		t := op.Offset(image.Pt((w-W)/2, 0)).Push(gtx.Ops)
		content.Add(gtx.Ops)
		t.Pop()
		o.Pop()
		cl.Pop()
	}

	// The orb: the tool in hand, fading as the bar opens.
	if alpha := 1 - clamp01(k/0.45); alpha > 0 {
		o := paint.PushOpacity(gtx.Ops, alpha)
		t := op.Offset(image.Pt((w-H)/2, 0)).Push(gtx.Ops)
		a.orbWith(gtx, &a.morph.orb, H, "Tools")
		t.Pop()
		o.Pop()
	}
	return D{Size: image.Pt(w, H)}
}

// orbWith is the closed bar: the tool in
// hand, on the accent, in a circle size px across, clicked through c.
func (a *App) orbWith(gtx C, c *widget.Clickable, size int, tipText string) D {
	return c.Layout(gtx, func(gtx C) D {
		inner := gtx.Dp(dockSize())
		off := (size - inner) / 2
		r := image.Rect(off, off, off+inner, off+inner)
		paint.FillShape(gtx.Ops, cAccent, clip.Ellipse(r).Op(gtx.Ops))
		isz := inner * 8 / 13
		t := op.Offset(image.Pt(off+(inner-isz)/2, off+(inner-isz)/2)).Push(gtx.Ops)
		a.toolGlyph()(gtx, isz, cWhite)
		t.Pop()
		if c.Hovered() {
			a.tooltip(gtx, tipText, image.Pt(size/2, size+gtx.Dp(6)))
		}
		return D{Size: image.Pt(size, size)}
	})
}

// toolGlyph is the pictogram of the tool in hand.
func (a *App) toolGlyph() glyph {
	if a.cv.Tool == canvas.Select && a.arrowSel {
		return gArrow
	}
	glyphs := []glyph{gSelect, gPen, gHighlight, gEraser, gShape, gFill, gText, gLaser, gHand}
	for i, t := range toolOrder {
		if a.cv.Tool == t && i < len(glyphs) {
			return glyphs[i]
		}
	}
	return gPen
}

// grabW is the grab handle's width in dp (plan 72). dockContent's chosen-tool
// marker has to skip it (it sits before the first button, with no slot gap).
const grabW = 16

// dockGrabEvents reads the grab handle's pointer events and updates the
// drag state. dockAt calls it right after laying the bar out (the handle's
// event region has to be in the frame for gtx.Event to see it) and before
// the bar is added — so a drag lands on the bar in the same frame, not one
// frame late.
func (a *App) dockGrabEvents(gtx C) {
	m := &a.morph
	winW := float32(gtx.Constraints.Max.X)
	// The event region lives at the bar's current spot (lastDock is the
	// previous frame's bar rectangle, which is where the press landed).
	r := a.lastDock
	sz := image.Pt(gtx.Dp(grabW), gtx.Dp(28))
	area := clip.Rect{Min: r.Min, Max: r.Min.Add(sz)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &m.dragTag)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &m.dragTag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			m.dragOn, m.dragID = true, e.PointerID
			m.dragFrom = e.Position
			m.startCenter = a.centerFrac()
			gtx.Execute(pointer.GrabCmd{Tag: &m.dragTag, ID: e.PointerID})
		case pointer.Drag:
			if !m.dragOn || e.PointerID != m.dragID {
				continue
			}
			if winW > 0 {
				// From the press point, not accumulated: a clamp at an edge
				// no longer eats travel and the bar tracks the pointer.
				x := m.startCenter + (e.Position.X-m.dragFrom.X)/winW
				m.center = max(0, min(1, x))
			}
			gtx.Execute(op.InvalidateCmd{})
		case pointer.Release, pointer.Cancel:
			if e.PointerID == m.dragID {
				m.dragOn = false
				a.cfg.DockCenter = m.center
				a.saveSettings()
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
	area.Pop()
}

// dockGrab draws the tool bar's grab handle (the drawn grip; the events are
// read earlier by dockGrabEvents).
func (a *App) dockGrab(gtx C) D {
	m := &a.morph
	sz := image.Pt(gtx.Dp(grabW), gtx.Dp(28))
	if m.measuring {
		// dockAt's measuring pass: no events, no state — just the size.
		return D{Size: sz}
	}
	area := clip.Rect{Max: sz}.Push(gtx.Ops)
	col := cMuted
	if m.dragOn {
		col = cAccent
	}
	grip := image.Rect(gtx.Dp(5), gtx.Dp(6), gtx.Dp(11), sz.Y-gtx.Dp(6))
	paint.FillShape(gtx.Ops, withAlpha(col, 0x40), clip.UniformRRect(grip, gtx.Dp(3)).Op(gtx.Ops))
	for _, y := range []int{gtx.Dp(10), gtx.Dp(15)} {
		r := image.Rect(gtx.Dp(7), y, gtx.Dp(9), y+gtx.Dp(3))
		paint.FillShape(gtx.Ops, col, clip.UniformRRect(r, gtx.Dp(1)).Op(gtx.Ops))
	}
	cursor := pointer.CursorGrab
	if m.dragOn {
		cursor = pointer.CursorGrabbing
	}
	cursor.Add(gtx.Ops)
	area.Pop()
	return D{Size: sz}
}

// centerFrac is the bar's middle along the top, 0–1 (plan 72): from the
// morph state, seeded from the setting on first use.
func (a *App) centerFrac() float32 {
	m := &a.morph
	if m.center <= 0 || m.center > 1 {
		m.center = a.cfg.DockCenterFrac()
	}
	return m.center
}
