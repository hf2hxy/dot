package ui

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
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
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	inp "dot/internal/input"
	"dot/internal/settings"
	"dot/internal/stats"
)

// Every control on Home answers a click, at any window size.
// UI_SNAP=/dir also writes pictures of each size, in both themes.
func TestHomeLayout(t *testing.T) {
	defer applyTheme(false, nil)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DOT_SERVER_URL", "http://127.0.0.1:9")
	cfg := settings.Default()
	cfg.TourDone, cfg.HomeTourDone, cfg.AccountIntroDone = true, true, true
	cfg.SearchIntroDone = true
	settings.Save(cfg)
	th := material.NewTheme()
	th.Shaper = canvas.Shaper()
	a := newApp(new(app.Window), th, nil, inp.NewProvider(), Options{})
	a.cfg = cfg
	a.w, a.isPane, a.home = nil, true, true
	dir := t.TempDir()
	a.cfg.SaveDir = dir
	for i, name := range []string{"Physics lecture 4", "Groceries", "Trip plan", "Maths homework", "Ideas", "Reading list", "Meeting 3 Dec"} {
		a.setDocument(newPresets()[i*2].build(), "")
		a.saveNow(filepath.Join(dir, name+".dott"))
	}
	for _, f := range []string{"University", "Work", "Personal"} {
		os.MkdirAll(filepath.Join(dir, f), 0o755)
		a.saveNow(filepath.Join(dir, f, "Notes.dott"))
	}
	for i, name := range []string{"Groceries", "Trip plan", "Reading list"} { // of other days
		old := time.Now().AddDate(0, 0, -3-i*20)
		os.Chtimes(filepath.Join(dir, name+".dott"), old, old)
	}
	a.path = filepath.Join(dir, "Ideas.dott")
	a.scanNotes()
	snap := os.Getenv("UI_SNAP")

	for _, sz := range []struct {
		w, h int
		dp   float32
	}{{1280, 860, 1}, {1440, 900, 1.25}, {1920, 1080, 1}, {900, 620, 1}, {620, 800, 1}, {1000, 420, 1}} {
		for _, light := range []bool{false, true} {
			applyTheme(light, th)
			var r input.Router
			size := image.Pt(sz.w, sz.h)
			now := time.Now()
			var last op.Ops
			frame := func(read bool) {
				last.Reset()
				now = now.Add(30 * time.Millisecond)
				a.drainResults()
				gtx := layout.Context{Ops: &last, Metric: unit.Metric{PxPerDp: sz.dp, PxPerSp: sz.dp}, Now: now, Constraints: layout.Exact(size), Source: r.Source()}
				if read {
					a.homeClicks(gtx)
				}
				a.settingsClicks(gtx)
				a.handleClicks(gtx)
				a.homeView(gtx)
				a.notices(gtx)
				r.Frame(&last)
			}
			for i := 0; i < 100 && (i < 4 || len(a.homeUI.notes) < 7 || !a.homeUI.notes[6].loaded); i++ {
				frame(true)
				time.Sleep(20 * time.Millisecond)
			}
			h := &a.homeUI
			if snap != "" {
				for _, page := range []string{"home", "templates", "analytics", "leaderboard", "settings"} {
					a.leavePages()
					a.toastUntil = time.Time{}
					switch page {
					case "templates":
						h.gallery = true
					case "analytics":
						a.openStats()
						a.pops, a.popAt = []stats.Badge{stats.Badges[12]}, now.Add(-time.Second)
						a.toast, a.toastUntil = "Saved Physics lecture 4", now.Add(1500*time.Millisecond)
					case "leaderboard":
						a.openBoard()
					case "settings":
						a.openSettings()
					}
					for range 12 {
						frame(true)
					}
					time.Sleep(500 * time.Millisecond)
					a.home = true
					frame(true)
					win, err := headless.NewWindow(sz.w, sz.h)
					if err != nil {
						t.Skip(err)
					}
					win.Frame(&last)
					img := image.NewRGBA(image.Rectangle{Max: size})
					win.Screenshot(img)
					win.Release()
					f, _ := os.Create(filepath.Join(snap, fmt.Sprintf("%s-%dx%d-%v.png", page, sz.w, sz.h, map[bool]string{true: "light", false: "dark"}[light])))
					png.Encode(f, img)
					f.Close()
				}
				a.leavePages()
				a.pops = nil
				frame(true)
			}

			// Sweep the window with the pointer: each control is hovered at
			// some point (after scrolling a short sidebar to its end too).
			want := map[string]*widget.Clickable{
				"new": &h.newBtn, "pdf": &h.pdfBtn, "open": &h.openBtn, "folder": &h.folderBtn, "back": &h.backBtn,
				"analytics": &h.statsBtn, "leaderboard": &h.boardBtn, "keys": &h.keysBtn, "theme": &h.themeBtn, "github": &h.githubBtn,
				"sign in": &h.avSignIn, "picture": &h.avatarBtn, "today": &h.chipToday, "streak": &h.chipStreak, "badges": &h.chipBadges,
				"file type": &h.fmtXopp, "notebooks": &h.navNotes, "templates": &h.navTemplates, "settings": &h.navSettings, "recent": &h.sortRecent, "a-z": &h.sortName,
				"a notebook": &h.notes[0].click, "a subfolder": &h.folders[0].click,
			}
			sweep := func() {
				for y := 4; y < sz.h && len(want) > 0; y += 9 {
					for x := 6; x < sz.w; x += 14 {
						r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(x), float32(y))})
						r.Source()
						gtx := layout.Context{Source: r.Source()}
						a.noteMenuClicks(gtx) // reads the moves, as each frame does
						for k, c := range want {
							c.Update(gtx)
							if c.Hovered() {
								delete(want, k)
							}
						}
					}
				}
			}
			frame(true)
			sweep()
			for _, at := range []f32.Point{{X: 20, Y: 200}, {X: float32(sz.w) - 60, Y: float32(sz.h) - 60}} {
				if len(want) == 0 {
					break
				}
				for range 40 { // what's further down
					r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, 60)})
					frame(false)
				}
				sweep()
			}
			h.list.Position, h.sideList.Position = layout.Position{}, layout.Position{}
			var missing []string
			for k := range want {
				missing = append(missing, k)
			}
			if len(missing) > 0 {
				t.Errorf("%dx%d: can't reach %s", sz.w, sz.h, strings.Join(missing, ", "))
			}
		}
	}

	// The Templates page has every template, and starts a notebook.
	var r input.Router
	frame := func() {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(), Constraints: layout.Exact(image.Pt(1280, 860)), Source: r.Source()}
		a.homeClicks(gtx)
		if a.home {
			a.homeView(gtx)
		}
		r.Frame(&ops)
	}
	frame()
	c := a.homeRect("templates")
	click := func(at f32.Point) {
		r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at})
		frame()
	}
	click(f32.Pt(float32(c.Min.X+c.Max.X)/2, float32(c.Min.Y+c.Max.Y)/2))
	if !a.homeUI.gallery {
		t.Fatal("Templates didn't open")
	}
	for _, tpl := range newTemplates() {
		found := false
		for _, k := range templateKinds {
			found = found || tpl.kind == k
		}
		if !found {
			t.Errorf("%s isn't under any heading", tpl.name)
		}
	}
	frame()
	click(f32.Pt(310, 160)) // the first one
	if a.home || a.homeUI.gallery && a.home {
		t.Error("clicking a template didn't start a notebook")
	}

	// A notebook the search finds in another folder opens.
	a.goHome()
	for i := 0; i < 100 && (i < 4 || len(a.homeUI.all) < 10); i++ {
		a.drainResults()
		time.Sleep(10 * time.Millisecond)
	}
	for _, n := range a.homeUI.all {
		if n.name == "Notes" {
			n.click.Click()
			break
		}
	}
	frame()
	if a.loading != "Notes.dott" {
		t.Error("a search result in a folder didn't open")
	}
	for i := 0; i < 100 && a.loading != ""; i++ { // let it finish before the folder goes
		a.drainResults()
		time.Sleep(10 * time.Millisecond)
	}
}

func TestNoteGroup(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 30, 0, 0, time.Local)
	for ago, want := range map[time.Duration]string{
		10 * time.Minute: "Today", time.Hour: "Previous 7 days", 3 * 24 * time.Hour: "Previous 7 days", 20 * 24 * time.Hour: "Earlier",
	} {
		if got := noteGroup(now.Add(-ago), now); got != want {
			t.Errorf("%v ago: %q, want %q", ago, got, want)
		}
	}
}

// The folder button (or any) lets go of the pointer when a dialog takes it
// or it leaves the window, and hovers again when it's back.
func TestHoverLetsGo(t *testing.T) {
	k := newKeyApp(t, document.New())
	a := k.App
	a.home = true
	var r input.Router
	frame := func() {
		var ops op.Ops
		a.homeView(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(), Constraints: layout.Exact(image.Pt(1280, 860)), Source: r.Source()})
		r.Frame(&ops)
	}
	frame()
	c := a.homeRect("folder")
	at := f32.Pt(float32(c.Min.X+c.Max.X)/2, float32(c.Min.Y+c.Max.Y)/2)
	for _, gone := range []pointer.Kind{pointer.Cancel, pointer.Leave} {
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at})
		frame()
		frame()
		if !a.homeUI.folderBtn.Hovered() {
			t.Fatal("not hovered")
		}
		r.Queue(pointer.Event{Kind: gone, Source: pointer.Mouse, Position: f32.Pt(-1, -1)})
		frame()
		frame()
		if a.homeUI.folderBtn.Hovered() {
			t.Errorf("still hovered after %v", gone)
		}
	}
}
