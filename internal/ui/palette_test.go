package ui

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/i18n"
	"dot/internal/settings"
)

// fullFrame lays out the whole window, as the real one does.
func (k *keyApp) fullFrame(ops *op.Ops, size image.Point, dp float32) {
	ops.Reset()
	k.drainResults()
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: dp, PxPerSp: dp}, Now: time.Now(),
		Constraints: layout.Exact(size), Source: k.r.Source()}
	k.layout(gtx)
	k.r.Frame(ops)
}

func newPaletteApp(t *testing.T) *keyApp {
	k := newKeyApp(t, document.New())
	k.results, k.isPane = make(chan func(), 64), true // a pane: no window title to set
	k.cfg.NoUpdateCheck, k.cfg.NoBadgePops, k.cfg.NoFocusHint = true, true, true
	return k
}

// labels are the palette's results, in order.
func (k *keyApp) labels() []string {
	var out []string
	for _, it := range k.paletteUI.found {
		out = append(out, it.label)
	}
	return out
}

func (k *keyApp) search(q string) {
	k.paletteUI.field.SetText(q)
	k.refilterPalette()
}

func TestPaletteOpensAndCloses(t *testing.T) {
	k := newPaletteApp(t)
	var ops op.Ops
	size := image.Pt(1200, 800)
	k.fullFrame(&ops, size, 1)

	k.press(kSC, "P")
	if !k.paletteUI.on {
		t.Fatal("⌘P didn't open the search")
	}
	k.fullFrame(&ops, size, 1)
	if !k.typing(layout.Context{Source: k.r.Source()}) {
		t.Error("letters typed in the search would pick tools")
	}
	// Plain letters are text, not shortcuts.
	k.cv.SetTool(canvas.Eraser)
	k.press(0, "P")
	if k.cv.Tool != canvas.Eraser || !k.paletteUI.on {
		t.Errorf("P while searching: tool %v, open %v", k.cv.Tool, k.paletteUI.on)
	}
	// ↓ ↑ move the choice, and wrap around.
	k.press(0, key.NameDownArrow)
	if k.paletteUI.sel != 1 {
		t.Errorf("↓: choice %d", k.paletteUI.sel)
	}
	k.press(0, key.NameUpArrow)
	k.press(0, key.NameUpArrow)
	if k.paletteUI.sel != len(k.paletteUI.found)-1 {
		t.Errorf("↑ from the top: choice %d of %d", k.paletteUI.sel, len(k.paletteUI.found))
	}
	k.press(0, key.NameEscape)
	if k.paletteUI.on {
		t.Fatal("Esc didn't close it")
	}
	// ⌘P again closes it too, and it works on Home.
	k.press(kSC, "H")
	k.press(kSC, "P")
	if !k.home || !k.paletteUI.on {
		t.Fatalf("⌘P on Home: home %v open %v", k.home, k.paletteUI.on)
	}
	k.press(kSC, "P")
	if k.paletteUI.on {
		t.Fatal("⌘P didn't close it")
	}
}

func TestPaletteFinds(t *testing.T) {
	k := newPaletteApp(t)
	k.openPalette()
	// Both the theme switch and the Theme setting, at the top.
	for _, q := range []string{"brightness", "dark mode"} {
		k.search(q)
		if got := k.labels(); len(got) < 2 || !strings.Contains(strings.Join(got[:2], "|"), "Theme") ||
			!strings.Contains(strings.Join(got[:2], "|"), "dark theme") {
			t.Errorf("%q: %v", q, got)
		}
	}
	for _, c := range []struct{ q, first string }{
		{"pressure", "Pressure sensitivity"},
		{"autosave", "Save every"},
		{"leader", "Leaderboard"},
		{"stats", "Analytics"},
		{"eras", "Eraser"},
		{"split", "Split view"},
		{"prsens", "Pressure sensitivity"},
		{"liquid", "Liquid tool bar"},
		{"morph", "Liquid tool bar"},
		{"toolbar", "Liquid tool bar"},
	} {
		k.search(c.q)
		if got := k.labels(); len(got) == 0 || got[0] != c.first {
			t.Errorf("%q: first is %v, want %q", c.q, got, c.first)
		}
	}
	k.search("zzzqqq")
	if len(k.paletteUI.found) != 0 {
		t.Errorf("nonsense found %v", k.labels())
	}
	// In a notebook, Home's own actions aren't offered.
	k.search("sort")
	for _, l := range k.labels() {
		if strings.HasPrefix(l, "Sort:") {
			t.Error("Home's Sort is offered in a notebook")
		}
	}
}

func TestPaletteNotebooks(t *testing.T) {
	k := newPaletteApp(t)
	dir := t.TempDir()
	k.cfg.SaveDir = dir
	os.MkdirAll(filepath.Join(dir, "Physics"), 0o755)
	os.WriteFile(filepath.Join(dir, "Physics", "Lecture 3.dott"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "Shopping.xopp"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)
	var ops op.Ops
	k.openPalette()
	for range 20 {
		if len(k.paletteUI.notes) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
		k.fullFrame(&ops, image.Pt(1200, 800), 1)
	}
	if len(k.paletteUI.notes) != 2 {
		t.Fatalf("found %d notebooks, want 2", len(k.paletteUI.notes))
	}
	k.search("lecture")
	if got := k.labels(); len(got) == 0 || got[0] != "Lecture 3" || k.paletteUI.found[0].where != "Physics" {
		t.Errorf("lecture: %v", got)
	}
	k.search("txt notes")
	if len(k.paletteUI.found) != 0 {
		t.Errorf("a text file is offered: %v", k.labels())
	}
}

func TestPaletteShowsSetting(t *testing.T) {
	k := newPaletteApp(t)
	var ops op.Ops
	size := image.Pt(1200, 800)
	k.fullFrame(&ops, size, 1)
	k.openPalette()
	k.search("reset settings")
	if got := k.labels(); len(got) == 0 || got[0] != "Reset settings" {
		t.Fatalf("reset settings: %v", got)
	}
	gtx := layout.Context{Ops: new(op.Ops), Source: k.r.Source(), Now: time.Now()}
	k.runPalette(gtx, 0)
	if k.paletteUI.on || !k.settingsUI.over || k.settingsUI.find != "Reset settings" {
		t.Fatalf("open %v settings %v find %q", k.paletteUI.on, k.settingsUI.over, k.settingsUI.find)
	}
	k.fullFrame(&ops, size, 1)
	k.fullFrame(&ops, size, 1)
	if k.settingsUI.jump || k.settingsUI.findY == 0 || k.settingsUI.list.Position.Offset == 0 {
		t.Errorf("didn't scroll to the row: jump %v y %d offset %d", k.settingsUI.jump, k.settingsUI.findY, k.settingsUI.list.Position.Offset)
	}
}

// Every setting the palette offers is a row of the Settings page.
func TestPaletteSettingsExist(t *testing.T) {
	src, err := os.ReadFile("settingspage.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range paletteSettings {
		if strings.HasPrefix(s.name, "xynote ") {
			continue // the version's row
		}
		if !regexp.MustCompile(`\{"` + regexp.QuoteMeta(s.name) + `", `).Match(src) {
			t.Errorf("no Settings row is called %q", s.name)
		}
		if !strings.Contains(string(src), `group{`) || !strings.Contains(string(src), `"`+s.group+`"`) {
			t.Errorf("no Settings group is called %q", s.group)
		}
	}
}

func TestPaletteSnapshot(t *testing.T) {
	dir := os.Getenv("UI_SNAP")
	if dir == "" {
		t.Skip("UI_SNAP not set")
	}
	defer applyTheme(false, nil)
	motionOff = true // stills: everything where it ends up
	defer func() { motionOff = false }()
	k := newPaletteApp(t)
	size := image.Pt(2400, 1500)
	var ops op.Ops
	shot := func(name string) {
		win, err := headless.NewWindow(size.X, size.Y)
		if err != nil {
			t.Skip(err)
		}
		defer win.Release()
		k.fullFrame(&ops, size, 2)
		win.Frame(&ops)
		img := image.NewRGBA(image.Rectangle{Max: size})
		win.Screenshot(img)
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		png.Encode(f, img)
		f.Close()
	}
	for _, light := range []bool{false, true} {
		applyTheme(light, k.th)
		k.openPalette()
		k.fullFrame(&ops, size, 2)
		shot("palette-empty-" + themeName(light))
		k.search("dark")
		k.movePalette(1)
		shot("palette-dark-" + themeName(light))
		k.closePalette(layout.Context{Source: k.r.Source(), Ops: new(op.Ops)})
	}
	// Half way in.
	applyTheme(false, k.th)
	motionOff = false
	k.openPalette()
	k.fullFrame(&ops, size, 2)
	for _, at := range []int{15, 50, 85} {
		k.paletteUI.opened = time.Now().Add(-paletteIn * time.Duration(at) / 100)
		shot(fmt.Sprintf("palette-opening-%d", at))
	}
	k.closePalette(layout.Context{Source: k.r.Source(), Ops: new(op.Ops)})
	motionOff = true
	k.showSetting(layout.Context{Now: time.Now()}, "Stabiliser")
	k.fullFrame(&ops, size, 2)
	shot("palette-setting")
}

// The card on Home that says ⌘P searches: once, and gone for good after.
func TestSearchIntroShowsOnce(t *testing.T) {
	k := newPaletteApp(t)
	k.cfg.HomeTourDone, k.cfg.SearchIntroDone = true, false
	k.isPane = false // only a window's left side shows it
	k.home = true
	if !k.showSearchIntro() {
		t.Fatal("not shown on Home")
	}
	k.press(0, key.NameEscape)
	if !k.cfg.SearchIntroDone || !settings.Load().SearchIntroDone {
		t.Fatal("Esc didn't put it away for good")
	}
	// Pressing ⌘P while it shows counts as having read it.
	k.cfg.SearchIntroDone = false
	k.press(kSC, "P")
	if !k.paletteUI.on {
		t.Fatal("⌘P didn't open the search over the card")
	}
	if !k.cfg.SearchIntroDone {
		t.Fatal("⌘P didn't put the card away")
	}
	// Not before the tour of Home.
	k.closePalette(layout.Context{Source: k.r.Source(), Ops: new(op.Ops)})
	k.cfg.SearchIntroDone, k.cfg.HomeTourDone = false, false
	if k.showSearchIntro() {
		t.Error("shown before Home's tour")
	}
}

func TestSearchInHelpMenuAndSheet(t *testing.T) {
	resetKeys()
	defer resetKeys()
	it, ok := findItem(menus(menuState{}, true), "act:"+string(actPalette))
	if !ok || it.Label != i18n.T("Search Everything…") {
		t.Fatalf("Help menu: %v %+v", ok, it)
	}
	if m := menus(menuState{}, true); m[len(m)-1].Title != i18n.T("Help") || m[len(m)-1].Items[0].ID != "act:"+string(actPalette) {
		t.Error("search isn't first in the Help menu")
	}
	found := false
	for _, r := range sheetRows() {
		found = found || r.id == actPalette
	}
	if !found {
		t.Error("the shortcuts sheet doesn't list it")
	}
}

func TestSearchIntroSnapshot(t *testing.T) {
	dir := os.Getenv("UI_SNAP")
	if dir == "" {
		t.Skip("UI_SNAP not set")
	}
	k := newPaletteApp(t)
	k.cfg.HomeTourDone, k.cfg.SearchIntroDone = true, false
	k.home = true
	size := image.Pt(2400, 1500)
	var ops op.Ops
	shot := func(name string) {
		win, err := headless.NewWindow(size.X, size.Y)
		if err != nil {
			t.Skip(err)
		}
		defer win.Release()
		k.fullFrame(&ops, size, 2)
		win.Frame(&ops)
		img := image.NewRGBA(image.Rectangle{Max: size})
		win.Screenshot(img)
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		png.Encode(f, img)
		f.Close()
	}
	k.isPane = false
	ok := k.showSearchIntro()
	k.isPane = true
	if !ok {
		t.Fatal("card not shown")
	}
	// isPane hides the card in tests; draw it as a window would.
	k.fullFrame(&ops, size, 2)
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skip(err)
	}
	ops.Reset()
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Now(), Constraints: layout.Exact(size), Source: k.r.Source()}
	k.homeView(gtx)
	k.searchIntro(gtx)
	win.Frame(&ops)
	img := image.NewRGBA(image.Rectangle{Max: size})
	win.Screenshot(img)
	f, _ := os.Create(filepath.Join(dir, "search-intro.png"))
	png.Encode(f, img)
	f.Close()
	win.Release()

	k.cfg.SearchIntroDone = true
	k.openShortcuts()
	shot("shortcuts-sheet")
}
