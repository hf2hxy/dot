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
	"dot/internal/settings"
)

// morphApp runs frames in the app's order (clicks, then the page and its
// bar), with real pointer events, 20 ms apart.
func morphApp(t *testing.T) (*App, func(evs ...pointer.Event), func() time.Time) {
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
	frame()
	return a, frame, func() time.Time { return now }
}

func settle(frame func(...pointer.Event)) {
	for range 30 { // 600 ms: past any morph
		frame()
	}
}

// Writing on the page melts the bar into the orb; tapping the orb opens
// it again; while closed, the hidden tools can't be clicked by mistake.
func TestMorphWhileWriting(t *testing.T) {
	a, frame, now := morphApp(t)
	open := a.lastDock
	if a.morph.closed || open.Dx() < 300 {
		t.Fatalf("the bar should start open (%v)", open)
	}
	a.cv.SetTool(canvas.Pen)
	p := f32.Pt(700, 500)
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p})
	frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p.Add(f32.Pt(40, 10))})
	if !a.morph.closed {
		t.Fatal("writing didn't send the bar away")
	}
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p.Add(f32.Pt(40, 10))})
	settle(frame)
	if k, _ := a.morph.progress(now()); k != 0 {
		t.Fatalf("after writing the bar is %.2f open", k)
	}
	orb := a.lastDock
	if orb.Dx() != orb.Dy() || orb.Dx() > 60 {
		t.Fatalf("closed, the bar is %v: not a circle", orb)
	}
	// Where the highlighter was, open: closed, a click there does nothing.
	hl := image.Pt(open.Min.X+4+2*(26+2)+14, open.Min.Y+16)
	click := func(q image.Point) {
		pos := f32.Pt(float32(q.X), float32(q.Y))
		frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos})
		frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos})
	}
	if !hl.In(orb) {
		click(hl)
		if a.cv.Tool != canvas.Pen {
			t.Fatalf("a hidden tool was picked: %v", a.cv.Tool)
		}
	}
	a.morph.closed, a.morph.at = true, now().Add(-time.Second) // (the click may have counted as writing)
	click(orb.Min.Add(orb.Max).Div(2))
	settle(frame)
	if a.morph.closed || a.lastDock.Dx() < 300 {
		t.Fatalf("tapping the orb didn't open the bar (%v)", a.lastDock)
	}
}

// While its panels are open the bar stays, even mid-stroke; with reduce
// motion it switches at once.
func TestMorphStaysAndSwitches(t *testing.T) {
	a, frame, now := morphApp(t)
	a.instBar.open = true
	a.cv.SetTool(canvas.Pen)
	p := f32.Pt(700, 600)
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p})
	frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p.Add(f32.Pt(30, 0))})
	if a.morph.closed {
		t.Fatal("the bar went while its instruments row was open")
	}
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p.Add(f32.Pt(30, 0))})
	a.instBar.open = false

	defer func(v bool) { motionOff = v }(motionOff)
	motionOff = true
	a.morph.set(false, now())
	if k, raw := a.morph.progress(now()); k != 0 || raw != 1 {
		t.Fatalf("with reduce motion, closing took time: %.2f %.2f", k, raw)
	}
	a.morph.set(true, now())
	if k, _ := a.morph.progress(now()); k != 1 {
		t.Fatalf("with reduce motion, opening took time: %.2f", k)
	}
}

// The liquid bar is the default; with Liquid tool bar off in Settings,
// the normal bar stays put while you write, at its original size.
func TestNormalToolbar(t *testing.T) {
	if settings.Default().PlainToolbar {
		t.Fatal("the liquid tool bar should be the default")
	}
	a, frame, _ := morphApp(t)
	liquid := a.lastDock
	a.cfg.PlainToolbar, plainDock = true, true
	defer func() { plainDock = false }()
	settle(frame)
	normal := a.lastDock
	if normal.Dx() <= liquid.Dx() || normal.Dy() <= liquid.Dy() {
		t.Fatalf("the normal bar (%v) should be the original, bigger one (liquid %v)", normal, liquid)
	}
	a.cv.SetTool(canvas.Pen)
	p := f32.Pt(700, 600)
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p})
	frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p.Add(f32.Pt(30, 0))})
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p.Add(f32.Pt(30, 0))})
	settle(frame)
	if a.morph.closed || a.lastDock != normal {
		t.Fatalf("the normal bar moved while writing: %v → %v", normal, a.lastDock)
	}
	// The choice is saved with the other settings.
	if s := a.collectSettings(); !s.PlainToolbar {
		t.Fatal("the normal tool bar isn't saved in the settings")
	}
}

// The zoom buttons, bottom right, hide until the pointer comes near, as
// the other corners' do (and stay with Keep buttons in view).
func TestZoomCornerHides(t *testing.T) {
	a, _ := graphApp()
	shown := func(pointer image.Point, at time.Time) bool {
		a.pointerAt, a.tourUI.zoom = pointer, image.Rectangle{}
		var ops op.Ops
		g := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: at,
			Constraints: layout.Exact(image.Pt(1400, 900))}
		a.canvasArea(g)
		return !a.tourUI.zoom.Empty()
	}
	now := time.Now()
	if shown(image.Pt(700, 400), now) {
		t.Fatal("the zoom buttons show with the pointer in the middle of the page")
	}
	if !shown(image.Pt(1350, 870), now.Add(time.Second)) {
		t.Fatal("the zoom buttons don't come with the pointer")
	}
	if shown(image.Pt(700, 400), now.Add(3*time.Second)) {
		t.Fatal("the zoom buttons stay after the pointer has gone")
	}
	a.cfg.KeepButtons = true
	if !shown(image.Pt(700, 400), now.Add(4*time.Second)) {
		t.Fatal("Keep buttons in view should keep the zoom buttons")
	}
}
