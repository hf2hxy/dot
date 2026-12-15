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
)

// labelsOf are the shortcut rows' names, and the headings kept.
func labelsOf(rows []sheetRow) (names, heads []string) {
	for _, r := range rows {
		switch {
		case r.head != "":
			heads = append(heads, r.head)
		case r.id != "":
			names = append(names, actionLabel(r.id))
		case r.fixed != nil:
			names = append(names, r.fixed.label)
		default:
			names = append(names, r.info[1])
		}
	}
	return
}

func TestFilterSheet(t *testing.T) {
	resetKeys()
	defer resetKeys()
	all := sheetRows()
	if got := filterSheet(all, "  "); len(got) != len(all) {
		t.Fatal("an empty search hides rows")
	}
	names, heads := labelsOf(filterSheet(all, "search"))
	if len(names) == 0 || names[0] != "Find in the PDF · search notebooks on Home" || !contains(names, "Search everything") {
		t.Errorf("search: %v", names)
	}
	if !contains(heads, "View") || contains(heads, "Tools") {
		t.Errorf("search: headings %v", heads)
	}
	// By section, by key, by other words, and words in any order.
	if names, _ := labelsOf(filterSheet(all, "pages")); !contains(names, "Delete the page") || !contains(names, "Pages panel") {
		t.Errorf("pages: %v", names)
	}
	if names, _ := labelsOf(filterSheet(all, keyLabel(actPalette))); !contains(names, "Search everything") {
		t.Errorf("%s: %v", keyLabel(actPalette), names)
	}
	if names, _ := labelsOf(filterSheet(all, "dark mode")); !contains(names, "Light · dark theme") {
		t.Errorf("dark mode: %v", names)
	}
	if names, _ := labelsOf(filterSheet(all, "page delete")); len(names) != 1 || names[0] != "Delete the page" {
		t.Errorf("page delete: %v", names)
	}
	if names, _ := labelsOf(filterSheet(all, "trackpad")); !contains(names, "Zoom · move around (trackpad)") {
		t.Errorf("trackpad: %v", names)
	}
	if got := filterSheet(all, "zzzqqq"); len(got) != 0 {
		t.Errorf("nonsense kept %d rows", len(got))
	}
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func TestShortcutSheetSearch(t *testing.T) {
	k := newPaletteApp(t)
	var ops op.Ops
	size := image.Pt(1600, 1000)
	k.fullFrame(&ops, size, 1)
	k.press(kShift, "/") // ?
	if !k.showHelp {
		t.Fatal("? didn't open the sheet")
	}
	k.fullFrame(&ops, size, 1)
	k.fullFrame(&ops, size, 1)
	gtx := layout.Context{Source: k.r.Source()}
	if !gtx.Source.Focused(&k.keysUI.search) || !k.typing(gtx) {
		t.Fatal("the search box isn't ready to type in")
	}
	// Letters are text here, not tools.
	k.cv.SetTool(canvas.Eraser)
	k.press(0, "P")
	if k.cv.Tool != canvas.Eraser {
		t.Error("P in the search picked the pen")
	}
	// Esc clears the search first, then closes the sheet.
	k.keysUI.search.SetText("pen")
	k.press(0, key.NameEscape)
	if !k.showHelp || k.keysUI.search.Text() != "" {
		t.Fatalf("first Esc: open %v text %q", k.showHelp, k.keysUI.search.Text())
	}
	k.press(0, key.NameEscape)
	if k.showHelp {
		t.Fatal("second Esc didn't close it")
	}
	k.fullFrame(&ops, size, 1)
	if k.typing(layout.Context{Source: k.r.Source()}) {
		t.Fatal("the closed sheet still has the keyboard")
	}
	k.press(0, "P")
	if k.cv.Tool != canvas.Pen {
		t.Error("P doesn't pick the pen after the sheet closed")
	}
}

func TestShortcutSheetSearchSnapshot(t *testing.T) {
	dir := os.Getenv("UI_SNAP")
	if dir == "" {
		t.Skip("UI_SNAP not set")
	}
	k := newPaletteApp(t)
	k.openShortcuts()
	size := image.Pt(2400, 1500)
	var ops op.Ops
	for _, q := range []string{"", "page"} {
		k.keysUI.search.SetText(q)
		win, err := headless.NewWindow(size.X, size.Y)
		if err != nil {
			t.Skip(err)
		}
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Now(), Constraints: layout.Exact(size), Source: k.r.Source()}
		k.layout(gtx)
		win.Frame(&ops)
		img := image.NewRGBA(image.Rectangle{Max: size})
		win.Screenshot(img)
		name := "sheet-search-" + q
		if q == "" {
			name = "sheet-search-empty"
		}
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		png.Encode(f, img)
		f.Close()
		win.Release()
	}
}
