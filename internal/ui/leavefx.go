package ui

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/paint"
)

// Going Home from a notebook (the Home button, Ctrl/⌘ H): the notebook
// shrinks back and fades, as if going back among the others, and Home
// shows through it: opening one played backwards. The notebook is drawn
// once more as it was, into ops of its own, and that picture is what
// goes: nothing on it answers clicks.

const leaveFor = 320 * time.Millisecond

type leaveFX struct {
	ops  op.Ops
	call op.CallOp
	at   time.Time
	on   bool
}

// captureEditor draws the notebook as it was, to slide away.
func (a *App) captureEditor(gtx C) {
	l := &a.leave
	if motionOff {
		l.on = false
		return
	}
	l.ops.Reset()
	g := gtx
	g.Ops = &l.ops
	m := op.Record(g.Ops)
	a.canvasArea(g)
	l.call, l.at, l.on = m.Stop(), gtx.Now, true
}

// leaving draws the notebook going back, over Home.
func (a *App) leaving(gtx C) {
	l := &a.leave
	if !l.on {
		return
	}
	k := float32(gtx.Now.Sub(l.at)) / float32(leaveFor)
	if k >= 1 || motionOff {
		l.on = false
		l.ops.Reset()
		return
	}
	k = max(0, k)
	gtx.Execute(op.InvalidateCmd{})
	size := gtx.Constraints.Max
	e := float32(ease(float64(k)))
	sc := 1 - 0.14*e
	mid := f32.Pt(float32(size.X)/2, float32(size.Y)/2)
	o := paint.PushOpacity(gtx.Ops, 1-e)
	t := op.Affine(f32.AffineId().Scale(mid, f32.Pt(sc, sc))).Push(gtx.Ops)
	l.call.Add(gtx.Ops)
	t.Pop()
	o.Pop()
	// The picture takes no clicks; Home's take them again once it's gone.
	drainBlocker(gtx)
	block(gtx, image.Rectangle{Max: size}, 0)
}
