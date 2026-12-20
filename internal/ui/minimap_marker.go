package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// Plan 57 follow-up (user, 19 Dec 14:58): while the Pages minimap is open,
// the current page's thumbnail shows where the view is — a glowing dot that
// pulses once a second (bright → fading → bright …) at the page point the
// middle of the visible view sits on (Canvas.ViewCenter).

// minimapPulse is one pulse cycle of the view marker: bright, fading out,
// and back. User 19 Dec 15:05: two seconds a cycle (was one).
const minimapPulse = 2 * time.Second

// minimapPulseAt is the pulse value (0 dim … 1 bright) at now. One cycle per
// minimapPulse: starts bright, eases down to dim at half way, comes back.
func minimapPulseAt(now time.Time) float32 {
	ph := float64(now.UnixNano()%int64(minimapPulse)) / float64(minimapPulse)
	return float32(0.5 + 0.5*math.Cos(2*math.Pi*ph))
}

// drawMinimapMarker draws the pulsing glow dot at at (local thumbnail px):
// a soft accent halo (its alpha follows the pulse), a solid accent core and
// a thin white ring so it reads on any paper or ink.
func drawMinimapMarker(gtx C, at f32.Point, v float32) {
	// halo: two soft rings, the outer one fainter
	hr := float32(gtx.Dp(7)) * (0.75 + 0.25*v)
	paint.FillShape(gtx.Ops, withAlpha(cAccent, uint8(0x20+0x28*v)), clip.Ellipse(image.Rect(
		int(at.X-hr), int(at.Y-hr), int(at.X+hr), int(at.Y+hr))).Op(gtx.Ops))
	ir := hr * 0.62
	paint.FillShape(gtx.Ops, withAlpha(cAccent, uint8(0x40+0x40*v)), clip.Ellipse(image.Rect(
		int(at.X-ir), int(at.Y-ir), int(at.X+ir), int(at.Y+ir))).Op(gtx.Ops))
	// core: accent dot with a white rim
	cr := float32(gtx.Dp(3.2))
	paint.FillShape(gtx.Ops, cWhite, clip.Ellipse(image.Rect(
		int(at.X-cr-1), int(at.Y-cr-1), int(at.X+cr+1), int(at.Y+cr+1))).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, withAlpha(cAccent, uint8(0xc0+0x3f*v)), clip.Ellipse(image.Rect(
		int(at.X-cr), int(at.Y-cr), int(at.X+cr), int(at.Y+cr))).Op(gtx.Ops))
}

// minimapMarkerAt maps a page point (pt) into a thumbnail's local px, for
// the geometry thumbBody recorded (area/scale/border): the inverse of
// thumbJump. ok is false when the thumbnail has never been drawn.
func minimapMarkerAt(g thumbGeom, pt f32.Point) (f32.Point, bool) {
	if g.scale <= 0 {
		return f32.Point{}, false
	}
	return f32.Pt((pt.X-g.area.Min.X)*g.scale+float32(g.border), (pt.Y-g.area.Min.Y)*g.scale+float32(g.border)), true
}
