package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/input"
	"dot/internal/settings"
	"dot/internal/stats"
)

// UI_SNAP=/out go test ./internal/ui -run AnalyticsSnapshot
func TestAnalyticsSnapshot(t *testing.T) {
	dir := os.Getenv("UI_SNAP")
	if dir == "" {
		t.Skip("UI_SNAP not set")
	}
	home := t.TempDir() // a year of made-up use, kept away from the real stats
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	stats.Open(filepath.Join(home, "Documents", "dot"))
	rng := rand.New(rand.NewSource(7))
	now := time.Now()
	for d := 300; d >= 0; d-- {
		if rng.Intn(10) < 3 && d > 6 {
			continue // days off
		}
		day := time.Date(now.Year(), now.Month(), now.Day(), 9+rng.Intn(14), 0, 0, 0, time.Local).AddDate(0, 0, -d)
		for m := range rng.Intn(150) + 5 {
			stats.Active(day.Add(time.Duration(m) * time.Minute))
		}
	}
	for k, n := range map[string]int64{"pen.Fountain": 4200, "pen.Fineliner": 2600, "highlight": 950, "pen.Rainbow": 610,
		"shape": 120, "text": 64, "erase": 300, "lasso": 41, "pen.Calligraphy": 180, "stroke": 8700, "pdf.open": 6, "page.add": 140} {
		stats.Add(k, n)
	}
	th := material.NewTheme()
	th.Shaper = canvas.Shaper()
	doc := document.New()
	a := &App{th: th, doc: doc, cv: canvas.New(doc, &document.History{}, input.NewProvider(), th),
		cfg: settings.Settings{SaveDir: filepath.Join(home, "Documents", "dot")}, home: true}
	stats.RecapMade(time.Now().AddDate(0, -1, 0).Format("2006-01")) // two recaps made: the header shows them
	stats.RecapMade(fmt.Sprint(time.Now().Year() - 1))
	a.openStats()
	w, h := 2600, 3000
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skip(err)
	}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(w, h))}
	a.statsView(gtx)
	win.Frame(&ops)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	win.Screenshot(img)
	f, _ := os.Create(filepath.Join(dir, "analytics.png"))
	png.Encode(f, img)
	f.Close()

	shot := func(name string, draw func()) {
		ops.Reset()
		draw()
		win.Frame(&ops)
		win.Screenshot(img)
		f, _ := os.Create(filepath.Join(dir, name))
		png.Encode(f, img)
		f.Close()
	}
	// A badge opened large over the blurred page: one earned, one not.
	for name, id := range map[string]string{"analytics-badge.png": "rainbow", "analytics-badge-locked.png": "calligrapher"} {
		for i, b := range stats.Badges {
			if b.ID == id {
				a.statsUI.open, a.statsUI.openAt = i, gtx.Now.Add(-time.Second)
			}
		}
		shot(name, func() { a.statsView(gtx) })
	}
	a.statsUI.open = -1
	// A badge sliding in over the page, fully in.
	a.pops, a.popAt = []stats.Badge{stats.Badges[12]}, gtx.Now.Add(-time.Second)
	shot("analytics-popup.png", func() {
		paint.Fill(gtx.Ops, color.NRGBA{0x2a, 0x2b, 0x31, 0xff})
		a.notices(gtx)
	})
	a.pops = nil

	// Recaps: this month opened large, and the pictures themselves.
	a.statsUI.recapOpen, a.statsUI.openAt = time.Now().Format("2006-01"), gtx.Now.Add(-time.Second)
	shot("analytics-recap.png", func() { a.statsView(gtx) })
	a.statsUI.recapOpen = ""
	d := stats.Snapshot()
	for _, r := range []stats.Recap{stats.MonthRecap(d, time.Now().Year(), time.Now().Month(), time.Local), stats.YearRecap(d, time.Now().Year(), time.Local)} {
		data, err := a.recapPNG(r)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, recapFile(r)), data, 0o644)
	}

	// The year list open, then one year picked.
	a.statsUI.yearOpen = true
	shot("analytics-years.png", func() { a.statsView(gtx) })
	a.statsUI.yearOpen, a.statsUI.year = false, time.Now().Year()
	shot("analytics-year.png", func() { a.statsView(gtx) })
	a.statsUI.year = 0

	// Light theme: Analytics, a badge opened, and Home.
	applyTheme(true, th)
	shot("analytics-light.png", func() { a.statsView(gtx) })
	a.statsUI.open, a.statsUI.openAt = 12, gtx.Now.Add(-time.Second)
	shot("analytics-badge-light.png", func() { a.statsView(gtx) })
	a.statsUI.open = -1
	shot("home-light.png", func() { a.homeView(gtx) })
	applyTheme(false, th)
	shot("home-dark.png", func() { a.homeView(gtx) })

	// The reset question.
	a.statsUI.confirm = true
	ops.Reset()
	a.statsView(gtx)
	win.Frame(&ops)
	win.Screenshot(img)
	f, _ = os.Create(filepath.Join(dir, "analytics-reset.png"))
	png.Encode(f, img)
	f.Close()
}
