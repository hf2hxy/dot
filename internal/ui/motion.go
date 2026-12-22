package ui

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/semantic"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"dot/internal/i18n"
)

// Motion: buttons ease into being hovered, pressed and chosen instead of
// snapping. Frames are asked for only while something is moving, so a
// still window costs nothing.

// motionOff turns every animation off (Settings), in every window.
var motionOff bool

const (
	hoverFor  = 140 * time.Millisecond
	pressFor  = 80 * time.Millisecond
	chooseFor = 180 * time.Millisecond
	pageFor   = 200 * time.Millisecond
	// A frame after a still spell moves things by at most this much time.
	maxStep = 34 * time.Millisecond
	// frameInterval is how long a running animation waits before asking for
	// the next frame (plan 74): about 30 fps instead of every frame, so a
	// continuous animation costs half the frames. maxStep (34 ms) already
	// matches it, so the motion looks the same.
	frameInterval = 33 * time.Millisecond
)

// move is how far along a button is towards each state, 0 to 1.
type move struct {
	hover, press, on float32
	at               time.Time
}

// slide is where a switch's marker is.
type slide struct {
	x, w float32
	at   time.Time
}

// motion is how hovered, pressed and chosen c looks right now.
func (a *App) motion(gtx C, c *widget.Clickable, chosen bool) (hover, press, on float32) {
	to := func(b bool) float32 {
		if b {
			return 1
		}
		return 0
	}
	th, tp, tn := to(c.Hovered()), to(c.Pressed()), to(chosen)
	if motionOff {
		return th, tp, tn
	}
	if a.morph.measuring {
		// dockAt's measuring pass (plan 72): don't advance or touch the
		// animation state — just report where it currently is.
		if m, ok := a.moves[c]; ok {
			return smooth(m.hover), smooth(m.press), smooth(m.on)
		}
		return 0, 0, 0
	}
	m, ok := a.moves[c]
	if !ok {
		if th == 0 && tp == 0 && tn == 0 {
			return 0, 0, 0
		}
		m.at = gtx.Now
	}
	dt := max(0, min(gtx.Now.Sub(m.at), maxStep))
	step := func(v, target float32, over time.Duration) float32 {
		d := float32(dt) / float32(over)
		return v + max(-d, min(d, target-v))
	}
	m.hover, m.press, m.on = step(m.hover, th, hoverFor), step(m.press, tp, pressFor), step(m.on, tn, chooseFor)
	m.at = gtx.Now
	if a.moves == nil {
		a.moves = map[*widget.Clickable]move{}
	}
	moving := m.hover != th || m.press != tp || m.on != tn
	if moving && !a.morph.dragOn {
		// Plan 72 drag fix: one frame source while dragging (see slideTo).
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(frameInterval)}) // plan 74: 30 fps
	}
	if !moving && th == 0 && tp == 0 && tn == 0 {
		delete(a.moves, c)
	} else {
		a.moves[c] = m
	}
	if len(a.moves) > 64 { // buttons that went away in mid-move
		for k, v := range a.moves {
			if gtx.Now.Sub(v.at) > 10*time.Second {
				delete(a.moves, k)
			}
		}
	}
	return smooth(m.hover), smooth(m.press), smooth(m.on)
}

// slideTo moves the marker of the switch named by key to x, w px.
func (a *App) slideTo(gtx C, key any, x, w int) (int, int) {
	tx, tw := float32(x), float32(w)
	if a.morph.measuring {
		if s, ok := a.slides[key]; ok {
			return int(s.x + 0.5), int(s.w + 0.5)
		}
		return x, w
	}
	s, ok := a.slides[key]
	if !ok || motionOff {
		s = slide{x: tx, w: tw, at: gtx.Now}
	}
	dt := max(0, min(gtx.Now.Sub(s.at), maxStep))
	k := float32(1 - math.Exp(-float64(dt)/float64(50*time.Millisecond)))
	s.x, s.w, s.at = s.x+(tx-s.x)*k, s.w+(tw-s.w)*k, gtx.Now
	if abs(s.x-tx) < 0.5 && abs(s.w-tw) < 0.5 {
		s.x, s.w = tx, tw
	} else if !a.morph.dragOn {
		// Plan 72 drag fix: while the bar is being dragged, the drag's own
		// InvalidateCmd{} is the single frame source — a second, timed
		// wake-up (30 fps) interleaves with it and makes the bar flicker.
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(frameInterval)}) // plan 74: 30 fps
	}
	if a.slides == nil {
		a.slides = map[any]slide{}
	}
	a.slides[key] = s
	return int(s.x + 0.5), int(s.w + 0.5)
}

func abs(v float32) float32 { return max(v, -v) }

// smooth eases 0–1 at both ends.
func smooth(t float32) float32 { return t * t * (3 - 2*t) }

// blend is the colour t of the way from a to b.
func blend(a, b color.NRGBA, t float32) color.NRGBA {
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), l(a.A, b.A)}
}

// faded is c at t of its opacity.
func faded(c color.NRGBA, t float32) color.NRGBA {
	c.A = uint8(float32(c.A)*t + 0.5)
	return c
}

// pressed draws what follows a little smaller, as if pushed in; Pop it.
func pressed(gtx C, size image.Point, press float32) op.TransformStack {
	s := 1 - 0.04*press
	return op.Affine(f32.AffineId().Scale(f32.Pt(float32(size.X)/2, float32(size.Y)/2), f32.Pt(s, s))).Push(gtx.Ops)
}

// softShadow is a blurred-looking shadow under r.
func softShadow(gtx C, r image.Rectangle, rad int) {
	a := uint8(0x16)
	if lightTheme {
		a = 0x0a
	}
	for i := 5; i > 0; i-- {
		d := gtx.Dp(2) * i
		paint.FillShape(gtx.Ops, color.NRGBA{A: a}, clip.UniformRRect(r.Add(image.Pt(0, gtx.Dp(4))).Inset(-d), rad+d).Op(gtx.Ops))
	}
}

// onOff is a switch; its knob slides across.
func (a *App) onOff(gtx C, b *widget.Bool, label string) D {
	return b.Layout(gtx, func(gtx C) D {
		semantic.Switch.Add(gtx.Ops)
		semantic.DescriptionOp(i18n.T(label)).Add(gtx.Ops)
		size := image.Pt(gtx.Dp(38), gtx.Dp(22))
		pad := gtx.Dp(3)
		knob := size.Y - 2*pad
		far := size.X - size.Y // how far it slides
		to := 0
		if b.Value {
			to = far
		}
		x, _ := a.slideTo(gtx, b, to, 0)
		off := blend(cBorder, cMuted, 0.25)
		if b.Hovered() {
			off = blend(cBorder, cMuted, 0.45)
		}
		paint.FillShape(gtx.Ops, blend(off, cAccent, float32(x)/float32(far)), clip.UniformRRect(image.Rectangle{Max: size}, size.Y/2).Op(gtx.Ops))
		k := image.Rect(pad+x, pad, pad+x+knob, pad+knob)
		paint.FillShape(gtx.Ops, color.NRGBA{A: 0x30}, clip.Ellipse(k.Add(image.Pt(0, max(1, gtx.Dp(1))))).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, cWhite, clip.Ellipse(k).Op(gtx.Ops))
		return D{Size: size}
	})
}
