package canvas

import (
	"fmt"
	"image"
	"image/color"
	"math/rand/v2"
	"slices"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/document"
	"dot/internal/ink"
)

// ---- groups: items that select and move as one ----

// expandGroups adds every member of the groups the items belong to.
func expandGroups(page *document.Page, items []selItem) []selItem {
	groups := map[string]bool{}
	in := map[document.Item]bool{}
	for _, si := range items {
		in[si.item] = true
		if g := document.GroupOf(si.item); g != "" {
			groups[g] = true
		}
	}
	if len(groups) == 0 {
		return items
	}
	for _, l := range page.Layers {
		if l.Hidden {
			continue
		}
		for _, it := range l.Items {
			if !in[it] && groups[document.GroupOf(it)] {
				items = append(items, selItem{l, it})
			}
		}
	}
	return items
}

// SelectionGrouped reports whether the selection is exactly one group.
func (c *Canvas) SelectionGrouped() bool {
	if c.sel == nil {
		return false
	}
	g := document.GroupOf(c.sel.items[0].item)
	for _, si := range c.sel.items {
		if document.GroupOf(si.item) != g {
			return false
		}
	}
	return g != ""
}

// Group makes the selection one group (⌘G); Ungroup breaks it up.
func (c *Canvas) Group() {
	if c.sel == nil || len(c.sel.items) < 2 {
		return
	}
	g := newGroupID()
	c.Restyle(func(it document.Item) document.Item { return document.Grouped(it, g) }, false)
}

func (c *Canvas) Ungroup() {
	c.Restyle(func(it document.Item) document.Item {
		if document.GroupOf(it) == "" {
			return it
		}
		return document.Grouped(it, "")
	}, false)
}

func newGroupID() string { return fmt.Sprintf("g%x", rand.Uint64()) }

// ---- stickers ----

// SelectedItems is a copy of the selection, moved so its top-left is at
// the origin (for saving as a sticker).
func (c *Canvas) SelectedItems() []document.Item {
	if c.sel == nil {
		return nil
	}
	c.bake()
	m := f32.AffineId().Offset(c.sel.bounds.Min.Mul(-1))
	var out []document.Item
	for _, si := range c.sel.items {
		out = append(out, document.WithLock(document.Grouped(document.Transformed(si.item, m, 1), ""), false))
	}
	return out
}

// InsertItems adds copies of items in the middle of the view, as one
// group, and selects them.
func (c *Canvas) InsertItems(items []document.Item) {
	if len(items) == 0 {
		return
	}
	page, ctr := c.viewCenter()
	b, _ := (&document.Page{Layers: []*document.Layer{{Items: items}}}).ContentBounds()
	m := f32.AffineId().Offset(ctr.Sub(b.Min.Add(b.Max).Mul(0.5)))
	g := ""
	if len(items) > 1 {
		g = newGroupID()
	}
	c.ClearSelection()
	layer := page.TopLayer()
	var batch document.Batch
	var sel []selItem
	for _, it := range items {
		n := document.Grouped(document.Transformed(it, m, 1), g)
		batch = append(batch, &document.AddItem{Page: page, Layer: layer, Item: n})
		sel = append(sel, selItem{layer, n})
	}
	c.History.Do(c.Doc, batch)
	c.Tool = Select
	c.sel = newSelection(page, sel)
	var put []document.Item
	for _, si := range sel {
		put = append(put, si.item)
	}
	c.bounceIn(page, put) // drops in
}

// ---- locking ----

// LockSelection locks the selected items in place and lets them go.
func (c *Canvas) LockSelection() {
	if c.sel == nil {
		return
	}
	c.Restyle(func(it document.Item) document.Item { return document.WithLock(it, true) }, false)
	c.sel = nil
}

// lockHint is a locked item the user tapped: it gets an outline and an
// Unlock button (laid out by the app).
type lockHint struct {
	page  *document.Page
	layer *document.Layer
	item  document.Item
}

// hintLocked notes the topmost locked item under a tap at pt, if any.
func (c *Canvas) hintLocked(page *document.Page, pt f32.Point) {
	for li := len(page.Layers) - 1; li >= 0; li-- {
		l := page.Layers[li]
		if l.Hidden {
			continue
		}
		for i := len(l.Items) - 1; i >= 0; i-- {
			if it := l.Items[i]; document.IsLocked(it) && hitItem(it, pt, 4/c.scale) {
				c.lockHint = &lockHint{page, l, it}
				return
			}
		}
	}
}

// LockHintRect is the on-screen box of the tapped locked item.
func (c *Canvas) LockHintRect() (image.Rectangle, bool) {
	h := c.lockHint
	if h == nil || c.pageIndex(h.page) < 0 || !slices.Contains(h.layer.Items, h.item) {
		c.lockHint = nil
		return image.Rectangle{}, false
	}
	b, _ := document.ItemBounds(h.item)
	a, z := c.toScreen(h.page, b.Min), c.toScreen(h.page, b.Max)
	return image.Rect(int(a.X), int(a.Y), int(z.X), int(z.Y)).Inset(-6), true
}

// UnlockHinted unlocks just the tapped locked item and selects it.
func (c *Canvas) UnlockHinted() {
	h := c.lockHint
	c.lockHint = nil
	if h == nil || !slices.Contains(h.layer.Items, h.item) {
		return
	}
	n := document.WithLock(h.item, false)
	c.History.Do(c.Doc, &document.Splice{Page: h.page, Layer: h.layer, Old: h.item, New: []document.Item{n}})
	c.Tool = Select
	c.sel = newSelection(h.page, []selItem{{h.layer, n}})
}

// drawLockHint outlines the tapped locked item, dashed, so it's clear
// what the Unlock button is for.
func (c *Canvas) drawLockHint(gtx layout.Context) {
	r, ok := c.LockHintRect()
	if !ok {
		return
	}
	col := color.NRGBA{0x9a, 0x9a, 0xa8, 0xff}
	dash, gap := gtx.Dp(6), gtx.Dp(4)
	edge := func(a, b image.Point) {
		d := b.Sub(a)
		n := max(abs(d.X), abs(d.Y))
		for s := 0; s < n; s += dash + gap {
			e := min(s+dash, n)
			p0 := a.Add(d.Mul(s).Div(max(n, 1)))
			p1 := a.Add(d.Mul(e).Div(max(n, 1)))
			paint.FillShape(gtx.Ops, col, clip.Rect{Min: image.Pt(min(p0.X, p1.X)-1, min(p0.Y, p1.Y)-1), Max: image.Pt(max(p0.X, p1.X)+1, max(p0.Y, p1.Y)+1)}.Op())
		}
	}
	edge(r.Min, image.Pt(r.Max.X, r.Min.Y))
	edge(image.Pt(r.Max.X, r.Min.Y), r.Max)
	edge(r.Max, image.Pt(r.Min.X, r.Max.Y))
	edge(image.Pt(r.Min.X, r.Max.Y), r.Min)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// LockedCount is how many items are locked on the current page.
func (c *Canvas) LockedCount() int {
	n := 0
	for _, l := range c.Doc.Pages[c.Current()].Layers {
		for _, it := range l.Items {
			if document.IsLocked(it) {
				n++
			}
		}
	}
	return n
}

// UnlockAll unlocks every item on the current page and selects them.
func (c *Canvas) UnlockAll() {
	page := c.Doc.Pages[c.Current()]
	c.ClearSelection()
	var batch document.Batch
	var items []selItem
	for _, l := range page.Layers {
		for _, it := range l.Items {
			if document.IsLocked(it) {
				n := document.WithLock(it, false)
				batch = append(batch, &document.Splice{Page: page, Layer: l, Old: it, New: []document.Item{n}})
				items = append(items, selItem{l, n})
			}
		}
	}
	if len(batch) == 0 {
		return
	}
	c.History.Do(c.Doc, batch)
	c.Tool = Select
	c.sel = newSelection(page, items)
}

// ---- stacking order ----

// Arrange brings the selection in front of everything else on its
// layers, or sends it behind (back). Selected items keep their order
// among themselves.
func (c *Canvas) Arrange(front bool) {
	if c.sel == nil {
		return
	}
	c.bake()
	in := map[document.Item]bool{}
	for _, si := range c.sel.items {
		in[si.item] = true
	}
	var batch document.Batch
	for _, l := range c.sel.page.Layers {
		var picked, rest []document.Item
		for _, it := range l.Items {
			if in[it] {
				picked = append(picked, it)
			} else {
				rest = append(rest, it)
			}
		}
		if len(picked) == 0 || len(rest) == 0 {
			continue
		}
		n := append(append([]document.Item(nil), rest...), picked...)
		if !front {
			n = append(append([]document.Item(nil), picked...), rest...)
		}
		same := true
		for i := range n {
			same = same && n[i] == l.Items[i]
		}
		if !same {
			batch = append(batch, &document.SetItems{Page: c.sel.page, Layer: l, Old: l.Items, New: n})
		}
	}
	if len(batch) > 0 {
		c.History.Do(c.Doc, batch)
	}
}

// ---- restyling the selection (sliders & toggles in the panel) ----

type restyleState struct {
	base    []selItem
	applied document.Batch
}

// Restyle replaces each selected item with fn(item); returning the item
// itself leaves it as it is. While live (a slider being dragged) the
// change shows without an undo step; a non-live call or CommitRestyle
// records the whole drag as one.
func (c *Canvas) Restyle(fn func(document.Item) document.Item, live bool) {
	if c.sel == nil {
		return
	}
	if c.restyle == nil {
		c.bake()
		c.restyle = &restyleState{base: append([]selItem(nil), c.sel.items...)}
	}
	rs := c.restyle
	rs.applied.Revert(c.Doc)
	rs.applied = nil
	for i, si := range rs.base {
		c.sel.items[i] = si
		n := fn(si.item)
		if n == nil || n == si.item {
			continue
		}
		sp := &document.Splice{Page: c.sel.page, Layer: si.layer, Old: si.item, New: []document.Item{n}}
		sp.Apply(c.Doc)
		rs.applied = append(rs.applied, sp)
		c.sel.items[i].item = n
	}
	c.sel.recomputeBounds()
	if !live {
		c.CommitRestyle()
	}
}

// CommitRestyle records a live restyle as one undo step.
func (c *Canvas) CommitRestyle() {
	rs := c.restyle
	c.restyle = nil
	if rs != nil && len(rs.applied) > 0 {
		c.History.Push(c.Doc, rs.applied)
	}
}

// SelStyle describes the selection for the panel.
type SelStyle struct {
	Strokes bool    // has lines or shapes (thickness, hand-drawn)
	Width   float32 // the first one's thickness
	Sketch  bool
	Rects   bool    // has shapes with corners: boxes, triangles, stars... (corner roundness)
	Corner  float32 // the first one's roundness, 0–1
	Opacity uint8
	Color   color.NRGBA // the first line or shape's outline colour
	Style   string      // the first one's line pattern
	Fills   bool        // has shapes with an inside (fill colour, fill opacity)
	Fill    color.NRGBA // the first of those's fill (A == 0: none)
	Shapes  bool        // has drawn shapes that can become another shape
	Lines   bool        // has lines or arrows (can become another kind)
}

func (c *Canvas) SelectionStyle() (SelStyle, bool) {
	var st SelStyle
	if c.sel == nil {
		return st, false
	}
	st.Opacity = 255
	first := true
	for _, si := range c.sel.items {
		if first {
			st.Opacity, first = document.Opacity(si.item), false
		}
		s, ok := si.item.(*document.Stroke)
		if !ok || s.Tool == document.ToolHighlighter {
			continue
		}
		if !st.Strokes {
			st.Strokes, st.Width, st.Sketch = true, s.Width, s.Sketch
			st.Color, st.Style = s.Color, s.Style
		}
		if !st.Fills && (closedOutline(s) || s.Fill.A > 0) {
			st.Fills, st.Fill = true, s.Fill
		}
		st.Shapes = st.Shapes || reshapeable(s)
		st.Lines = st.Lines || len(s.Ctrl) >= 3
		if !st.Rects {
			if lo, hi, ok := rectBox(s); ok {
				st.Rects = true
				st.Corner = s.Corner / max(0.01, min(hi.X-lo.X, hi.Y-lo.Y)/2)
			} else if v, ok := polyVerts(s); ok {
				st.Rects = true
				st.Corner = min(1, s.Corner/max(0.01, ink.MaxCorner(v)))
			}
		}
	}
	return st, true
}

// rectBox is the box of a rectangle (rounded or not).
func rectBox(s *document.Stroke) (lo, hi f32.Point, ok bool) {
	if s.Ctrl != nil || len(s.Points) < 4 {
		return lo, hi, false
	}
	if s.Shape != "Rectangle" {
		// A plain rectangle from before shapes were labelled.
		p := s.Points
		if s.Shape != "" || len(p) != 5 || p[0] != p[4] {
			return lo, hi, false
		}
		for i := 1; i < 5; i++ {
			if p[i].X != p[i-1].X && p[i].Y != p[i-1].Y {
				return lo, hi, false
			}
		}
	}
	lo, hi = s.Points[0], s.Points[0]
	for _, p := range s.Points {
		lo = f32.Pt(min(lo.X, p.X), min(lo.Y, p.Y))
		hi = f32.Pt(max(hi.X, p.X), max(hi.Y, p.Y))
	}
	return lo, hi, true
}

// strokeStyle restyles the selection's lines and shapes with fn.
func (c *Canvas) strokeStyle(fn func(n *document.Stroke) bool, live bool) {
	c.Restyle(func(it document.Item) document.Item {
		s, ok := it.(*document.Stroke)
		if !ok || s.Tool == document.ToolHighlighter {
			return it
		}
		n := s.Clone()
		if !fn(n) {
			return it
		}
		n.Invalidate()
		return n
	}, live)
}

// SetSelectionWidth sets the thickness of the selected lines and shapes.
func (c *Canvas) SetSelectionWidth(w float32, live bool) {
	c.strokeStyle(func(n *document.Stroke) bool {
		if n.Width <= 0 {
			return false
		}
		k := w / n.Width
		for i := range n.Widths {
			n.Widths[i] *= k
		}
		n.Width = w
		return true
	}, live)
}

// SetSelectionCorners rounds the selected shapes' corners: 0 sharp,
// 1 as round as they go (a box's short sides become half circles).
func (c *Canvas) SetSelectionCorners(f float32, live bool) {
	c.strokeStyle(func(n *document.Stroke) bool { return roundCorners(n, f) }, live)
}

// roundCorners rounds a box's or polygon's corners to fraction f of the
// most they take; false if n has no corners.
func roundCorners(n *document.Stroke, f float32) bool {
	if lo, hi, ok := rectBox(n); ok {
		n.Corner = f * min(hi.X-lo.X, hi.Y-lo.Y) / 2
		n.Shape, n.Points, n.Widths = "Rectangle", ink.RoundedBox(lo, hi, n.Corner), nil
		return true
	}
	v, ok := polyVerts(n)
	if !ok {
		return false
	}
	n.Verts, n.Corner, n.Widths = v, f*ink.MaxCorner(v), nil
	n.Points = ink.RoundPoly(v, n.Corner)
	return true
}

func (c *Canvas) SetSelectionSketch(on bool) {
	c.strokeStyle(func(n *document.Stroke) bool { n.Sketch = on; return true }, false)
}

func (c *Canvas) SetSelectionOpacity(a uint8, live bool) {
	c.Restyle(func(it document.Item) document.Item { return document.Faded(it, a) }, live)
}

// ---- snap guides while moving ----

type guide struct{ a, b f32.Point }

var guideColor = color.NRGBA{0xff, 0x3d, 0x9a, 0xff}

// snapMove nudges a move of the selection so an edge or centre lines up
// with another item's (or the page's), and returns the guides to show.
func (c *Canvas) snapMove(mv f32.Point) (f32.Point, []guide) {
	if !c.snapHeld { // plan 28: snapping is off unless the modifier is held
		return mv, nil
	}
	s := c.sel
	skip := map[document.Item]bool{}
	for _, si := range s.items {
		skip[si.item] = true
	}
	for _, f := range s.followers {
		skip[f.old] = true
		if f.label != nil {
			skip[f.label] = true
		}
	}
	targets := []document.Rect{{Max: f32.Pt(s.page.Width, s.page.Height)}}
	for _, l := range s.page.Layers {
		if l.Hidden {
			continue
		}
		for _, it := range l.Items {
			if r, ok := document.ItemBounds(it); ok && !skip[it] {
				targets = append(targets, r)
			}
		}
	}
	thr := 6 / c.scale
	b := s.bounds
	at := func(r document.Rect, x bool) [3]float32 {
		if x {
			return [3]float32{r.Min.X, (r.Min.X + r.Max.X) / 2, r.Max.X}
		}
		return [3]float32{r.Min.Y, (r.Min.Y + r.Max.Y) / 2, r.Max.Y}
	}
	moved := document.Rect{Min: b.Min.Add(mv), Max: b.Max.Add(mv)}
	var guides []guide
	for _, x := range []bool{true, false} {
		var best, line float32
		var hit document.Rect
		found := false
		for _, r := range targets {
			for _, t := range at(r, x) {
				for _, v := range at(moved, x) {
					if d := t - v; abs32(d) <= thr && (!found || abs32(d) < abs32(best)) {
						best, line, hit, found = d, t, r, true
					}
				}
			}
		}
		if !found {
			continue
		}
		if x {
			mv.X += best
		} else {
			mv.Y += best
		}
		moved = document.Rect{Min: b.Min.Add(mv), Max: b.Max.Add(mv)}
		if x {
			guides = append(guides, guide{f32.Pt(line, min(moved.Min.Y, hit.Min.Y)-8), f32.Pt(line, max(moved.Max.Y, hit.Max.Y)+8)})
		} else {
			guides = append(guides, guide{f32.Pt(min(moved.Min.X, hit.Min.X)-8, line), f32.Pt(max(moved.Max.X, hit.Max.X)+8, line)})
		}
	}
	return mv, guides
}

func (c *Canvas) drawGuides(gtx layout.Context, p *document.Page) {
	if c.gesture != gMove || c.sel == nil || c.sel.page != p {
		return
	}
	for _, g := range c.guides {
		var path clip.Path
		path.Begin(gtx.Ops)
		path.MoveTo(g.a)
		path.LineTo(g.b)
		paint.FillShape(gtx.Ops, guideColor, clip.Stroke{Path: path.End(), Width: 1.2 / c.scale}.Op())
	}
}

// ---- labels on arrows ----

// arrowAt is the topmost line or arrow near pt.
func (c *Canvas) arrowAt(page *document.Page, pt f32.Point) *document.Stroke {
	for li := len(page.Layers) - 1; li >= 0; li-- {
		l := page.Layers[li]
		if l.Hidden {
			continue
		}
		for i := len(l.Items) - 1; i >= 0; i-- {
			if s, ok := l.Items[i].(*document.Stroke); ok && !s.Locked && !polyLine(s) && len(s.Ctrl) >= 3 && len(s.Ctrl) <= 4 && hits(s, pt, 6/c.scale) {
				return s
			}
		}
	}
	return nil
}

// arrowMid is the point at t=0.5 of the line, quadratic or cubic.
func arrowMid(s *document.Stroke) f32.Point {
	if len(s.Ctrl) == 4 {
		return s.Ctrl[0].Mul(0.125).Add(s.Ctrl[1].Mul(0.375)).Add(s.Ctrl[2].Mul(0.375)).Add(s.Ctrl[3].Mul(0.125))
	}
	return ink.MidPoint(s.Ctrl[0], s.Ctrl[1], s.Ctrl[2])
}

// arrowLabel finds the label sitting on arrow s.
func arrowLabel(page *document.Page, s *document.Stroke) (*document.RawElement, *document.Layer) {
	if polyLine(s) || len(s.Ctrl) < 3 || len(s.Ctrl) > 4 {
		return nil, nil
	}
	mid := arrowMid(s)
	for _, l := range page.Layers {
		for _, it := range l.Items {
			if r, ok := it.(*document.RawElement); ok && r.Name == "text" && r.Attr("inkBg") != "" {
				if b, ok := document.ItemBounds(r); ok && b.Expand(4).Contains(mid) {
					return r, l
				}
			}
		}
	}
	return nil, nil
}

// carried is label moved by as much as its arrow's middle moved.
func carried(label *document.RawElement, from, to *document.Stroke) document.Item {
	d := arrowMid(to).Sub(arrowMid(from))
	return document.Transformed(label, f32.AffineId().Offset(d), 1)
}
