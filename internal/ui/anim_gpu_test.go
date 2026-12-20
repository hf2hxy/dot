package ui

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	inp "dot/internal/input"
	"dot/internal/settings"
)

// Every animation, drawn on the GPU frame by frame, as the window does
// (two frames' ops in turn, the theme cross-fade on top). Opening a
// notebook once crashed the renderer here: an opaque cover over a layer.
func TestAnimationsDrawOnTheGPU(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DOT_SERVER_URL", "http://127.0.0.1:9")
	defer applyTheme(false, nil)
	cfg := settings.Default()
	cfg.TourDone, cfg.HomeTourDone, cfg.AccountIntroDone, cfg.SearchIntroDone, cfg.NoTrashAsk = true, true, true, true, false
	settings.Save(cfg)
	th := material.NewTheme()
	th.Shaper = canvas.Shaper()
	a := newApp(new(app.Window), th, nil, inp.NewProvider(), Options{})
	a.cfg = cfg
	a.w, a.isPane, a.home = nil, true, true
	dir := t.TempDir()
	a.cfg.SaveDir = dir
	for i, name := range []string{"Physics", "Groceries", "Trip plan", "Ideas"} {
		a.setDocument(colourDoc(i+2), "")
		a.saveNow(filepath.Join(dir, name+".dott"))
	}
	a.scanNotes()
	win, err := headless.NewWindow(1100, 700)
	if err != nil {
		t.Skip(err)
	}
	defer win.Release()
	var r input.Router
	var frames frameFX
	size := image.Pt(1100, 700)
	now := time.Now()
	frame := func(evs ...pointer.Event) {
		for _, e := range evs {
			r.Queue(e)
		}
		if a.promote != nil { // the left side closed: the right one has the window
			a, a.promote = a.promote, nil
		}
		now = now.Add(16 * time.Millisecond)
		ops := frames.next()
		a.drainResults()
		gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now, Constraints: layout.Exact(size), Source: r.Source()}
		m := op.Record(gtx.Ops)
		a.layoutWindow(gtx)
		call := m.Stop()
		call.Add(gtx.Ops)
		frames.finish(gtx, call)
		r.Frame(gtx.Ops)
		if err := win.Frame(gtx.Ops); err != nil {
			t.Fatal(err)
		}
	}
	run := func(n int) {
		for range n {
			frame()
			time.Sleep(2 * time.Millisecond)
		}
	}
	click := func(c interface{ Hovered() bool }) {
		for y := 0; y < size.Y; y += 16 {
			for x := 0; x < size.X; x += 16 {
				p := f32.Pt(float32(x), float32(y))
				frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
				if c.Hovered() {
					frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p})
					frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
					return
				}
			}
		}
		t.Fatal("couldn't find it to click")
	}
	run(40)
	h := &a.homeUI
	click(&h.notes[0].click) // open a notebook
	run(40)
	if a.home {
		t.Fatal("didn't open")
	}
	// In the notebook: a stroke, undo, a page, focus, panels, dialogs.
	p := a.doc.Pages[0]
	s := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 3, Points: []f32.Point{{X: 100, Y: 200}, {X: 300, Y: 220}, {X: 400, Y: 260}}}
	a.hist.Do(a.doc, &document.AddItem{Page: p, Layer: p.TopLayer(), Item: s})
	run(3)
	a.undo()
	run(10)
	a.addPageAtEnd()
	run(25)
	a.focus = true
	run(20)
	a.focus = false
	run(20)
	for _, open := range []*bool{&a.showPages, &a.showSetup, &a.showMenu, &a.showHelp, &a.findUI.on} {
		*open = true
		run(15)
		*open = false
		run(15)
	}
	a.exportPDF()
	run(15)
	a.cancelExport()
	run(15)
	a.toggleTheme() // cross-fade
	run(25)
	a.toggleTheme()
	run(25)
	// Plan 58: with the ☰ menu open (its pop transition is still running),
	// switching the theme must draw cleanly too — the menu overlay's fading
	// layers and the cross-fade used to hand the GPU a layer with an
	// out-of-range op span (panic [N:0], then "active render pass").
	a.showMenu = true
	run(3) // mid pop-in
	a.toggleTheme()
	run(25)
	a.showMenu = false
	run(25)
	a.showMenu = true
	run(10)
	a.toggleTheme()
	a.showMenu = false
	run(25)
	a.goHome() // the notebook shrinks back into Home
	run(30)
	a.setDocument(newFromDefaults(a.cfg), "") // a new one springs in
	a.home = false
	run(30)
	a.goHome()
	run(30)
	n := h.notes[len(h.notes)-1] // breaks apart
	n.dying = now
	h.fading = append(h.fading, n)
	run(70)
	h.confirmDelete = h.notes[0] // a dialog in and out
	run(15)
	h.confirmDelete = nil
	run(15)
	// Split view: a side slides in; closing either breaks it apart.
	a.setDocument(newFromDefaults(a.cfg), "")
	a.home = false
	run(20)
	a.toggleSplit()
	run(30)
	a.pane.wantClose = true // the right side
	run(3)
	if a.pane != nil || a.gone == nil {
		t.Fatal("the right side didn't close, or didn't break apart")
	}
	run(50)
	a.toggleSplit()
	run(30)
	a.wantClose = true // the left side
	run(50)
	if a.pane != nil || a.isPane {
		t.Fatal("the left side didn't close")
	}
}
