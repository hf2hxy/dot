package canvas

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
	"dot/internal/ink"
)

// plan70Line puts a straight Line stroke at y=300 from x=140..460 on the
// page, selects nothing, Select tool, and returns the stroke.
func plan70Line(t *testing.T, c *Canvas) (*document.Page, *document.Layer, *document.Stroke) {
	t.Helper()
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	a, b := f32.Pt(140, 300), f32.Pt(460, 300)
	s := &document.Stroke{Tool: document.ToolPen, Color: inkColor, Width: 2,
		Shape: ink.ShapeNames[ink.Line], Ctrl: []f32.Point{a, a.Add(b).Mul(0.5), b}}
	s.Points = ink.Curve(ink.Line, s.Ctrl[0], s.Ctrl[1], s.Ctrl[2])
	layer.Items = append(layer.Items, s)
	c.Tool = Select
	c.ClearSelection()
	return page, layer, s
}

// Plan 70 §七 A1: a thin line is selected with a click ~8px off it (the tap
// tolerance grew from 4dp to 10dp and nearest wins).
func TestTapSlop70(t *testing.T) {
	c, frame := addPageCanvas(t)
	page, _, s := plan70Line(t, c)
	mid := c.toScreen(page, f32.Pt(300, 300))
	off := f32.Pt(mid.X, mid.Y+8) // 8 screen px off the line
	drag(frame, off, off)        // a tap
	if c.sel == nil {
		t.Fatal("tap 8px off the thin line selected nothing")
	}
	if c.sel.items[0].item != s {
		t.Errorf("selected %v, want the line", c.sel.items[0].item)
	}
}

// Plan 70 §七 (rolled back 20 Dec): handles keep their original priority —
// a press on the bend midpoint handle bends the line (it no longer yields
// to an overall drag), while a press on the body away from any handle
// still drags the whole line (the widened capsule).
func TestBendHandleStillWorks70(t *testing.T) {
	c, frame := addPageCanvas(t)
	page, _, s := plan70Line(t, c)
	c.sel = newSelection(page, []selItem{{page.TopLayer(), s}})
	// Press on the middle of the line (where the bend handle sits): the
	// handle wins → bends, ends stay.
	mid := c.toScreen(page, f32.Pt(300, 300))
	drag(frame, mid, mid.Add(f32.Pt(0, -40)))
	got := c.sel.items[0].item.(*document.Stroke)
	if got.Ctrl[0] != s.Ctrl[0] || got.Ctrl[2] != s.Ctrl[2] {
		t.Fatalf("ends moved: %v %v (the handle should bend, not drag)", got.Ctrl[0], got.Ctrl[2])
	}
}

// Plan 70 §七: a press on the line body away from any handle drags the
// whole line — the capsule is 16dp now.
func TestLineBodyDrag70(t *testing.T) {
	c, frame := addPageCanvas(t)
	page, _, s := plan70Line(t, c)
	c.sel = newSelection(page, []selItem{{page.TopLayer(), s}})
	// A point on the body between the middle handle and the end handle (x=380
	// page → away from both handles at x=300 and x=460).
	body := c.toScreen(page, f32.Pt(380, 300))
	drag(frame, body, body.Add(f32.Pt(0, 40)))
	got := c.sel.items[0].item.(*document.Stroke)
	if got.Ctrl[1].Sub(s.Ctrl[1]).Y < 10 {
		t.Fatalf("line did not move by a body drag: ctrl %v -> %v", s.Ctrl[1], got.Ctrl[1])
	}
}

// Plan 70 §七 A1: two parallel lines 20px apart: tapping between picks the
// nearest one, not the topmost.
func TestNearestParallel70(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	mk := func(y float32) *document.Stroke {
		a, b := f32.Pt(140, y), f32.Pt(460, y)
		s := &document.Stroke{Tool: document.ToolPen, Color: inkColor, Width: 2,
			Shape: ink.ShapeNames[ink.Line], Ctrl: []f32.Point{a, a.Add(b).Mul(0.5), b}}
		s.Points = ink.Curve(ink.Line, s.Ctrl[0], s.Ctrl[1], s.Ctrl[2])
		return s
	}
	top, bot := mk(300), mk(310) // 10 page pt apart → at scale 2, 20 screen px
	layer.Items = []document.Item{top, bot}
	c.Tool = Select
	c.ClearSelection()
	// Tap 4 screen px below the bottom line: nearest is bottom, though the
	// loop would otherwise favour the topmost (bot is later → also topmost,
	// so reverse order to make topmost != nearest).
	layer.Items = []document.Item{bot, top} // top is topmost
	// screen pt for y=310 on page: use pageAt to pick true screen pt.
	mp := c.toScreen(page, f32.Pt(300, 310))
	off := f32.Pt(mp.X, mp.Y+6) // near bottom line only
	drag(frame, off, off)
	if c.sel == nil {
		t.Fatal("nothing selected")
	}
	if c.sel.items[0].item != bot {
		t.Errorf("picked %v, want the nearest (bottom) line", c.sel.items[0].item)
	}
}

// Plan 70 §七 B2: pressing on blank paper within senseSlop of an unselected
// line selects it and goes straight to dragging (gMove).
func TestSenseSelectAndDrag70(t *testing.T) {
	c, frame := addPageCanvas(t)
	page, _, s := plan70Line(t, c)
	mid := c.toScreen(page, f32.Pt(300, 300))
	off := f32.Pt(mid.X, mid.Y+8) // within 12dp (24px at scale 2)
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: off})
	if c.sel == nil || c.sel.items[0].item != s {
		t.Fatalf("blank press near the line did not select it: sel=%v", c.sel)
	}
	if c.gesture != gMove {
		t.Fatalf("blank press near the line gesture = %v, want gMove", c.gesture)
	}
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: off})
}

// Plan 70 §七 B1: hovering in Select picks the nearest stroke for highlight.
func TestHoverPick70(t *testing.T) {
	c, frame := addPageCanvas(t)
	page, _, s := plan70Line(t, c)
	mid := c.toScreen(page, f32.Pt(300, 300))
	frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(mid.X, mid.Y+6)})
	if c.hoverPick != s {
		t.Fatalf("hoverPick = %v, want the line", c.hoverPick)
	}
}
