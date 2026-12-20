package canvas

import (
	"math"

	"gioui.org/f32"

	"dot/internal/document"
	"dot/internal/ink"
)

// Editing a selection's shape after it's drawn: exact size and place,
// flipping, turning, another kind of shape, line pattern and fill opacity.

// rebox redraws a rounded rectangle from its box, so one that was
// stretched keeps evenly round corners.
func rebox(n *document.Stroke) {
	if n.Shape == ink.ShapeNames[ink.Polyline] {
		if len(n.Ctrl) > 0 {
			n.Points = ink.CurveChain(n.Verts, n.Ctrl)
		} else {
			n.Points = ink.PolylinePoints(n.Verts)
		}
		n.Widths = nil
		n.Invalidate()
		return
	}
	if len(n.Verts) >= 3 && n.Ctrl == nil {
		n.Points, n.Widths = ink.RoundPoly(n.Verts, n.Corner), nil
		n.Invalidate()
		return
	}
	if n.Shape != "Rectangle" || n.Corner <= 0 {
		return
	}
	if lo, hi, ok := rectBox(n); ok {
		n.Points, n.Widths = ink.RoundedBox(lo, hi, n.Corner), nil
		n.Invalidate()
	}
}

// reshapeable reports whether s is a drawn shape (not handwriting) that
// can be swapped for another closed shape filling the same box.
func reshapeable(s *document.Stroke) bool {
	return s.Tool != document.ToolHighlighter && s.Widths == nil && s.Ctrl == nil && closedOutline(s)
}

// polyVerts is the corners of a polygon shape: its own, or, for a
// straight-sided shape from before corners were kept (a few points,
// closed), its outline's points.
func polyVerts(s *document.Stroke) ([]f32.Point, bool) {
	if s.Ctrl != nil || s.Tool == document.ToolHighlighter {
		return nil, false
	}
	if s.Shape == ink.ShapeNames[ink.Polyline] {
		if len(s.Verts) >= 3 {
			return append([]f32.Point(nil), s.Verts...), true
		}
		return nil, false
	}
	if len(s.Verts) >= 3 {
		return append([]f32.Point(nil), s.Verts...), true
	}
	p := s.Points
	if s.Shape != "" || s.Widths != nil || len(p) < 4 || len(p) > 12 || p[0] != p[len(p)-1] {
		return nil, false
	}
	return append([]f32.Point(nil), p[:len(p)-1]...), true
}

// pointsBox is the box around a stroke's points (no line thickness).
func pointsBox(pts []f32.Point) (lo, hi f32.Point) {
	lo, hi = pts[0], pts[0]
	for _, p := range pts[1:] {
		lo = f32.Pt(min(lo.X, p.X), min(lo.Y, p.Y))
		hi = f32.Pt(max(hi.X, p.X), max(hi.Y, p.Y))
	}
	return lo, hi
}

// SelectionBox is the selection's box in page pt, measured along the
// lines' middles (not their thickness), so a 100×50 rectangle reads 100×50.
func (c *Canvas) SelectionBox() (document.Rect, bool) {
	if c.sel == nil {
		return document.Rect{}, false
	}
	var r document.Rect
	first := true
	for _, si := range c.sel.items {
		var b document.Rect
		if s, ok := si.item.(*document.Stroke); ok && len(s.Points) > 0 {
			b.Min, b.Max = pointsBox(s.Points)
		} else if bb, ok := document.ItemBounds(si.item); ok {
			b = bb
		} else {
			continue
		}
		if first {
			r, first = b, false
			continue
		}
		r.Min = f32.Pt(min(r.Min.X, b.Min.X), min(r.Min.Y, b.Min.Y))
		r.Max = f32.Pt(max(r.Max.X, b.Max.X), max(r.Max.Y, b.Max.Y))
	}
	return r, !first
}

// SetSelectionBox moves and stretches the selection so its box (as
// SelectionBox measures it) is r. A side that has no length (a level
// line's height) stays as it is. One undo step.
func (c *Canvas) SetSelectionBox(r document.Rect) {
	g, ok := c.SelectionBox()
	if !ok {
		return
	}
	gw, gh := g.Max.X-g.Min.X, g.Max.Y-g.Min.Y
	w, h := r.Max.X-r.Min.X, r.Max.Y-r.Min.Y
	sx, sy := float32(1), float32(1)
	if gw > 0.01 && w > 0.01 {
		sx = w / gw
	}
	if gh > 0.01 && h > 0.01 {
		sy = h / gh
	}
	c.CommitRestyle()
	c.bake()
	c.lift()
	c.sel.anchor, c.sel.sx, c.sel.sy = g.Min, sx, sy
	c.sel.move = r.Min.Sub(g.Min)
	c.bake()
}

// FlipSelection mirrors the selection left-to-right (or top-to-bottom)
// in place.
func (c *Canvas) FlipSelection(vertical bool) {
	if c.sel == nil {
		return
	}
	c.CommitRestyle()
	c.bake()
	b := c.sel.bounds
	c.lift()
	c.sel.anchor = b.Min.Add(b.Max).Mul(0.5)
	if vertical {
		c.sel.sy = -1
	} else {
		c.sel.sx = -1
	}
	c.bake()
}

// RotateSelection turns the selection by deg degrees (clockwise) about
// its middle.
func (c *Canvas) RotateSelection(deg float32) {
	if c.sel == nil {
		return
	}
	c.CommitRestyle()
	c.bake()
	b := c.sel.bounds
	c.lift()
	c.sel.pivot = b.Min.Add(b.Max).Mul(0.5)
	c.sel.rot = deg * math.Pi / 180
	c.bake()
}

// SetSelectionLineStyle sets the pattern ("", "dash", "dot", "dashdot")
// of the selected lines and shapes.
func (c *Canvas) SetSelectionLineStyle(style string) {
	c.strokeStyle(func(n *document.Stroke) bool {
		if n.Style == style {
			return false
		}
		n.Style = style
		return true
	}, false)
}

// SetSelectionFillOpacity changes how solid the selected shapes' fills
// are (shapes without a fill keep none).
func (c *Canvas) SetSelectionFillOpacity(a uint8, live bool) {
	a = max(a, 1)
	c.strokeStyle(func(n *document.Stroke) bool {
		if n.Fill.A == 0 || n.Fill.A == a {
			return false
		}
		n.Fill.A = a
		return true
	}, live)
}

// SetSelectionShape turns the selected shapes into kind, each filling
// its own box and keeping its colours, thickness and pattern. Lines and
// arrows switch among line kinds (keeping their bend); boxes, circles
// and the rest among closed shapes.
func (c *Canvas) SetSelectionShape(kind ink.Shape) {
	c.strokeStyle(func(n *document.Stroke) bool {
		if n.Shape == ink.ShapeNames[ink.Polyline] {
			return false // plan 43: a paused polyline has no other shape category
		}
		if len(n.Ctrl) >= 3 && len(n.Ctrl) <= 4 {
			if !kind.Bendable() || n.Shape == ink.ShapeNames[kind] {
				return false
			}
			n.Shape = ink.ShapeNames[kind]
			if len(n.Ctrl) == 4 {
				n.Points = ink.Curve3(kind, n.Ctrl[0], n.Ctrl[1], n.Ctrl[2], n.Ctrl[3])
			} else {
				n.Points = ink.Curve(kind, n.Ctrl[0], n.Ctrl[1], n.Ctrl[2])
			}
			return true
		}
		if !kind.Closed() || !reshapeable(n) {
			return false
		}
		// Keep how round its corners were, in the same box.
		round := float32(0)
		if st := cornerFraction(n); st > 0 {
			round = st
		}
		lo, hi := pointsBox(n.Points)
		if len(n.Verts) >= 3 {
			lo, hi = pointsBox(n.Verts)
		}
		n.Verts, n.Shape, n.Corner = nil, "", 0
		n.Points = ink.Build(kind, lo, hi)
		switch kind {
		case ink.Rect:
			n.Shape = "Rectangle"
		case ink.RoundRect:
			n.Shape, round = "Rectangle", max(round, 0.36)
		}
		if kind.Polygonal() {
			if n.Shape == "" {
				n.Verts = ink.Vertices(kind, lo, hi)
			}
			roundCorners(n, round)
		}
		return true
	}, false)
}

// cornerFraction is how round a shape's corners are, 0 (sharp) to 1.
func cornerFraction(n *document.Stroke) float32 {
	if n.Corner <= 0 {
		return 0
	}
	if lo, hi, ok := rectBox(n); ok {
		return min(1, n.Corner/max(0.01, min(hi.X-lo.X, hi.Y-lo.Y)/2))
	}
	if v, ok := polyVerts(n); ok {
		return min(1, n.Corner/max(0.01, ink.MaxCorner(v)))
	}
	return 0
}

// shapeOutline sets s (a shape being drawn from a to b) to kind, with
// its corners rounded by ShapeCorner.
func (c *Canvas) shapeOutline(s *document.Stroke, kind ink.Shape, a, b f32.Point) {
	c.buildOutline(s, kind, a, b, c.ShapeCorner)
}

// buildOutline sets s to kind from the box a..b, rounding its corners
// by fraction round (0 is sharp). The Shape tool passes ShapeCorner; a
// shape made by draw-and-hold passes 0, so a snapped shape always comes
// out with sharp corners.
func (c *Canvas) buildOutline(s *document.Stroke, kind ink.Shape, a, b f32.Point, round float32) {
	s.Points, s.Verts, s.Corner = ink.Build(kind, a, b), nil, 0
	switch {
	case kind == ink.Rect || kind == ink.RoundRect:
		s.Shape = "Rectangle"
		if kind == ink.RoundRect {
			round = max(round, 0.36)
		}
		// Keep the four corners, so a rectangle can be dragged into any
		// quadrilateral (roundCorners fills Verts from them otherwise).
		s.Verts = ink.Vertices(ink.Rect, a, b)
		if round > 0 {
			roundCorners(s, round)
		}
	case kind.Polygonal():
		s.Verts = ink.Vertices(kind, a, b)
		roundCorners(s, round)
	}
}

// SetSelectionOutlineOpacity changes how solid the selected lines and
// outlines are, leaving fills as they are (text and pictures fade as a
// whole).
func (c *Canvas) SetSelectionOutlineOpacity(a uint8, live bool) {
	a = max(a, 1)
	c.Restyle(func(it document.Item) document.Item {
		s, ok := it.(*document.Stroke)
		if !ok {
			return document.Faded(it, a)
		}
		if s.Tool == document.ToolHighlighter || s.Color.A == a {
			return it
		}
		n := s.Clone()
		n.Color.A = a
		return n
	}, live)
}
