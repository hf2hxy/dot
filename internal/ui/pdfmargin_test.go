package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/pdf"
)

// User, 23 Dec: a PDF page with a note margin exports as a wider page:
// the original PDF stays its own size pinned to the left edge (printed
// words don't move), and the note margin is on the right.
func TestExportPDFPageWithMargin(t *testing.T) {
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "source.pdf")
	plain := document.New()
	plain.Pages[0].Width, plain.Pages[0].Height = 480, 640
	plain.Pages[0].TopLayer().Items = append(plain.Pages[0].TopLayer().Items,
		document.NewText(f32.Pt(40, 95), 20, document.Black, "Source text"))
	var raw bytes.Buffer
	if err := export.PDF(&raw, plain); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath, raw.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	d := document.NewPDFDocument(sourcePath, [][2]float32{{480, 640}}) // 20% margin
	d.Pages[0].TopLayer().Items = append(d.Pages[0].TopLayer().Items,
		document.NewText(f32.Pt(40, 170), 22, document.Black, "Fresh annotation"))
	b, err := renderExportPDF(d, export.Original)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "export.pdf")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	sizes, err := pdf.PageSizes(path)
	if err != nil || len(sizes) != 1 {
		t.Fatalf("pages %v %v", sizes, err)
	}
	// 480 * (1 + 0.2) = 576 wide (the margin is all on the right); height
	// stays 640.
	if sizes[0][0] != 576 || sizes[0][1] != 640 {
		t.Fatalf("exported size %v, want 576 × 640", sizes[0])
	}
	// The printed text stays at the PDF's own place (pinned to the left edge,
	// no shift): its left edge is near x=40, not moved or stretched.
	img, err := pdf.Render(path, 0, 72)
	if err != nil {
		t.Fatal(err)
	}
	inkIn := func(x0, x1, y0, y1 int) bool {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if img.RGBAAt(x, y).R < 80 {
					return true
				}
			}
		}
		return false
	}
	// The printed text's left edge: ink starts around x=40 (and never at
	// x=0 or pushed right past 70 as a centred margin would).
	if inkIn(0, 34, 90, 130) {
		t.Error("printed text starts at the page edge: it was not where the PDF put it")
	}
	if !inkIn(34, 100, 90, 130) {
		t.Error("original text not at its own place (left edge ~x=40)")
	}
	if !inkIn(30, 220, 160, 205) {
		t.Error("fresh annotation missing")
	}
}
