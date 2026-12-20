package canvas

import (
	"math"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/document"
	"dot/internal/ink"
)

// Plan 70 §七: picking and dragging a thin selected line was hard — the tap
// tolerance was only 4dp, the move box was a degenerate rectangle, and
// handles stole presses on the line itself. Four tunable slops (screen dp):
// tap to select, along-line drag capsule, hover preview, and a blank-press
// "sense" select.
const (
	pickSlop  = 10 // dp, tap to select (was 4)
	moveSlop  = 10 // dp, along-line drag capsule
	senseSlop = 12 // dp, press near an unselected line → select and drag
)

// pickStroke finds the stroke nearest p within r (page units) on page,
// preferring the smallest distance, then the topmost layer/item. It skips
// hidden layers and locked items (the same as selectLasso). ok is false when
// nothing is within r.
func (c *Canvas) pickStroke(page *document.Page, p f32.Point, r float32) (layer *document.Layer, item document.Item, dist float32, ok bool) {
	if page == nil {
		return nil, nil, 0, false
	}
	best := r * r
	for _, l := range page.Layers {
		if l.Hidden {
			continue
		}
		for _, it := range l.Items {
			if document.IsLocked(it) {
				continue
			}
			s, isStroke := it.(*document.Stroke)
			if !isStroke {
				continue
			}
			d2, hit := strokeDist2(s, p)
			if hit && (s.Fill.A > 0 || closedOutline(s)) && pointInPoly(p, s.Points) {
				d2 = 0 // clicking inside a box or filled shape picks it (like hitItem)
			}
			if hit && d2 <= best {
				best, layer, item, ok = d2, l, it, true
			}
		}
	}
	if ok {
		dist = float32(math.Sqrt(float64(best)))
	}
	return layer, item, dist, ok
}

// strokeDist2 is the squared distance from p to the nearest part of s (its
// polyline, taking half the stroke width off it), and whether that is within
// the stroke's own bound. It is the cheap per-stroke core of pickStroke.
func strokeDist2(s *document.Stroke, p f32.Point) (d2 float32, ok bool) {
	if len(s.Points) == 0 {
		return 0, false
	}
	best := float32(1e30)
	for i := range s.Points {
		a := s.Points[i]
		b := a
		if i+1 < len(s.Points) {
			b = s.Points[i+1]
		}
		d := segDist2(p, a, b)
		if hw := s.WidthAt(i) / 2; hw > 0 {
			d = max(0, d-hw*hw) // subtract the half-width (approx)
		}
		if d < best {
			best = d
		}
	}
	return best, true
}

// selStrokeHit reports whether screen point p lies in the drag capsule
// (moveSlop) of any stroke in the selection (plan 70 §七 A2).
func (c *Canvas) selStrokeHit(p f32.Point) bool {
	if c.sel == nil {
		return false
	}
	page, pt, ok := c.pageAt(p)
	if !ok || page != c.sel.page {
		return false
	}
	r := moveSlop / c.scale
	for _, it := range c.sel.items {
		s, isStroke := it.item.(*document.Stroke)
		if !isStroke || !lineLike(s) {
			continue
		}
		if hits(s, pt, r) {
			return true
		}
	}
	return false
}

// lineLike reports whether s is a line/arrow/polyline stroke — the kind the
// plan-70 §七 drag capsule and handle yield apply to. Closed shapes (box,
// triangle, …) keep their corner/edge handles: their outlines are the shape,
// not a thin line to grab.
func lineLike(s *document.Stroke) bool {
	switch s.Shape {
	case ink.ShapeNames[ink.Line], ink.ShapeNames[ink.Arrow], ink.ShapeNames[ink.DoubleArrow], ink.ShapeNames[ink.Polyline]:
		return true
	}
	return false
}

// handlesYield reports whether the handles at p should give way to an
// overall drag: the press lands on the selected stroke's capsule (and Shift
// isn't held). Plan 70 §七 A3 — includes end and middle handles that sit on
// the line itself.
func (c *Canvas) handlesYield(p f32.Point, mods key.Modifiers) bool {
	if c.Tool != Select || c.sel == nil || mods&key.ModShift != 0 {
		return false
	}
	return c.selStrokeHit(p)
}

// drawHoverPick paints a faint highlight around the stroke the pointer would
// pick (plan 70 §七 B1): only when it isn't part of the current selection.
func (c *Canvas) drawHoverPick(gtx layout.Context) {
	if c.Tool != Select || c.gesture != gNone || !c.hovering || c.hoverPick == nil {
		return
	}
	if c.sel != nil {
		for _, it := range c.sel.items {
			if it.item == c.hoverPick {
				return
			}
		}
	}
	s, ok := c.hoverPick.(*document.Stroke)
	if !ok || len(s.Points) == 0 {
		return
	}
	page, ok2 := c.pageOfItem(c.hoverPick)
	if !ok2 {
		return
	}
	var pts []f32.Point
	for _, p := range s.Points {
		pts = append(pts, c.toScreen(page, p))
	}
	if len(pts) < 2 {
		return
	}
	col := Accent
	col.A = 0x99
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(pts[0])
	for _, p := range pts[1:] {
		path.LineTo(p)
	}
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: path.End(), Width: 2}.Op())
}

// pageOfItem finds the page that holds item (the hover pick).
func (c *Canvas) pageOfItem(item document.Item) (*document.Page, bool) {
	if c.Doc == nil {
		return nil, false
	}
	for _, p := range c.Doc.Pages {
		for _, l := range p.Layers {
			for _, it := range l.Items {
				if it == item {
					return p, true
				}
			}
		}
	}
	return nil, false
}

// hoverPickFor returns the stroke the pointer would pick (plan 70 §七 B1),
// or nil when there is none.
func (c *Canvas) hoverPickFor() document.Item {
	if c.Tool != Select || !c.hovering {
		return nil
	}
	page, pt, ok := c.pageAt(c.hover)
	if !ok {
		return nil
	}
	_, it, _, ok := c.pickStroke(page, pt, pickSlop/c.scale)
	if !ok {
		return nil
	}
	return it
}

// refreshHoverPick updates c.hoverPick from the current pointer (called on
// pointer move; no timer).
func (c *Canvas) refreshHoverPick() {
	c.hoverPick = c.hoverPickFor()
}

// senseStroke picks a stroke near pt when pressing on blank paper in Select
// (plan 70 §七 B2): it returns the item to select-and-drag, or nil.
func (c *Canvas) senseStroke(page *document.Page, pt f32.Point) *document.Stroke {
	if page == nil {
		return nil
	}
	_, it, _, ok := c.pickStroke(page, pt, senseSlop/c.scale)
	if !ok {
		return nil
	}
	if s, isStroke := it.(*document.Stroke); isStroke {
		return s
	}
	return nil
}

// (unused helpers kept out of the build; ensure imports are honest)
