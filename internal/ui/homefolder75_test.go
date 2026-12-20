package ui

import (
	"os"
	"path/filepath"
	"testing"
)

// Plan 75: newFolder makes a child of the open folder and rejects bad names
// and duplicates; a second call with the same name is refused.
func TestNewFolder75(t *testing.T) {
	k := newPaletteApp(t)
	a := k.App
	dir := a.cfg.Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	a.newFolder("Math")
	if fi, err := os.Stat(filepath.Join(dir, "Math")); err != nil || !fi.IsDir() {
		t.Fatalf("Math folder not made: %v", err)
	}
	a.newFolder("bad/name")
	if _, err := os.Stat(filepath.Join(dir, "bad/name")); err == nil {
		t.Error("bad/name was created")
	}
	a.newFolder(".hidden")
	if _, err := os.Stat(filepath.Join(dir, ".hidden")); err == nil {
		t.Error(".hidden was created")
	}
	a.newFolder("Math") // duplicate refused
	if _, err := os.Stat(filepath.Join(dir, "Math")); err != nil {
		t.Errorf("Math vanished after duplicate: %v", err)
	}
}

// Plan 75: moveNote moves the notebook and its .bg.pdf sidecar to another
// folder, refuses a same-name collision, and does nothing when the target is
// already its folder.
func TestMoveNote75(t *testing.T) {
	k := newPaletteApp(t)
	a := k.App
	root := a.cfg.Dir()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "a.xopp")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src+".bg.pdf", []byte("pdf"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	n := &noteInfo{path: src, name: "a"}
	a.moveNote(n, filepath.Join(root, "sub"))
	dst := filepath.Join(root, "sub", "a.xopp")
	if _, err := os.Stat(dst); err != nil {
		t.Fatalf("moved file missing: %v", err)
	}
	if _, err := os.Stat(dst + ".bg.pdf"); err != nil {
		t.Errorf("sidecar .bg.pdf not moved: %v", err)
	}
	if _, err := os.Stat(src); err == nil {
		t.Error("original still there")
	}
	if n.path != dst {
		t.Errorf("n.path = %q, want %q", n.path, dst)
	}
	// Same-name collision: put another a.xopp back in root and try to move
	// sub/a.xopp to root → refused, stays.
	if err := os.WriteFile(src, []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.moveNote(n, root)
	if _, err := os.Stat(dst); err != nil {
		t.Errorf("collision moved the file anyway: %v", err)
	}
	// Moving to the folder it is already in does nothing.
	a.moveNote(n, filepath.Join(root, "sub"))
	if _, err := os.Stat(dst); err != nil {
		t.Errorf("no-op move broke the file: %v", err)
	}
}
