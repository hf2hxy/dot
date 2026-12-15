package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/settings"
	"dot/internal/stats"
)

// Each control on the Settings page changes its setting, and it's kept.
func TestSettingsPage(t *testing.T) {
	defer func() { accentName = ""; setUIScale(0); applyTheme(false, nil); motionOff = false }()
	k := newKeyApp(t, document.New())
	a := k.App
	var r input.Router
	now := time.Now()
	frame := func() {
		var ops op.Ops
		now = now.Add(20 * time.Millisecond)
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now, Constraints: layout.Exact(image.Pt(1100, 4000)), Source: r.Source()}
		a.settingsClicks(gtx)
		a.handleClicks(gtx)
		a.settingsView(gtx)
		r.Frame(&ops)
	}
	a.home = true
	a.openSettings()
	frame()
	if a.homePage() != "settings" {
		t.Fatal("not on Settings")
	}
	s := &a.settingsUI
	click := func(c *widget.Clickable) { c.Click(); frame() }
	click(&s.light)
	click(&s.xopp)
	click(&s.byName)
	click(&s.saves[2])
	got := settings.Load()
	if !lightTheme || got.Theme != "light" || got.NewFormat != "xopp" || !got.SortByName || !a.homeUI.byName || got.AutosaveSecs != 60 {
		t.Fatalf("not kept: %+v", got)
	}
	if a.autosaveEvery() != time.Minute {
		t.Error("autosave", a.autosaveEvery())
	}
	a.cv.Ink.Sensitivity, a.cv.SnapShapes = 0.25, false // moved in the pen panel or here
	frame()
	if got = settings.Load(); got.Sensitivity != 0.25 || got.SnapShapes {
		t.Error("the writing settings weren't kept")
	}

	click(&s.accents[1])
	click(&s.sizes[2])
	click(&s.cards[0])
	click(&s.startLast)
	click(&s.erasePrecise)
	for _, b := range []*widget.Bool{&s.art, &s.labels, &s.askTrash, &s.keepButtons, &a.sketchB} {
		b.Value = !b.Value
	}
	a.cfg.NoPenArt, a.cfg.NoFileLabels, a.cfg.NoTrashAsk, a.cfg.KeepButtons, a.cv.Sketch = true, true, true, true, true
	frame()
	got = settings.Load()
	if got.Accent != "blue" || cAccent != accents[1].c || got.UIScale != 115 || uiScale != 115 || got.CardSize != -1 || !got.OpenLast || got.EraserMode != 1 ||
		!got.NoPenArt || !got.NoFileLabels || !got.NoTrashAsk || !got.KeepButtons || !got.Sketch {
		t.Fatalf("not kept: %+v", got)
	}
	a.cfg.Recent = []string{"/gone.dott"}
	if a.lastNotebook() != "" {
		t.Error("the last notebook is gone")
	}
	click(&s.clearRecent)
	if len(settings.Load().Recent) != 0 {
		t.Error("the recent list wasn't cleared")
	}

	// Reset asks twice, and leaves what isn't a preference.
	a.cfg.SaveDir = t.TempDir()
	dir := a.cfg.SaveDir
	click(&s.reset)
	if a.cfg.NewFormat != "xopp" {
		t.Fatal("reset without asking")
	}
	click(&s.reset)
	got = settings.Load()
	if lightTheme || got.NewFormat == "xopp" || got.SortByName || got.AutosaveSecs != 0 || !got.SnapShapes {
		t.Errorf("not reset: %+v", got)
	}
	if got.Accent != "" || cAccent != darkPalette.accent || uiScale != 100 || got.UIScale != 0 || got.CardSize != 0 || got.KeepButtons || got.NoTrashAsk {
		t.Errorf("not reset: %+v", got)
	}
	if got.SaveDir != dir || !got.TourDone {
		t.Error("reset lost the notebook folder or the tour")
	}

	// Leaving: the notebooks again.
	a.openFolder(a.cfg.Dir())
	if a.homePage() != "notebooks" {
		t.Error("still on", a.homePage())
	}
	// From a notebook, the key opens it over the notebook.
	a.home = false
	k.press(kSC, ",")
	if a.home || !s.over {
		t.Error("the key should open Settings over the notebook")
	}
	tool := a.cv.Tool
	for _, n := range []key.Name{"E", "T", key.NameDeleteBackward} { // not the notebook's now
		k.press(0, n)
	}
	if a.cv.Tool != tool || !s.over {
		t.Error("a key reached the notebook under Settings")
	}
	k.press(0, key.NameEscape)
	if s.over || a.home {
		t.Error("Esc should go back to the notebook")
	}
	k.press(kSC, ",")
	k.press(kSC, ",") // and again: closes
	if s.over {
		t.Error("the key didn't close Settings")
	}
	a.menuSettings.Click()
	a.showMenu = true
	frame()
	if !s.over || a.home || a.showMenu {
		t.Error("the menu didn't open Settings over the notebook")
	}
	click(&s.light)
	if !lightTheme || !s.over {
		t.Error("a setting didn't change there")
	}
	click(&s.close)
	if s.over || a.home {
		t.Error("✕ should go back to the notebook")
	}
}

func TestPagesReplaceEachOther(t *testing.T) {
	k := newKeyApp(t, document.New())
	a := k.App
	a.home = true
	for _, p := range []struct {
		open func()
		name string
	}{{a.openStats, "analytics"}, {a.openBoard, "leaderboard"}, {a.openSettings, "settings"}, {a.openStats, "analytics"}, {a.openSettings, "settings"}} {
		p.open()
		if a.homePage() != p.name {
			t.Errorf("on %s, want %s", a.homePage(), p.name)
		}
	}
}

// Buttons ease towards hovered and back, then rest (no frames asked for,
// nothing remembered); with animations off they snap.
func TestMotion(t *testing.T) {
	defer func() { motionOff = false }()
	a := &App{}
	var c widget.Clickable
	var r input.Router
	now := time.Now()
	gtx := func() C {
		now = now.Add(16 * time.Millisecond)
		return layout.Context{Ops: new(op.Ops), Now: now, Source: r.Source()}
	}
	last := float32(0)
	for i := range 30 {
		_, _, on := a.motion(gtx(), &c, true)
		if on < last || i == 2 && (on <= 0 || on >= 1) {
			t.Fatalf("frame %d: %v after %v", i, on, last)
		}
		last = on
	}
	if last != 1 {
		t.Fatal("never arrived:", last)
	}
	for range 30 {
		a.motion(gtx(), &c, false)
	}
	if len(a.moves) != 0 {
		t.Error("a resting button is still remembered")
	}
	motionOff = true
	if _, _, on := a.motion(gtx(), &c, true); on != 1 {
		t.Error("animations off, but it eased:", on)
	}
}

func TestNotices(t *testing.T) {
	for el, want := range map[time.Duration]float32{0: 0, noticeIn: 1, noticeIn + time.Second: 1, noticeIn + 2*time.Second + noticeOut: 0} {
		if got := inView(el, 2*time.Second); got != want {
			t.Errorf("%v in: %v, want %v", el, got, want)
		}
	}
	// A badge comes, stays a while and goes; not at all if turned off.
	k := newKeyApp(t, document.New())
	a := k.App
	a.home = true
	now := time.Now()
	a.pops, a.popAt = []stats.Badge{stats.Badges[0]}, now
	for range 60 {
		now = now.Add(100 * time.Millisecond)
		var ops op.Ops
		a.notices(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now, Constraints: layout.Exact(image.Pt(900, 600))})
	}
	if len(a.pops) != 0 {
		t.Error("the badge never left")
	}
}

// A page nobody is touching asks for no frames.
func TestPagesRest(t *testing.T) {
	k := newKeyApp(t, document.New())
	a := k.App
	a.home = true
	for _, open := range []func(){a.leavePages, func() { a.homeUI.gallery = true }, a.openBoard, a.openSettings} {
		a.leavePages()
		open()
		var r input.Router
		now := time.Now()
		for range 60 {
			now = now.Add(20 * time.Millisecond)
			var ops op.Ops
			gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now, Constraints: layout.Exact(image.Pt(1280, 860)), Source: r.Source()}
			a.homeClicks(gtx)
			a.homeView(gtx)
			a.notices(gtx)
			r.Frame(&ops)
		}
		var at time.Time
		for range 3 {
			now = now.Add(20 * time.Millisecond)
			var ops op.Ops
			r.WakeupTime() // forget earlier requests
			gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now, Constraints: layout.Exact(image.Pt(1280, 860)), Source: r.Source()}
			a.homeView(gtx)
			a.notices(gtx)
			r.Frame(&ops)
			at = now.Add(time.Hour)
			if w, ok := r.WakeupTime(); ok {
				at = w
			}
		}
		if wait := at.Sub(now); wait < 500*time.Millisecond {
			t.Errorf("%s asks for a frame in %v", a.homePage(), wait)
		}
	}
}

// Settings over a notebook takes the pointer: nothing under it is drawn on.
// UI_SNAP=/dir also writes pictures.
func TestSettingsOver(t *testing.T) {
	defer applyTheme(false, nil)
	k := newKeyApp(t, document.New())
	a := k.App
	a.isPane = true // no window of its own to title
	a.results = make(chan func(), 64)
	var r input.Router
	var ops op.Ops
	size, dp := image.Pt(1200, 800), float32(1)
	now := time.Now()
	frame := func() {
		ops.Reset()
		now = now.Add(30 * time.Millisecond)
		a.layout(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: dp, PxPerSp: dp}, Now: now, Constraints: layout.Exact(size), Source: r.Source()})
		r.Frame(&ops)
	}
	drag := func(from, to f32.Point) {
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: from},
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from})
		frame()
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: to})
		frame()
		r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: to})
		frame()
		frame()
	}
	a.cv.SetTool(canvas.Pen)
	frame()
	ink := func() int { return len(a.doc.Pages[0].Layers[0].Items) }
	drag(f32.Pt(500, 400), f32.Pt(700, 500))
	if ink() != 1 {
		t.Fatalf("%d strokes; the test can't draw", ink())
	}
	zoom := a.cv.Zoom
	a.openSettings()
	frame()
	drag(f32.Pt(600, 100), f32.Pt(640, 110)) // on the panel's title
	if ink() != 1 || !a.settingsUI.over || a.cv.Zoom != zoom {
		t.Errorf("%d strokes, over %v", ink(), a.settingsUI.over)
	}
	if dir := os.Getenv("UI_SNAP"); dir != "" {
		for name, v := range map[string]struct {
			size  image.Point
			light bool
		}{"dark": {image.Pt(2400, 1500), false}, "light": {image.Pt(2400, 1500), true}, "narrow": {image.Pt(1000, 1300), false}} {
			applyTheme(v.light, a.th)
			size, dp = v.size, 2
			for range 12 {
				frame()
			}
			win, err := headless.NewWindow(size.X, size.Y)
			if err != nil {
				t.Skip(err)
			}
			win.Frame(&ops)
			img := image.NewRGBA(image.Rectangle{Max: size})
			win.Screenshot(img)
			win.Release()
			f, _ := os.Create(filepath.Join(dir, "settings-over-"+name+".png"))
			png.Encode(f, img)
			f.Close()
		}
		size, dp = image.Pt(1200, 800), 1
		frame()
	}
	drag(f32.Pt(40, 400), f32.Pt(40, 400)) // outside
	if ink() != 1 || a.settingsUI.over || a.home {
		t.Errorf("outside: %d strokes, over %v, home %v", ink(), a.settingsUI.over, a.home)
	}
	drag(f32.Pt(500, 500), f32.Pt(700, 600))
	if ink() != 2 {
		t.Error("can't write after closing Settings")
	}
}
