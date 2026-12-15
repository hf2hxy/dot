package canvas

import (
	"testing"
	"time"

	"dot/internal/document"
	"gioui.org/f32"
	"gioui.org/io/pointer"
)

// A stroke the system interrupts (pointer.Cancel) is kept, not lost, and
// ends where the pen last was.
func TestCancelMidStrokeKeepsInk(t *testing.T) {
	c, frame := addPageCanvas(t)
	d := document.New()
	page := d.Pages[0]
	c.SetDocument(d)
	c.SetTool(Pen)
	c.CentreOn(page, f32.Pt(200, 200))
	frame()
	ev := func(k pointer.Kind, at f32.Point, tick int) {
		frame(pointer.Event{Kind: k, Source: pointer.Mouse, PointerID: 5, Position: c.toScreen(page, at),
			Buttons: pointer.ButtonPrimary, Time: time.Second + time.Duration(tick)*20*time.Millisecond})
	}
	ev(pointer.Press, f32.Pt(150, 200), 0)
	for i := 1; i <= 10; i++ {
		ev(pointer.Move, f32.Pt(150+float32(i)*8, 200), i)
	}
	frame(pointer.Event{Kind: pointer.Cancel, Source: pointer.Mouse, PointerID: 5})
	items := page.Layers[0].Items
	if len(items) != 1 {
		t.Fatalf("%d items after an interrupted stroke, want 1", len(items))
	}
	s := items[0].(*document.Stroke)
	for _, p := range s.Points {
		if p.X < 140 || p.X > 240 || p.Y < 190 || p.Y > 210 {
			t.Fatalf("stroke has a stray point %v", p)
		}
	}
}
