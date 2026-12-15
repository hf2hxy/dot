package canvas

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/document"
)

// ---- geometry instruments: ruler, set square, protractor ----
//
// An instrument lies on a page like a real one on paper. Dragging its
// body moves it, dragging its round knob turns it (it clicks to every
// 15°), and a pen or highlighter stroke started near one of its edges
// follows that edge: dead straight along a ruler or set square, exactly
// round along a protractor's curve, with the length (or angle) shown as
// it's drawn. It's a tool, not part of the notebook: nothing is saved.

// InstrumentKind is which instrument is out.
type InstrumentKind int

const (
	NoInstrument InstrumentKind = iota
	Ruler
	SetSquare
	Protractor
)

const (
	ptPerMM    = 72 / 25.4
	rulerLen   = 150 * ptPerMM // 15 cm
	rulerWidth = 46
	squareSide = 100 * ptPerMM // 10 cm legs
	protRadius = 60 * ptPerMM  // 6 cm
	edgeBand   = 16            // dp from an edge where a stroke follows it
	knobRadius = 11            // dp
	snapAngle  = 15            // degrees the turn clicks to…
	snapNear   = 2.5           // …when this close
)

// instrument is the instrument out: its kind, the page it lies on, and
// where its centre is (page pt) and how it's turned (radians). Its shape
// is drawn round that centre.
type instrument struct {
	kind  InstrumentKind
	page  *document.Page
	at    f32.Point
	angle float32
}

// edge is one side of an instrument that a stroke can follow, in the
// instrument's own coordinates: a straight side from a to b, or (arc)
// the curve of radius r round the centre from angle a0 to a1.
type edge struct {
	a, b   f32.Point
	arc    bool
	r      float32
	a0, a1 float32
}

func (k InstrumentKind) edges() []edge {
	switch k {
	case Ruler:
		h, w := float32(rulerLen/2), float32(rulerWidth/2)
		return []edge{{a: f32.Pt(-h, -w), b: f32.Pt(h, -w)}, {a: f32.Pt(-h, w), b: f32.Pt(h, w)}}
	case SetSquare:
		v := squareVerts()
		return []edge{{a: v[0], b: v[1]}, {a: v[1], b: v[2]}, {a: v[2], b: v[0]}}
	case Protractor:
		r := float32(protRadius)
		return []edge{{a: f32.Pt(-r, 0), b: f32.Pt(r, 0)}, {arc: true, r: r, a0: math.Pi, a1: 2 * math.Pi}}
	}
	return nil
}

// squareVerts are the set square's corners, round its centre: the right
// angle first, then the ends of the two legs.
func squareVerts() [3]f32.Point {
	s := float32(squareSide)
	c := f32.Pt(s/3, s/3) // the centroid of (0,0), (s,0), (0,s)
	return [3]f32.Point{f32.Pt(0, 0).Sub(c), f32.Pt(s, 0).Sub(c), f32.Pt(0, s).Sub(c)}
}

// knob is where the turning knob is, in the instrument's coordinates.
func (k InstrumentKind) knob() f32.Point {
	switch k {
	case Ruler:
		return f32.Pt(rulerLen/2-22, 0)
	case SetSquare:
		v := squareVerts()
		return v[0].Add(f32.Pt(24, 24))
	case Protractor:
		return f32.Pt(0, -protRadius*0.42)
	}
	return f32.Point{}
}

// toPage and toLocal turn the instrument's coordinates into the page's
// and back.
func (in *instrument) toPage() f32.Affine2D {
	return f32.AffineId().Rotate(f32.Point{}, in.angle).Offset(in.at)
}

func (in *instrument) toLocal() f32.Affine2D { return in.toPage().Invert() }

// inside reports whether local point p is on the instrument's body.
func (k InstrumentKind) inside(p f32.Point) bool {
	switch k {
	case Ruler:
		return math.Abs(float64(p.X)) <= rulerLen/2 && math.Abs(float64(p.Y)) <= rulerWidth/2
	case SetSquare:
		v := squareVerts()
		return pointInPoly(p, v[:])
	case Protractor:
		return p.Y <= 0 && p.X*p.X+p.Y*p.Y <= protRadius*protRadius
	}
	return false
}

// outside is the edge moved d out from the instrument (away from its
// centre): where a pen's line runs, beside the edge rather than under it.
func (e edge) outside(d float32) edge {
	if e.arc {
		e.r += d
		return e
	}
	t := e.b.Sub(e.a)
	n := f32.Pt(-t.Y, t.X).Mul(1 / hypot(t))
	mid := e.a.Add(e.b).Mul(0.5)
	if mid.X*n.X+mid.Y*n.Y < 0 { // the centre is the instrument's origin
		n = n.Mul(-1)
	}
	e.a, e.b = e.a.Add(n.Mul(d)), e.b.Add(n.Mul(d))
	return e
}

// nearest is the point on edge e closest to local point p, and how far
// p is from it.
func (e edge) nearest(p f32.Point) (f32.Point, float32) {
	if e.arc {
		ang := float32(math.Atan2(float64(p.Y), float64(p.X)))
		if ang < 0 {
			ang += 2 * math.Pi
		}
		ang = max(e.a0, min(e.a1, ang))
		q := f32.Pt(e.r*float32(math.Cos(float64(ang))), e.r*float32(math.Sin(float64(ang))))
		return q, hypot(p.Sub(q))
	}
	d := e.b.Sub(e.a)
	t := max(0, min(1, (p.Sub(e.a).X*d.X+p.Sub(e.a).Y*d.Y)/(d.X*d.X+d.Y*d.Y)))
	q := e.a.Add(d.Mul(t))
	return q, hypot(p.Sub(q))
}

// edgeGuide is the edge a stroke is following, on the page it's drawn on.
type edgeGuide struct {
	page  *document.Page
	in    instrument // as it was when the stroke began
	e     edge
	start f32.Point // where the stroke began on the edge (page pt)
}

// project puts page point p on the edge.
func (g *edgeGuide) project(p f32.Point) f32.Point {
	q, _ := g.e.nearest(g.in.toLocal().Transform(p))
	return g.in.toPage().Transform(q)
}

// measure is how far the stroke has gone along the edge: "4.2 cm" along
// a straight side, "37°" round the protractor's curve.
func (g *edgeGuide) measure(p f32.Point) string {
	if g.e.arc {
		m := g.in.toLocal()
		a, b := m.Transform(g.start), m.Transform(p)
		deg := math.Abs(float64(angleOf(b)-angleOf(a))) * 180 / math.Pi
		if deg > 180 {
			deg = 360 - deg
		}
		return fmt.Sprintf("%.0f°", deg)
	}
	return fmt.Sprintf("%.1f cm", float64(hypot(p.Sub(g.start)))/ptPerMM/10)
}

// ShowInstrument puts an instrument on the page in view, in the middle,
// or puts it away (NoInstrument). Showing the one already out puts it
// away too.
func (c *Canvas) ShowInstrument(k InstrumentKind) {
	if k == NoInstrument || c.inst != nil && c.inst.kind == k {
		c.inst = nil
		return
	}
	page, ctr := c.viewCenter()
	if k == Protractor {
		ctr.Y += protRadius / 2 // its centre a little low, so the curve is in view
	}
	c.inst = &instrument{kind: k, page: page, at: ctr}
}

// Instrument is the instrument out, if any.
func (c *Canvas) Instrument() InstrumentKind {
	if c.inst == nil || c.pageIndex(c.inst.page) < 0 { // its page has gone
		c.inst = nil
		return NoInstrument
	}
	return c.inst.kind
}

// instPress handles a press on the instrument: on its knob it turns it,
// on its body it moves it, and near an edge with the pen or highlighter
// it sets the guide the stroke will follow (and lets the stroke start).
// It reports whether it took the press.
func (c *Canvas) instPress(gtx layout.Context, e pointer.Event) bool {
	if c.Instrument() == NoInstrument {
		return false
	}
	in := c.inst
	page, pt, ok := c.pageAt(e.Position)
	if !ok || page != in.page {
		pt = c.local(in.page, e.Position) // pressed beside the page, maybe on the instrument
	}
	local := in.toLocal().Transform(pt)
	px := c.scale // screen px per pt
	if hypot(local.Sub(in.kind.knob()))*px <= float32(gtx.Dp(knobRadius+6)) {
		c.gesture, c.gPage = gInstRotate, in.page
		c.instFrom, c.instAngle0 = angleOf(pt.Sub(in.at)), in.angle
		return true
	}
	writing := (c.Tool == Pen || c.Tool == Highlighter) && (e.Source != pointer.Touch || c.fingerWrites())
	if writing && ok && page == in.page {
		best, bestD := -1, float32(gtx.Dp(edgeBand))/px
		for i, ed := range in.kind.edges() {
			if _, d := ed.nearest(local); d < bestD {
				best, bestD = i, d
			}
		}
		if best >= 0 {
			w := c.PenWidth
			if c.Tool == Highlighter {
				w = c.HighlighterWidth
			}
			// The line runs just outside the edge, as a pen's does along a
			// real ruler, so the ink isn't hidden under it.
			g := &edgeGuide{page: page, in: *in, e: in.kind.edges()[best].outside(w*0.75 + 0.6)}
			g.start = g.project(pt)
			c.follow = g
			return false // the stroke starts, following the edge
		}
	}
	if in.kind.inside(local) {
		c.gesture, c.gPage, c.instGrab = gInstMove, in.page, pt.Sub(in.at)
		return true
	}
	return false
}

// instDrag moves or turns the instrument.
func (c *Canvas) instDrag(pt f32.Point) {
	in := c.inst
	if in == nil {
		return
	}
	switch c.gesture {
	case gInstMove:
		in.at = pt.Sub(c.instGrab)
	case gInstRotate:
		a := c.instAngle0 + angleOf(pt.Sub(in.at)) - c.instFrom
		deg := float64(a) * 180 / math.Pi
		if near := math.Round(deg/snapAngle) * snapAngle; math.Abs(deg-near) < snapNear {
			a = float32(near * math.Pi / 180)
		}
		in.angle = a
	}
}

// instCursor is the pointer's look over the instrument: a hand over its
// body (it moves), a pointing finger over its knob; ok is false off it
// and near an edge with the pen, where the pen draws.
func (c *Canvas) instCursor() (pointer.Cursor, bool) {
	if c.Instrument() == NoInstrument || !c.hovering || c.instDp == 0 {
		return 0, false
	}
	in := c.inst
	local := in.toLocal().Transform(c.local(in.page, c.hover))
	if hypot(local.Sub(in.kind.knob()))*c.scale <= c.instDp*(knobRadius+6) {
		return pointer.CursorPointer, true
	}
	if c.Tool == Pen || c.Tool == Highlighter {
		for _, ed := range in.kind.edges() {
			if _, d := ed.nearest(local); d*c.scale < c.instDp*edgeBand {
				return 0, false
			}
		}
	}
	if in.kind.inside(local) {
		if c.gesture == gInstMove {
			return pointer.CursorGrabbing, true
		}
		return pointer.CursorGrab, true
	}
	return 0, false
}

func (c *Canvas) instHover() bool { _, ok := c.instCursor(); return ok }

// guided is page point p on the edge being followed, if there is one.
func (c *Canvas) guided(p f32.Point) f32.Point {
	if c.follow == nil || c.gPage != c.follow.page {
		return p
	}
	return c.follow.project(p)
}

// ---- drawing ----

var (
	instBody   = color.NRGBA{0xf3, 0xf5, 0xfa, 0xc8}
	instEdge   = color.NRGBA{0x8a, 0x8f, 0xa3, 0xff}
	instMark   = color.NRGBA{0x2a, 0x2d, 0x38, 0xff}
	instBubble = color.NRGBA{0x22, 0x23, 0x29, 0xe8}
)

// drawInstrument draws the instrument out, over the pages, with the
// stroke's measure or the turning angle beside it.
func (c *Canvas) drawInstrument(gtx layout.Context) {
	if c.Instrument() == NoInstrument {
		return
	}
	in := c.inst
	c.instDp = float32(gtx.Dp(1))
	origin := c.toScreen(in.page, f32.Point{})
	// Instrument coordinates → screen.
	m := in.toPage().Scale(f32.Point{}, f32.Pt(c.scale, c.scale)).Offset(origin)
	path := func(pts []f32.Point, closed bool) clip.PathSpec {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(m.Transform(pts[0]))
		for _, q := range pts[1:] {
			p.LineTo(m.Transform(q))
		}
		if closed {
			p.Close()
		}
		return p.End()
	}
	line := func(a, b f32.Point, w float32, col color.NRGBA) {
		paint.FillShape(gtx.Ops, col, clip.Stroke{Path: path([]f32.Point{a, b}, false), Width: w}.Op())
	}
	outline := in.kind.outline()
	shadow := op.Offset(image.Pt(0, gtx.Dp(2))).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x30}, clip.Outline{Path: path(outline, true)}.Op())
	shadow.Pop()
	paint.FillShape(gtx.Ops, instBody, clip.Outline{Path: path(outline, true)}.Op())
	paint.FillShape(gtx.Ops, instEdge, clip.Stroke{Path: path(outline, true), Width: float32(gtx.Dp(1))}.Op())

	px := float32(gtx.Dp(1))
	mm := float32(ptPerMM)
	fine := mm*c.scale >= 4 // millimetres only when they're far enough apart to see
	label := func(at f32.Point, s string, size float32) {
		c.instText(gtx, m.Transform(at), in.angle, s, size, instMark)
	}
	switch in.kind {
	case Ruler:
		h, w := float32(rulerLen/2), float32(rulerWidth/2)
		for i := 0; i <= 150; i++ {
			x := -h + float32(i)*mm
			n := float32(4)
			switch {
			case i%10 == 0:
				n = 12
				if i < 150 {
					label(f32.Pt(x, -w+20), fmt.Sprint(i/10), 10)
				}
			case i%5 == 0:
				n = 8
			case !fine:
				continue
			}
			line(f32.Pt(x, -w), f32.Pt(x, -w+n), px, instMark)
			line(f32.Pt(x, w), f32.Pt(x, w-n), px, instMark)
		}
		label(f32.Pt(h-22, 13), "cm", 9)
	case SetSquare:
		v := squareVerts()
		for _, leg := range [2][2]f32.Point{{v[0], v[1]}, {v[0], v[2]}} {
			d := leg[1].Sub(leg[0])
			l := hypot(d)
			u := d.Mul(1 / l)
			n := f32.Pt(-u.Y, u.X)
			if leg[1] == v[1] {
				n = n.Mul(-1) // marks point into the triangle
			}
			for i := 0; float32(i)*mm <= l-8; i++ {
				at := leg[0].Add(u.Mul(float32(i) * mm))
				k := float32(4)
				switch {
				case i%10 == 0:
					k = 11
					if i > 0 {
						label(at.Add(n.Mul(19)), fmt.Sprint(i/10), 9)
					}
				case i%5 == 0:
					k = 7
				case !fine:
					continue
				}
				line(at, at.Add(n.Mul(k)), px, instMark)
			}
		}
	case Protractor:
		r := float32(protRadius)
		for d := 0; d <= 180; d++ {
			a := math.Pi + float64(d)*math.Pi/180
			u := f32.Pt(float32(math.Cos(a)), float32(math.Sin(a)))
			k := float32(4)
			switch {
			case d%10 == 0:
				k = 12
				label(u.Mul(r-22), fmt.Sprint(d), 9)
			case d%5 == 0:
				k = 8
			case !fine:
				continue
			}
			line(u.Mul(r), u.Mul(r-k), px, instMark)
		}
		line(f32.Pt(-9, 0), f32.Pt(9, 0), px, instMark) // the centre
		line(f32.Pt(0, -9), f32.Pt(0, 0), px, instMark)
	}

	// The knob to turn it by.
	kc := m.Transform(in.kind.knob())
	kr := float32(gtx.Dp(knobRadius))
	knobBox := image.Rect(int(kc.X-kr), int(kc.Y-kr), int(kc.X+kr), int(kc.Y+kr))
	paint.FillShape(gtx.Ops, Accent, clip.Ellipse(knobBox).Op(gtx.Ops))
	var arrow clip.Path
	arrow.Begin(gtx.Ops)
	for i := 0; i <= 12; i++ {
		a := -0.3 + float64(i)/12*4.4
		p := kc.Add(f32.Pt(float32(math.Cos(a)), float32(math.Sin(a))).Mul(kr * 0.5))
		if i == 0 {
			arrow.MoveTo(p)
		} else {
			arrow.LineTo(p)
		}
	}
	paint.FillShape(gtx.Ops, color.NRGBA{0xff, 0xff, 0xff, 0xff}, clip.Stroke{Path: arrow.End(), Width: px * 1.6}.Op())

	// What it's measuring.
	switch {
	case c.gesture == gInstRotate || c.gesture == gInstMove:
		deg := math.Mod(float64(in.angle)*180/math.Pi+720, 360)
		if deg > 180 {
			deg -= 360
		}
		c.bubble(gtx, kc.Add(f32.Pt(0, -kr-float32(gtx.Dp(22)))), fmt.Sprintf("%.0f°", math.Abs(math.Round(deg))))
	case c.gesture == gInk && c.follow != nil && c.live != nil && len(c.live.Points) > 0:
		end := c.follow.project(c.live.Points[len(c.live.Points)-1])
		c.bubble(gtx, c.toScreen(c.follow.page, end).Add(f32.Pt(0, -float32(gtx.Dp(34)))), c.follow.measure(end))
	}
}

// outline is the instrument's shape, in its own coordinates.
func (k InstrumentKind) outline() []f32.Point {
	switch k {
	case Ruler:
		h, w := float32(rulerLen/2), float32(rulerWidth/2)
		return []f32.Point{{X: -h, Y: -w}, {X: h, Y: -w}, {X: h, Y: w}, {X: -h, Y: w}}
	case SetSquare:
		v := squareVerts()
		return v[:]
	case Protractor:
		var pts []f32.Point
		for i := 0; i <= 90; i++ {
			a := math.Pi + float64(i)/90*math.Pi
			pts = append(pts, f32.Pt(protRadius*float32(math.Cos(a)), protRadius*float32(math.Sin(a))))
		}
		return pts
	}
	return nil
}

// instText writes s centred on screen point at, turned with the instrument.
func (c *Canvas) instText(gtx layout.Context, at f32.Point, angle float32, s string, size float32, col color.NRGBA) {
	l := material.Body2(c.Theme, s)
	l.Color, l.TextSize, l.Alignment = col, unit.Sp(size), text.Middle
	w, h := gtx.Dp(40), gtx.Dp(unit.Dp(size*1.5))
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	t := op.Affine(f32.AffineId().Offset(f32.Pt(-float32(w)/2, -float32(h)/2)).Rotate(f32.Point{}, angle).Offset(at)).Push(gtx.Ops)
	l.Layout(g)
	t.Pop()
}

// bubble is a small dark label at screen point at.
func (c *Canvas) bubble(gtx layout.Context, at f32.Point, s string) {
	w, h := gtx.Dp(64), gtx.Dp(24)
	r := image.Rect(int(at.X)-w/2, int(at.Y)-h/2, int(at.X)+w/2, int(at.Y)+h/2)
	paint.FillShape(gtx.Ops, instBubble, clip.UniformRRect(r, h/2).Op(gtx.Ops))
	l := material.Body2(c.Theme, s)
	l.Color, l.Alignment = color.NRGBA{0xff, 0xff, 0xff, 0xff}, text.Middle
	g := gtx
	g.Constraints = layout.Exact(r.Size())
	t := op.Offset(r.Min.Add(image.Pt(0, gtx.Dp(2)))).Push(gtx.Ops)
	l.Layout(g)
	t.Pop()
}

// Drawing reports whether a pen, finger or mouse is at work on the page
// (writing, erasing, drawing a shape, selecting…), not just scrolling
// or moving an instrument: the tool bar gets out of the way meanwhile.
func (c *Canvas) Drawing() bool {
	switch c.gesture {
	case gNone, gPan, gInstMove, gInstRotate:
		return false
	}
	return true
}
