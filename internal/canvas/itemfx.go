package canvas

import (
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/document"
)

// Ink and pictures with a little life: erased ink goes in a small puff
// (it swells a touch, fades, and specks of it fly off) instead of just
// vanishing; a sticker or picture put on the page drops in with a bounce.

const (
	puffFor   = 420 * time.Millisecond
	bounceFor = 460 * time.Millisecond
	maxPuffs  = 48
)

type puff struct {
	p     *document.Page
	ink   *inkChunk // the stroke that went; nil for a bit erased off one
	at    f32.Point // where it bursts from, in pt
	col   color.NRGBA
	size  float32 // how far its specks fly, in pt
	start time.Time
}

type bounce struct {
	p     *document.Page
	items []document.Item
	ink   *inkChunk
	start time.Time
}

// puffStroke: s was just erased, whole (part: only near at).
func (c *Canvas) puffStroke(p *document.Page, s *document.Stroke, at f32.Point, whole bool) {
	if NoMotion {
		return
	}
	f := puff{p: p, at: at, col: s.Color, size: max(c.EraserRadius, 4), start: c.now}
	if whole {
		f.ink = c.recordChunk([]document.Item{s}, 1)
		b := s.Bounds()
		f.at = b.Min.Add(b.Max).Mul(0.5)
		f.size = max(min(b.Max.X-b.Min.X, b.Max.Y-b.Min.Y)/2, 6)
	}
	if len(c.puffs) >= maxPuffs {
		c.puffs = c.puffs[1:]
	}
	c.puffs = append(c.puffs, f)
}

// bounceIn drops items (just put on p) in with a bounce.
func (c *Canvas) bounceIn(p *document.Page, items []document.Item) {
	if NoMotion || len(items) == 0 {
		return
	}
	c.endBounce()
	for _, it := range items {
		c.skip[it] = true // drawn by itself until it lands
	}
	c.bnc = &bounce{p: p, items: items, ink: c.recordChunk(items, 1), start: c.now}
	p.Touch()
}

// endBounce puts a bouncing item back with the rest of its page.
func (c *Canvas) endBounce() {
	b := c.bnc
	if b == nil {
		return
	}
	c.bnc = nil
	lifted := c.sel != nil && c.sel.lifted // a drag owns them now
	for _, it := range b.items {
		if !lifted {
			delete(c.skip, it)
		}
	}
	b.p.Touch()
}

// updateItemFX ends what's done, and keeps frames coming for the rest.
func (c *Canvas) updateItemFX(gtx layout.Context) {
	live := c.puffs[:0]
	for _, f := range c.puffs {
		if gtx.Now.Sub(f.start) < puffFor {
			live = append(live, f)
		}
	}
	c.puffs = live
	if b := c.bnc; b != nil && (gtx.Now.Sub(b.start) >= bounceFor || c.pageIndex(b.p) < 0 || c.sel != nil && c.sel.lifted) {
		c.endBounce()
	}
	if len(c.puffs) > 0 || c.bnc != nil {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(33 * time.Millisecond)}) // plan 74: 30 fps
	}
}

// drawItemFX draws page p's puffs and bounce, in page pt.
func (c *Canvas) drawItemFX(gtx layout.Context, p *document.Page) {
	if b := c.bnc; b != nil && b.p == p {
		k := float32(gtx.Now.Sub(b.start)) / float32(bounceFor)
		s := 0.55 + 0.45*springy(k)
		mid := b.ink.bounds.Min.Add(b.ink.bounds.Max).Mul(0.5)
		drop := (1 - easeOut(k)) * -14 // falls a little as it lands
		o := paint.PushOpacity(gtx.Ops, min(1, k*3))
		t := op.Affine(f32.AffineId().Scale(mid, f32.Pt(s, s)).Offset(f32.Pt(0, drop))).Push(gtx.Ops)
		b.ink.call.Add(gtx.Ops)
		t.Pop()
		o.Pop()
	}
	for i, f := range c.puffs {
		if f.p != p {
			continue
		}
		k := float32(gtx.Now.Sub(f.start)) / float32(puffFor)
		if k < 0 || k >= 1 {
			continue
		}
		e := easeOut(k)
		if f.ink != nil { // the stroke itself, swelling as it fades
			s := 1 + 0.12*e
			o := paint.PushOpacity(gtx.Ops, (1-e)*0.8)
			t := op.Affine(f32.AffineId().Scale(f.at, f32.Pt(s, s))).Push(gtx.Ops)
			f.ink.call.Add(gtx.Ops)
			t.Pop()
			o.Pop()
		}
		// Specks of it, flying off and shrinking.
		n := 7
		if f.ink == nil {
			n = 4
		}
		for j := range n {
			ang := float64(j)/float64(n)*2*math.Pi + float64(i)*0.7
			d := f.size * (0.4 + 0.9*e)
			pt := f.at.Add(f32.Pt(float32(math.Cos(ang))*d, float32(math.Sin(ang))*d-6*e))
			r := max(0.4, 3.4*(1-e))
			col := f.col
			col.A = uint8(float32(col.A) * (1 - e*e))
			var path clip.Path
			path.Begin(gtx.Ops)
			circle(&path, pt, r)
			paint.FillShape(gtx.Ops, col, clip.Outline{Path: path.End()}.Op())
		}
	}
}

// springy goes 0 to 1 past 1 and back, like a dropped thing bouncing.
func springy(t float32) float32 {
	t = max(0, min(1, t))
	const c1, c3 = 1.9, 2.9
	u := t - 1
	return 1 + c3*u*u*u + c1*u*u
}
