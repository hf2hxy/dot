package canvas

import (
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/document"
)

// Pages coming and going: a new page grows into place and the ones after
// it glide down to make room; a deleted one folds shut and fades while the
// ones after glide up. Only the drawing moves: writing and hit-testing use
// the pages' real places, which the drawing reaches in a moment.

// NoMotion turns these off (the app's "reduce motion" setting).
var NoMotion bool

const pageInFor = 300 * time.Millisecond

type pageFX struct {
	doc  *document.Document
	last []*document.Page
	y    map[*document.Page]float32 // where each page's top is drawn, in pt
	born map[*document.Page]time.Time
	gone []pageGhost
	at   time.Time
}

type pageGhost struct {
	p    *document.Page
	x, y float32 // its top-left when it went, in pt
	at   time.Time
}

// trackPages notices pages added and removed since the last frame, and
// moves each page's drawn place towards its real one.
func (c *Canvas) trackPages(gtx layout.Context) {
	fx := &c.pfx
	pages := c.Doc.Pages
	if fx.doc != c.Doc || fx.y == nil || NoMotion { // another notebook: no animation
		fx.doc, fx.last, fx.gone, fx.at = c.Doc, append(fx.last[:0], pages...), nil, gtx.Now
		fx.y, fx.born = map[*document.Page]float32{}, map[*document.Page]time.Time{}
		for i, p := range pages {
			fx.y[p] = c.tops[i]
		}
		return
	}
	if !samePages(fx.last, pages) {
		here := make(map[*document.Page]bool, len(pages))
		for _, p := range pages {
			here[p] = true
		}
		for _, p := range fx.last {
			if !here[p] {
				fx.gone = append(fx.gone, pageGhost{p: p, x: (c.contentW - p.Width) / 2, y: fx.y[p], at: gtx.Now})
				delete(fx.y, p)
				delete(fx.born, p)
			}
		}
		for i, p := range pages {
			if _, ok := fx.y[p]; !ok {
				fx.y[p], fx.born[p] = c.tops[i], gtx.Now
			}
		}
		fx.last = append(fx.last[:0], pages...)
	}
	dt := float64(max(0, min(gtx.Now.Sub(fx.at), 34*time.Millisecond)))
	fx.at = gtx.Now
	k := float32(1 - math.Exp(-dt/float64(70*time.Millisecond)))
	moving := false
	for i, p := range pages {
		d := c.tops[i] - fx.y[p]
		if d > -0.3 && d < 0.3 {
			fx.y[p] = c.tops[i]
			continue
		}
		fx.y[p] += d * k
		moving = true
	}
	for p, t := range fx.born {
		if gtx.Now.Sub(t) >= pageInFor {
			delete(fx.born, p)
		}
	}
	live := fx.gone[:0]
	for _, g := range fx.gone {
		if gtx.Now.Sub(g.at) < pageInFor {
			live = append(live, g)
		}
	}
	fx.gone = live
	if moving || len(fx.born) > 0 || len(fx.gone) > 0 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(33 * time.Millisecond)}) // plan 74: 30 fps
	}
}

// pageShift is how far above or below its real place page i is drawn, in pt.
func (c *Canvas) pageShift(i int) float32 {
	if y, ok := c.pfx.y[c.Doc.Pages[i]]; ok {
		return y - c.tops[i]
	}
	return 0
}

// pageIn starts page p growing and fading in, if it's new; x0..y1 is where
// it's drawn on screen. The returned func ends it.
func (c *Canvas) pageIn(gtx layout.Context, p *document.Page, x0, y0, x1, y1 float32) func() {
	t, ok := c.pfx.born[p]
	if !ok {
		return func() {}
	}
	k := easeOut(float32(gtx.Now.Sub(t)) / float32(pageInFor))
	s := 0.94 + 0.06*k
	mid := f32.Pt((x0+x1)/2, (y0+y1)/2)
	o := paint.PushOpacity(gtx.Ops, k)
	tr := op.Affine(f32.AffineId().Scale(mid, f32.Pt(s, s))).Push(gtx.Ops)
	return func() { tr.Pop(); o.Pop() }
}

// drawGhosts draws the deleted pages folding shut.
func (c *Canvas) drawGhosts(gtx layout.Context) {
	for _, g := range c.pfx.gone {
		k := easeOut(float32(gtx.Now.Sub(g.at)) / float32(pageInFor))
		p := g.p
		x0, y0 := c.off.X+g.x*c.scale, c.off.Y+g.y*c.scale
		mid := f32.Pt(x0+p.Width*c.scale/2, y0+p.Height*c.scale/2)
		o := paint.PushOpacity(gtx.Ops, 1-k)
		fold := op.Affine(f32.AffineId().Scale(mid, f32.Pt(1-0.06*k, 1-k))).Push(gtx.Ops)
		t := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(c.scale, c.scale)).Offset(f32.Pt(x0, y0))).Push(gtx.Ops)
		view := document.Rect{Min: f32.Pt(-x0/c.scale, -y0/c.scale),
			Max: f32.Pt((float32(c.view.X)-x0)/c.scale, (float32(c.view.Y)-y0)/c.scale)}
		c.drawPageVisible(gtx.Ops, p, view)
		t.Pop()
		fold.Pop()
		o.Pop()
	}
}

func samePages(a, b []*document.Page) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func easeOut(t float32) float32 {
	t = 1 - max(0, min(1, t))
	return 1 - t*t*t
}

// ---- what an undo or redo changed, lit up for a moment ----

const flashFor = 520 * time.Millisecond

type changeFlash struct {
	p  *document.Page
	r  document.Rect
	at time.Time
}

// ItemsNow is every item in the notebook, with its page: what FlashChanges
// compares against.
func (c *Canvas) ItemsNow() map[document.Item]*document.Page {
	m := map[document.Item]*document.Page{}
	if c.Doc == nil {
		return m
	}
	for _, p := range c.Doc.Pages {
		for _, l := range p.Layers {
			for _, it := range l.Items {
				m[it] = p
			}
		}
	}
	return m
}

// FlashChanges lights up, briefly, where the items differ from before (an
// undo or redo just happened), so you can see what it did.
func (c *Canvas) FlashChanges(before map[document.Item]*document.Page) {
	c.endBounce()
	if NoMotion {
		return
	}
	after := c.ItemsNow()
	areas := map[*document.Page]document.Rect{}
	add := func(it document.Item, p *document.Page) {
		r, ok := document.ItemBounds(it)
		if !ok || c.pageIndex(p) < 0 {
			return
		}
		if a, ok := areas[p]; ok {
			r = document.Rect{Min: f32.Pt(min(a.Min.X, r.Min.X), min(a.Min.Y, r.Min.Y)), Max: f32.Pt(max(a.Max.X, r.Max.X), max(a.Max.Y, r.Max.Y))}
		}
		areas[p] = r
	}
	for it, p := range before {
		if _, ok := after[it]; !ok {
			add(it, p)
		}
	}
	for it, p := range after {
		if _, ok := before[it]; !ok {
			add(it, p)
		}
	}
	for p, r := range areas {
		c.flashes = append(c.flashes, changeFlash{p: p, r: r, at: c.now})
	}
}

// drawFlashes draws page p's lit-up changes, in page pt.
func (c *Canvas) drawFlashes(gtx layout.Context, p *document.Page) {
	for _, f := range c.flashes {
		if f.p != p {
			continue
		}
		k := float32(gtx.Now.Sub(f.at)) / float32(flashFor)
		if k >= 1 || k < 0 {
			continue
		}
		a := (1 - easeOut(k))
		pad := 6 / max(c.Zoom, 0.2)
		r := f.r
		box := boxRect(r.Min.X-pad, r.Min.Y-pad, r.Max.X+pad, r.Max.Y+pad)
		col := Accent
		col.A = uint8(70 * a)
		t := boxScale(gtx.Ops) // box units, as boxRect is in
		paint.FillShape(gtx.Ops, col, clip.UniformRRect(image.Rectangle(box), int(pad*boxUnits)).Op(gtx.Ops))
		t.Pop()
	}
}

// expireFlashes drops the ones done, and keeps frames coming for the rest.
func (c *Canvas) expireFlashes(gtx layout.Context) {
	live := c.flashes[:0]
	for _, f := range c.flashes {
		if gtx.Now.Sub(f.at) < flashFor {
			live = append(live, f)
		}
	}
	c.flashes = live
	if len(live) > 0 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(33 * time.Millisecond)}) // plan 74: 30 fps
	}
}
