package canvas

import (
	"testing"

	"dot/internal/document"
	"dot/internal/pdf"
)

// User, 23 Dec: a note margin must not move the printed words. The PDF page's
// rect grows to the right while the PDF itself stays pinned to the page's left
// edge, so the PDF's own left edge is the page's x=0 and the note margin is
// all on the right.
func TestPDFWordsStayPutWithNoteMargin(t *testing.T) {
	path := findPDF(t, 1)
	sizes, err := pdf.PageSizes(path)
	if err != nil {
		t.Fatal(err)
	}
	doc := document.NewPDFDocument(path, sizes)
	p := doc.Pages[0]
	for _, margin := range []float32{0, 0.5, 1} {
		p.Background.PDFMargin = margin
		p.Width = sizes[0][0] * (1 + margin)
		if l := p.Background.PDFLeftMargin(p.Width); l != 0 {
			t.Fatalf("margin %v: PDFLeftMargin %v, want 0 (the printed words must not shift)", margin, l)
		}
		if r := p.Background.PDFRightMargin(p.Width); abs32(r-sizes[0][0]*margin) > 0.01 {
			t.Fatalf("margin %v: PDFRightMargin %v, want %v", margin, r, sizes[0][0]*margin)
		}
		// The PDF keeps its own width (not stretched into the wider page).
		if n := p.Background.PDFNativeWidth(p.Width); abs32(n-sizes[0][0]) > 0.01 {
			t.Fatalf("margin %v: PDFNativeWidth %v, want %v", margin, n, sizes[0][0])
		}
	}
}
