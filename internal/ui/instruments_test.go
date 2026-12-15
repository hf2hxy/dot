package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/i18n"
)

// ⇧R, ⇧T and ⇧A bring out the ruler, set square and protractor (and put
// them away); the Tools menu ticks the one that's out.
func TestInstrumentActions(t *testing.T) {
	a, gtx := graphApp()
	for _, c := range []struct {
		act  action
		key  binding
		kind canvas.InstrumentKind
		menu string
	}{
		{actRuler, kb(kShift, "R"), canvas.Ruler, "Ruler"},
		{actSetSquare, kb(kShift, "T"), canvas.SetSquare, "Set Square"},
		{actProtractor, kb(kShift, "A"), canvas.Protractor, "Protractor"},
	} {
		if keyOf(c.act) != c.key {
			t.Errorf("%s's key is %s", c.act, keyOf(c.act).label())
		}
		a.runAction(gtx, c.act)
		if a.cv.Instrument() != c.kind {
			t.Fatalf("%s brought out %v", c.act, a.cv.Instrument())
		}
		ticked := false
		for _, m := range menus(a.menuState(gtx), false) {
			for _, it := range m.Items {
				if it.Label == i18n.T(c.menu) && it.On {
					ticked = true
				}
			}
		}
		if !ticked {
			t.Errorf("%s isn't ticked in the menu while it's out", c.menu)
		}
		a.runAction(gtx, c.act)
		if a.cv.Instrument() != canvas.NoInstrument {
			t.Fatalf("%s again should put it away", c.act)
		}
	}
}

// The tool bar's instruments button opens its row; tapping an instrument
// there brings it out and closes the row; tapping it again puts it away.
// Clicked for real, in the app's frame order.
func TestInstrumentsButton(t *testing.T) {
	a, _ := graphApp()
	var r gioinput.Router
	now := time.Now()
	frame := func(evs ...pointer.Event) {
		for _, e := range evs {
			r.Queue(e)
		}
		var ops op.Ops
		now = now.Add(20 * time.Millisecond)
		g := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
			Constraints: layout.Exact(image.Pt(1400, 900)), Source: r.Source()}
		a.handleClicks(g)
		a.canvasArea(g)
		r.Frame(&ops)
	}
	click := func(p image.Point) {
		at := f32.Pt(float32(p.X), float32(p.Y))
		frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at})
		frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at})
		frame()
	}
	frame()
	btn := a.instBar.at
	if btn.Empty() {
		t.Fatal("no instruments button on the tool bar")
	}
	mid := func(r image.Rectangle) image.Point { return r.Min.Add(r.Max).Div(2) }
	click(mid(btn))
	if !a.instBar.open {
		t.Fatal("the button didn't open the row")
	}
	// The row is three 36 dp buttons (each with 2 dp either side) in a
	// pill, centred under the button.
	rowY := btn.Max.Y + 8 + 4 + 18
	for i, want := range instKinds {
		x := mid(btn).X + (i-1)*40
		click(image.Pt(x, rowY))
		if a.cv.Instrument() != want || a.instBar.open {
			t.Fatalf("tapping instrument %d: out %v, row open %v", i, a.cv.Instrument(), a.instBar.open)
		}
		click(mid(btn))
		click(image.Pt(x, rowY)) // the one that's out: put away
		if a.cv.Instrument() != canvas.NoInstrument {
			t.Fatalf("tapping %v again didn't put it away", want)
		}
		click(mid(btn))
	}
}
