package ui

import (
	"time"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/document"
)

// The editor coming in: opening a notebook (from Home, Open… or a recent
// one), the page grows into place as Home's background dissolves away; a
// new notebook (Home's button, or Ctrl/⌘ N anywhere) pops in with a little
// spring, a fresh sheet. With motion off (Settings) it simply appears.

const (
	openFor = 340 * time.Millisecond
	newFor  = 420 * time.Millisecond
)

type enterFX struct {
	seen  bool               // a frame has been drawn: dot! starting in a notebook isn't animated
	home  bool               // Home was showing last frame
	doc   *document.Document // the notebook shown last frame
	at    time.Time          // when this one came in
	fresh bool               // a new notebook, not one opened
}

// entering reports how far the editor is into coming in (0 to 1), and
// whether it is a new notebook; ok is false when it's settled.
func (a *App) entering(gtx C) (k float32, fresh, ok bool) {
	e := &a.enter
	if e.doc != a.doc || e.home {
		if e.seen && !motionOff {
			e.at, e.fresh = gtx.Now, a.path == ""
		}
		e.doc, e.home = a.doc, false
	}
	e.seen = true
	if e.at.IsZero() {
		return 1, false, false
	}
	span := openFor
	if e.fresh {
		span = newFor
	}
	el := gtx.Now.Sub(e.at)
	if el >= span || motionOff {
		e.at = time.Time{}
		return 1, false, false
	}
	gtx.Execute(op.InvalidateCmd{})
	return float32(max(0, el)) / float32(span), e.fresh, true
}

// enterTransform scales the editor about the window's middle: opened
// notebooks ease out from 96%, new ones spring from 88%, a touch past
// full size, and back.
func enterTransform(gtx C, k float32, fresh bool) f32.Affine2D {
	s := 0.96 + 0.04*float32(ease(float64(k)))
	if fresh {
		s = 0.88 + 0.12*springOut(k)
	}
	mid := f32.Pt(float32(gtx.Constraints.Max.X)/2, float32(gtx.Constraints.Max.Y)/2)
	return f32.AffineId().Scale(mid, f32.Pt(s, s))
}

// enterCover is Home's background over the editor, fading away: the editor
// seems to come out of it. A plain colour, so it costs next to nothing.
func (a *App) enterCover(gtx C, k float32) {
	cover := min(1, k/0.75)
	alpha := min(0.97, 1-float32(ease(float64(cover)))) // never quite opaque: the editor shows through from the start
	if alpha <= 0 {
		return
	}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, withAlpha(homeBG, uint8(255*alpha)))
}

// springOut goes from 0 to 1, overshooting a little before it settles.
func springOut(t float32) float32 {
	t = clamp01(t)
	const c1 = 1.25
	const c3 = c1 + 1
	u := t - 1
	return 1 + c3*u*u*u + c1*u*u
}
