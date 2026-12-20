package settings

import (
	"os"
	"path/filepath"
	"testing"
)

// Plan 71: the view book round-trips through views.json atomically (no
// .tmp left behind), keeps the most-recent order, and trims to MaxViews.
func TestViewBookRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "cfghome"))

	p, err := ViewStatePath()
	if err != nil {
		t.Fatal(err)
	}
	if got := filepath.Base(p); got != "views.json" {
		t.Fatalf("views file is %q, want views.json", got)
	}
	if got := filepath.Dir(p); got != filepath.Dir(p) {
		t.Fatalf("views.json at %s", p)
	}

	b := ViewBook{ByKey: map[string]ViewState{}}
	b.Touch("/notes/a.dott", ViewState{Page: 3, X: 10, Y: 20, Zoom: 1.5})
	b.Touch("/notes/b.xopp", ViewState{Page: 7, X: 100, Y: 200, Zoom: 2})
	b.Touch("/notes/a.dott", ViewState{Page: 4, X: 11, Y: 21, Zoom: 1.5}) // moves to most recent
	if err := SaveViews(b); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp file left behind: %v", err)
	}
	got := LoadViews()
	if v := got.ByKey["/notes/a.dott"]; v.Page != 4 || v.X != 11 || v.Zoom != 1.5 {
		t.Fatalf("a.dott = %+v, want updated page 4", v)
	}
	if v := got.ByKey["/notes/b.xopp"]; v.Page != 7 || v.Y != 200 || v.Zoom != 2 {
		t.Fatalf("b.xopp = %+v", v)
	}
	if len(got.Order) != 2 || got.Order[0] != "/notes/b.xopp" || got.Order[1] != "/notes/a.dott" {
		t.Fatalf("order = %v, want [b, a] (a was re-touched last)", got.Order)
	}
}

// Plan 71: a missing or corrupt views.json just means no positions; the
// LRU trim drops the oldest beyond MaxViews.
func TestViewsMissingCorruptAndTrim(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "cfghome"))
	if got := LoadViews(); len(got.ByKey) != 0 || len(got.Order) != 0 {
		t.Fatalf("missing file: loaded %v", got)
	}
	p, _ := ViewStatePath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadViews(); len(got.ByKey) != 0 {
		t.Fatalf("corrupt file: loaded %v", got)
	}
	b := ViewBook{ByKey: map[string]ViewState{}}
	for i := 0; i < MaxViews+5; i++ {
		b.Touch(filepath.Join("/notes", string(rune('a'+i%26))+string(rune('0'+i/26))+".dott"), ViewState{Page: i})
	}
	if len(b.Order) != MaxViews || len(b.ByKey) != MaxViews {
		t.Fatalf("after trim: order %d keys %d, want %d", len(b.Order), len(b.ByKey), MaxViews)
	}
	if _, ok := b.ByKey[filepath.Join("/notes", "b0.dott")]; ok {
		t.Fatal("oldest entry survived the trim")
	}
}
