package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// Plan 75 follow-up (user, 22 Dec): Enter in the new-folder name box confirms
// the name and gives up the keyboard. Before this, the editor had no Submit,
// so Enter was inserted as a literal '\n' (newFolder saw no SubmitEvent and
// the field kept the keyboard); the folder only came into being when the
// pointer moved away.
func TestFolderNameEnterConfirms(t *testing.T) {
	k := newPaletteApp(t)
	a := k.App
	dir := a.cfg.Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	a.home = true
	h := &a.homeUI
	var ops op.Ops
	now := time.Now()
	frame := func() {
		ops.Reset()
		now = now.Add(16 * time.Millisecond)
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
			Constraints: layout.Exact(image.Pt(1280, 860)), Source: k.r.Source()}
		a.homeClicks(gtx)
		a.homeView(gtx)
		k.r.Frame(&ops)
	}
	
	frame()
	frame()

	// Click the "+" that opens the inline name box.
	h.addFolderBtn.Click()
	frame()
	frame() // folderFocus -> FocusCmd is taken on this frame
	if !h.folderNaming {
		t.Fatal("the name box did not open")
	}
	// Type a name through the editor (text events, as the IME would).
	k.r.Queue(key.EditEvent{Text: "Math"})
	frame()
	frame()
	if h.folderName.Text() != "Math" {
		t.Fatalf("name box holds %q, want Math", h.folderName.Text())
	}
	// Enter: confirm, make the folder, and let go of the keyboard.
	k.r.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	frame()
	frame()
	if _, err := os.Stat(filepath.Join(dir, "Math")); err != nil {
		t.Fatalf("folder not created on Enter: %v", err)
	}
	if h.folderName.Text() != "Math" && h.folderName.Text() != "" {
		t.Errorf("name box still holds %q after Enter", h.folderName.Text())
	}
	if h.folderNaming {
		t.Error("the name box stayed open after Enter")
	}
	// The keyboard was released: the next keystroke is not eaten by the field.
	if k.r.Source().Focused(&h.folderName) {
		t.Error("the name box kept keyboard focus after Enter")
	}
}
