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
	from, to int
	on       bool // a thumbnail is held
	moving   bool // and has been dragged (or held long enough, by touch)
	touch    bool
	id       pointer.ID
	y0, dy   float32
	at       time.Time
}

func (a *App) pageDragEvents(gtx C) {
	d := &a.pageDrag
	n := len(a.doc.Pages)
	if len(d.tags) != n {
		d.tags, d.h, d.on, d.moving = make([]int, n), make([]int, n), false, false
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
				*d = pageDrag{tags: d.tags, h: d.h, from: i, to: i, on: true, touch: e.Source == pointer.Touch, id: e.PointerID, y0: e.Position.Y, at: gtx.Now}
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
