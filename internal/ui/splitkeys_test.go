package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	inp "dot/internal/input"
	"dot/internal/settings"
)

// Option/Alt-W closes the side of a split view that has the keyboard: the
// new right one (on Home, as it opens) or the left one, never the other.
func TestCloseSideClosesTheChosenOne(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DOT_SERVER_URL", "http://127.0.0.1:9")
	cfg := settings.Default()
	cfg.TourDone, cfg.HomeTourDone, cfg.AccountIntroDone, cfg.SearchIntroDone = true, true, true, true
	settings.Save(cfg)
	for _, rightHasKeys := range []bool{true, false} {
		th := material.NewTheme()
		th.Shaper = canvas.Shaper()
		a := newApp(new(app.Window), th, nil, inp.NewProvider(), Options{})
		a.cfg = cfg
		a.w, a.isPane, a.home = nil, true, false
		a.isPane = false
		a.setDocument(newFromDefaults(a.cfg), "")
		var r input.Router
		now := time.Now()
		frame := func(evs ...key.Event) {
			for _, e := range evs {
				r.Queue(e)
			}
			if a.promote != nil {
				a, a.promote = a.promote, nil
			}
			now = now.Add(16 * time.Millisecond)
			var ops op.Ops
			gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now, Constraints: layout.Exact(image.Pt(1200, 800)), Source: r.Source()}
			a.layoutWindow(gtx)
			r.Frame(&ops)
		}
		for range 5 {
			frame()
		}
		left := a
		a.toggleSplit()
		right := a.pane
		for range 25 {
			frame()
		}
		if !right.home {
			t.Fatal("the new side should start on Home")
		}
		left.paneActive = rightHasKeys
		for range 3 {
			frame()
		}
		frame(key.Event{Name: "W", Modifiers: key.ModAlt, State: key.Press})
		for range 3 {
			frame()
		}
		switch {
		case rightHasKeys && (a != left || left.pane != nil):
			t.Fatalf("right had the keyboard: the right side should have closed (left kept=%v, split=%v)", a == left, left.pane != nil)
		case !rightHasKeys && (a != right || right.pane != nil || right.isPane):
			t.Fatalf("left had the keyboard: the left side should have closed (window now right=%v)", a == right)
		}
	}
}

// Search finds the window shortcuts on Home and in a notebook (a tablet,
// with one window, only closing a side of a split).
func TestSearchFindsWindowShortcuts(t *testing.T) {
	for _, home := range []bool{true, false} {
		a := &App{home: home}
		var labels []string
		for _, it := range a.paletteAll() {
			labels = append(labels, it.label)
		}
		all := strings.Join(labels, "|")
		for _, want := range []string{"Close this window", "Switch to the next window", "Close the chosen side of a split view"} {
			tablet := touchUI && want != "Close the chosen side of a split view" // one window: nothing to switch or close
			if strings.Contains(all, want) == tablet {
				t.Errorf("home=%v tablet=%v: search lists %q: %v", home, touchUI, want, !tablet)
			}
		}
	}
}
