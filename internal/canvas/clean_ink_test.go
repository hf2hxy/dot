package canvas

import (
	"bytes"
	"image/color"
	"slices"
	"testing"
	"time"

	"dot/internal/document"
	"gioui.org/f32"
	"gioui.org/io/pointer"
)

func testWobblyInk(x, y float32) *document.Stroke {
	return &document.Stroke{Tool: document.ToolPen, Color: color.NRGBA{B: 130, A: 255}, Width: 2,
		Points: []f32.Point{f32.Pt(x, y), f32.Pt(x+1, y), f32.Pt(x+2, y+.32), f32.Pt(x+3, y-.3),
			f32.Pt(x+4, y+.32), f32.Pt(x+5, y), f32.Pt(x+6, y)},
		Widths: []float32{.3, .7, 1.4, 1.6, 1.4, .7, .3}}
}

func TestTabletCleanInkPreservesPressureEndpointsAndCorners(t *testing.T) {
	s := testWobblyInk(80, 90)
	original := s.Clone()
	n := cleanedInk(s)
	if n == nil || !slices.Equal(s.Points, original.Points) || len(n.Points) != len(s.Points) ||
		!slices.Equal(n.Widths, s.Widths) || n.Color != s.Color || n.Tool != s.Tool || n.Width != s.Width {
		t.Fatal("cleanup mutated the source or changed its ink style")
	}
	for _, i := range []int{0, 1, len(s.Points) - 2, len(s.Points) - 1} {
		if n.Points[i] != s.Points[i] {
			t.Fatalf("changed endpoint or adjacent point %d", i)
		}
	}
	for i := 2; i <= 4; i++ {
		if hypot(n.Points[i].Sub(s.Points[i])) > .38 {
			t.Fatalf("large correction %d: %v -> %v", i, s.Points[i], n.Points[i])
		}
		if abs32(n.Points[i].Y-90) >= abs32(s.Points[i].Y-90) {
			t.Fatalf("didn't reduce jitter at %d: %v -> %v", i, s.Points[i], n.Points[i])
		}
	}
	corner := s.Clone()
	corner.Points = []f32.Point{{}, {X: 1}, {X: 2}, {X: 3}, {X: 3, Y: 1}, {X: 3, Y: 2}, {X: 3, Y: 3}}
	if cleanedInk(corner) != nil {
		t.Fatal("rounded a deliberate corner")
	}
	for i := range corner.Points {
		corner.Points[i] = f32.Pt(float32(i), 0)
	}
	if cleanedInk(corner) != nil {
		t.Fatal("modified clean straight ink")
	}
}

func TestTabletCleanInkLassoAndSaveRoundTrip(t *testing.T) {
	c, frame := addPageCanvas(t)
	d := document.New()
	page := d.Pages[0]
	a, b, outside := testWobblyInk(90, 180), testWobblyInk(90, 200), testWobblyInk(130, 220)
	shape, highlighter, locked := testWobblyInk(90, 192), testWobblyInk(90, 204), testWobblyInk(90, 195)
	shape.Shape = "Arrow"
	highlighter.Tool = document.ToolHighlighter
	locked.Locked = true
	page.Layers[0].Items = []document.Item{a, shape, highlighter, locked, outside}
	layer := &document.Layer{Items: []document.Item{b}}
	page.Layers = append(page.Layers, layer)
	before := slices.Clone(page.Layers[0].Items)
	c.SetDocument(d)
	c.SetTool(Select)
	c.CentreOn(page, f32.Pt(92, 192))
	frame()
	ev := func(k pointer.Kind, at f32.Point, tick int) {
		frame(pointer.Event{Kind: k, Source: pointer.Mouse, PointerID: 5, Position: c.toScreen(page, at),
			Buttons: pointer.ButtonPrimary, Time: time.Second + time.Duration(tick)*20*time.Millisecond})
	}
	ev(pointer.Press, f32.Pt(72, 168), 0)
	ev(pointer.Move, f32.Pt(111, 168), 1)
	ev(pointer.Move, f32.Pt(111, 210), 2)
	ev(pointer.Move, f32.Pt(72, 210), 3)
	ev(pointer.Release, f32.Pt(72, 168), 4)
	if !c.CanCleanInk() || d.Dirty {
		t.Fatalf("lasso did not select editable ink or modified the page: selected=%v dirty=%v lasso=%v screen=%v", c.HasSelection(), d.Dirty, c.lasso, c.toScreen(page, f32.Pt(92, 192)))
	}
	if found := c.CleanSelectedInk(); found != 2 {
		t.Fatalf("cleaned %d strokes, want 2", found)
	}
	changedA, changedB := page.Layers[0].Items[0], layer.Items[0]
	if changedA == a || changedB == b || !slices.Equal(page.Layers[0].Items[1:], before[1:]) ||
		!d.Dirty || d.Edits != 1 {
		t.Fatal("changed draw order, touched unselected/non-ink items or did not mark one edit")
	}
	var dst bytes.Buffer
	if err := document.SaveDott(&dst, d, nil); err != nil {
		t.Fatal(err)
	}
	reopened, err := document.LoadDott(dst.Bytes(), "")
	if err != nil {
		t.Fatal(err)
	}
	after := reopened.Pages[0].Layers[0].Items[0].(*document.Stroke)
	if !slices.Equal(after.Points, changedA.(*document.Stroke).Points) {
		t.Fatal("cleaned coordinates changed after saving/reopening")
	}
	c.ClearSelection()
	if !c.History.Undo(d) || !slices.Equal(page.Layers[0].Items, before) || layer.Items[0] != b || c.History.CanUndo() {
		t.Fatal("one undo didn't restore both original ink layers")
	}
	if !c.History.Redo(d) || page.Layers[0].Items[0] != changedA || layer.Items[0] != changedB {
		t.Fatal("redo didn't restore the exact cleaned strokes")
	}
}
