package ui

import (
	"image"
	"math"
	"time"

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
		surface(gtx, image.Rectangle{Max: cd.Size}, min(H/2, gtx.Dp(24)))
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
	surface(gtx, body, h/2)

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
