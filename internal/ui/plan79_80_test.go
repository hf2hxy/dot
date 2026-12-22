package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Plan 79: a new (untitled) notebook's default save name leads with the
// timestamp — no "Notebook " prefix — and keeps the -<id> suffix so two
// windows in the same second never collide.
func TestSavePathTimestamp79(t *testing.T) {
	k := newPaletteApp(t)
	a := k.App
	a.path = ""
	base := filepath.Base(a.savePath())
	// Timestamp leads: "2026-12-21 ..." (year first), not "Notebook 2026..."
	if !strings.HasPrefix(base, "20") {
		t.Fatalf("default name does not lead with the timestamp: %q", base)
	}
	if strings.HasPrefix(base, "Notebook") {
		t.Fatalf("default name still has the Notebook prefix: %q", base)
	}
	if !strings.Contains(base, "-"+strconv.FormatInt(a.id, 10)+".") {
		t.Errorf("default name lacks the -<id> suffix: %q", base)
	}
	if !strings.HasSuffix(base, a.newExt()) {
		t.Errorf("default name lacks the extension %q: %q", a.newExt(), base)
	}
}

// Plan 80: inside a sub-folder the sidebar shows an "up one level" row at
// the top; at the root it does not. The row goes up one directory.
func TestSideFoldersUpRow80(t *testing.T) {
	k := newPaletteApp(t)
	a := k.App
	root := a.cfg.Dir()
	if err := os.MkdirAll(filepath.Join(root, "A", "B"), 0o755); err != nil {
		t.Fatal(err)
	}
	// At the root there is no "up" row: crumbs depth == 1.
	a.homeUI.dir = ""
	if n := len(a.homeCrumbs()); n != 1 {
		t.Fatalf("at root, crumbs = %d, want 1", n)
	}
	// Inside A/B the row shows (crumbs > 1), and the target is A.
	a.homeUI.dir = filepath.Join(root, "A", "B")
	if n := len(a.homeCrumbs()); n <= 1 {
		t.Fatalf("inside A/B, crumbs = %d, want > 1", n)
	}
	// The sidebar row and the right pane's upBtn do the same thing:
	// openFolder(filepath.Dir(homeDir())) lands on the parent.
	a.openFolder(filepath.Dir(a.homeDir()))
	if got, want := a.homeDir(), filepath.Join(root, "A"); got != want {
		t.Fatalf("up from A/B: homeDir = %q, want %q", got, want)
	}
	// Sanity: the sidebar has its own clickable, separate from upBtn.
	_ = a.homeUI.sideUpBtn
	_ = a.homeUI.upBtn
}
