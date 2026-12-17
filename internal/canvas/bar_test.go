package canvas

import (
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
	"dot/internal/ink"
)

// tapAt queues a press+release at p.
func tapAt(frame func(...pointer.Event), p f32.Point, at time.Duration) {
	ev := func(k pointer.Kind) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: at}
	}
	frame(ev(pointer.Press))
	frame(ev(pointer.Release))
}

func TestSelectionBarOnlyOnDoubleClick(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Tool = Select
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	s := &document.Stroke{Tool: document.ToolPen, Color: inkColor, Width: 2}
	c.buildOutline(s, ink.Rect, f32.Pt(160, 120), f32.Pt(420, 340), 0)
	layer.Items = append(layer.Items, s)
	c.sel = newSelection(page, []selItem{{layer, s}})
	frame()

	if _, ok := c.SelectionRect(); !ok {
		t.Fatal("SelectionRect is empty for a selection")
	}
	if _, ok := c.SelectionBarRect(); ok {
		t.Fatal("the action bar should stay hidden right after a selection")
	}
	// Double-click on the selection's box border (the 8px pad around the
	// shape, which is not inside the shape, so it doesn't start typing).
	r := c.selScreenRect()
	brd := f32.Pt(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y)+2)
	tapAt(frame, brd, 0)
	tapAt(frame, brd, 60*time.Millisecond)
	if _, ok := c.SelectionBarRect(); !ok {
		t.Fatal("double-click on the selection box didn't ask for the action bar")
	}
	// Starting a new selection clears it.
	c.ClearSelection()
	c.sel = newSelection(page, []selItem{{layer, s}})
	if _, ok := c.SelectionBarRect(); ok {
		t.Fatal("showBar survived a new selection")
	}
}
