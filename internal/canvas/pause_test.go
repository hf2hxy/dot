package canvas

import (
	"bytes"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"dot/internal/document"
	"dot/internal/ink"
)

// penPaused draws with the pen along pts (page coordinates), resting at
// the given indices for rest, then holds long enough to snap. The event
// times are explicit (e.Time), which is how the engine's pause detection
// sees a deliberate mid-stroke pause.
func penPaused(t *testing.T, c *Canvas, frame func(...pointer.Event), pts []f32.Point, rests map[int]time.Duration) *document.Stroke {
	t.Helper()
	return penPausedMod(t, c, frame, pts, rests, 0)
}

// penPausedMod is penPaused with the given modifier on every event
// (key.ModAlt = Option held, for hold-snap strokes).
func penPausedMod(t *testing.T, c *Canvas, frame func(...pointer.Event), pts []f32.Point, rests map[int]time.Duration, mods key.Modifiers) *document.Stroke {
	t.Helper()
	page := c.Doc.Pages[0]
	c.Tool = Pen
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	tm := time.Unix(1000, 0)
	ev := func(k pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: time.Duration(tm.UnixNano()), Modifiers: mods}
	}
	before := len(page.TopLayer().Items)
	frame(ev(pointer.Press, at(pts[0])))
	for i, p := range pts[1:] {
		tm = tm.Add(16 * time.Millisecond)
		if d, ok := rests[i]; ok {
			// The pen rests at pts[i] (its previous sample) for d before
			// the next event is issued; the next event's timestamp then
			// says so.
			tm = tm.Add(d)
		}
		frame(ev(pointer.Move, at(p)))
	}
	// Hold at the end until the snap fires (frames advance 16 ms each).
	tm = tm.Add(16 * time.Millisecond)
	frame(ev(pointer.Move, at(pts[len(pts)-1])))
	for range 60 {
		tm = tm.Add(16 * time.Millisecond)
		frame()
		if c.snapped {
			break
		}
	}
	if !c.snapped {
		t.Fatal("didn't snap")
	}
	tm = tm.Add(16 * time.Millisecond)
	frame(ev(pointer.Release, at(pts[len(pts)-1])))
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

// Plan 43 end to end: a paused V snaps to an open Polyline whose vertex is
// the paused point; it is selected with vertex handles that drag.
func TestPausedStrokeSnapsToPolyline(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	c.SnapShapes = true
	side1 := linePts(f32.Pt(180, 150), f32.Pt(300, 260))
	side2 := linePts(f32.Pt(300, 260), f32.Pt(420, 150))
	pts := append(append([]f32.Point{}, side1...), side2[1:]...)
	s := penPaused(t, c, frame, pts, map[int]time.Duration{len(side1) - 1: 350 * time.Millisecond})
	if s.Shape != ink.ShapeNames[ink.Polyline] {
		t.Fatalf("paused V snapped to %q, want Polyline", s.Shape)
	}
	if len(s.Verts) != 3 {
		t.Fatalf("polyline verts %v, want start, corner, end", s.Verts)
	}
	if d := hypot(s.Verts[1].Sub(f32.Pt(300, 260))); d > 8 {
		t.Fatalf("corner %v, want near the paused point (300,260)", s.Verts[1])
	}
	if len(s.Ctrl) != 0 {
		t.Fatalf("plan 43 polyline has no per-side controls yet, got %v", s.Ctrl)
	}
	// Selected with vertex handles (the corner is draggable).
	if c.sel == nil || c.sel.items[0].item != s {
		t.Fatal("the snapped polyline isn't selected")
	}
	hs, ok := c.vertexHandles()
	if !ok || len(hs) != 3 {
		t.Fatalf("vertex handles: %v %v, want 3", hs, ok)
	}
	// Drag the corner: the V changes shape.
	corner := c.toScreen(c.Doc.Pages[0], s.Verts[1])
	drag(frame, hs[1], hs[1].Add(f32.Pt(0, 40)))
	cur := c.sel.items[0].item.(*document.Stroke)
	if d := hypot(cur.Verts[1].Sub(f32.Pt(300, 260 + 20))); d > 30 {
		t.Fatalf("dragged corner %v did not follow the drag (from %v)", cur.Verts[1], corner)
	}
	// Plan 44: Points is the per-side curve chain; with the sides still
	// straight (no bend dragged) the curve is the polyline itself — every
	// point sits on one of the two side chords, and the ends are the ends.
	if len(cur.Points) != 65 { // 2 sides × 32 segments + the final vertex
		t.Fatalf("straight sides: %d points, want 65 (2 sides × 32 + 1)", len(cur.Points))
	}
	for _, p := range cur.Points {
		onSide := distToSegment(p, cur.Verts[0], cur.Verts[1]) < 3 || distToSegment(p, cur.Verts[1], cur.Verts[2]) < 3
		if !onSide {
			t.Fatalf("straight side point %v is off both side chords", p)
		}
	}
}

// distToSegment is the distance from p to the segment a-b.
func distToSegment(p, a, b f32.Point) float32 {
	d := b.Sub(a)
	l := hypot(d)
	if l == 0 {
		return hypot(p.Sub(a))
	}
	t := max(0, min(1, ((p.X-a.X)*d.X+(p.Y-a.Y)*d.Y)/(l*l)))
	q := a.Add(d.Mul(t))
	return hypot(p.Sub(q))
}

// A straight angle: two collinear sides with a pause between them snap to
// a Polyline whose middle vertex is the pause, not to a plain Line.
func TestPausedStraightAngleStaysPolyline(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	c.SnapShapes = true
	pts := linePts(f32.Pt(180, 300), f32.Pt(420, 300))
	s := penPaused(t, c, frame, pts, map[int]time.Duration{6: 350 * time.Millisecond})
	if s.Shape != ink.ShapeNames[ink.Polyline] || len(s.Verts) != 3 {
		t.Fatalf("straight angle: shape %q verts %d, want Polyline with 3 vertices", s.Shape, len(s.Verts))
	}
}

// xopp round trip keeps the polyline's vertices so its handles survive.
func TestPolylineRoundTrip(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	c.SnapShapes = true
	side1 := linePts(f32.Pt(180, 150), f32.Pt(300, 260))
	side2 := linePts(f32.Pt(300, 260), f32.Pt(420, 150))
	pts := append(append([]f32.Point{}, side1...), side2[1:]...)
	penPaused(t, c, frame, pts, map[int]time.Duration{len(side1) - 1: 350 * time.Millisecond})
	var buf bytes.Buffer
	if err := document.Save(&buf, c.Doc); err != nil {
		t.Fatalf("save: %v", err)
	}
	d2, err := document.Load(&buf)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	st, ok := d2.Pages[0].TopLayer().Items[0].(*document.Stroke)
	if !ok || st.Shape != ink.ShapeNames[ink.Polyline] || len(st.Verts) != 3 {
		t.Fatalf("polyline lost in xopp round-trip: %+v", d2.Pages[0].TopLayer().Items)
	}
}

// A smooth arc without pauses still snaps to a parabola (a Line whose
// bend handle is at the fitted control point).
func TestSmoothArcSnapsToParabola(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	c.SnapShapes = true
	a, ctl, b := f32.Pt(180, 420), f32.Pt(300, 330), f32.Pt(420, 420)
	var pts []f32.Point
	for i := 0; i <= 40; i++ {
		s := float32(i) / 40
		pts = append(pts, a.Mul((1-s)*(1-s)).Add(ctl.Mul(2*(1-s)*s)).Add(b.Mul(s*s)))
	}
	s := penPausedMod(t, c, frame, pts, nil, key.ModAlt) // hold-snap: plan 28 modifier held
	if s.Shape != ink.ShapeNames[ink.Line] || len(s.Ctrl) != 3 {
		t.Fatalf("arc: shape %q, %d controls, want Line with a/ctrl/b", s.Shape, len(s.Ctrl))
	}
	if d := hypot(s.Ctrl[1].Sub(ctl)); d > 10 {
		t.Fatalf("parabola control %v, want near the drawn curve's %v (d=%v)", s.Ctrl[1], ctl, d)
	}
}

// Plan 43 (user decision, 18 Dec): a pause is the ONLY trigger for a
// one-stroke shape — no Option/Alt modifier and no setting switches it
// on or off. SnapShapes=false and no modifier: a paused V still snaps to
// Polyline, a plain line resting to holdSnap still snaps to Line, and a
// smooth arc still snaps to its parabola.
func TestPauseIsTheOnlyTrigger(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	c.SnapShapes = false // the setting does not gate it any more
	side1 := linePts(f32.Pt(180, 150), f32.Pt(300, 260))
	side2 := linePts(f32.Pt(300, 260), f32.Pt(420, 150))
	pts := append(append([]f32.Point{}, side1...), side2[1:]...)
	s := penPaused(t, c, frame, pts, map[int]time.Duration{len(side1) - 1: 350 * time.Millisecond})
	if s.Shape != ink.ShapeNames[ink.Polyline] || len(s.Verts) != 3 {
		t.Fatalf("paused V with SnapShapes off: snapped to %q (verts %d), want Polyline", s.Shape, len(s.Verts))
	}
	// A plain straight stroke (no pause, no modifier, SnapShapes off):
	// resting to holdSnap still snaps — the pause is the only trigger.
	c2, frame2 := addPageCanvas(t)
	c2.Doc.Pages[0].TopLayer().Items = nil
	c2.SnapShapes = false
	page := c2.Doc.Pages[0]
	c2.Tool = Pen
	at := func(p f32.Point) f32.Point { return c2.toScreen(page, p) }
	ev := func(k pointer.Kind, p f32.Point, tm time.Duration) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: tm} // no Modifiers
	}
	line := linePts(f32.Pt(180, 150), f32.Pt(420, 150))
	tm := time.Duration(1000)
	frame2(ev(pointer.Press, at(line[0]), tm))
	for _, p := range line[1:] {
		tm += 16 * time.Millisecond
		frame2(ev(pointer.Move, at(p), tm))
	}
	for range 60 {
		tm += 16 * time.Millisecond
		frame2()
	}
	if !c2.snapped {
		t.Fatal("no modifier, SnapShapes off: a resting straight line did not snap — the pause must be the only trigger")
	}
	if c2.live.Shape != ink.ShapeNames[ink.Line] {
		t.Fatalf("resting straight line snapped to %q, want Line", c2.live.Shape)
	}
	tm += 16 * time.Millisecond
	frame2(ev(pointer.Release, at(line[len(line)-1]), tm))
}

// Plan 43: while the pen rests mid-stroke (no new events), the wake-up
// frame at PauseMark records the pause and starts the ring, so the ring
// shows BEFORE the pen moves on.
func TestPauseRingShowsWhileResting(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	page := c.Doc.Pages[0]
	c.Tool = Pen
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	ev := func(k pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
	}
	// Draw a straight line to a corner point and then stop sending events.
	pts := linePts(f32.Pt(180, 150), f32.Pt(300, 260))
	frame(ev(pointer.Press, at(pts[0])))
	for _, p := range pts[1:] {
		frame(ev(pointer.Move, at(p)))
	}
	if c.pauseMarkAt.IsZero() == false {
		t.Fatal("ring marked before the pause threshold")
	}
	// The rest: frames advance 16 ms each. After PauseMark (300 ms, ~19
	// frames) the ring must be up even though no pointer event arrived.
	for i := 0; i < 25; i++ {
		frame()
	}
	if c.engine.Pauses == nil {
		t.Fatal("rest: no pause recorded while the pen rested")
	}
	if c.pauseMarkAt.IsZero() || c.pauseRingPage == nil {
		t.Fatal("rest: ring not marked while the pen rested")
	}
	// Releasing here: the pen held to the end (not a mid-stroke pause); the
	// stroke is a line, not a polyline.
	frame(ev(pointer.Release, at(pts[len(pts)-1])))
	s, ok := page.TopLayer().Items[len(page.TopLayer().Items)-1].(*document.Stroke)
	if !ok {
		t.Fatalf("last item %T", page.TopLayer().Items[len(page.TopLayer().Items)-1])
	}
	if s.Shape == ink.ShapeNames[ink.Polyline] {
		t.Fatal("a hold at the end became a polyline; want a held shape (Line)")
	}
}

// Plan 43 regression: a pen held still at the END keeps sending samples
// (a held mouse writes Move events every frame at the same spot). The
// rest must not turn into a "pause" that breaks the hold-snap: a
// rectangle snaps to Rectangle, not to a failed polyline. Only a pause
// the pen MOVED ON from is a corner.
func TestHeldPenRestStillSnapsShape(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	page := c.Doc.Pages[0]
	c.Tool = Pen
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	tm := time.Duration(1000)
	ev := func(k pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 5, Position: p, Time: tm}
	}
	a, b := f32.Pt(140, 80), f32.Pt(340, 210)
	corners := []f32.Point{a, f32.Pt(b.X, a.Y), b, f32.Pt(a.X, b.Y), a}
	var path []f32.Point
	for i := 0; i < len(corners)-1; i++ {
		seg := linePts(corners[i], corners[i+1])
		if i > 0 {
			seg = seg[1:]
		}
		path = append(path, seg...)
	}
	frame(ev(pointer.Press, at(path[0])))
	for _, p := range path[1:] {
		tm += 16 * time.Millisecond
		frame(ev(pointer.Move, at(p)))
	}
	// Held pen: a Move at the same spot every frame.
	tip := at(path[len(path)-1])
	for range 45 {
		tm += 16 * time.Millisecond
		frame(ev(pointer.Move, tip))
	}
	if !c.snapped {
		t.Fatal("held-pen rest did not snap")
	}
	if c.live.Shape != ink.ShapeNames[ink.Rect] {
		t.Fatalf("held-pen rest snapped to %q, want Rectangle (rest at end must not become a pause)", c.live.Shape)
	}
	if len(c.engine.Pauses) != 0 {
		t.Fatalf("pauses after a held rest: %v, want none", c.engine.Pauses)
	}
}

// plan44Poly builds a straight-angle polyline directly on the canvas: a
// horizontal line with a vertex in the middle (2 collinear sides), selected.
func plan44Poly(t *testing.T, c *Canvas) (*document.Stroke, []f32.Point) {
	t.Helper()
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	verts := []f32.Point{{X: 180, Y: 300}, {X: 300, Y: 300}, {X: 420, Y: 300}}
	s := &document.Stroke{Tool: document.ToolPen, Color: inkColor, Width: 2,
		Shape: ink.ShapeNames[ink.Polyline], Verts: append([]f32.Point(nil), verts...)}
	s.Points = ink.CurveChain(verts, nil)
	layer.Items = append(layer.Items, s)
	c.Tool = Select
	c.sel = newSelection(page, []selItem{{layer, s}})
	return s, verts
}

// Plan 44: a selected polyline shows every vertex and every side midpoint
// (2N+1 handles for N sides); dragging a side midpoint bends only that
// side — the flat angle becomes a wave half, neighbours and vertices stay.
func TestPolylineSideHandleBendsOnlyItsSide(t *testing.T) {
	c, frame := addPageCanvas(t)
	_, verts := plan44Poly(t, c)
	hs, ok := c.bendHandles()
	if !ok || len(hs) != 5 { // 3 vertices + 2 side midpoints
		t.Fatalf("polyline handles: %d %v, want 5", len(hs), ok)
	}
	// Side midpoints sit where the sides are: (240,300) and (360,300).
	for i, want := range []f32.Point{{X: verts[0].X, Y: 300}, {X: verts[1].X, Y: 300}, {X: verts[2].X, Y: 300},
		{X: 240, Y: 300}, {X: 360, Y: 300}} {
		w := c.toScreen(c.Doc.Pages[0], want)
		if d := hypot(hs[i].Sub(w)); d > 4 {
			t.Fatalf("handle %d at %v, want near %v", i, hs[i], w)
		}
	}
	// Drag side 0's midpoint (index 3: vertices are 0..2) up: only side 0 bends.
	// Plan 70 §七 A3: a handle lying on the line yields to an overall drag;
	// Shift brings the handle back for a precise bend.
	dragMod(frame, hs[3], hs[3].Add(f32.Pt(0, -60)), key.ModShift)
	cur := c.sel.items[0].item.(*document.Stroke)
	if len(cur.Verts) != 3 || cur.Verts[1] != verts[1] {
		t.Fatalf("vertex moved by a side drag: %v", cur.Verts)
	}
	if len(cur.Ctrl) != 2 {
		t.Fatalf("control points: %d, want 2 (one per side)", len(cur.Ctrl))
	}
	// Side 1 unchanged: its samples lie on the chord (v1→v2).
	for _, p := range cur.Points[32:] {
		if distToSegment(p, cur.Verts[1], cur.Verts[2]) > 1 {
			t.Fatalf("side 1 bent while only side 0 was dragged: %v", p)
		}
	}
	// Side 0 bent up: some point is well above the chord.
	top := float32(1e9)
	for _, p := range cur.Points[:33] {
		top = min(top, p.Y)
	}
	if top > 280 {
		t.Fatalf("side 0 did not bend: highest y=%v", top)
	}
	// Undo restores the flat angle in one step.
	c.History.Undo(c.Doc)
	back, ok := c.Doc.Pages[0].TopLayer().Items[0].(*document.Stroke)
	if !ok {
		t.Fatal("after undo the polyline is gone")
	}
	if len(back.Ctrl) != 0 {
		t.Fatalf("undo left %d controls, want none (the straight stroke)", len(back.Ctrl))
	}
	for _, p := range back.Points {
		if distToSegment(p, back.Verts[0], back.Verts[1]) > 1 && distToSegment(p, back.Verts[1], back.Verts[2]) > 1 {
			t.Fatalf("undo left a bent point %v", p)
		}
	}
}

// Plan 44: dragging a vertex carries both neighbouring sides' controls —
// the bends keep their shape while the corner moves.
func TestPolylineVertexDragCarriesControls(t *testing.T) {
	c, frame := addPageCanvas(t)
	plan44Poly(t, c)
	hs, _ := c.bendHandles()
	// First bend side 0 so the polyline has controls (Shift for the handle,
	// plan 70 §七 A3).
	dragMod(frame, hs[3], hs[3].Add(f32.Pt(0, -50)), key.ModShift)
	cur := c.sel.items[0].item.(*document.Stroke)
	if len(cur.Ctrl) != 2 {
		t.Fatalf("controls after bend: %d", len(cur.Ctrl))
	}
	ctrlBefore := append([]f32.Point(nil), cur.Ctrl...)
	hs, _ = c.bendHandles()
	// Drag vertex 1 (the middle corner) right by 30 px (Shift, plan 70 A3).
	dragMod(frame, hs[1], hs[1].Add(f32.Pt(30, 0)), key.ModShift)
	got := c.sel.items[0].item.(*document.Stroke)
	if got.Verts[1].Sub(cur.Verts[1]).X < 10 {
		t.Fatalf("vertex did not follow the drag: %v -> %v", cur.Verts[1], got.Verts[1])
	}
	_ = ctrlBefore
	// Shape preserved: the curve's midpoint keeps its offset from the chord.
	sag := func(v []f32.Point, cs []f32.Point, i int) f32.Point {
		return ink.MidPoint(v[i], cs[i], v[i+1]).Sub(v[i].Add(v[i+1]).Mul(0.5))
	}
	if d := hypot(sag(got.Verts, got.Ctrl, 0).Sub(sag(cur.Verts, cur.Ctrl, 0))); d > 0.5 {
		t.Fatalf("side 0 bend shape changed by %v while its vertex moved", d)
	}
	if d := hypot(sag(got.Verts, got.Ctrl, 1).Sub(sag(cur.Verts, cur.Ctrl, 1))); d > 0.5 {
		t.Fatalf("side 1 bend shape changed by %v while its vertex moved", d)
	}
}

// Plan 44: a bent polyline round-trips through xopp (vertices + per-side
// controls survive).
func TestPolylineBendRoundTrip(t *testing.T) {
	c, frame := addPageCanvas(t)
	plan44Poly(t, c)
	hs, _ := c.bendHandles()
	dragMod(frame, hs[3], hs[3].Add(f32.Pt(0, -50)), key.ModShift) // plan 70 A3: handle on the line needs Shift
	cur := c.sel.items[0].item.(*document.Stroke)
	var buf bytes.Buffer
	if err := document.Save(&buf, c.Doc); err != nil {
		t.Fatalf("save: %v", err)
	}
	d2, err := document.Load(&buf)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	st, ok := d2.Pages[0].TopLayer().Items[0].(*document.Stroke)
	if !ok || st.Shape != ink.ShapeNames[ink.Polyline] || len(st.Ctrl) != 2 || len(st.Verts) != 3 {
		t.Fatalf("polyline bend lost in round trip: shape %q ctrl %d verts %d", st.Shape, len(st.Ctrl), len(st.Verts))
	}
	if d := hypot(st.Ctrl[0].Sub(cur.Ctrl[0])); d > 0.1 {
		t.Fatalf("control 0 changed in round trip by %v", d)
	}
}

// Plan 44 regression (crash): dragging a polyline's END vertex goes through
// the same handle path as a line's end, which used to call aim()/arrowMid()
// on the polyline's per-side Ctrl (2 controls for a 2-side polyline) and
// panic. The end must drag cleanly; a 3-side polyline (3 controls — the
// same count as a quadratic line) must not be taken for a line either.
func TestPolylineEndDragDoesNotPanic(t *testing.T) {
	c, frame := addPageCanvas(t)
	plan44Poly(t, c) // 2-side straight-angle polyline
	hs, ok := c.bendHandles()
	if !ok || len(hs) != 5 {
		t.Fatalf("handles: %d %v", len(hs), ok)
	}
	// Drag the start vertex (index 0) — this is the path that panicked.
	// (Shift: plan 70 §七 A3, handles on the line yield otherwise.)
	dragMod(frame, hs[0], hs[0].Add(f32.Pt(-20, -30)), key.ModShift)
	cur := c.sel.items[0].item.(*document.Stroke)
	if cur.Verts[0].X > 180 {
		t.Fatalf("start vertex did not follow the drag: %v", cur.Verts[0])
	}
	// Drag the end vertex (index 2).
	hs, _ = c.bendHandles()
	dragMod(frame, hs[2], hs[2].Add(f32.Pt(20, 30)), key.ModShift)
	cur = c.sel.items[0].item.(*document.Stroke)
	if cur.Verts[2].X < 420 {
		t.Fatalf("end vertex did not follow the drag: %v", cur.Verts[2])
	}
	// 3 sides → Ctrl has 3 points, same count as a quadratic line: must
	// still behave as a polyline (no arrowMid/aim/arrowLabel confusion).
	c2, frame2 := addPageCanvas(t)
	page := c2.Doc.Pages[0]
	layer := page.TopLayer()
	layer.Items = nil
	verts := []f32.Point{{X: 180, Y: 300}, {X: 260, Y: 300}, {X: 340, Y: 300}, {X: 420, Y: 300}}
	s := &document.Stroke{Tool: document.ToolPen, Color: inkColor, Width: 2,
		Shape: ink.ShapeNames[ink.Polyline], Verts: append([]f32.Point(nil), verts...)}
	s.Points = ink.CurveChain(verts, nil)
	layer.Items = append(layer.Items, s)
	c2.Tool = Select
	c2.sel = newSelection(page, []selItem{{layer, s}})
	hs2, ok := c2.bendHandles()
	if !ok || len(hs2) != 7 { // 4 vertices + 3 side midpoints
		t.Fatalf("3-side handles: %d %v, want 7", len(hs2), ok)
	}
	// Side midpoint (index 5 = side 1) then end vertex (Shift: plan 70 A3).
	dragMod(frame2, hs2[5], hs2[5].Add(f32.Pt(0, -40)), key.ModShift)
	dragMod(frame2, hs2[0], hs2[0].Add(f32.Pt(-10, 0)), key.ModShift)
	dragMod(frame2, hs2[6], hs2[6].Add(f32.Pt(10, 0)), key.ModShift)
	cur2 := c2.sel.items[0].item.(*document.Stroke)
	if len(cur2.Verts) != 4 || len(cur2.Ctrl) != 3 {
		t.Fatalf("3-side polyline after drags: verts %d ctrl %d", len(cur2.Verts), len(cur2.Ctrl))
	}
}
