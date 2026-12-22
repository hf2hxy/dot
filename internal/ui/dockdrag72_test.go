package ui

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

// Plan 72 follow-up: dragging the grab handle moves the bar along the top,
// and the very first drag event is not eaten by dockAt's measuring pass.
func TestDockDragMoves72(t *testing.T) {
	a, frame, _ := morphApp(t)
	settle(frame)
	start := a.centerFrac()
	bar := a.lastDock
	grab := f32.Pt(float32(bar.Min.X+8), float32((bar.Min.Y+bar.Max.Y)/2))
	// Press on the grab handle, then drag right in several steps.
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: grab})
	if !a.morph.dragOn {
		t.Fatalf("press on the grab handle did not start a drag (dragOn=%v, bar=%v, grab=%v)", a.morph.dragOn, bar, grab)
	}
	x := grab.X
	for i := 0; i < 5; i++ {
		x += 20
		frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, grab.Y)})
	}
	if got := a.centerFrac(); got <= start {
		t.Fatalf("drag right did not move the bar: center %.3f → %.3f", start, got)
	}
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(x, grab.Y)})
	if a.morph.dragOn {
		t.Error("release did not end the drag")
	}
}
