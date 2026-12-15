//go:build tabletpreview

package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/export"
	inp "dot/internal/input"
	"dot/internal/settings"
)

// On a tablet a picked PDF shows on Home once, as its notebook, however
// often it's opened again; a copy 0.16.3 kept beside its notebook is
// hidden; and opening one doesn't pop up a notice.
func TestTabletPDFOnHomeOnce(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("DOT_SERVER_URL", "http://127.0.0.1:9")
	th := material.NewTheme()
	th.Shaper = canvas.Shaper()
	a := newApp(new(app.Window), th, nil, inp.NewProvider(), Options{})
	a.cfg = settings.Default()
	a.w, a.isPane, a.home = nil, true, true
	dir := t.TempDir()
	a.cfg.SaveDir = dir
	var buf bytes.Buffer
	if err := export.PDF(&buf, document.New()); err != nil {
		t.Fatal(err)
	}
	settle := func() {
		for range 300 {
			time.Sleep(10 * time.Millisecond)
			a.drainResults()
		}
	}
	home := func() []string {
		a.goHome()
		settle()
		var names []string
		for _, n := range a.homeUI.all {
			names = append(names, filepath.Base(n.path))
		}
		slices.Sort(names)
		return names
	}
	old, _ := a.keepCopy("Old.pdf", buf.Bytes()) // where 0.16.3 kept it
	a.openPDF(old)
	settle()
	p, err := a.keepPDF("Syllabus.pdf", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	a.toast = ""
	a.openPDF(p)
	settle()
	if a.home || filepath.Base(a.path) != "Syllabus.dott" {
		t.Fatalf("the PDF didn't open: home %v, %q", a.home, a.path)
	}
	if a.toast != "" {
		t.Errorf("a notice popped up: %q", a.toast)
	}
	want := []string{"Old.dott", "Syllabus.dott"}
	if got := home(); !slices.Equal(got, want) {
		t.Fatalf("Home: %q, want %q", got, want)
	}
	for range 3 { // open it again, from Home and from the picker
		again, _ := a.keepPDF("Syllabus.pdf", buf.Bytes())
		a.openPDF(again)
		settle()
		if a.toast != "" {
			t.Errorf("a notice popped up: %q", a.toast)
		}
		if got := home(); !slices.Equal(got, want) {
			t.Fatalf("Home after opening it again: %q, want %q", got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "Syllabus 2.dott")); err == nil {
		t.Error("opening it again made another notebook")
	}
}
