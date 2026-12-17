package canvas

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/document"
	"dot/internal/ink"
	inp "dot/internal/input"
)

var inkColor = color.NRGBA{0x10, 0x10, 0x10, 0xff}

// selectPolygon puts a polygon shape (from the Shape tool at a..b) on the
// page and selects it, ready for its corner handles.
func selectPolygon(t *testing.T, c *Canvas, kind ink.Shape, a, b f32.Point) (*document.Stroke, *document.Layer) {
	t.Helper()
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	s := &document.Stroke{Tool: document.ToolPen, Color: inkColor, Width: 2}
	c.buildOutline(s, kind, a, b, 0)
	layer.Items = append(layer.Items, s)
	c.Tool = Select
	c.sel = newSelection(page, []selItem{{layer, s}})
	return s, layer
}

func TestTriangleVerticesDragFreely(t *testing.T) {
	c, frame := addPageCanvas(t)
	s, _ := selectPolygon(t, c, ink.Triangle, f32.Pt(160, 100), f32.Pt(420, 380))
	if len(s.Verts) != 3 {
		t.Fatalf("triangle has %d vertices, want 3", len(s.Verts))
	}
	hs, ok := c.vertexHandles()
	if !ok || len(hs) != 3 {
		t.Fatalf("vertex handles: %v %v", hs, ok)
	}
	before := append([]f32.Point(nil), s.Verts...)
	// Drag the top corner right and down: the triangle stops being upright.
	drag(frame, hs[0], hs[0].Add(f32.Pt(90, 40)))
	page := c.Doc.Pages[0]
	got := page.TopLayer().Items[0].(*document.Stroke)
	if c.sel == nil || c.sel.items[0].item != got {
		t.Fatal("the reshaped triangle isn't selected")
	}
	if len(got.Verts) != 3 {
		t.Fatalf("%d vertices after drag", len(got.Verts))
	}
	if hypot(got.Verts[0].Sub(before[0])) < 20 {
		t.Fatalf("corner 0 moved only %v", hypot(got.Verts[0].Sub(before[0])))
	}
	for i := 1; i < 3; i++ {
		if hypot(got.Verts[i].Sub(before[i])) > 0.01 {
			t.Fatalf("corner %d moved (%v -> %v)", i, before[i], got.Verts[i])
		}
	}
	// The outline follows the corners.
	if len(got.Points) < 4 || got.Points[0] != got.Points[len(got.Points)-1] {
		t.Fatalf("outline not rebuilt: %d points", len(got.Points))
	}
}

func TestQuadVerticesDragFreely(t *testing.T) {
	c, frame := addPageCanvas(t)
	s, _ := selectPolygon(t, c, ink.Rect, f32.Pt(140, 100), f32.Pt(400, 320))
	if s.Shape != "Rectangle" || len(s.Verts) != 4 {
		t.Fatalf("rect: shape %q, %d vertices", s.Shape, len(s.Verts))
	}
	hs, ok := c.vertexHandles()
	if !ok || len(hs) != 4 {
		t.Fatalf("vertex handles: %v %v", hs, ok)
	}
	before := append([]f32.Point(nil), s.Verts...)
	// Drag the bottom-right corner inwards: it stops being a rectangle.
	drag(frame, hs[2], hs[2].Add(f32.Pt(-120, -90)))
	got := c.Doc.Pages[0].TopLayer().Items[0].(*document.Stroke)
	if len(got.Verts) != 4 {
		t.Fatalf("%d vertices after drag", len(got.Verts))
	}
	if hypot(got.Verts[2].Sub(before[2])) < 20 {
		t.Fatalf("corner 2 moved only %v", hypot(got.Verts[2].Sub(before[2])))
	}
	// The dragged corner is no longer at the box's corner.
	lo, hi := pointsBox(got.Verts)
	if got.Verts[2].X == hi.X && got.Verts[2].Y == hi.Y {
		t.Fatalf("corner 2 still sits at the box corner %v", got.Verts[2])
	}
	if lo == hi {
		t.Fatal("the quad collapsed")
	}
}

func TestSnappedTriangleUsesDrawnCorners(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	// A lopsided hand-drawn triangle: one corner higher and left of centre.
	var pts []f32.Point
	corner := [][2]f32.Point{{f32.Pt(200, 70), f32.Pt(420, 260)}, {f32.Pt(420, 262), f32.Pt(132, 264)}, {f32.Pt(130, 260), f32.Pt(200, 70)}}
	for _, e := range corner {
		for i := 0; i < 12; i++ {
			pts = append(pts, e[0].Add(e[1].Sub(e[0]).Mul(float32(i)/12)))
		}
	}
	s := penSnap(t, c, frame, pts)
	if len(s.Verts) != 3 {
		t.Fatalf("snapped triangle: %d vertices", len(s.Verts))
	}
	// Not the upright isosceles template: the top corner is off-centre.
	top := s.Verts[0]
	lo, hi := pointsBox(s.Verts)
	if top.Y != lo.Y {
		t.Fatalf("top corner %v isn't the highest point", top)
	}
	if mid := (lo.X + hi.X) / 2; top.X == mid {
		t.Fatalf("top corner is centred (x=%v): isosceles template slipped in", top.X)
	}
	if c.sel == nil || c.sel.items[0].item != s {
		t.Fatal("the snapped triangle isn't selected")
	}
}

func TestSnappedShapeIsSharpWithShapeCornerSet(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.ShapeCorner = 0.5
	c.Doc.Pages[0].TopLayer().Items = nil
	// Rect.
	s := penSnap(t, c, frame, rectSnapPath(f32.Pt(140, 80), f32.Pt(340, 210)))
	if s.Corner != 0 {
		t.Fatalf("snapped rect corner %v, want 0 (sharp)", s.Corner)
	}
	// Triangle.
	c.Doc.Pages[0].TopLayer().Items = nil
	var pts []f32.Point
	corner := [][2]f32.Point{{f32.Pt(260, 70), f32.Pt(390, 260)}, {f32.Pt(390, 262), f32.Pt(132, 264)}, {f32.Pt(130, 260), f32.Pt(260, 70)}}
	for _, e := range corner {
		for i := 0; i < 12; i++ {
			pts = append(pts, e[0].Add(e[1].Sub(e[0]).Mul(float32(i)/12)))
		}
	}
	s = penSnap(t, c, frame, pts)
	if s.Corner != 0 {
		t.Fatalf("snapped triangle corner %v, want 0 (sharp)", s.Corner)
	}
}

func rectSnapPath(a, b f32.Point) []f32.Point {
	var pts []f32.Point
	corner := [][2]f32.Point{{a, f32.Pt(b.X, a.Y)}, {f32.Pt(b.X, a.Y), b}, {b, f32.Pt(a.X, b.Y)}, {f32.Pt(a.X, b.Y), a}}
	for _, e := range corner {
		for i := 0; i < 12; i++ {
			pts = append(pts, e[0].Add(e[1].Sub(e[0]).Mul(float32(i)/12)))
		}
	}
	return pts
}

func TestDragVertexDrawsMovingOutline(t *testing.T) {
	const W, H = 1200, 800
	win, err := headless.NewWindow(W, H)
	if err != nil {
		t.Skip(err)
	}
	defer win.Release()
	doc := document.New()
	c := New(doc, &document.History{}, inp.NewProvider(), material.NewTheme())
	c.Tool = Select
	c.Zoom = 1
	var r input.Router
	now := time.Now()
	frame := func(evs ...pointer.Event) {
		for _, e := range evs {
			r.Queue(e)
		}
		now = now.Add(16 * time.Millisecond)
		var ops op.Ops
		c.Layout(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
			Constraints: layout.Exact(image.Pt(W, H)), Source: r.Source()})
		r.Frame(&ops)
		win.Frame(&ops)
	}
	page := doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	s := &document.Stroke{Tool: document.ToolPen, Color: color.NRGBA{0xe0, 0x20, 0x20, 0xff}, Width: 4}
	c.buildOutline(s, ink.Triangle, f32.Pt(200, 150), f32.Pt(450, 450), 0)
	layer.Items = append(layer.Items, s)
	c.sel = newSelection(page, []selItem{{layer, s}})
	frame()
	frame()
	hs, ok := c.vertexHandles()
	if !ok || len(hs) != 3 {
		t.Fatalf("handles: %v %v", hs, ok)
	}
	ev := func(k pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
	}
	// Start dragging vertex 0 (top) far to the right, mid-drag (no release).
	frame(ev(pointer.Press, hs[0]))
	to := hs[0].Add(f32.Pt(90, 40))
	frame(ev(pointer.Move, to))
	frame(ev(pointer.Move, to))
	if c.ver == nil {
		t.Fatal("no vertex drag in progress")
	}
	// Mid-drag the new outline must be drawn: look for the test's red ink
	// near the midpoint of the edge from the moved corner to the next.
	cur := c.ver.cur
	v := cur.Verts
	mid := c.toScreen(page, v[0].Add(v[1]).Mul(0.5))
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	if err := win.Screenshot(img); err != nil {
		t.Skip(err)
	}
	drawn := false
	for dy := -6; dy <= 6 && !drawn; dy++ {
		for dx := -6; dx <= 6 && !drawn; dx++ {
			x, y := int(mid.X)+dx, int(mid.Y)+dy
			if x < 0 || y < 0 || x >= W || y >= H {
				continue
			}
			px := img.RGBAAt(x, y)
			if px.R > 150 && px.G < 120 && px.B < 120 { // the red ink
				drawn = true
			}
		}
	}
	if !drawn {
		t.Fatalf("outline not drawn while dragging a corner (mid %v)", mid)
	}
	frame(ev(pointer.Release, to))
}

// Plan 42: a one-stroke pentagon is recognised as a polygon with its corners
// kept in Verts, so it gets draggable vertex handles.
func TestSnappedPentagonHasVertexHandles(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	corner := []f32.Point{{X: 160, Y: 120}, {X: 380, Y: 150}, {X: 440, Y: 340}, {X: 300, Y: 440}, {X: 140, Y: 320}}
	var pts []f32.Point
	for i := range corner {
		a, b := corner[i], corner[(i+1)%len(corner)]
		for k := 0; k < 10; k++ {
			pts = append(pts, a.Add(b.Sub(a).Mul(float32(k)/10)))
		}
	}
	pts = append(pts, corner[0])
	s := penSnap(t, c, frame, pts)
	if len(s.Verts) < 5 {
		t.Fatalf("snapped pentagon: %d verts, want 5", len(s.Verts))
	}
	hs, ok := c.vertexHandles()
	if !ok || len(hs) != len(s.Verts) {
		t.Fatalf("vertex handles: %v %v (verts %d)", len(hs), ok, len(s.Verts))
	}
	before := append([]f32.Point(nil), s.Verts...)
	drag(frame, hs[2], hs[2].Add(f32.Pt(30, -40)))
	if c.sel == nil {
		t.Fatal("selection lost after dragging a vertex")
	}
	cur := c.sel.items[0].item.(*document.Stroke)
	if cur.Verts[2] == before[2] {
		t.Fatalf("vertex 2 didn't move: %v", cur.Verts[2])
	}
}
