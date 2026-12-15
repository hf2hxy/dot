package ui

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/settings"
)

func ids(items []dockItem) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.id)
	}
	return out
}

// The tool bar follows the order and hidden tools in the settings; an
// order from another version (unknown or missing tools) still works.
func TestDockOrder(t *testing.T) {
	if got := dockOrder(settings.Settings{}); !slices.Equal(got, dockIDs) {
		t.Fatalf("the first order is %v", got)
	}
	got := dockOrder(settings.Settings{ToolbarOrder: []string{"eraser", "pen", "bogus", "pen"}})
	if got[0] != "eraser" || got[1] != "pen" || len(got) != len(dockIDs) || slices.Contains(got, "bogus") {
		t.Fatalf("a partial, odd order gave %v", got)
	}
	a, frame, _ := morphApp(t)
	full := a.lastDock.Dx()
	a.cfg.ToolbarOrder = []string{"pen", "eraser"}
	a.cfg.ToolbarHidden = []string{"laser", "fill", "pan"}
	settle(frame)
	shown := ids(a.dockShown())
	if shown[0] != "pen" || shown[1] != "eraser" || slices.Contains(shown, "laser") || len(shown) != len(dockIDs)-3 {
		t.Fatalf("shown: %v", shown)
	}
	if a.lastDock.Dx() >= full {
		t.Fatal("hiding tools didn't make the bar shorter")
	}
	// The instruments' row still hangs from its button, wherever it is.
	inst := a.instAt(gtxFor(a), a.lastDock)
	if inst.Empty() || !inst.In(a.lastDock) {
		t.Fatalf("the instruments button at %v isn't on the bar %v", inst, a.lastDock)
	}
	a.cfg.ToolbarHidden = append(a.cfg.ToolbarHidden, "instruments")
	if !a.instAt(gtxFor(a), a.lastDock).Empty() {
		t.Fatal("a hidden instruments button still has a place")
	}
}

// gtxFor is a context to run actions in, outside a frame.
func gtxFor(*App) layout.Context {
	return layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
}

// In the panel, dragging a row moves the tool; its switch hides it; the
// last tool can't be hidden; Reset puts everything back.
func TestBarPanel(t *testing.T) {
	a, _ := graphApp()
	a.openBarPanel()
	var r gioinput.Router
	now := time.Now()
	frame := func(evs ...pointer.Event) {
		for _, e := range evs {
			r.Queue(e)
		}
		var ops op.Ops
		now = now.Add(20 * time.Millisecond)
		g := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
			Constraints: layout.Exact(image.Pt(1200, 900)), Source: r.Source()}
		a.barClicks(g)
		a.barBody(g)
		r.Frame(&ops)
	}
	frame()
	// Find the list: the first row (lasso) sits under the panel's title.
	var top f32.Point
	for y := float32(0); y < 900; y += 4 {
		frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(450, y)})
		frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(450, y)})
		if a.barUI.drag == -1 && a.cfg.ToolbarOrder == nil && pressedList(a) {
			top = f32.Pt(450, y)
			break
		}
	}
	if top == (f32.Point{}) {
		t.Fatal("couldn't find the list")
	}
	// Drag the first row (lasso) down three rows.
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: top})
	for k := 1; k <= 6; k++ {
		frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: top.Add(f32.Pt(0, float32(k)*barRow/2))})
	}
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: top.Add(f32.Pt(0, 3*barRow))})
	order := dockOrder(a.cfg)
	if order[3] != "lasso" || order[0] != "objects" {
		t.Fatalf("after dragging lasso down 3 rows: %v", order)
	}
	// Switch everything off, as the switches do: the last one stays.
	refused := 0
	for _, id := range dockIDs {
		if !a.showTool(id, false) {
			refused++
		}
	}
	if len(a.dockShown()) != 1 || refused != 1 {
		t.Fatalf("%d tools left, %d refusals", len(a.dockShown()), refused)
	}
	if !a.showTool("pen", true) || !slices.Contains(ids(a.dockShown()), "pen") {
		t.Fatal("switching the pen back on didn't")
	}
	a.barUI.reset.Click()
	frame()
	if a.cfg.ToolbarOrder != nil || a.cfg.ToolbarHidden != nil {
		t.Fatal("Reset didn't put the tool bar back")
	}
	a.barUI.done.Click()
	frame()
	if a.barUI.on {
		t.Fatal("Done didn't close the panel")
	}
}

// pressedList reports whether the last press landed on the list (the
// panel picked a row up and let it go).
func pressedList(a *App) bool { return a.barUI.grabY > 0 || a.barUI.atY > 0 }
