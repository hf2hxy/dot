package ui

import (
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/paint"
)

// Dialogs, menus and panels ease in when they open and out when they
// close, instead of popping. Each is drawn into ops of its own; when it
// closes, the last of those is what fades (and takes no clicks), so its
// code doesn't need to know; clicks go through it to what's beneath. At
// rest nothing extra is drawn.

// popLook is how one comes in: from slightly smaller (about at, in the
// window), and/or from off by from.
type popLook struct {
	at    f32.Point
	scale float32 // its size when hidden: 1 for none
	from  f32.Point
	dur   time.Duration
}

type popState struct {
	ops  [2]op.Ops
	cur  int // the ops holding its last whole picture
	has  bool
	call op.CallOp
	v    float32 // 0 hidden, 1 shown
	t    time.Time
}

// popDialog: in the middle of the window, from 95%.
func popDialog(gtx C) popLook {
	s := gtx.Constraints.Max
	return popLook{at: f32.Pt(float32(s.X)/2, float32(s.Y)/2), scale: 0.95, dur: 170 * time.Millisecond}
}

// popFrom: unfolding from a point (a menu from its corner).
func popFrom(p f32.Point) popLook {
	return popLook{at: p, scale: 0.9, dur: 150 * time.Millisecond}
}

// popSlide: sliding in by d (a panel from its edge).
func popSlide(gtx C, dx, dy float32) popLook {
	return popLook{scale: 1, from: f32.Pt(dx*gtx.Metric.PxPerDp, dy*gtx.Metric.PxPerDp), dur: 180 * time.Millisecond}
}

// pop draws draw while open() is true, easing it in; once it closes, its
// last picture eases out. open is asked again after drawing, as a click
// in it may have closed it.
func (a *App) pop(gtx C, key any, open func() bool, look popLook, draw func(gtx C)) {
	if a.popFX == nil {
		a.popFX = map[any]*popState{}
	}
	p := a.popFX[key]
	shown := open()
	if p == nil {
		if !shown {
			return
		}
		p = &popState{t: gtx.Now}
		a.popFX[key] = p
	}
	if shown {
		next := 1 - p.cur
		p.ops[next].Reset()
		g := gtx
		g.Ops = &p.ops[next]
		m := op.Record(g.Ops)
		draw(g)
		call := m.Stop()
		if shown = open(); shown || !p.has { // closed while drawing: keep the last whole picture
			p.cur, p.call, p.has = next, call, true
		}
	}
	// Move towards shown or hidden.
	dt := max(0, min(gtx.Now.Sub(p.t), maxStep))
	p.t = gtx.Now
	d := float32(dt) / float32(look.dur)
	if shown {
		p.v = min(1, p.v+d)
	} else {
		p.v = max(0, p.v-d*1.3) // going is a little quicker
	}
	if motionOff {
		p.v = 0
		if shown {
			p.v = 1
		}
	}
	if !shown && p.v <= 0 || !p.has {
		delete(a.popFX, key)
		return
	}
	if shown && p.v >= 1 {
		p.call.Add(gtx.Ops)
		return
	}
	gtx.Execute(op.InvalidateCmd{})
	e := float32(ease(float64(p.v)))
	s := look.scale + (1-look.scale)*e
	tr := f32.AffineId().Scale(look.at, f32.Pt(s, s)).Offset(look.from.Mul(1 - e))
	o := paint.PushOpacity(gtx.Ops, e)
	if !shown { // the picture going away lets clicks through to what's under it
		defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	}
	t := op.Affine(tr).Push(gtx.Ops)
	p.call.Add(gtx.Ops)
	t.Pop()
	o.Pop()
}

// popOpen is a pop that's open while on is.
func popOpen(on *bool) func() bool { return func() bool { return *on } }
