package canvas

import (
	"math"
	"slices"

	"dot/internal/document"
	"gioui.org/f32"
)

// cleanableInk excludes objects that use strokes as a storage format.
// Unlabelled closed outlines with no pressure data may be legacy shapes.
func cleanableInk(it document.Item) (*document.Stroke, bool) {
	s, ok := it.(*document.Stroke)
	return s, ok && s.Tool == document.ToolPen && len(s.Points) >= 5 &&
		!s.Locked && s.Shape == "" && len(s.Ctrl) == 0 && len(s.Verts) == 0 &&
		s.Bind == 0 && s.Fill.A == 0 && s.Style == "" && !s.Sketch &&
		(s.Widths != nil || !closedOutline(s))
}

// CanCleanInk is a cheap eligibility check for the contextual selection bar.
func (c *Canvas) CanCleanInk() bool {
	if c.sel == nil {
		return false
	}
	for _, item := range c.sel.items {
		if _, ok := cleanableInk(item.item); ok && !item.layer.Hidden {
			return true
		}
	}
	return false
}

// cleanedInk gently damps sideways wobble without resampling the stroke. This
// keeps pressure at its original point indices and preserves endpoints and
// pen lifts. Use page units, so the result doesn't depend on reader zoom.
func cleanedInk(s *document.Stroke) *document.Stroke {
	const (
		near = 0.04 // ignore duplicate samples / subvisual changes
		far  = 3.5  // leave sparse sampling and large intentional features alone
		keep = 0.38 // max change in page points in one pass
	)
	pts := s.Points
	var out *document.Stroke
	for i := 2; i+2 < len(pts); i++ {
		p, prev, next := pts[i], pts[i-1], pts[i+1]
		in, end := p.Sub(prev), next.Sub(p)
		a, b := hypot(in), hypot(end)
		if !(near <= a && a <= far && near <= b && b <= far) {
			continue
		}
		if in.X*end.X+in.Y*end.Y < 0.30*a*b { // preserve sharp bends
			continue
		}
		// Project onto the chord, rather than averaging x/y independently.
		// This avoids pulling unevenly sampled points along the stroke.
		chord := next.Sub(prev)
		length := hypot(chord)
		normal := f32.Pt(-chord.Y/length, chord.X/length)
		off := in.X*normal.X + in.Y*normal.Y
		if abs := float32(math.Abs(float64(off))); !(near <= abs && abs <= 1.5) {
			continue
		}
		// A strong outer turn is an intentional corner near this point,
		// even if the three samples closest to the point are nearly straight.
		v := p.Sub(pts[i-2])
		w := pts[i+2].Sub(p)
		if v.X*w.X+v.Y*w.Y <= 0.25*hypot(v)*hypot(w) {
			continue
		}
		maxMove := min(keep, 0.18*min(a, b))
		delta := max(-maxMove, min(maxMove, 0.55*off))
		// Keep any crossing/loop that already nearly touches intact as
		// much as possible by keeping every modification local and small.
		if out == nil {
			out = s.Clone()
			out.Invalidate()
		}
		out.Points[i] = p.Sub(normal.Mul(delta))
	}
	return out
}

type inkChange struct {
	index         int
	before, after *document.Stroke
}

type cleanInkLayer struct {
	page    *document.Page
	layer   *document.Layer
	changes []inkChange
}

func (e *cleanInkLayer) Apply(*document.Document)  { e.replace(false) }
func (e *cleanInkLayer) Revert(*document.Document) { e.replace(true) }

func (e *cleanInkLayer) replace(reverse bool) {
	// Clone once per layer, not once per stroke. The prior slice might
	// be held by an earlier reorder command or a pending save snapshot.
	items := slices.Clone(e.layer.Items)
	for _, change := range e.changes {
		if reverse {
			items[change.index] = change.before
		} else {
			items[change.index] = change.after
		}
	}
	e.layer.Items = items
	e.page.Touch()
}

// CleanSelectedInk replaces only explicitly selected pen strokes. Nothing is
// scheduled while writing or scrolling, and the whole action undoes at once.
func (c *Canvas) CleanSelectedInk() int {
	if c.gesture != gNone || c.Doc == nil || c.History == nil || !c.CanCleanInk() {
		return 0
	}
	c.CommitRestyle()
	c.bake()
	s := c.sel
	selected := make(map[document.Item]int, len(s.items))
	for i, item := range s.items {
		selected[item.item] = i
	}
	var action document.Batch
	count := 0
	for _, layer := range s.page.Layers {
		if layer.Hidden {
			continue
		}
		var changes []inkChange
		for i, it := range layer.Items {
			si, found := selected[it]
			if !found || s.items[si].layer != layer {
				continue
			}
			old, ok := cleanableInk(it)
			if !ok {
				continue
			}
			if next := cleanedInk(old); next != nil {
				changes = append(changes, inkChange{i, old, next})
				s.items[si].item = next
				count++
			}
		}
		if len(changes) > 0 {
			action = append(action, &cleanInkLayer{page: s.page, layer: layer, changes: changes})
		}
	}
	if count > 0 {
		c.History.Do(c.Doc, action)
		s.recomputeBounds()
	}
	return count
}
