package canvas

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/document"
	"dot/internal/ink"
)

// Grab mode (plan 39): pressing on a selected line and moving right away
// moves the whole selection. Resting on the line for grabHold instead turns
// the press into a grab handle at that point on the line: dragging it bends
// the line there, adding a control point, and it stays a handle afterwards.
// Releasing without dragging does nothing.

// bendableGrab reports whether s is a line-like stroke grab mode can bend.
func bendableGrab(s *document.Stroke) bool {
	return len(s.Ctrl) >= 3 && len(s.Ctrl) <= 4 && !s.Locked
}

// grabTarget is the selected line under screen point p, if the selection is
// a single bendable line and p is within a few px of it (not just anywhere
// in the selection box).
func (c *Canvas) grabTarget(p f32.Point) (*document.Stroke, *document.Layer, bool) {
	if c.sel == nil || len(c.sel.items) != 1 {
		return nil, nil, false
	}
	si := c.sel.items[0]
	s, ok := si.item.(*document.Stroke)
	if !ok || !bendableGrab(s) || s.Tool == document.ToolHighlighter {
		return nil, nil, false
	}
	pt := c.local(c.sel.page, p)
	if !hits(s, pt, 7/c.scale) {
		return nil, nil, false
	}
	return s, si.layer, true
}

// armGrab is called on press for the gMove branch: remember where the press
// began so the hold can turn it into a grab. Only in the Select tool, only
// on a single selected line and only when the pointer is on the line.
func (c *Canvas) armGrab(e pointer.Event, now time.Time) {
	c.grabOK, c.grabFrom, c.pressAt = false, e.Position, now
	c.grabAnchor = e.Position
	if c.Tool != Select {
		return
	}
	if _, _, ok := c.grabTarget(e.Position); ok {
		c.grabOK = true
	}
}

// forgot: lift() marks the selection lifted (the drag owns it); a grab
// target is the un-lifted line it came from, which is what grabTarget
// checks.

// checkGrab is called each frame: while a press sits still on the selected
// line, after grabHold it becomes a grab.
func (c *Canvas) checkGrab(gtx layout.Context) {
	if c.gesture != gMove || !c.grabOK || c.grab != nil {
		return
	}
	// Jitter while holding is normal (a pen resting on a tablet reports a
	// few px of noise). Only a real move — the pointer has gone further than
	// holdSlop and stayed there — gives up the grab; a small drift is
	// followed, so the hold still counts.
	d := c.pointer.Sub(c.grabAnchor)
	if d.X*d.X+d.Y*d.Y > holdSlop*holdSlop {
		c.grabOK = false // it became a drag: never a grab
		return
	}
	c.grabFrom = c.pointer
	wait := c.pressAt.Add(grabHold)
	if gtx.Now.Before(wait) {
		gtx.Execute(op.InvalidateCmd{At: wait})
		return
	}
	s, layer, ok := c.grabTarget(c.grabFrom)
	if !ok {
		c.grabOK = false
		return
	}
	c.grabOK = false
	c.startGrab(s, layer, c.grabFrom)
}

// startGrab turns the pressed line into a live bent copy with a control
// point inserted where the pointer is. The old stroke is skipped and the
// copy is drawn in its place until the drag finishes.
func (c *Canvas) startGrab(s *document.Stroke, layer *document.Layer, screen f32.Point) {
	pt := c.local(c.sel.page, screen)
	ctrl, ok := ink.InsertGrab(s.Ctrl, pt)
	if !ok {
		return
	}
	cur := s.Clone()
	cur.Ctrl = ctrl
	cur.Points = ink.CurveList(ink.ShapeByName(cur.Shape), ctrl)
	cur.Invalidate()
	c.grab = &grabState{old: s, cur: cur, layer: layer, screen: screen, from: pt,
		base: append([]f32.Point(nil), s.Ctrl...), ctrl: ctrl, target: pt, t: ink.NearestT(s.Ctrl, pt)}
	c.skip[s] = true
	c.sel.page.Touch()
	c.gesture, c.gPage = gGrab, c.sel.page
}

// dragGrab moves the grabbed control point with the pointer. The release
// event reaches here too (with the pointer still on the grab point), so a
// move only counts when the pointer actually travelled: a grab released
// without dragging must leave the line exactly as it was.
func (c *Canvas) dragGrab(pt f32.Point) {
	g := c.grab
	if g == nil {
		return
	}
	d := pt.Sub(g.from)
	if !g.moved && d.X*d.X+d.Y*d.Y <= 4*4 {
		return // still on the grab point (jitter, or the release itself)
	}
	g.moved = true
	// The dragged point is the grab point moved by the pointer's travel:
	// the curve is rebuilt to pass through it, so the bent line follows the
	// pointer (dragging the inner control point directly would not).
	g.target = g.target.Add(d)
	g.from = pt
	s := g.cur
	s.Ctrl = ink.BendThrough(g.base, g.t, g.target)
	s.Points = ink.CurveList(ink.ShapeByName(s.Shape), s.Ctrl)
	s.Invalidate()
}

// finishGrab commits the bent line (unless nothing moved: a grab released
// without dragging leaves the line exactly as it was).
func (c *Canvas) finishGrab() {
	g := c.grab
	c.grab = nil
	if g == nil {
		return
	}
	delete(c.skip, g.old)
	if !g.moved {
		// Released without dragging: the line stays exactly as it was.
		c.sel.page.Touch()
		return
	}
	c.History.Do(c.Doc, &document.Splice{Page: c.gPage, Layer: g.layer, Old: g.old, New: []document.Item{g.cur}})
	c.sel = newSelection(c.gPage, []selItem{{g.layer, g.cur}})
}

// cancelGrab drops the grab, keeping the old stroke untouched.
func (c *Canvas) cancelGrab() {
	if g := c.grab; g != nil {
		delete(c.skip, g.old)
	}
	c.grab = nil
}

// drawGrab draws the grab preview: the ring filling while the press waits,
// and the grabbed handle while it is dragged.
func (c *Canvas) drawGrab(gtx layout.Context) {
	if g := c.grab; g != nil {
		// Only the grabbed point shows while dragging (plan 36): the
		// line's handles are hidden, drawSelectionChrome skips gGrab too.
		p := c.toScreen(c.sel.page, g.ctrl[1])
		r, col := c.handleStyle(gtx, true)
		rect := image.Rect(int(p.X)-r, int(p.Y)-r, int(p.X)+r, int(p.Y)+r)
		paint.FillShape(gtx.Ops, col, clip.Ellipse(rect).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, 255}, clip.Ellipse(rect.Inset(1)).Op(gtx.Ops))
		return
	}
	if c.gesture != gMove || !c.grabOK {
		return
	}
	// The ring grows as grabHold nears: from a small faint circle to a big
	// bright one, with a filled core that appears at the end. It is the
	// only feedback that the hold is working, so it must be obvious.
	el := float32(gtx.Now.Sub(c.pressAt)) / float32(grabHold)
	el = max(0, min(1, el))
	// Repaint every frame while the ring is filling.
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(16 * time.Millisecond)})
	p := c.grabFrom
	rad := gtx.Dp(6) + int(16*el)
	var path clip.Path
	path.Begin(gtx.Ops)
	circle(&path, p, float32(rad))
	w := 2.5 + 2.5*el
	ring := Accent
	ring.A = uint8(0x99 + 0x66*el)
	paint.FillShape(gtx.Ops, ring, clip.Stroke{Path: path.End(), Width: w}.Op())
	// A growing filled core makes the target unmistakable.
	core := Accent
	core.A = uint8(0x44 + 0xaa*el)
	cr := int(1 + 4*el)
	paint.FillShape(gtx.Ops, core, clip.Ellipse(image.Rect(int(p.X)-cr, int(p.Y)-cr, int(p.X)+cr, int(p.Y)+cr)).Op(gtx.Ops))
}

var _ = key.ModShift
