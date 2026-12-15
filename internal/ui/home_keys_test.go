package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/marks"
)

// Home's shortcuts, on the notebook picked with the arrow keys; the same key
// does something else in a notebook, and both can be changed.
func TestHomeKeys(t *testing.T) {
	k := newKeyApp(t, document.New())
	a := k.App
	marks.Load()
	defer marks.Load()
	dir := t.TempDir()
	a.cfg.SaveDir, a.results = dir, make(chan func(), 64)
	a.cfg.HomeTourDone = true
	for i, name := range []string{"A", "B", "C"} {
		a.saveNow(filepath.Join(dir, name+".dott"))
		at := time.Now().Add(-time.Duration(i) * time.Minute)
		os.Chtimes(filepath.Join(dir, name+".dott"), at, at)
	}
	a.path = ""
	a.home = true
	h := &a.homeUI
	frame := func() {
		var ops op.Ops
		a.drainResults()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(), Constraints: layout.Exact(image.Pt(620, 500)), Source: k.r.Source()}
		a.handleKeys(gtx)
		if a.home {
			a.homeClicks(gtx)
			a.homeView(gtx)
		} else {
			a.handleClicks(gtx)
		}
		k.r.Frame(&ops)
	}
	press := func(m key.Modifiers, n key.Name) {
		k.r.Queue(key.Event{Name: n, Modifiers: m, State: key.Press})
		frame()
		frame()
	}
	a.scanNotes()
	for i := 0; i < 100 && len(h.all) < 3; i++ {
		frame()
		time.Sleep(10 * time.Millisecond)
	}
	path := func(name string) string { return filepath.Join(dir, name+".dott") }
	tool := a.cv.Tool
	press(0, "P") // nothing picked
	press(0, key.NameDownArrow)
	if h.sel.path != path("A") {
		t.Fatalf("picked %q", h.sel.path)
	}
	press(0, key.NameRightArrow)
	press(0, "P")
	if !marks.Of(path("B")).Pinned || marks.Of(path("A")).Pinned || a.cv.Tool != tool {
		t.Fatal("P should pin B")
	}
	for range 6 { // down past the end: it's scrolled into view
		press(0, key.NameDownArrow)
	}
	if h.sel.path != path("A") && h.sel.path != path("C") || h.list.Position.First == 0 && h.list.Position.Offset == 0 {
		t.Errorf("picked %q, list at %+v", h.sel.path, h.list.Position)
	}
	h.sel.path = path("A")
	press(0, "R")
	if h.renaming == nil || h.renaming.path != path("A") {
		t.Fatal("R should rename A")
	}
	press(0, "P") // typing a name: not a shortcut
	press(kSC, key.NameDeleteBackward)
	if marks.Of(path("A")).Pinned || h.confirmDelete != nil {
		t.Error("shortcuts acted while typing")
	}
	press(0, key.NameEscape)
	press(0, "T")
	if h.tagEdit.path != path("A") {
		t.Error("T should open A's tags")
	}
	press(0, key.NameEscape)
	k.r.Source().Execute(key.FocusCmd{})
	frame()
	press(kSC, key.NameDeleteBackward)
	if h.confirmDelete == nil || h.confirmDelete.path != path("A") {
		t.Error("⌘⌫ should ask to move A to the Trash")
	}
	press(0, "P")
	if marks.Of(path("A")).Pinned {
		t.Error("P acted behind the dialog")
	}
	press(0, key.NameEscape)
	press(kSC, "2")
	if !h.gallery {
		t.Error("⌘2 should show the templates")
	}
	press(kSC, "1")
	by := h.byName
	press(0, "S")
	if h.gallery || h.byName == by {
		t.Error("⌘1 then S should sort the notebooks")
	}
	// Changed, they follow; the notebook's own P isn't in the way.
	a.tryShortcut(actNotePin, kb(0, "E")) // Eraser, in a notebook
	if a.keysUI.conflictFor != "" {
		t.Error("a key used only in notebooks should be free on Home")
	}
	h.sel = homeSel{path: path("C"), keys: true}
	press(0, "E")
	if !marks.Of(path("C")).Pinned {
		t.Error("E should pin now")
	}

	// In a notebook.
	a.home = false
	a.cv.SetTool(canvas.Select)
	press(0, "P")
	if a.cv.Tool != canvas.Pen {
		t.Error("P should be the pen")
	}
	press(0, "E")
	if a.cv.Tool != canvas.Eraser {
		t.Error("E should be the eraser")
	}
	press(0, "N")
	if a.cv.Tool != canvas.Pen || a.cv.PenStyle != 1 {
		t.Errorf("N: tool %v, pen %v", a.cv.Tool, a.cv.PenStyle)
	}
	press(kShift, "N")
	press(kShift, "D")
	if n := len(a.doc.Pages); n != 3 {
		t.Errorf("%d pages", n)
	}
	press(kSC|kShift, key.NameDeleteBackward)
	if n := len(a.doc.Pages); n != 2 {
		t.Errorf("%d pages after deleting one", n)
	}
	press(0, "C")
	press(kShift, "S")
	press(0, "M")
	if !a.showStyle || !a.showSetup || !a.showMenu {
		t.Errorf("panels: %v %v %v", a.showStyle, a.showSetup, a.showMenu)
	}
}

// A key wanted everywhere can clash with one action on Home and another in a
// notebook: each is asked about.
func TestTwoOwners(t *testing.T) {
	k := newKeyApp(t, document.New())
	a := k.App
	a.showHelp = true
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Source: k.r.Source()}
	a.shortcutClicks(gtx)
	a.tryShortcut(actTheme, kb(0, "P"))
	for _, want := range []action{actNotePin, actPen} {
		if a.keysUI.conflictWith != want {
			t.Fatalf("asked about %q, want %q", a.keysUI.conflictWith, want)
		}
		a.keysUI.take.Click()
		a.shortcutClicks(gtx)
	}
	if a.keysUI.conflictFor != "" || keyOf(actTheme) != kb(0, "P") || keyOf(actPen).Name != "" || keyOf(actNotePin).Name != "" {
		t.Errorf("theme %v pen %v pin %v", keyOf(actTheme), keyOf(actPen), keyOf(actNotePin))
	}
}

// UI_SNAP=/dir go test ./internal/ui -run KeysSheetSnapshot
func TestKeysSheetSnapshot(t *testing.T) {
	dir := os.Getenv("UI_SNAP")
	if dir == "" {
		t.Skip("UI_SNAP not set")
	}
	k := newKeyApp(t, document.New())
	k.showHelp = true
	size := image.Pt(2600, 1600)
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skip(err)
	}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Now(), Constraints: layout.Exact(size)}
	k.home = true
	k.homeView(gtx)
	k.shortcutsSheet(gtx)
	win.Frame(&ops)
	img := image.NewRGBA(image.Rectangle{Max: size})
	win.Screenshot(img)
	f, _ := os.Create(filepath.Join(dir, "keys-sheet.png"))
	png.Encode(f, img)
	f.Close()
}
