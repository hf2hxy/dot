package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/input"
	"dot/internal/settings"
	"dot/internal/stats"
)

// UI_SNAP=/out HOME_LIB=/dir go test ./internal/ui -run HomeFoldersSnapshot
func TestHomeFoldersSnapshot(t *testing.T) {
	dir, lib := os.Getenv("UI_SNAP"), os.Getenv("HOME_LIB")
	if dir == "" || lib == "" {
		t.Skip("UI_SNAP / HOME_LIB not set")
	}
	home := t.TempDir() // sample stats, away from the real ones
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	stats.Open(filepath.Join(home, "notes"))
	stats.Add("pen.Rainbow", 500) // a new badge…
	stats.RecapMade("2026-11")    // …and a new recap, not yet seen
	th := material.NewTheme()
	th.Shaper = canvas.Shaper()
	doc := document.New()
	a := &App{th: th, doc: doc, cv: canvas.New(doc, &document.History{}, input.NewProvider(), th),
		cfg: settings.Settings{SaveDir: lib}, home: true, results: make(chan func(), 64)}
	w, h := 2600, 2000
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skip(err)
	}
	shot := func(name string) {
		// Scan (in the background), then wait for the previews.
		a.scanNotes()
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case f := <-a.results:
				if f != nil {
					f()
				}
				continue
			case <-time.After(300 * time.Millisecond):
			}
			done := true
			for _, n := range a.homeUI.notes {
				done = done && n.loaded
			}
			if done {
				break
			}
		}
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Now(),
			Constraints: layout.Exact(image.Pt(w, h))}
		a.homeUI.list.Position = layout.Position{First: 3}
		a.homeView(gtx)
		win.Frame(&ops)
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		win.Screenshot(img)
		f, _ := os.Create(filepath.Join(dir, name))
		png.Encode(f, img)
		f.Close()
	}
	shot("home-folders.png")
	a.homeUI.dir = filepath.Join(lib, "Semester 5")
	shot("home-folders-inside.png")
}
