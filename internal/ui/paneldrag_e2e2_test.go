package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"dot/internal/canvas"
)

// A real drag: hover, press, then move several frames with the button
// held; the panel's offset must keep following (not reset each frame).
func TestStylePanelDragFollowsPointerFrames(t *testing.T) {
	k := newPaletteApp(t)
	k.cv.Tool = canvas.Select
	k.showStyle = true
	k.home = false
	var ops op.Ops
	for range 3 {
		k.fullFrame(&ops, image.Pt(1200, 800), 1)
	}
	// The handle is the band across the panel's top; press its middle.
	r := k.panelDrag.styleRect
	hit := f32.Pt(float32((r.Min.X+r.Max.X)/2), float32(r.Min.Y+handleH/2))
	k.panelDrag.styleOn = false
	k.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: hit})
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	k.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: hit})
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	if !k.panelDrag.styleOn {
		t.Fatal("no drag handle hit")
	}
	// Now move in steps; the offset must follow each step.
	want := []f32.Point{{20, 10}, {60, 30}, {120, 60}}
	for i, d := range want {
		k.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: hit.Add(d)})
		k.fullFrame(&ops, image.Pt(1200, 800), 1)
		k.fullFrame(&ops, image.Pt(1200, 800), 1)
		got := k.panelDrag.style
		if absf(got.X-d.X) > 2 || absf(got.Y-d.Y) > 2 {
			t.Fatalf("step %d: offset %v, want about %v", i, got, d)
		}
	}
	k.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: hit.Add(want[2])})
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	if k.panelDrag.styleOn {
		t.Fatal("still dragging after release")
	}
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestPanelDefaultOpacity(t *testing.T) {
	var p panelDrag
	if a := p.alpha(true); a <= 0 || a >= 1 {
		t.Fatalf("style panel default alpha %v, want see-through (0<a<1)", a)
	}
	if a := p.alpha(false); a != p.alpha(true) {
		t.Fatalf("bar default alpha %v differs from style %v", a, p.alpha(true))
	}
	p.styleOpacity = 0.5
	if a := p.alpha(true); a != 0.5 {
		t.Fatalf("style alpha %v after set 0.5", a)
	}
}
