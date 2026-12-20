package canvas

import (
	"image/color"
	"math"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"dot/internal/document"
	"dot/internal/ink"
)

// penPath draws with the pen along pts (page coordinates), then holds the
// pen still long enough for "draw and hold" to snap it to a shape.
func penPath(c *Canvas, frame func(...pointer.Event), pts []f32.Point, hold bool) {
	penPathMod(c, frame, pts, hold, key.ModAlt) // hold-snap: plan 28 OPTION/Alt held
}

// penPathMod draws with the pen along pts holding the given modifier
// (key.ModAlt for hold-snap, 0 for a plain stroke without the snap
// modifier). hold waits for the hold-snap, which only fires when the
// modifier is held on the stroke events (plan 28/43).
func penPathMod(c *Canvas, frame func(...pointer.Event), pts []f32.Point, hold bool, mods key.Modifiers) {
	page := c.Doc.Pages[0]
	c.Tool = Pen
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	ev := func(k pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Modifiers: mods}
	}
	frame(ev(pointer.Press, at(pts[0])))
	for _, p := range pts[1:] {
		frame(ev(pointer.Move, at(p)))
	}
	if hold {
		// The frame advances 16 ms a call; holdSnap is 550 ms.
		for range 40 {
			frame()
		}
		if c.live == nil || !c.snapped {
			panic("didn't snap")
		}
	}
	frame(ev(pointer.Release, at(pts[len(pts)-1])))
}

func linePts(a, b f32.Point) []f32.Point {
	var pts []f32.Point
	for i := 0; i <= 12; i++ {
		pts = append(pts, a.Add(b.Sub(a).Mul(float32(i)/12)))
	}
	return pts
}

// penSnap draws with the pen, waits for draw-and-hold and releases.
func penSnap(t *testing.T, c *Canvas, frame func(...pointer.Event), pts []f32.Point) *document.Stroke {
	t.Helper()
	page := c.Doc.Pages[0]
	before := len(page.TopLayer().Items)
	penPath(c, frame, pts, true)
	items := page.TopLayer().Items
	if len(items) != before+1 {
		t.Fatalf("pen path left %d items, want %d", len(items), before+1)
	}
	s, ok := items[len(items)-1].(*document.Stroke)
	if !ok {
		t.Fatalf("last item is %T", items[len(items)-1])
	}
	return s
}

func TestSnappedLineIsAShapeLineWithBendHandle(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	s := penSnap(t, c, frame, linePts(f32.Pt(180, 120), f32.Pt(440, 140)))
	if s.Shape != ink.ShapeNames[ink.Line] || len(s.Ctrl) != 3 {
		t.Fatalf("snapped line: shape %q, %d control points", s.Shape, len(s.Ctrl))
	}
	// Plan 43 rolled plan 39 back: it is selected with the ordinary three
	// handles — two ends and one middle bend handle, like a Shape-tool line.
	if c.sel == nil || c.sel.items[0].item != s {
		t.Fatal("the snapped line isn't selected")
	}
	hs, ok := c.bendHandles()
	if !ok || len(hs) != 3 {
		t.Fatalf("bend handles: %v %v, want 3", hs, ok)
	}
	// Drag the middle handle: the line bends.
	drag(frame, hs[1], hs[1].Add(f32.Pt(0, 60)))
	if c.bend != nil {
		t.Fatal("bend didn't finish")
	}
	cur := c.sel.items[0].item.(*document.Stroke)
	if len(cur.Ctrl) < 3 {
		t.Fatalf("%d control points after bending", len(cur.Ctrl))
	}
	if d := hypot(cur.Ctrl[1].Sub(s.Ctrl[1])); d < 20 {
		t.Fatalf("control point moved only %v", d)
	}
}

func TestSnappedArrowIsAShapeArrow(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	pts := linePts(f32.Pt(180, 300), f32.Pt(440, 300))
	pts = append(pts, linePts(f32.Pt(440, 300), f32.Pt(426, 292))[1:]...)
	pts = append(pts, linePts(f32.Pt(426, 292), f32.Pt(426, 308))[1:]...)
	s := penSnap(t, c, frame, pts)
	if s.Shape != ink.ShapeNames[ink.Arrow] || len(s.Ctrl) != 3 {
		t.Fatalf("snapped arrow: shape %q, %d control points", s.Shape, len(s.Ctrl))
	}
	body := ink.Curve(ink.Line, s.Ctrl[0], s.Ctrl[1], s.Ctrl[2])
	if len(s.Points) <= len(body) {
		t.Fatalf("arrow points %d, body %d: no arrowhead", len(s.Points), len(body))
	}
	if d := hypot(s.Ctrl[2].Sub(f32.Pt(440, 300))); d > 6 {
		t.Fatalf("arrow tip %v, want near (440,300)", s.Ctrl[2])
	}
}

// Plans 39 (bend) and 40 (S-curve) were rolled back on 2026-12-17: their
// draw-and-hold detectors could not be made reliable on real stylus input.
// An open hand-drawn curve must therefore stay an ordinary hand-drawn stroke
// (no snapping), while plan 38's arrow still snaps.
func TestSnappedBendIsNotSnapped(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	a, ctl, b := f32.Pt(180, 400), f32.Pt(310, 330), f32.Pt(440, 400)
	var pts []f32.Point
	for i := 0; i <= 30; i++ {
		s := float32(i) / 30
		pts = append(pts, a.Mul((1-s)*(1-s)).Add(ctl.Mul(2*(1-s)*s)).Add(b.Mul(s*s)))
	}
	penPath(c, frame, pts, false)
	if c.snapped {
		t.Fatal("a hand-drawn bend snapped although plan 39 was rolled back")
	}
	if c.sel != nil {
		t.Fatal("an unsnapped bend must not be selected")
	}
	items := c.Doc.Pages[0].TopLayer().Items
	if len(items) != 1 {
		t.Fatalf("pen path left %d items, want 1", len(items))
	}
	s := items[0].(*document.Stroke)
	if s.Shape != "" || len(s.Ctrl) != 0 {
		t.Fatalf("ordinary stroke turned into a shape: %q, %d controls", s.Shape, len(s.Ctrl))
	}
}

func TestSnappedSIsNotSnapped(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	a, c1, c2, b := f32.Pt(180, 300), f32.Pt(250, 220), f32.Pt(370, 380), f32.Pt(440, 300)
	penPath(c, frame, ink.Curve3(ink.Line, a, c1, c2, b), false)
	if c.snapped || c.sel != nil {
		t.Fatal("a hand-drawn S snapped although plan 40 was rolled back")
	}
	s := c.Doc.Pages[0].TopLayer().Items[0].(*document.Stroke)
	if s.Shape != "" || len(s.Ctrl) != 0 {
		t.Fatalf("ordinary stroke turned into a shape: %q, %d controls", s.Shape, len(s.Ctrl))
	}
}

func TestSnappedRectIsAShapeRectangle(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	// A hand-drawn rectangle (axis-aligned, slightly wobbly).
	var pts []f32.Point
	corner := [][2]f32.Point{{f32.Pt(140, 80), f32.Pt(340, 74)}, {f32.Pt(342, 76), f32.Pt(348, 200)}, {f32.Pt(346, 204), f32.Pt(136, 210)}, {f32.Pt(138, 208), f32.Pt(142, 78)}}
	for _, e := range corner {
		for i := 0; i < 12; i++ {
			pts = append(pts, e[0].Add(e[1].Sub(e[0]).Mul(float32(i)/12)))
		}
	}
	s := penSnap(t, c, frame, pts)
	if s.Shape != "Rectangle" {
		t.Fatalf("snapped rect: shape %q, points %d", s.Shape, len(s.Points))
	}
	if len(s.Points) < 4 || s.Points[0] != s.Points[len(s.Points)-1] {
		t.Fatal("rect outline isn't closed")
	}
	if !isFaintTint(s.Fill) {
		t.Fatalf("rect fill %v, want a faint tint", s.Fill)
	}
	if s.Fill.R != s.Color.R || s.Fill.B != s.Color.B {
		t.Fatalf("tint colour %v, want the pen's %v", s.Fill, s.Color)
	}
	if c.sel == nil || c.sel.items[0].item != s {
		t.Fatal("the snapped rect isn't selected")
	}
	// It has the same selection handles as a shape drawn with the Shape tool.
	if lo, hi, ok := rectBox(s); !ok || hi.X-lo.X < 100 || hi.Y-lo.Y < 80 {
		t.Fatalf("rectBox %v %v %v", lo, hi, ok)
	}
	if _, _, ok := c.edgeHandles(); !ok {
		t.Fatal("no edge handles on the snapped rect")
	}
}

func TestSnappedTriangleIsAShapeTriangle(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	var pts []f32.Point
	corner := [][2]f32.Point{{f32.Pt(260, 70), f32.Pt(390, 260)}, {f32.Pt(390, 262), f32.Pt(132, 264)}, {f32.Pt(130, 260), f32.Pt(260, 70)}}
	for _, e := range corner {
		for i := 0; i < 12; i++ {
			pts = append(pts, e[0].Add(e[1].Sub(e[0]).Mul(float32(i)/12)))
		}
	}
	s := penSnap(t, c, frame, pts)
	if len(s.Verts) != 3 {
		t.Fatalf("snapped triangle: %d vertices", len(s.Verts))
	}
	if !isFaintTint(s.Fill) {
		t.Fatal("triangle has no faint tint")
	}
	if _, ok := polyVerts(s); !ok {
		t.Fatal("triangle outline isn't a polygon")
	}
	if c.sel == nil || c.sel.items[0].item != s {
		t.Fatal("the snapped triangle isn't selected")
	}
}

func TestSnappedEllipseIsAShapeEllipse(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	cx, cy, rx, ry := float32(280), float32(180), float32(100), float32(80)
	var pts []f32.Point
	for i := 0; i < 36; i++ {
		a := 2 * 3.14159265 * float32(i) / 36
		pts = append(pts, f32.Pt(cx+rx*cosf(a), cy+ry*sinf(a)))
	}
	pts = append(pts, pts[0])
	s := penSnap(t, c, frame, pts)
	if len(s.Points) < 20 {
		t.Fatalf("snapped ellipse has %d points", len(s.Points))
	}
	if !isFaintTint(s.Fill) {
		t.Fatal("ellipse has no faint tint")
	}
	if c.sel == nil || c.sel.items[0].item != s {
		t.Fatal("the snapped ellipse isn't selected")
	}
}

func cosf(a float32) float32 { return float32(math.Cos(float64(a))) }
func sinf(a float32) float32 { return float32(math.Sin(float64(a))) }

func TestEraserOnFaintTintClearsJustTheTint(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.TopLayer().Items = nil
	ring := &document.Stroke{Tool: document.ToolPen, Color: color.NRGBA{A: 255}, Width: 2,
		Points: ink.Build(ink.Rect, f32.Pt(130, 70), f32.Pt(330, 210))}
	ring.Fill = faintTint(color.NRGBA{R: 200, G: 30, B: 30, A: 255})
	page.TopLayer().Items = []document.Item{ring}
	frame()
	c.Tool = Eraser
	at := c.toScreen(page, f32.Pt(230, 140)) // inside, not on the outline
	drag(frame, at, at.Add(f32.Pt(1, 0)))
	items := page.TopLayer().Items
	if len(items) != 1 {
		t.Fatalf("%d items after erasing the tint", len(items))
	}
	got := items[0].(*document.Stroke)
	if got.Fill.A != 0 {
		t.Fatalf("fill alpha %d after the eraser, want 0", got.Fill.A)
	}
	if len(got.Points) != len(ring.Points) {
		t.Fatal("the outline changed while erasing the tint")
	}
	// A second tap inside (now no tint) does nothing to the outline.
	drag(frame, at, at.Add(f32.Pt(1, 0)))
	if len(page.TopLayer().Items) != 1 {
		t.Fatal("the outline went after the tint was gone")
	}
}

func TestPenPressClearsSnapSelection(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	penSnap(t, c, frame, linePts(f32.Pt(180, 120), f32.Pt(440, 140)))
	if c.sel == nil {
		t.Fatal("not selected after the snap")
	}
	// A new pen stroke elsewhere drops the old selection.
	penPath(c, frame, linePts(f32.Pt(180, 480), f32.Pt(300, 500)), false)
	if c.sel != nil {
		t.Fatal("the old selection stayed after starting a new stroke")
	}
}

// A draw-and-hold snap calls OnSnapped once; a plain hand-drawn stroke
// does not (plan 19).
func TestSnappedStrokeCallsOnSnapped(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	n := 0
	c.OnSnapped = func() { n++ }
	penSnap(t, c, frame, linePts(f32.Pt(180, 120), f32.Pt(440, 140)))
	if n != 1 {
		t.Fatalf("OnSnapped called %d times after a snap, want 1", n)
	}
	// A wiggly stroke that doesn't snap: no callback.
	penPath(c, frame, []f32.Point{{X: 180, Y: 480}, {X: 200, Y: 470}, {X: 230, Y: 490}, {X: 260, Y: 460}, {X: 300, Y: 500}}, false)
	if n != 1 {
		t.Fatalf("OnSnapped called %d times after a plain stroke, want still 1", n)
	}
}

// A press with the Select (lasso) tool drops the selection and tells the
// app (plan 33); without a selection there is nothing to drop.
func TestLassoClearedCallback(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	n := 0
	c.OnLassoCleared = func() { n++ }
	// Draw-and-hold snap → selected, the app would switch to lasso.
	penSnap(t, c, frame, linePts(f32.Pt(180, 120), f32.Pt(440, 140)))
	if !c.HasSelection() {
		t.Fatal("snap didn't select")
	}
	c.SetTool(Select)
	// Tap empty space: the selection is dropped and the callback fires.
	at := c.toScreen(c.Doc.Pages[0], f32.Pt(380, 420)) // inside the 1000x1600 view
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at})
	if n != 1 {
		t.Fatalf("OnLassoCleared called %d times after an empty tap, want 1", n)
	}
	if c.HasSelection() {
		t.Fatal("selection stayed after an empty tap")
	}
	// A second empty press (no selection now) doesn't fire again.
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at})
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at})
	if n != 1 {
		t.Fatalf("OnLassoCleared called again with no selection: %d", n)
	}
}
