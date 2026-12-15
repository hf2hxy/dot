package canvas

import (
	"testing"
	"time"

	"dot/internal/document"
	"dot/internal/pdf"
)

// A PDF page with a note margin has its text boxes shifted right by the
// left margin and scaled to the PDF's own size (not the wider page).
func TestFindBoxesShiftWithPDFMargin(t *testing.T) {
	path := findPDF(t, 1)
	sizes, err := pdf.PageSizes(path)
	if err != nil {
		t.Fatal(err)
	}
	doc := document.NewPDFDocument(path, sizes)
	doc.Pages[0].Background.PDFMargin = 0.5
	doc.Pages[0].Width = sizes[0][0] * 1.5
	c := &Canvas{Doc: doc}
	c.FindOpen()
	c.Find("dot")
	if _, total := waitFind(t, c); total != 1 {
		t.Fatalf("%d matches, want 1", total)
	}
	bs := boxesOf(t, c, 0)
	if len(bs) != 1 {
		t.Fatalf("boxes %v", bs)
	}
	// Without a margin the box starts around x=152.75..; with 50% margin
	// (25% each side, 612*0.25 = 153pt) it is shifted by 153pt.
	b := bs[0]
	if b.Min.X < 152.75+153-2 || b.Min.X > 152.75+153+2 {
		t.Fatalf("box %v not shifted by the margin", b)
	}
	if b.Max.X-b.Min.X > 40 { // not stretched by the wider page
		t.Fatalf("box %v stretched by the page width", b)
	}

	// The highlight letter boxes use the same map.
	prefetchHighlight(doc.Pages[0])
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if len(pdfLetters(doc.Pages[0])) > 0 {
			break
		}
	}
	lb := pdfLetters(doc.Pages[0])
	if len(lb) == 0 {
		t.Fatal("no highlight letter boxes")
	}
	found := false
	for _, r := range lb {
		if r.Max.X > b.Min.X && r.Min.X < b.Max.X && r.Max.Y > b.Min.Y && r.Min.Y < b.Max.Y {
			found = true
		}
	}
	if !found {
		t.Fatalf("no letter box overlaps %v in %v", b, lb)
	}
}
