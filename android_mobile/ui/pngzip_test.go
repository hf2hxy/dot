package ui

import (
	"archive/zip"
	"bytes"
	"image/png"
	"testing"

	"dot/internal/document"
)

// Exporting all pages as PNG gives one ZIP with a numbered PNG per page.
func TestPNGZipHasEveryPage(t *testing.T) {
	d := document.New()
	for len(d.Pages) < 3 {
		cp := *d.Pages[0]
		d.Pages = append(d.Pages, &cp)
	}
	data, n, err := pngZip(d.Pages, "Notes", 1)
	if err != nil || n != 3 {
		t.Fatalf("pngZip: n=%d err=%v", n, err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Notes page 01.png", "Notes page 02.png", "Notes page 03.png"}
	if len(zr.File) != len(want) {
		t.Fatalf("%d files in the ZIP, want %d", len(zr.File), len(want))
	}
	for i, f := range zr.File {
		if f.Name != want[i] {
			t.Fatalf("file %d is %q, want %q", i, f.Name, want[i])
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(r)
		r.Close()
		if err != nil {
			t.Fatalf("%s isn't a PNG: %v", f.Name, err)
		}
		if b := img.Bounds(); b.Dx() < 100 || b.Dy() < 100 {
			t.Fatalf("%s is only %v", f.Name, b)
		}
	}
}
