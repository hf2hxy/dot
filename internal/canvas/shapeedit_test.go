package canvas

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
	"dot/internal/ink"
)

func near(a, b float32) bool { return a-b < 0.01 && b-a < 0.01 }

func TestSideHandleStretchesOneWay(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	box := boxAt(f32.Pt(200, 100), f32.Pt(300, 160))
	layer.Items = []document.Item{box}
	c.Tool = Select
	c.sel = newSelection(page, []selItem{{layer, box}})
	frame()
	hs, shown, ok := c.edgeHandles()
	if !ok || !shown[1] {
		t.Fatal("no right-hand side handle")
	}
	// Drag the right side 50 pt further right.
	drag(frame, hs[1], hs[1].Add(f32.Pt(50*c.scale, 30*c.scale)))
	got, _ := c.SelectionBox()
	if !near(got.Min.X, 200) || !near(got.Min.Y, 100) || !near(got.Max.Y, 160) || got.Max.X < 340 {
		t.Fatalf("box after stretching = %v, want only the right side moved", got)
	}
	if s := layer.Items[0].(*document.Stroke); s.Width != 1.5 {
		t.Fatalf("stretching changed the thickness to %v", s.Width)
	}
}

func TestSetSelectionBox(t *testing.T) {
	c, _ := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	box := boxAt(f32.Pt(200, 100), f32.Pt(300, 160))
	box.Shape, box.Corner = "Rectangle", 10
	box.Points = ink.RoundedBox(f32.Pt(200, 100), f32.Pt(300, 160), 10)
	layer.Items = []document.Item{box}
	c.sel = newSelection(page, []selItem{{layer, box}})
	c.SetSelectionBox(document.Rect{Min: f32.Pt(50, 40), Max: f32.Pt(250, 70)})
	got, _ := c.SelectionBox()
	want := document.Rect{Min: f32.Pt(50, 40), Max: f32.Pt(250, 70)}
	if !near(got.Min.X, want.Min.X) || !near(got.Min.Y, want.Min.Y) || !near(got.Max.X, want.Max.X) || !near(got.Max.Y, want.Max.Y) {
		t.Fatalf("box = %v, want %v", got, want)
	}
	s := layer.Items[0].(*document.Stroke)
	if s.Shape != "Rectangle" || s.Corner != 10 {
		t.Fatalf("rounded box lost its corners: shape %q corner %v", s.Shape, s.Corner)
	}
	c.History.Undo(c.Doc)
	if layer.Items[0] != box {
		t.Fatal("not one undo step")
	}
}

func TestFlipAndReshape(t *testing.T) {
	c, _ := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	tri := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 1.5,
		Points: ink.Build(ink.Triangle, f32.Pt(100, 100), f32.Pt(200, 180))}
	layer.Items = []document.Item{tri}
	c.sel = newSelection(page, []selItem{{layer, tri}})
	c.FlipSelection(true) // upside down: the apex is now at the bottom
	s := layer.Items[0].(*document.Stroke)
	if !near(s.Points[0].Y, 180) {
		t.Fatalf("apex at y=%v after a vertical flip, want 180", s.Points[0].Y)
	}
	if st, _ := c.SelectionStyle(); !st.Shapes {
		t.Fatal("triangle not offered other shapes")
	}
	c.SetSelectionShape(ink.Ellipse)
	s = layer.Items[0].(*document.Stroke)
	lo, hi := pointsBox(s.Points)
	if len(s.Points) < 40 || !near(lo.X, 100) || !near(hi.Y, 180) {
		t.Fatalf("not an ellipse in the same box: %d points, %v-%v", len(s.Points), lo, hi)
	}
	c.SetSelectionLineStyle("dash")
	if s := layer.Items[0].(*document.Stroke); s.Style != "dash" {
		t.Fatalf("style %q", s.Style)
	}
}

func TestRoundTriangleCorners(t *testing.T) {
	c, _ := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	// A triangle from before corners were kept: just its outline.
	tri := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 1.5,
		Points: ink.Build(ink.Triangle, f32.Pt(100, 100), f32.Pt(200, 180))}
	layer.Items = []document.Item{tri}
	c.sel = newSelection(page, []selItem{{layer, tri}})
	if st, _ := c.SelectionStyle(); !st.Rects {
		t.Fatal("no corner roundness offered for a triangle")
	}
	c.SetSelectionCorners(0.5, false)
	s := layer.Items[0].(*document.Stroke)
	if len(s.Verts) != 3 || s.Corner <= 0 || len(s.Points) < 10 {
		t.Fatalf("not rounded: %d verts, corner %v, %d points", len(s.Verts), s.Corner, len(s.Points))
	}
	if st, _ := c.SelectionStyle(); st.Corner < 0.49 || st.Corner > 0.51 {
		t.Fatalf("slider would show %v, want 0.5", st.Corner)
	}
	// Stretching keeps the corners round (rebuilt, not squashed).
	c.SetSelectionBox(document.Rect{Min: f32.Pt(100, 100), Max: f32.Pt(400, 180)})
	s = layer.Items[0].(*document.Stroke)
	if s.Verts[1].X < 399 || s.Corner <= 0 {
		t.Fatalf("stretch lost the corners: %v %v", s.Verts, s.Corner)
	}
	// So does turning it, and a turned box becomes a rounded polygon.
	c.RotateSelection(30)
	if s := layer.Items[0].(*document.Stroke); len(s.Verts) != 3 || s.Corner <= 0 {
		t.Fatal("turning lost the corners")
	}
}

func TestNewShapeRoundedAndSelected(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.TopLayer().Items = nil
	c.SetTool(Shape)
	c.ShapeKind, c.ShapeCorner = ink.Hexagon, 0.4
	frame()
	drag(frame, c.toScreen(page, f32.Pt(100, 100)), c.toScreen(page, f32.Pt(200, 180)))
	items := page.TopLayer().Items
	if len(items) != 1 {
		t.Fatalf("%d items drawn", len(items))
	}
	s := items[0].(*document.Stroke)
	if len(s.Verts) != 6 || s.Corner <= 0 {
		t.Fatalf("hexagon not rounded: %d verts, corner %v", len(s.Verts), s.Corner)
	}
	if !c.HasSelection() {
		t.Fatal("the new shape isn't selected")
	}
	c.SetSelectionWidth(5, false)
	if s := page.TopLayer().Items[0].(*document.Stroke); s.Width != 5 {
		t.Fatalf("width %v", s.Width)
	}
	// Starting the next shape lets the last one go.
	drag(frame, c.toScreen(page, f32.Pt(300, 300)), c.toScreen(page, f32.Pt(350, 350)))
	if len(page.TopLayer().Items) != 2 || c.sel == nil || c.sel.items[0].item != page.TopLayer().Items[1] {
		t.Fatal("the second shape isn't the one selected")
	}
}

func TestOutlineOpacityKeepsFill(t *testing.T) {
	c, _ := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	box := boxAt(f32.Pt(100, 100), f32.Pt(200, 160))
	box.Fill = document.White
	layer.Items = []document.Item{box}
	c.sel = newSelection(page, []selItem{{layer, box}})
	c.SetSelectionOutlineOpacity(100, false)
	s := layer.Items[0].(*document.Stroke)
	if s.Color.A != 100 || s.Fill.A != 255 {
		t.Fatalf("outline %d fill %d, want 100 and 255", s.Color.A, s.Fill.A)
	}
	c.SetSelectionFillOpacity(60, false)
	s = layer.Items[0].(*document.Stroke)
	if s.Color.A != 100 || s.Fill.A != 60 {
		t.Fatalf("outline %d fill %d, want 100 and 60", s.Color.A, s.Fill.A)
	}
}

// Plan 36: while a handle is dragged, the canvas reports only that one as
// the dragged handle (the rest hide in drawSelectionChrome).
func TestDragHandleTracksOnlyDraggedOne(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	box := boxAt(f32.Pt(200, 100), f32.Pt(300, 160))
	layer.Items = []document.Item{box}
	c.Tool = Select
	c.sel = newSelection(page, []selItem{{layer, box}})
	frame()
	// Not dragging yet.
	if _, ok := c.dragging(); ok {
		t.Fatal("dragging() reported true with no gesture")
	}
	// Start dragging the right side handle (index 1) and check mid-drag.
	hs, _, _ := c.edgeHandles()
	ev := func(k pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
	}
	frame(ev(pointer.Press, hs[1]))
	if got, ok := c.dragging(); !ok || got != 1 {
		t.Fatalf("mid-drag dragging() = (%v,%v), want (1,true)", got, ok)
	}
	frame(ev(pointer.Move, hs[1].Add(f32.Pt(30, 0))))
	if got, ok := c.dragging(); !ok || got != 1 {
		t.Fatalf("after move dragging() = (%v,%v), want (1,true)", got, ok)
	}
	frame(ev(pointer.Release, hs[1].Add(f32.Pt(30, 0))))
	if _, ok := c.dragging(); ok {
		t.Fatal("dragging() still true after release")
	}
}
