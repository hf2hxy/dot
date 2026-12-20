package ui

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"

	"dot/internal/document"
)

// Reordering pages by dragging their thumbnails in the Pages panel: the
// page lifts and follows the pointer, the others slide out of its way, and
// letting go moves it there (one undo puts it back). A mouse drags at
// once; a finger holds still a moment first, so a swipe still scrolls.

const pageHoldFor = 350 * time.Millisecond

type pageDrag struct {
	tags     []int // the thumbnails' pointer tags
	h        []int // their heights, as last drawn
	geom     []thumbGeom // each thumbnail's drawing area, as last drawn
	from, to int
	on       bool // a thumbnail is held
	moving   bool // and has been dragged (or held long enough, by touch)
	touch    bool
	id       pointer.ID
	y0, dy   float32
	at       time.Time
	pressAt  f32.Point // where the press on the thumbnail was (plan 50)
}

// thumbGeom is the page rectangle a thumbnail was drawn for, and how it was
// scaled: page pt = area.Min + (local px - border)/scale. Plan 50 uses it to
// turn a click on a thumbnail into the spot on the page it shows.
type thumbGeom struct {
	area   document.Rect
	scale  float32
	border int
	padX   int // px from the item's top-left to the thumbnail box (layout inset)
	padY   int
}

func (a *App) pageDragEvents(gtx C) {
	d := &a.pageDrag
	n := len(a.doc.Pages)
	if len(d.tags) != n {
		d.tags, d.h, d.geom, d.on, d.moving = make([]int, n), make([]int, n), make([]thumbGeom, n), false, false
	}
	for i := range d.tags {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &d.tags[i], Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
			if !ok {
				break
			}
			e, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			switch e.Kind {
			case pointer.Press:
				if e.Source == pointer.Mouse && !e.Buttons.Contain(pointer.ButtonPrimary) {
					break
				}
				tags, h, geom := d.tags, d.h, d.geom
				*d = pageDrag{tags: tags, h: h, geom: geom, from: i, to: i, on: true, touch: e.Source == pointer.Touch, id: e.PointerID, y0: e.Position.Y, at: gtx.Now}
				d.dy = 0 // plan 50: also keeps the pressed position
				d.pressAt = e.Position
			case pointer.Drag:
				if !d.on || d.from != i {
					break
				}
				d.dy = e.Position.Y - d.y0
				far := abs(d.dy) > float32(gtx.Dp(6))
				if !d.moving && far {
					if d.touch && gtx.Now.Sub(d.at) < pageHoldFor { // a swipe: the list scrolls
						d.on = false
						break
					}
					d.moving = true
					gtx.Execute(pointer.GrabCmd{Tag: &d.tags[i], ID: d.id})
				}
				if d.moving {
					d.to = d.target()
				}
			case pointer.Release:
				if d.on && d.moving && d.from == i && d.to != d.from && d.to < len(a.doc.Pages) {
					a.hist.Do(a.doc, &document.MovePage{From: d.from, To: d.to})
					for j := range d.tags { // everything is in its new place already
						delete(a.slides, &d.tags[j])
					}
				} else if d.on && !d.moving && d.from == i {
					// Plan 50: a click on a thumbnail (no drag) jumps the page to
					// the spot there — like clicking a code editor's minimap.
					a.thumbJump(i, d.pressAt)
				}
				d.on, d.moving = false, false
			case pointer.Cancel:
				d.on, d.moving = false, false
			}
		}
	}
	if d.on && d.touch && !d.moving {
		if gtx.Now.Sub(d.at) >= pageHoldFor { // held still: it lifts
			d.moving = true
			gtx.Execute(pointer.GrabCmd{Tag: &d.tags[d.from], ID: d.id})
		} else {
			gtx.Execute(op.InvalidateCmd{At: d.at.Add(pageHoldFor)})
		}
	}
}

// thumbJump centres the view on the page point a click on thumbnail i
// showed at local px (relative to the thumbnail's outer box).
func (a *App) thumbJump(i int, at f32.Point) {
	if i < 0 || i >= len(a.pageDrag.geom) {
		return
	}
	g := a.pageDrag.geom[i]
	if g.scale <= 0 {
		return
	}
	px := (at.X - float32(g.padX+g.border)) / g.scale
	py := (at.Y - float32(g.padY+g.border)) / g.scale
	pt := g.area.Min.Add(f32.Pt(px, py))
	a.cv.CentreOnPoint(a.doc.Pages[i], pt)
}

// target is where the held page would go if let go now.
func (d *pageDrag) target() int {
	h := func(j int) float32 {
		if d.h[j] > 0 {
			return float32(d.h[j])
		}
		return float32(d.h[d.from])
	}
	t, acc := d.from, float32(0)
	for d.dy > 0 && t+1 < len(d.h) && d.dy > acc+h(t+1)/2 {
		acc += h(t + 1)
		t++
	}
	for d.dy < 0 && t > 0 && -d.dy > acc+h(t-1)/2 {
		acc += h(t - 1)
		t--
	}
	return t
}

// thumb is page i's thumbnail: in its place, out of the held one's way,
// or (the held one) following the pointer over the rest.
func (a *App) thumb(gtx C, i int) D {
	d := &a.pageDrag
	m := op.Record(gtx.Ops)
	dims := a.thumbBody(gtx, i)
	call := m.Stop()
	if i < len(d.h) {
		d.h[i] = dims.Size.Y
	}
	held := d.on && d.moving && d.from == i
	switch {
	case held:
		// Drawn last, lifted: a touch bigger, with a shadow.
		lift := op.Record(gtx.Ops)
		t := op.Offset(image.Pt(0, int(d.dy))).Push(gtx.Ops)
		mid := f32.Pt(float32(dims.Size.X)/2, float32(dims.Size.Y)/2)
		s := op.Affine(f32.AffineId().Scale(mid, f32.Pt(1.05, 1.05))).Push(gtx.Ops)
		softShadow(gtx, image.Rect(gtx.Dp(16), gtx.Dp(6), dims.Size.X-gtx.Dp(16), dims.Size.Y-gtx.Dp(20)), gtx.Dp(8))
		call.Add(gtx.Ops)
		s.Pop()
		t.Pop()
		op.Defer(gtx.Ops, lift.Stop())
		gtx.Execute(op.InvalidateCmd{})
	default:
		off := 0
		if d.on && d.moving && i < len(d.tags) {
			hf := d.h[d.from]
			switch {
			case d.from < i && i <= d.to:
				off = -hf
			case d.to <= i && i < d.from:
				off = hf
			}
		}
		if i < len(d.tags) {
			off, _ = a.slideTo(gtx, &d.tags[i], off, 0)
		}
		t := op.Offset(image.Pt(0, off)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		t.Pop()
	}
	if i < len(d.tags) { // the thumbnail's place takes the drag (and lets clicks through)
		pass := pointer.PassOp{}.Push(gtx.Ops)
		area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
		event.Op(gtx.Ops, &d.tags[i])
		area.Pop()
		pass.Pop()
	}
	return dims
}
