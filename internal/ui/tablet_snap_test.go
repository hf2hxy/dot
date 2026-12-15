//go:build tabletpreview

package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	inp "dot/internal/input"
	"dot/internal/settings"
)

// Pictures of the tablet's interface, landscape and portrait:
//
//	UI_SNAP=/dir go test -tags tabletpreview ./internal/ui -run TabletSnapshot
func TestTabletSnapshot(t *testing.T) {
	snap := os.Getenv("UI_SNAP")
	if snap == "" {
		t.Skip("UI_SNAP not set")
	}
	defer applyTheme(false, nil)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DOT_SERVER_URL", "http://127.0.0.1:9")
	cfg := settings.Default()
	cfg.TourDone, cfg.HomeTourDone, cfg.AccountIntroDone, cfg.SearchIntroDone = true, true, true, true
	settings.Save(cfg)
	setUIScale(0) // the tablet's own size
	th := material.NewTheme()
	th.Shaper = canvas.Shaper()
	a := newApp(new(app.Window), th, nil, inp.NewProvider(), Options{})
	a.cfg = cfg
	a.w, a.isPane, a.home = nil, true, true // no real window: its title is left alone
	dir := t.TempDir()
	a.cfg.SaveDir = dir
	for i, name := range []string{"Physics lecture 4", "Groceries", "Trip plan", "Maths homework", "Ideas", "Reading list"} {
		a.setDocument(newPresets()[i*2].build(), "")
		a.saveNow(filepath.Join(dir, name+".dott"))
	}
	os.MkdirAll(filepath.Join(dir, "University"), 0o755)
	a.scanNotes()
	menu := newMenuWindow(func() {})

	for _, sz := range []struct {
		name string
		w, h int // dp
	}{{"landscape", 1280, 800}, {"portrait", 800, 1280}} {
		const dp = 2
		size := image.Pt(sz.w*dp, sz.h*dp)
		win, err := headless.NewWindow(size.X, size.Y)
		if err != nil {
			t.Skip(err)
		}
		var r input.Router
		var ops op.Ops
		now := time.Now()
		frame := func() {
			ops.Reset()
			now = now.Add(30 * time.Millisecond)
			a.drainResults()
			gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: dp, PxPerSp: dp}, Now: now, Constraints: layout.Exact(size), Source: r.Source()}
			menu.layout(scaled(gtx, float32(uiScale)/100), a, menuBarShown(a))
			r.Frame(&ops)
		}
		shot := func(name string) {
			for range 40 {
				frame()
				time.Sleep(5 * time.Millisecond)
			}
			win.Frame(&ops)
			img := image.NewRGBA(image.Rectangle{Max: size})
			win.Screenshot(img)
			f, _ := os.Create(filepath.Join(snap, "tablet-"+sz.name+"-"+name+".png"))
			png.Encode(f, img)
			f.Close()
		}
		a.home = true
		a.leavePages()
		shot("home")
		a.openSettings()
		shot("settings")
		a.leavePages()
		a.openAsync(filepath.Join(dir, "Physics lecture 4.dott"), nil)
		for i := 0; i < 100 && a.home; i++ {
			frame()
			time.Sleep(10 * time.Millisecond)
		}
		a.cfg.KeepButtons = false
		shot("notebook")
		a.cfg.KeepButtons = true // the eye button tapped
		shot("notebook-buttons")
		// Home, beside undo and redo, goes home.
		if a.home {
			t.Fatal("not in a notebook")
		}
		a.goHomeBtn.Click()
		frame()
		frame()
		if !a.home {
			t.Error("the Home button beside undo didn't go home")
		}
		a.openAsync(filepath.Join(dir, "Physics lecture 4.dott"), nil)
		for i := 0; i < 100 && a.home; i++ {
			frame()
			time.Sleep(10 * time.Millisecond)
		}
		a.cfg.KeepButtons = false
		// The quick bars: the pen's, the shapes', then More's full panel.
		a.cv.Tool, a.showStyle = canvas.Pen, true
		shot("pen-bar")
		a.cv.Tool = canvas.Shape
		shot("shape-bar")
		a.styleFull = true
		shot("shape-more")
		a.showStyle, a.styleFull, a.cv.Tool = false, false, canvas.Pen
		a.showMenu = true
		shot("menu")
		a.showMenu = false
		win.Release()
	}
}
