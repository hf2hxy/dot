package canvas

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/document"
	"dot/internal/ink"
)

// ---- connectors: lines & arrows that stick to shapes, Excalidraw-style ----
//
// An arrow end drawn onto a box sticks to it (Stroke.Bind). Which box is
// worked out from geometry, so nothing else needs saving: a stuck end sits
// just outside its box's outline, aimed at the box's centre. Moving or
// resizing the box re-aims the end, so the arrow follows.

const (
	bindGap   = 4  // pt between a stuck end and the shape's outline
	bindReach = 10 // screen px outside a shape that still snaps to it
	sproutGap = 56 // pt between a shape and one sprouted from it
	sproutOff = 30 // screen px from the selection box to a side handle
)

// connState is a connector being dragged out of a shape's side handle.
type connState struct {
	from  *document.Stroke
	layer *document.Layer
	dir   int       // 0 right, 1 down, 2 left, 3 up
	at    f32.Point // screen px of the press
}

// follower is an arrow stuck to a shape that is being moved.
type follower struct {
	layer *document.Layer
	old   *document.Stroke
	a, b  *document.Stroke // the shapes its ends are stuck to, or nil
	// label: the arrow's label (if any), which rides along.
	label  *document.RawElement
	llayer *document.Layer
}

var dirs = [4]f32.Point{{X: 1}, {Y: 1}, {X: -1}, {Y: -1}}

func centre(s *document.Stroke) f32.Point {
	b := s.Bounds()
	return b.Min.Add(b.Max).Mul(0.5)
}

// connectable reports whether arrows can stick to s.
func connectable(s *document.Stroke) bool {
	return s.Tool != document.ToolHighlighter && closedOutline(s)
}

func outlineDist(p f32.Point, pts []f32.Point) float32 {
	best := float32(1e9)
	for i := range pts {
		best = min(best, segDist2(p, pts[i], pts[(i+1)%len(pts)]))
	}
	return float32(sqrt(float64(best)))
}

// cross returns where segments a-b and p-q meet, as a fraction of a-b.
func cross(a, b, p, q f32.Point) (float32, bool) {
	r, s := b.Sub(a), q.Sub(p)
	den := r.X*s.Y - r.Y*s.X
	if den > -1e-9 && den < 1e-9 {
		return 0, false
	}
	ap := p.Sub(a)
	t := (ap.X*s.Y - ap.Y*s.X) / den
	u := (ap.X*r.Y - ap.Y*r.X) / den
	return t, t >= 0 && t <= 1 && u >= 0 && u <= 1
}

// edgePoint is where an end of connector w wide, aimed from toward at
// shape s, sits: on the line from s's centre to toward, just outside the
// outline.
func edgePoint(s *document.Stroke, toward f32.Point, w float32) f32.Point {
	b := s.Bounds()
	ctr := b.Min.Add(b.Max).Mul(0.5)
	d := toward.Sub(ctr)
	l := hypot(d)
	if l < 1e-3 {
		d, l = f32.Pt(1, 0), 1
	}
	u := d.Div(l)
	far := ctr.Add(u.Mul(b.Max.X - b.Min.X + b.Max.Y - b.Min.Y))
	best := float32(0)
	for i, p := range s.Points {
		if t, ok := cross(ctr, far, p, s.Points[(i+1)%len(s.Points)]); ok && t > best {
			best = t // the outermost crossing, for concave shapes like stars
		}
	}
	hit := ctr.Add(far.Sub(ctr).Mul(best))
	return hit.Add(u.Mul(bindGap + (s.Width+w)/2))
}

// stuckTo reports whether an end at p of a connector w wide sits on s.
func stuckTo(s *document.Stroke, p f32.Point, w float32) bool {
	reach := bindGap + (s.Width+w)/2 + 3
	return s.Bounds().Expand(reach).Contains(p) && (pointInPoly(p, s.Points) || outlineDist(p, s.Points) <= reach)
}

// stuckShapes finds the shapes an arrow's stuck ends are on.
func stuckShapes(page *document.Page, s *document.Stroke) (a, b *document.Stroke) {
	if polyLine(s) || s.Bind == 0 || len(s.Ctrl) < 3 || len(s.Ctrl) > 4 {
		return nil, nil
	}
	end := len(s.Ctrl) - 1
	for _, l := range page.Layers {
		for _, it := range l.Items {
			sh, ok := it.(*document.Stroke)
			if !ok || sh == s || !connectable(sh) {
				continue
			}
			// Later items are on top: let them win.
			if s.Bind&document.BindStart != 0 && stuckTo(sh, s.Ctrl[0], s.Width) {
				a = sh
			}
			if s.Bind&document.BindEnd != 0 && stuckTo(sh, s.Ctrl[end], s.Width) {
				b = sh
			}
		}
	}
	return a, b
}

// snapTarget is the topmost shape on page that pt is in or just outside
// of, other than not.
func (c *Canvas) snapTarget(page *document.Page, pt f32.Point, not *document.Stroke) *document.Stroke {
	if !c.snapHeld { // plan 28: snapping is off unless the modifier is held
		return nil
	}
	reach := bindReach / c.scale
	var near *document.Stroke
	nearD := reach
	for li := len(page.Layers) - 1; li >= 0; li-- {
		l := page.Layers[li]
		if l.Hidden {
			continue
		}
		for i := len(l.Items) - 1; i >= 0; i-- {
			s, ok := l.Items[i].(*document.Stroke)
			if !ok || s == not || !connectable(s) || !s.Bounds().Expand(reach).Contains(pt) {
				continue
			}
			if pointInPoly(pt, s.Points) {
				return s
			}
			if d := outlineDist(pt, s.Points); d < nearD {
				near, nearD = s, d
			}
		}
	}
	return near
}

// aim re-points a connector's ends at the shapes they're stuck to (nil:
// that end stays put), keeping any bend, and sets its Bind bits.
func aim(s *document.Stroke, sa, sb *document.Stroke) {
	if polyLine(s) || (len(s.Ctrl) != 3 && len(s.Ctrl) != 4) {
		return // a polyline's Ctrl is per side, not a line's a/ctrl/b
	}
	cubic := len(s.Ctrl) == 4
	a, b := s.Ctrl[0], s.Ctrl[len(s.Ctrl)-1]
	bend := arrowMid(s).Sub(a.Add(b).Mul(0.5))
	s.Bind = 0
	if sa == nil && sb == nil {
		return
	}
	pa, pb := a, b // where each end is headed: a free end, or a shape's centre
	if sa != nil {
		pa = centre(sa)
		s.Bind |= document.BindStart
	}
	if sb != nil {
		pb = centre(sb)
		s.Bind |= document.BindEnd
	}
	ta, tb := pb, pa // straight: each end points at the other
	if hypot(bend) > 0.5 {
		mid := pa.Add(pb).Mul(0.5).Add(bend)
		ta, tb = mid, mid
	}
	if sa != nil {
		a = edgePoint(sa, ta, s.Width)
	}
	if sb != nil {
		b = edgePoint(sb, tb, s.Width)
	}
	target := a.Add(b).Mul(0.5).Add(bend) // where t=0.5 should land
	kind := ink.ShapeByName(s.Shape)
	if cubic {
		c1, c2 := s.Ctrl[1], s.Ctrl[2]
		want := f32.Pt((8*target.X-a.X-b.X)/3, (8*target.Y-a.Y-b.Y)/3)
		d := want.Sub(c1.Add(c2)).Mul(0.5)
		s.Ctrl = []f32.Point{a, c1.Add(d), c2.Add(d), b}
		s.Points = ink.Curve3(kind, a, s.Ctrl[1], s.Ctrl[2], b)
	} else {
		ctl := ink.ControlFor(a, target, b)
		s.Ctrl = []f32.Point{a, ctl, b}
		s.Points = ink.Curve(kind, a, ctl, b)
	}
	s.Invalidate()
}

// ---- arrows that follow a moved selection ----

// findFollowers collects the arrows stuck to the selection (but not in
// it), and hides them from the cached page so they can be drawn live.
func (c *Canvas) findFollowers() {
	s := c.sel
	in := map[document.Item]bool{}
	for _, si := range s.items {
		in[si.item] = true
	}
	s.followers = s.followers[:0]
	for _, l := range s.page.Layers {
		for _, it := range l.Items {
			a, ok := it.(*document.Stroke)
			if !ok || a.Bind == 0 || a.Locked || in[a] {
				continue
			}
			sa, sb := stuckShapes(s.page, a)
			if in[sa] || in[sb] {
				f := follower{layer: l, old: a, a: sa, b: sb}
				if lb, ll := arrowLabel(s.page, a); lb != nil && !in[lb] {
					f.label, f.llayer = lb, ll
					c.skip[lb] = true
				}
				s.followers = append(s.followers, f)
				c.skip[a] = true
			}
		}
	}
}

// followed is f's arrow re-aimed at its shapes after the live transform.
func (s *selection) followed(f follower) *document.Stroke {
	m, sc := s.transform()
	moved := func(sh *document.Stroke) *document.Stroke {
		for _, si := range s.items {
			if si.item == sh {
				return document.Transformed(sh, m, sc).(*document.Stroke)
			}
		}
		return sh
	}
	n := f.old.Clone()
	aim(n, moved(f.a), moved(f.b))
	return n
}

// keptBind is a selected arrow's Bind once moved with the selection in:
// an end stays stuck only if its shape comes along, so an arrow dragged
// on its own comes off its boxes.
func (s *selection) keptBind(a *document.Stroke, in map[document.Item]bool) uint8 {
	sa, sb := stuckShapes(s.page, a)
	bind := a.Bind
	if sa == nil || !in[sa] {
		bind &^= document.BindStart
	}
	if sb == nil || !in[sb] {
		bind &^= document.BindEnd
	}
	return bind
}

// ---- side handles: drag out a connector, or click for a connected copy ----

// sproutShape is the one shape selected (plus maybe its label), if any.
func (c *Canvas) sproutShape() (*document.Stroke, *document.Layer, bool) {
	if c.sel == nil || c.sel.lifted || c.bend != nil || c.Tool != Select || c.gesture != gNone {
		return nil, nil, false
	}
	var shape *document.Stroke
	var layer *document.Layer
	for _, si := range c.sel.items {
		switch it := si.item.(type) {
		case *document.Stroke:
			if shape != nil || !connectable(it) {
				return nil, nil, false
			}
			shape, layer = it, si.layer
		case *document.RawElement:
			if it.Name != "text" {
				return nil, nil, false
			}
		}
	}
	return shape, layer, shape != nil
}

// sproutHandles: on-screen side handles of the selected shape.
func (c *Canvas) sproutHandles() ([4]f32.Point, bool) {
	var hs [4]f32.Point
	if _, _, ok := c.sproutShape(); !ok {
		return hs, false
	}
	r := c.selScreenRect()
	mid := f32.Pt(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	half := f32.Pt(float32(r.Dx())/2+sproutOff, float32(r.Dy())/2+sproutOff)
	for i, d := range dirs {
		hs[i] = mid.Add(f32.Pt(d.X*half.X, d.Y*half.Y))
	}
	return hs, true
}

func (c *Canvas) sproutHandleAt(p f32.Point) (int, bool) {
	hs, ok := c.sproutHandles()
	if !ok {
		return 0, false
	}
	for i, q := range hs {
		if hypot(q.Sub(p)) < 12 {
			return i, true
		}
	}
	return 0, false
}

func (c *Canvas) drawSproutHandles(gtx layout.Context) {
	hs, ok := c.sproutHandles()
	if !ok {
		return
	}
	r, arm, th := gtx.Dp(9), gtx.Dp(4), max(1, gtx.Dp(1))
	white := color.NRGBA{255, 255, 255, 255}
	for _, q := range hs {
		p := image.Pt(int(q.X), int(q.Y))
		a := Accent
		if c.hovering && hypot(c.hover.Sub(q)) >= 12 {
			a.A = 0xb0
		}
		paint.FillShape(gtx.Ops, a, clip.Ellipse(image.Rectangle{Min: p.Sub(image.Pt(r, r)), Max: p.Add(image.Pt(r, r))}).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, white, clip.Rect{Min: image.Pt(p.X-arm, p.Y-th), Max: image.Pt(p.X+arm, p.Y+th)}.Op())
		paint.FillShape(gtx.Ops, white, clip.Rect{Min: image.Pt(p.X-th, p.Y-arm), Max: image.Pt(p.X+th, p.Y+arm)}.Op())
	}
}

// startConnect begins dragging a connector out of side handle dir.
func (c *Canvas) startConnect(dir int, at f32.Point) {
	from, layer, _ := c.sproutShape()
	c.conn = &connState{from: from, layer: layer, dir: dir, at: at}
	ctr := centre(from)
	c.live = &document.Stroke{Tool: document.ToolPen, Color: from.Color, Width: from.Width,
		Style: c.LineStyle, Shape: ink.ShapeNames[ink.Arrow], Ctrl: []f32.Point{ctr, ctr, ctr}}
	c.gesture, c.gPage, c.gStart = gConnect, c.sel.page, ctr
	c.hot = [2]*document.Stroke{from, nil}
}

func (c *Canvas) dragConnect(pt f32.Point) {
	cs := c.conn
	target := c.snapTarget(c.gPage, pt, cs.from)
	c.hot[1] = target
	s := c.live
	a := s.Ctrl[0]
	s.Ctrl = []f32.Point{a, a.Add(pt).Mul(0.5), pt}
	aim(s, cs.from, target)
}

func (c *Canvas) finishConnect(at f32.Point) {
	cs := c.conn
	c.conn, c.hot = nil, [2]*document.Stroke{}
	if hypot(at.Sub(cs.at)) < 6 {
		c.sprout(cs.from, cs.layer, cs.dir, nil)
		return
	}
	pt := c.gLast
	if target := c.snapTarget(c.gPage, pt, cs.from); target != nil {
		arrow := c.live
		aim(arrow, cs.from, target)
		c.History.Do(c.Doc, &document.AddItem{Page: c.gPage, Layer: cs.layer, Item: arrow})
		c.sel = newSelection(c.gPage, []selItem{{c.layerOf(c.gPage, target), target}})
		return
	}
	c.sprout(cs.from, cs.layer, cs.dir, &pt)
}

// Sprout adds a copy of the selected shape next to it in direction dir
// (0 right, 1 down, 2 left, 3 up), joined by an arrow, and selects it.
func (c *Canvas) Sprout(dir int) bool {
	from, layer, ok := c.sproutShape()
	if !ok {
		return false
	}
	c.sprout(from, layer, dir, nil)
	return true
}

// sprout adds a copy of from joined to it by an arrow: centred on at, or
// beside from in direction dir (in the first free spot).
func (c *Canvas) sprout(from *document.Stroke, layer *document.Layer, dir int, at *f32.Point) {
	page := c.sel.page
	b := from.Bounds()
	size := b.Max.Sub(b.Min)
	ctr := centre(from)
	var to f32.Point
	if at != nil && !overlaps(b.Expand(bindGap), rectAround(*at, size)) {
		to = *at
	} else {
		d := dirs[dir]
		perp := f32.Pt(d.Y, d.X)
		step := abs32(d.X)*size.X + abs32(d.Y)*size.Y + sproutGap
		side := abs32(perp.X)*size.X + abs32(perp.Y)*size.Y + sproutGap/2
		base := ctr.Add(d.Mul(step))
		to = base
		for _, k := range []float32{0, 1, -1, 2, -2, 3, -3} {
			cand := base.Add(perp.Mul(k * side))
			if !c.occupied(page, rectAround(cand, size)) {
				to = cand
				break
			}
		}
	}
	shape := document.Transformed(from, f32.AffineId().Offset(to.Sub(ctr)), 1).(*document.Stroke)
	arrow := &document.Stroke{Tool: document.ToolPen, Color: from.Color, Width: from.Width,
		Style: c.LineStyle, Shape: ink.ShapeNames[ink.Arrow], Ctrl: []f32.Point{ctr, ctr.Add(to).Mul(0.5), to}}
	aim(arrow, from, shape)
	c.History.Do(c.Doc, document.Batch{
		&document.AddItem{Page: page, Layer: layer, Item: shape},
		&document.AddItem{Page: page, Layer: layer, Item: arrow},
	})
	c.sel = newSelection(page, []selItem{{layer, shape}})
}

func rectAround(ctr, size f32.Point) document.Rect {
	return document.Rect{Min: ctr.Sub(size.Mul(0.5)), Max: ctr.Add(size.Mul(0.5))}
}

func overlaps(a, b document.Rect) bool {
	return a.Min.X < b.Max.X && b.Min.X < a.Max.X && a.Min.Y < b.Max.Y && b.Min.Y < a.Max.Y
}

// occupied reports whether any visible item overlaps r.
func (c *Canvas) occupied(page *document.Page, r document.Rect) bool {
	r = r.Expand(bindGap)
	for _, l := range page.Layers {
		if l.Hidden {
			continue
		}
		for _, it := range l.Items {
			if b, ok := document.ItemBounds(it); ok && overlaps(r, b) {
				return true
			}
		}
	}
	return false
}

func (c *Canvas) layerOf(page *document.Page, it document.Item) *document.Layer {
	for _, l := range page.Layers {
		for _, x := range l.Items {
			if x == it {
				return l
			}
		}
	}
	return page.TopLayer()
}

// drawHot outlines the shapes a connector being drawn will stick to.
func (c *Canvas) drawHot(gtx layout.Context, p *document.Page) {
	if c.gPage != p {
		return
	}
	col := Accent
	col.A = 0x90
	for _, s := range c.hot {
		if s == nil || len(s.Points) < 2 {
			continue
		}
		var path clip.Path
		path.Begin(gtx.Ops)
		path.MoveTo(s.Points[0])
		for _, q := range s.Points[1:] {
			path.LineTo(q)
		}
		path.Close()
		paint.FillShape(gtx.Ops, col, clip.Stroke{Path: path.End(), Width: s.Width + 5/c.scale}.Op())
	}
}
