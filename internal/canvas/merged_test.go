package canvas

import (
	"image"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/document"
	inp "dot/internal/input"
)

// bundlingPen is a stylus hook like Windows': each pointer event carries
// the samples bundled into it since the previous one.
type bundlingPen map[time.Duration][]inp.Sample

func (bundlingPen) Attach(app.ViewEvent) {}
func (bundlingPen) Name() string         { return "test pen" }
func (b bundlingPen) At(t time.Duration) (inp.Reading, bool) {
	m, ok := b[t]
	return inp.Reading{Pressure: 0.5, T: t, Merged: m}, ok
}

// A fast curve delivered as one event per frame, with the pen samples in
// between bundled into each event, must be drawn through those samples.
func TestBundledPenSamplesShapeTheStroke(t *testing.T) {
	pen := bundlingPen{}
	doc := document.New()
	c := New(doc, &document.History{}, inp.NewProviderFor(pen), material.NewTheme())
	c.Ink.Smoothing = 0
	var r input.Router
	now := time.Now()
	frame := func(evs ...pointer.Event) {
		for _, e := range evs {
			r.Queue(e)
		}
		now = now.Add(16 * time.Millisecond)
		var ops op.Ops
		c.Layout(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
			Constraints: layout.Exact(image.Pt(800, 1000)), Source: r.Source()})
		r.Frame(&ops)
	}
	frame()
	// A zigzag: the events alone are a straight line along y = 300;
	// the bundled samples between them swing 40 px up and down.
	ev := func(k pointer.Kind, x float32, ms int) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary,
			Position: f32.Pt(x, 300), Time: time.Duration(ms) * time.Millisecond}
	}
	frame(ev(pointer.Press, 200, 1000))
	for i := 1; i <= 5; i++ {
		ms := 1000 + i*16
		pen[time.Duration(ms)*time.Millisecond] = []inp.Sample{
			{Off: f32.Pt(-30, -40), Pressure: 0.5, T: time.Duration(ms-12) * time.Millisecond},
			{Off: f32.Pt(-15, 40), Pressure: 0.5, T: time.Duration(ms-6) * time.Millisecond},
		}
		frame(ev(pointer.Move, float32(200+i*40), ms))
	}
	frame(ev(pointer.Release, 400, 1080))
	items := doc.Pages[0].Layers[0].Items
	s, ok := items[len(items)-1].(*document.Stroke)
	if !ok {
		t.Fatal("no stroke written")
	}
	lo, hi := float32(1e9), float32(-1e9)
	for _, p := range s.Points {
		lo, hi = min(lo, p.Y), max(hi, p.Y)
	}
	if hi-lo < 30*c.Zoom { // the swings are 80 px; a straight line has none
		t.Fatalf("stroke spans %.1f pt vertically: the bundled samples were dropped", hi-lo)
	}
}
