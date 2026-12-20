package canvas

import (
	"gioui.org/f32"

	"dot/internal/document"
	"dot/internal/ink"
)

// Dragging a polygon's corners: a selected triangle, rectangle or other
// polygon shows a handle at each of its corners; dragging one moves it,
// so the shape can become any triangle or quadrilateral.

type vertexState struct {
	old, cur *document.Stroke
	layer    *document.Layer
	vertex   int // index in cur.Verts
}

// vertexHandles: on-screen corners of a single selected polygon, for a
// triangle (3), rectangle (4) or other polygon. Rectangles only once
// they carry their corners (new ones do); older ones keep the box handles.
func (c *Canvas) vertexHandles() ([]f32.Point, bool) {
	if c.sel == nil || len(c.sel.items) != 1 || c.sel.lifted {
		return nil, false
	}
	s, ok := c.sel.items[0].item.(*document.Stroke)
	if !ok {
		return nil, false
	}
	if c.ver != nil {
		s = c.ver.cur
	}
	v := vertexPoints(s)
	if len(v) < 2 || (s.Shape != ink.ShapeNames[ink.Polyline] && len(v) < 3) {
		return nil, false
	}
	hs := make([]f32.Point, len(v))
	for i, p := range v {
		hs[i] = c.toScreen(c.sel.page, p)
	}
	return hs, true
}

// vertexPoints is the draggable corners of s: its Verts, if it has
// them; a plain polygonal outline (a shape from before corners were
// kept) has none. A plan-43 polyline (open, Shape "Polyline") keeps its
// vertices in Verts too, so its corners drag the same way.
func vertexPoints(s *document.Stroke) []f32.Point {
	if s.Tool == document.ToolHighlighter {
		return nil
	}
	if s.Shape == ink.ShapeNames[ink.Polyline] {
		// Plan 44: a polyline also carries per-side controls (Ctrl), so
		// the "no Ctrl" test above would hide its corners.
		if len(s.Verts) >= 2 {
			return s.Verts
		}
		return nil
	}
	if s.Ctrl != nil {
		return nil
	}
	if len(s.Verts) >= 3 {
		return s.Verts
	}
	return nil
}

func (c *Canvas) vertexHandleAt(p f32.Point) (int, bool) {
	hs, ok := c.vertexHandles()
	if !ok {
		return 0, false
	}
	for i, q := range hs {
		if hypot(q.Sub(p)) < 13 {
			return i, true
		}
	}
	return 0, false
}

func (c *Canvas) startVertex(i int) {
	si := c.sel.items[0]
	old := si.item.(*document.Stroke)
	cur := old.Clone()
	v := vertexPoints(cur)
	if i < 0 || i >= len(v) {
		return
	}
	c.ver = &vertexState{old: old, cur: cur, layer: si.layer, vertex: i}
	c.skip[old] = true
	c.sel.page.Touch()
	c.gesture, c.gPage = gVertex, c.sel.page
}

func (c *Canvas) dragVertex(pt f32.Point) {
	vs := c.ver
	s := vs.cur
	v := vertexPoints(s)
	if vs.vertex < 0 || vs.vertex >= len(v) {
		return
	}
	v[vs.vertex] = pt
	s.Verts = v
	if s.Shape == ink.ShapeNames[ink.Polyline] {
		// Plan 44: a polyline's vertex drags normally go through the bend
		// handles (dragBendPolyline, which also carries side controls);
		// this path keeps the straight-side render if reached directly.
		s.Points = ink.PolylinePoints(v)
		s.Invalidate()
		return
	}
	s.Corner = min(s.Corner, ink.MaxCorner(v))
	s.Points = ink.RoundPoly(v, s.Corner)
	s.Invalidate()
}

func (c *Canvas) finishVertex() {
	vs := c.ver
	c.ver = nil
	delete(c.skip, vs.old)
	batch := document.Batch{&document.Splice{Page: c.gPage, Layer: vs.layer, Old: vs.old, New: []document.Item{vs.cur}}}
	c.History.Do(c.Doc, batch)
	c.sel = newSelection(c.gPage, []selItem{{vs.layer, vs.cur}})
}
