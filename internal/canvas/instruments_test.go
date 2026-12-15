package canvas

import (
	"math"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
)

// instCanvas is a canvas with one A4 page in view and an instrument of
// kind k lying on it at (300, 420), straight.
func instCanvas(t *testing.T, k InstrumentKind) (*Canvas, *document.Page, func(evs ...pointer.Event)) {
	c, frame := addPageCanvas(t)
	d := document.New()
	page := d.Pages[0]
	c.SetDocument(d)
	c.CentreOn(page, f32.Pt(300, 420))
	frame()
	c.inst = &instrument{kind: k, page: page, at: f32.Pt(300, 420)}
	frame()
	return c, page, frame
}

// stroke drags the pen (or a finger) through page points pts.
func stroke(c *Canvas, page *document.Page, frame func(...pointer.Event), src pointer.Source, pts ...f32.Point) {
	tm := time.Second
	ev := func(k pointer.Kind, p f32.Point) {
		tm += 16 * time.Millisecond
		e := pointer.Event{Kind: k, Source: src, PointerID: 7, Position: c.toScreen(page, p), Time: tm}
		if src == pointer.Mouse {
			e.Buttons = pointer.ButtonPrimary
		}
		frame(e)
	}
	ev(pointer.Press, pts[0])
	for _, p := range pts[1:] {
		ev(pointer.Move, p)
	}
	ev(pointer.Release, pts[len(pts)-1])
}

func lastStroke(page *document.Page) *document.Stroke {
	items := page.Layers[0].Items
	if len(items) == 0 {
		return nil
	}
	s, _ := items[len(items)-1].(*document.Stroke)
	return s
}

// A wobbly stroke started near the ruler's edge comes out dead straight
// along it; one started far from the ruler is left as written.
func TestRulerStraightLine(t *testing.T) {
	c, page, frame := instCanvas(t, Ruler)
	c.SetTool(Pen)
	edgeY := float32(420 - rulerWidth/2)
	var wobbly []f32.Point
	for i := 0; i <= 20; i++ {
		x := 200 + float32(i)*8
		wobbly = append(wobbly, f32.Pt(x, edgeY-4+float32(math.Sin(float64(i)))*3))
	}
	stroke(c, page, frame, pointer.Mouse, wobbly...)
	s := lastStroke(page)
	if s == nil || len(s.Points) < 2 {
		t.Fatal("nothing was drawn along the ruler")
	}
	lineY := s.Points[0].Y
	if lineY >= edgeY || edgeY-lineY > c.PenWidth*2+1 {
		t.Fatalf("the line is at y = %v: it should run just outside the edge at %v", lineY, edgeY)
	}
	for _, p := range s.Points {
		if math.Abs(float64(p.Y-lineY)) > 0.01 {
			t.Fatalf("a point %v is off the straight line at y = %v", p, lineY)
		}
	}
	if c.follow != nil {
		t.Fatal("the edge is still being followed after the pen lifted")
	}

	stroke(c, page, frame, pointer.Mouse, f32.Pt(100, 700), f32.Pt(130, 712), f32.Pt(160, 698))
	if s := lastStroke(page); s.Points[len(s.Points)-1].Y == s.Points[0].Y {
		t.Fatal("a stroke far from the ruler was straightened")
	}
}

// Along the protractor's curve, the stroke is exactly round.
func TestProtractorArc(t *testing.T) {
	c, page, frame := instCanvas(t, Protractor)
	c.SetTool(Pen)
	r := float64(protRadius)
	var pts []f32.Point
	for i := 0; i <= 20; i++ {
		a := math.Pi*1.2 + float64(i)/20*0.6
		pts = append(pts, f32.Pt(300+float32((r+5)*math.Cos(a)), 420+float32((r+5)*math.Sin(a))))
	}
	stroke(c, page, frame, pointer.Mouse, pts...)
	s := lastStroke(page)
	if s == nil {
		t.Fatal("nothing drawn round the protractor")
	}
	r0 := math.Hypot(float64(s.Points[0].X-300), float64(s.Points[0].Y-420))
	if r0 <= r || r0-r > float64(c.PenWidth)*2+1 {
		t.Fatalf("the curve is at radius %.2f: it should run just outside the protractor's %.2f", r0, r)
	}
	for _, p := range s.Points {
		if d := math.Hypot(float64(p.X-300), float64(p.Y-420)); math.Abs(d-r0) > 0.05 {
			t.Fatalf("a point %v is %.2f from the centre: the curve isn't round (%.2f)", p, d, r0)
		}
	}
	if m := (&edgeGuide{in: *c.inst, e: Protractor.edges()[1], start: f32.Pt(300+float32(r), 420)}).measure(f32.Pt(300, 420-float32(r))); m != "90°" {
		t.Fatalf("a quarter turn round the protractor measures %q", m)
	}
}

// Dragging the body moves it; dragging the knob turns it, clicking to
// 15° steps; a finger moves it even though fingers otherwise scroll.
func TestMoveAndTurn(t *testing.T) {
	c, page, frame := instCanvas(t, Ruler)
	c.SetTool(Pen)
	stroke(c, page, frame, pointer.Mouse, f32.Pt(300, 420), f32.Pt(280, 440), f32.Pt(260, 460))
	if got := c.inst.at; math.Abs(float64(got.X-260)) > 0.5 || math.Abs(float64(got.Y-460)) > 0.5 {
		t.Fatalf("dragging the body moved it to %v", got)
	}
	if len(page.Layers[0].Items) != 0 {
		t.Fatal("moving the ruler drew on the page")
	}
	// Turn by the knob to about 31°: it clicks to 30°.
	knob := c.inst.toPage().Transform(Ruler.knob())
	arm := knob.Sub(c.inst.at)
	a := 31 * math.Pi / 180
	to := c.inst.at.Add(f32.Pt(float32(math.Cos(a))*hypot(arm), float32(math.Sin(a))*hypot(arm)))
	stroke(c, page, frame, pointer.Mouse, knob, knob.Add(to.Sub(knob).Mul(0.5)), to)
	if deg := float64(c.inst.angle) * 180 / math.Pi; math.Abs(deg-30) > 0.01 {
		t.Fatalf("turned to %.2f°, want it to click to 30°", deg)
	}
	at := c.inst.at
	stroke(c, page, frame, pointer.Touch, at, at.Add(f32.Pt(-30, 0)), at.Add(f32.Pt(-60, 0)))
	if c.inst.at.X > at.X-50 {
		t.Fatalf("a finger didn't move the ruler: %v → %v", at, c.inst.at)
	}
}

func TestShowAndPutAway(t *testing.T) {
	c, _, frame := instCanvas(t, Ruler)
	c.ShowInstrument(Ruler) // the one out: put away
	if c.Instrument() != NoInstrument {
		t.Fatal("showing the ruler again should put it away")
	}
	c.ShowInstrument(Protractor)
	c.ShowInstrument(SetSquare) // another: swaps
	if c.Instrument() != SetSquare {
		t.Fatalf("out: %v", c.Instrument())
	}
	frame() // draws without trouble
	c.SetDocument(document.New())
	if c.Instrument() != NoInstrument {
		t.Fatal("the instrument stayed when another notebook opened")
	}
}

// Each set square edge is followed: the long one at 45°.
func TestSetSquareEdges(t *testing.T) {
	c, page, frame := instCanvas(t, SetSquare)
	c.SetTool(Pen)
	v := squareVerts()
	a, b := c.inst.toPage().Transform(v[1]), c.inst.toPage().Transform(v[2]) // the long side
	n := f32.Pt(b.Y-a.Y, a.X-b.X).Mul(1 / hypot(b.Sub(a)))                   // pointing out
	var pts []f32.Point
	for i := 2; i <= 8; i++ {
		p := a.Add(b.Sub(a).Mul(float32(i) / 10)).Add(n.Mul(float32(3 + i%2*2)))
		pts = append(pts, p)
	}
	stroke(c, page, frame, pointer.Mouse, pts...)
	s := lastStroke(page)
	first, last := s.Points[0], s.Points[len(s.Points)-1]
	if deg := math.Abs(float64(angleOf(last.Sub(first))) * 180 / math.Pi); math.Abs(deg-135) > 0.5 && math.Abs(deg-45) > 0.5 {
		t.Fatalf("along the long side the line is at %.1f°, want 45°", deg)
	}
}
