package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	inp "dot/internal/input"
	"dot/internal/marks"
	"dot/internal/settings"
)

// Pinning puts a notebook first; tags are added in the dialog, found by the
// search and by clicking them, and stay when the notebook is renamed.
// UI_SNAP=/dir also writes pictures.
func TestPinsAndTags(t *testing.T) {
	defer applyTheme(false, nil)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DOT_SERVER_URL", "http://127.0.0.1:9")
	marks.Load()
	defer marks.Load()
	cfg := settings.Default()
	cfg.TourDone, cfg.HomeTourDone, cfg.AccountIntroDone = true, true, true
	cfg.SearchIntroDone = true
	settings.Save(cfg)
	th := material.NewTheme()
	th.Shaper = canvas.Shaper()
	a := newApp(new(app.Window), th, nil, inp.NewProvider(), Options{})
	dir := t.TempDir()
	a.cfg = cfg
	a.cfg.SaveDir = dir
	a.w, a.isPane, a.home = nil, true, true
	os.MkdirAll(filepath.Join(dir, "Uni"), 0o755)
	for i, name := range []string{"Physics", "Groceries", "Maths", "Ideas", "Reading", "Uni/Thesis"} {
		a.setDocument(newPresets()[i*2].build(), "")
		p := filepath.Join(dir, name+".dott")
		a.saveNow(p)
		at := time.Now().Add(-time.Duration(i) * 30 * time.Hour)
		os.Chtimes(p, at, at)
	}
	a.path = ""
	h := &a.homeUI
	var r input.Router
	var ops op.Ops
	now := time.Now()
	size, dp := image.Pt(1280, 860), float32(1)
	frame := func() {
		ops.Reset()
		now = now.Add(30 * time.Millisecond)
		a.drainResults()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: dp, PxPerSp: dp}, Now: now, Constraints: layout.Exact(size), Source: r.Source()}
		a.handleKeys(gtx)
		a.homeClicks(gtx)
		a.homeView(gtx)
		r.Frame(&ops)
	}
	settle := func() {
		for i := 0; i < 150 && (i < 6 || len(h.all) < 6 || !h.all[0].loaded || !h.all[5].loaded); i++ {
			frame()
			time.Sleep(10 * time.Millisecond)
		}
	}
	note := func(name string) *noteInfo {
		t.Helper()
		for _, n := range h.all {
			if n.name == name {
				return n
			}
		}
		t.Fatalf("no %s", name)
		return nil
	}
	names := func(q string) (out []string) {
		ns, _ := a.notesToShow(q)
		for _, n := range ns {
			out = append(out, n.name)
		}
		return out
	}
	want := func(q string, w ...string) {
		t.Helper()
		if got := names(q); !slices.Equal(got, w) {
			t.Errorf("%q shows %v, want %v", q, got, w)
		}
	}
	a.scanNotes()
	settle()
	want("", "Physics", "Groceries", "Maths", "Ideas", "Reading")

	// The buttons over a card, by where they are: hover one to show them.
	click := func(p f32.Point) {
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
		frame()
		frame()
		r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		frame()
		frame()
	}
	find := func(over func() bool) f32.Point {
		t.Helper()
		for y := 50; y < 800; y += 6 {
			for x := 230; x < 1270; x += 8 {
				p := f32.Pt(float32(x), float32(y))
				r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
				frame()
				if over() {
					return p
				}
			}
		}
		t.Fatal("can't reach it")
		return f32.Point{}
	}
	ideas := note("Ideas")
	click(find(func() bool { return ideas.pinBtn.Hovered() }))
	want("", "Ideas", "Physics", "Groceries", "Maths", "Reading")
	if h.pinned != 1 || !a.home || a.loading != "" {
		t.Fatalf("pinned %d, home %v, loading %q", h.pinned, a.home, a.loading)
	}
	// One pinned in a folder is first in the notebook folder too.
	note("Thesis").pinBtn.Click()
	frame()
	want("", "Ideas", "Thesis", "Physics", "Groceries", "Maths", "Reading")
	// By name and back: the order by date isn't lost.
	h.byName = true
	want("", "Ideas", "Thesis", "Groceries", "Maths", "Physics", "Reading")
	h.byName = false
	want("", "Ideas", "Thesis", "Physics", "Groceries", "Maths", "Reading")

	// Tags, typed in the dialog.
	click(find(func() bool { return ideas.tagBtn.Hovered() }))
	if h.tagEdit.path != ideas.path {
		t.Fatal("the dialog didn't open")
	}
	frame()
	if !r.Source().Focused(&h.tagEdit.ed) {
		t.Error("the field isn't focused")
	}
	h.tagEdit.ed.SetText("#Exam later")
	r.Queue(key.Event{Name: key.NameReturn, State: key.Press}, key.Event{Name: key.NameReturn, State: key.Release})
	frame()
	frame()
	if got := marks.Of(ideas.path).Tags; !slices.Equal(got, []string{"exam", "later"}) {
		t.Fatalf("tags %v", got)
	}
	click(f32.Pt(640, 372)) // on the dialog: it stays (wherever it lands, nothing opens)
	if a.loading != "" {
		t.Error("a click went through the dialog")
	}
	h.tagEdit = tagEdit{path: ideas.path, name: ideas.name}
	frame()
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	if h.tagEdit.path != "" || !a.home {
		t.Error("Esc should close the dialog, and only that")
	}
	marks.AddTags(note("Thesis").path, "exam")
	marks.AddTags(note("Maths").path, "unit-2")
	want("#exam", "Ideas", "Thesis")
	want("#unit", "Maths")
	want("exam", "Ideas", "Thesis")
	want("ideas #exam", "Ideas")
	want("#nope")

	// Clicking a tag shows its notebooks; again, all of them.
	frame()
	at := find(func() bool { return h.tagBtns["exam"].Hovered() })
	click(at)
	if h.search.Text() != "#exam" {
		t.Errorf("search is %q", h.search.Text())
	}
	click(at)
	if h.search.Text() != "" {
		t.Errorf("search is still %q", h.search.Text())
	}
	click(find(func() bool { return ideas.tagBtns[1].Hovered() }))
	if h.search.Text() != "#later" || a.loading != "" {
		t.Errorf("a card's tag: search %q, loading %q", h.search.Text(), a.loading)
	}
	h.search.SetText("")

	// Right-clicking opens the menu; its rows work.
	frame()
	physics := note("Physics")
	card := find(func() bool { return physics.click.Hovered() }).Add(f32.Pt(30, 90))
	press := func(p f32.Point, b pointer.Buttons) {
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p},
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: b, Position: p},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		frame()
		frame()
	}
	menu := func() {
		t.Helper()
		press(card, pointer.ButtonSecondary)
		if h.noteMenu.path != physics.path || h.noteMenu.at != card || a.loading != "" {
			t.Fatalf("the menu: %q at %v (want %v), loading %q", h.noteMenu.path, h.noteMenu.at, card, a.loading)
		}
	}
	menu()
	press(f32.Pt(1200, 800), pointer.ButtonPrimary) // elsewhere
	if h.noteMenu.path != "" {
		t.Error("the menu stayed open")
	}
	menu()
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	if h.noteMenu.path != "" || !a.home {
		t.Error("Esc should close the menu, and only that")
	}
	menu()
	press(find(func() bool { return h.noteMenu.pin.Hovered() }), pointer.ButtonPrimary)
	if !marks.Of(physics.path).Pinned || h.noteMenu.path != "" {
		t.Error("Pin didn't")
	}
	marks.Pin(physics.path, false)
	frame()
	for what, v := range map[string]struct {
		c    func() bool
		done func() bool
	}{
		"rename": {func() bool { return h.noteMenu.rename.Hovered() }, func() bool { return h.renaming == physics }},
		"tags":   {func() bool { return h.noteMenu.tags.Hovered() }, func() bool { return h.tagEdit.path == physics.path }},
		"trash":  {func() bool { return h.noteMenu.trash.Hovered() }, func() bool { return h.confirmDelete == physics }},
	} {
		menu()
		press(find(v.c), pointer.ButtonPrimary)
		if !v.done() {
			t.Errorf("%s didn't", what)
		}
		h.renaming, h.confirmDelete, h.tagEdit = nil, nil, tagEdit{}
		frame()
	}
	marks.AddTags(physics.path, "lab")
	for range 2 {
		a.duplicateNote(physics)
		for i := 0; i < 100 && a.noteAt(filepath.Join(dir, "Physics copy.dott")) == nil; i++ {
			frame()
			time.Sleep(10 * time.Millisecond)
		}
	}
	for i := 0; i < 100 && a.noteAt(filepath.Join(dir, "Physics copy 2.dott")) == nil; i++ {
		frame()
		time.Sleep(10 * time.Millisecond)
	}
	src, _ := os.ReadFile(physics.path)
	for _, name := range []string{"Physics copy.dott", "Physics copy 2.dott"} {
		p := filepath.Join(dir, name)
		if b, err := os.ReadFile(p); err != nil || !slices.Equal(b, src) || !marks.Of(p).Has("lab") {
			t.Errorf("%s: %v, tags %v", name, err, marks.Of(p).Tags)
		}
	}

	// They stay through a rename.
	a.renameNote(note("Ideas"), "Plans")
	if m := marks.Of(filepath.Join(dir, "Plans.dott")); !m.Pinned || len(m.Tags) != 2 {
		t.Errorf("after a rename: %+v", m)
	}

	snap := os.Getenv("UI_SNAP")
	if snap == "" {
		return
	}
	marks.AddTags(note("Plans").path, "semester-5 revision")
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(5, 5)})
	for _, v := range []string{"pins", "hover", "dialog", "search", "narrow", "menu"} {
		for _, light := range []bool{false, true} {
			applyTheme(light, th)
			size, dp = image.Pt(2560, 1600), 2
			if v == "narrow" {
				size = image.Pt(1280, 1400)
			}
			h.tagEdit, h.noteMenu = tagEdit{}, noteMenu{}
			h.search.SetText("")
			mouse := f32.Pt(5, 5)
			switch v {
			case "hover":
				mouse = f32.Pt(580, 400)
			case "dialog":
				h.tagEdit = tagEdit{path: note("Plans").path, name: "Plans"}
			case "menu":
				a.opts.NewWindow = func(string) {}
				h.noteMenu = noteMenu{path: note("Plans").path, at: f32.Pt(640, 420)}
			case "search":
				h.search.SetText("#exam")
			}
			a.toastUntil = time.Time{}
			frame()
			r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: mouse})
			for range 30 {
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
			f, _ := os.Create(filepath.Join(snap, "tags-"+v+"-"+themeName(light)+".png"))
			png.Encode(f, img)
			f.Close()
		}
	}
}
