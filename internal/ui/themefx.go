package ui

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// Switching light and dark (or the accent): the window cross-fades from
// the old colours to the new instead of flipping. Frames are drawn into
// two ops lists in turn, so the one before the switch is still there to
// fade out over the new look.

const themeFadeFor = 260 * time.Millisecond

type frameFX struct {
	buf      [2]*op.Ops
	idx      int
	last     op.CallOp // the frame before this one
	has      bool
	look     string
	fade     *op.Ops // the old look, fading
	fadeCall op.CallOp
	fadeAt   time.Time
}

func themeLook() string { return themeName(lightTheme) + "/" + accentName }

// next is the ops to draw this frame into.
func (f *frameFX) next() *op.Ops {
	if f.buf[0] == nil {
		f.buf = [2]*op.Ops{new(op.Ops), new(op.Ops)}
	}
	f.idx ^= 1
	f.buf[f.idx].Reset()
	return f.buf[f.idx]
}

// finish lays the old look over the frame drawn (call) while it fades.
func (f *frameFX) finish(gtx C, call op.CallOp) {
	look := themeLook()
	if f.has && look != f.look && !motionOff { // switched during this frame
		f.fade, f.fadeCall, f.fadeAt = f.buf[f.idx^1], f.last, gtx.Now
		f.buf[f.idx^1] = new(op.Ops) // keep the old frame as it was
	}
	f.last, f.has, f.look = call, true, look
	if f.fade == nil {
		return
	}
	k := float32(gtx.Now.Sub(f.fadeAt)) / float32(themeFadeFor)
	if k >= 1 || motionOff {
		f.fade = nil
		return
	}
	gtx.Execute(op.InvalidateCmd{})
	o := paint.PushOpacity(gtx.Ops, 1-float32(ease(float64(max(0, k)))))
	f.fadeCall.Add(gtx.Ops)
	o.Pop()
	// The old picture takes no clicks; it's gone in a moment.
	defer clip.Rect{Max: image.Pt(1<<15, 1<<15)}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, f)
}
