package canvas

import (
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
)

// lassoDraw presses at pts[0], moves through pts, then holds still for
// the given number of frames (16 ms each) without lifting.
func lassoDraw(frame func(...pointer.Event), pts []f32.Point, holdFrames int) {
	ev := func(k pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
	}
	frame(ev(pointer.Press, pts[0]))
	for _, p := range pts[1:] {
		frame(ev(pointer.Move, p))
	}
	for range holdFrames {
		frame()
	}
}

func TestLassoPicksWholeStrokeFromPartialCircle(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	// A long horizontal stroke from x=100 to x=500 at y=300.
	var pts []f32.Point
	for i := 0; i <= 20; i++ {
		pts = append(pts, f32.Pt(100+float32(i)*20, 300))
	}
	s := &document.Stroke{Tool: document.ToolPen, Color: inkColor, Width: 2, Points: pts}
	layer.Items = append(layer.Items, s)
	c.Tool = Select
	// Circle only a small part of the stroke (around x=200..260), then lift.
	at := func(x, y float32) f32.Point { return c.toScreen(page, f32.Pt(x, y)) }
	lasso := []f32.Point{at(180, 270), at(280, 270), at(280, 330), at(180, 330), at(180, 270)}
	lassoDraw(frame, lasso, 0)
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: lasso[len(lasso)-1]})
	if c.sel == nil || len(c.sel.items) != 1 || c.sel.items[0].item != s {
		t.Fatalf("lasso didn't take the whole stroke from a partial circle (sel=%v)", c.sel)
	}

	// A lasso nowhere near the stroke selects nothing.
	c.ClearSelection()
	lasso = []f32.Point{at(600, 500), at(680, 500), at(680, 560), at(600, 560), at(600, 500)}
	lassoDraw(frame, lasso, 0)
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: lasso[len(lasso)-1]})
	if c.sel != nil {
		t.Fatal("lasso far from the stroke still selected it")
	}
}

func TestLassoHoldSelectsAndTurnsToMove(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	var pts []f32.Point
	for i := 0; i <= 20; i++ {
		pts = append(pts, f32.Pt(100+float32(i)*20, 300))
	}
	s := &document.Stroke{Tool: document.ToolPen, Color: inkColor, Width: 2, Points: pts}
	layer.Items = append(layer.Items, s)
	c.Tool = Select
	at := func(x, y float32) f32.Point { return c.toScreen(page, f32.Pt(x, y)) }
	lasso := []f32.Point{at(180, 270), at(280, 270), at(280, 330), at(180, 330), at(180, 270)}
	// Hold still for ~40 frames (640 ms): the lasso should select and
	// switch to moving without a release.
	lassoDraw(frame, lasso, 40)
	if c.gesture != gMove {
		t.Fatalf("gesture %v after holding the lasso, want gMove", c.gesture)
	}
	if c.sel == nil || len(c.sel.items) != 1 {
		t.Fatal("holding the lasso didn't select the stroke")
	}
	// Still down: dragging now moves the selection.
	from := lasso[len(lasso)-1]
	frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from.Add(f32.Pt(40, 0))})
	if c.sel.move.X == 0 && c.sel.move.Y == 0 {
		t.Fatalf("dragging after hold didn't move the selection: %v", c.sel.move)
	}
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from.Add(f32.Pt(40, 0))})
	_ = time.Millisecond
}

// An open lasso (its end far from its start) that is held still must turn
// into a move whose drag origin is the hold point, not the lasso's start.
// Before the fix gStart stayed at the start, so the box jumped by the
// whole start→hold distance while the item landed correctly (plan 15).
func TestLassoHoldOpenEndMovesFromHoldPoint(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	var pts []f32.Point
	for i := 0; i <= 20; i++ {
		pts = append(pts, f32.Pt(100+float32(i)*20, 300))
	}
	s := &document.Stroke{Tool: document.ToolPen, Color: inkColor, Width: 2, Points: pts}
	layer.Items = append(layer.Items, s)
	c.Tool = Select
	at := func(x, y float32) f32.Point { return c.toScreen(page, f32.Pt(x, y)) }
	// Open lasso: starts top-left, ends bottom-left — well away from the
	// start. Circling only part of the stroke still takes the whole one.
	lasso := []f32.Point{at(180, 270), at(300, 270), at(300, 330), at(180, 330)}
	lassoDraw(frame, lasso, 40)
	if c.gesture != gMove || c.sel == nil {
		t.Fatalf("open lasso hold: gesture %v sel %v, want gMove with a selection", c.gesture, c.sel)
	}
	from := lasso[len(lasso)-1]
	// The page is displayed at c.scale, so a drag of 40 screen px is 40/c.scale
	// page pt. With the fix gStart is the hold point (lasso[3] == page 180,330),
	// so move.X is exactly that; before the fix gStart stayed at the lasso
	// start (page 180,270), and the 60pt Y difference also shifted X by the
	// whole start→hold distance.
	want := 40 / c.scale
	frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from.Add(f32.Pt(40, 0))})
	if c.sel.move.X < want-2 || c.sel.move.X > want+2 {
		t.Fatalf("move.X = %.2f after a 40px drag from an open lasso, want ~%.1f (box offset by hold-start if wrong)", c.sel.move.X, want)
	}
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from.Add(f32.Pt(40, 0))})
	_ = time.Millisecond
}

// Same hold-to-move in rectangle-select mode: the pen is at lasso[2] (bottom
// right), not the last listed corner (bottom left).
func TestLassoHoldRectMovesFromCorner(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	var pts []f32.Point
	for i := 0; i <= 20; i++ {
		pts = append(pts, f32.Pt(100+float32(i)*20, 300))
	}
	s := &document.Stroke{Tool: document.ToolPen, Color: inkColor, Width: 2, Points: pts}
	layer.Items = append(layer.Items, s)
	c.Tool = Select
	c.SelectBox = true
	at := func(x, y float32) f32.Point { return c.toScreen(page, f32.Pt(x, y)) }
	// In rectangle mode the pointer's corner is lasso[2] (bottom-right); a
	// drag that ends bottom-left would overwrite lasso[2] with the moving
	// pointer, so stop at the bottom-right corner and hold there.
	lasso := []f32.Point{at(180, 270), at(300, 270), at(300, 330)}
	lassoDraw(frame, lasso, 40)
	if c.gesture != gMove || c.sel == nil {
		t.Fatalf("rect lasso hold: gesture %v sel %v, want gMove with a selection", c.gesture, c.sel)
	}
	from := lasso[2] // the pointer's corner in the rectangle path
	want := 40 / c.scale
	frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from.Add(f32.Pt(40, 0))})
	if c.sel.move.X < want-2 || c.sel.move.X > want+2 {
		t.Fatalf("rect move.X = %.2f after a 40px drag, want ~%.1f", c.sel.move.X, want)
	}
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from.Add(f32.Pt(40, 0))})
	_ = time.Millisecond
}

func TestDashSpansAreContinuousAcrossSegments(t *testing.T) {
	// A straight line made of many tiny segments (as the lasso's samples
	// are): there must be gaps, and the phase must not restart per
	// segment (which would make every short segment solid).
	var pts []f32.Point
	for i := 0; i <= 200; i++ {
		pts = append(pts, f32.Pt(float32(i)*2, 0)) // 2pt steps up to 400pt
	}
	spans := dashSpans(pts, false, 10, 7)
	var drawn float32
	for _, s := range spans {
		drawn += hypot(s[1].Sub(s[0]))
	}
	if len(spans) == 0 {
		t.Fatal("no dashes at all")
	}
	ratio := drawn / 400
	if ratio < 0.5 || ratio > 0.68 {
		t.Fatalf("drawn fraction %.2f, want ~0.59 (10 on of 17)", ratio)
	}
	// Gaps exist: at least one empty stretch between two drawn pieces.
	gapSeen := false
	for i := 1; i < len(spans); i++ {
		if spans[i][0].X-spans[i-1][1].X > 0.5 {
			gapSeen = true
			break
		}
	}
	if !gapSeen {
		t.Fatal("no gaps: the line came out solid")
	}
}

func TestDashSpansOnFewLongSegments(t *testing.T) {
	// A box of four long sides: dashes appear on every side, phase goes on.
	pts := []f32.Point{{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 100}, {X: 0, Y: 100}, {X: 0, Y: 0}}
	spans := dashSpans(pts, false, 10, 7)
	if len(spans) < 10 {
		t.Fatalf("%d dashes around a 400pt box, want ~23", len(spans))
	}
}
