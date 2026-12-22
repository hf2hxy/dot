package canvas

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

// Plan 82 (user, 22 Dec): the pen dot is handed to the system as a cursor
// image; macOS drops it back to the arrow as the pointer moves. The canvas
// re-sends the same image on every hover move, so the dot stays.
func TestPenDotResentOnMove82(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Tool = Pen
	c.PenColor = c.PenColor
	c.PenDotGlow = true
	c.PenCrosshair = false
	calls := 0
	c.SetPointerImage = func(img *image.NRGBA, scale float32) bool {
		calls++
		return true
	}
	systemDot.Lock()
	systemDot.sent, systemDot.ok = false, false
	systemDot.Unlock()
	t.Cleanup(func() {
		systemDot.Lock()
		systemDot.sent, systemDot.ok = false, false
		systemDot.Unlock()
	})
	frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(100, 100)})
	first := calls
	if first == 0 {
		t.Fatal("no pointer image sent on the first hover move")
	}
	// The same dot, moved again: it must be re-sent (the system lost it).
	for i := 0; i < 3; i++ {
		frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(110+i*10), 100)})
	}
	if calls <= first {
		t.Fatalf("pointer image not re-sent on moves: %d calls (was %d)", calls, first)
	}
	// A frame without any pointer event leaves it alone (no per-frame resend).
	before := calls
	frame()
	frame()
	if calls != before {
		t.Fatalf("re-sent with no move: %d calls (was %d)", calls, before)
	}
}
