package canvas

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"dot/internal/document"
	"dot/internal/ink"
)

// A stylus resting on a tablet keeps reporting a few px of position noise.
// Draw-and-hold must still fire: the residual jitter must not restart the
// 550 ms countdown on every frame (plans 38-40).
func TestDrawAndHoldToleratesStylusJitter(t *testing.T) {
	for _, jitter := range []float32{0, 3, 6, 10} {
		c, frame := addPageCanvas(t)
		c.Doc.Pages[0].TopLayer().Items = nil
		page := c.Doc.Pages[0]
		c.Tool = Pen
		at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
		ev := func(k pointer.Kind, p f32.Point) pointer.Event {
			return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 5, Position: p, Modifiers: key.ModAlt}
		}
		// An arrow: a straight shaft with a two-sided barb.
		pts := linePts(f32.Pt(180, 300), f32.Pt(440, 300))
		pts = append(pts, linePts(f32.Pt(440, 300), f32.Pt(426, 292))[1:]...)
		pts = append(pts, linePts(f32.Pt(426, 292), f32.Pt(426, 308))[1:]...)
		frame(ev(pointer.Press, at(pts[0])))
		for _, p := range pts[1:] {
			frame(ev(pointer.Move, at(p)))
		}
		tip := at(pts[len(pts)-1])
		// Hold phase: a stylus keeps sending small movements instead of
		// sitting perfectly still like a mouse.
		for i := range 40 {
			off := f32.Pt(0, 0)
			if jitter > 0 && i%2 == 0 {
				off = f32.Pt(jitter, 0)
			}
			frame(ev(pointer.Move, tip.Add(off)))
		}
		snapped := c.snapped
		frame(ev(pointer.Release, tip))
		if !snapped {
			t.Errorf("jitter=%.0fpx: stroke did not snap (want Arrow)", jitter)
			continue
		}
		if s, ok := c.Doc.Pages[0].TopLayer().Items[0].(*document.Stroke); !ok || s.Shape != ink.ShapeNames[ink.Arrow] {
			t.Errorf("jitter=%.0fpx: snapped shape is not an Arrow", jitter)
		}
	}
}

// A genuine move during the hold must still restart the countdown: a stroke
// that keeps being drawn must not snap prematurely.
func TestDrawAndHoldResetsOnRealMove(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	page := c.Doc.Pages[0]
	c.Tool = Pen
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	ev := func(k pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 5, Position: p, Modifiers: key.ModAlt}
	}
	pts := linePts(f32.Pt(180, 300), f32.Pt(440, 300))
	frame(ev(pointer.Press, at(pts[0])))
	for _, p := range pts[1:] {
		frame(ev(pointer.Move, at(p)))
	}
	// Keep making real moves (> holdSlop) so the countdown never completes.
	for i := range 40 {
		frame(ev(pointer.Move, at(f32.Pt(440, 300).Add(f32.Pt(float32(i%2)*40, 0)))))
	}
	if c.snapped {
		t.Error("stroke snapped while the pen was still moving")
	}
	frame(ev(pointer.Release, at(pts[len(pts)-1])))
}
