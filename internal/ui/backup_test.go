package ui

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestBackup(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "Uni"), 0o755)
	os.MkdirAll(filepath.Join(dir, ".hidden"), 0o755)
	want := map[string]string{"A.dott": "one", "Uni/B.xopp": "two"}
	for p, s := range want {
		os.WriteFile(filepath.Join(dir, p), []byte(s), 0o644)
	}
	os.WriteFile(filepath.Join(dir, ".hidden", "x"), []byte("no"), 0o644)
	os.WriteFile(filepath.Join(dir, ".DS_Store"), []byte("no"), 0o644)
	files, size, err := backupFiles(dir)
	if err != nil || len(files) != 2 || size != 6 {
		t.Fatal(files, size, err)
	}
	var b bytes.Buffer
	if err := writeBackup(&b, dir, files); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil || len(z.File) != 2 {
		t.Fatal(err, len(z.File))
	}
	for _, f := range z.File {
		r, _ := f.Open()
		s, err := io.ReadAll(r)
		if err != nil || want[f.Name] != string(s) {
			t.Errorf("%s: %q %v", f.Name, s, err)
		}
	}
}
