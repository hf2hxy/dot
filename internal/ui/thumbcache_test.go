package ui

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"

	"dot/internal/document"
)

// writeXopp saves a notebook of n pages, each with one stroke.
func writeXopp(t *testing.T, path string, n int) {
	t.Helper()
	d := document.New()
	for len(d.Pages) < n {
		d.Pages = append(d.Pages, document.NewPage(d.Pages[0].Width, d.Pages[0].Height, document.StylePlain, document.White))
	}
	for _, p := range d.Pages {
		p.Layers[0].Items = append(p.Layers[0].Items, &document.Stroke{Tool: document.ToolPen,
			Color: color.NRGBA{0, 0, 0, 255}, Width: 2, Points: []f32.Point{{X: 50, Y: 50}, {X: 200, Y: 200}}})
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := document.Save(f, d); err != nil {
		t.Fatal(err)
	}
}

// isolate keeps previews made by a test out of the real cache folder.
func isolate(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	thumbs.Lock()
	saved := thumbs.m
	thumbs.m = map[string]*thumbSlot{}
	thumbs.Unlock()
	t.Cleanup(func() {
		thumbs.Lock()
		thumbs.m = saved
		thumbs.Unlock()
	})
	return home
}

// A .xopp preview is made once, shared by later callers (other windows),
// kept on disk for the next run, and remade when the file changes.
func TestNoteThumbCache(t *testing.T) {
	home := isolate(t)
	path := filepath.Join(home, "notes.xopp")
	writeXopp(t, path, 3)

	t1, heavy := noteThumb(path)
	if !heavy || t1.img == nil || t1.pages != 3 {
		t.Fatalf("first preview: heavy=%v img=%v pages=%d, want a fresh 3-page preview", heavy, t1.img != nil, t1.pages)
	}
	if t2, heavy := noteThumb(path); heavy || t2.img != t1.img {
		t.Fatal("a second window remade the preview instead of sharing it")
	}

	// Next run: the in-memory previews are gone, the disk ones aren't.
	thumbs.Lock()
	thumbs.m = map[string]*thumbSlot{}
	thumbs.Unlock()
	t3, heavy := noteThumb(path)
	if heavy || t3.img == nil || t3.pages != 3 || t3.img.Bounds() != t1.img.Bounds() {
		t.Fatalf("after a restart: heavy=%v pages=%d, want the saved preview", heavy, t3.pages)
	}

	// Edited: the preview is remade.
	writeXopp(t, path, 5)
	later := time.Now().Add(time.Minute)
	os.Chtimes(path, later, later)
	t4, heavy := noteThumb(path)
	if !heavy || t4.pages != 5 {
		t.Fatalf("after an edit: heavy=%v pages=%d, want a fresh 5-page preview", heavy, t4.pages)
	}
}

// A broken notebook gets no preview (and doesn't crash Home).
func TestNoteThumbBroken(t *testing.T) {
	home := isolate(t)
	path := filepath.Join(home, "broken.xopp")
	os.WriteFile(path, []byte("not a notebook"), 0o644)
	if th, _ := noteThumb(path); th.img != nil {
		t.Fatal("broken notebook got a preview")
	}
	if th, _ := noteThumb(filepath.Join(home, "missing.xopp")); th.img != nil {
		t.Fatal("missing notebook got a preview")
	}
}

// Old preview files are pruned; recent ones and other files stay.
func TestPruneThumbFiles(t *testing.T) {
	dir := t.TempDir()
	old, fresh, other := filepath.Join(dir, "a.thumb"), filepath.Join(dir, "b.thumb"), filepath.Join(dir, "keep.txt")
	for _, p := range []string{old, fresh, other} {
		os.WriteFile(p, []byte("x"), 0o644)
	}
	long := time.Now().Add(-90 * 24 * time.Hour)
	os.Chtimes(old, long, long)
	os.Chtimes(other, long, long)
	pruneThumbFiles(dir, thumbKeep)
	if _, err := os.Stat(old); err == nil {
		t.Error("old preview kept")
	}
	for _, p := range []string{fresh, other} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s removed", filepath.Base(p))
		}
	}
}
