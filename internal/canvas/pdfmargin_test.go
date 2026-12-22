package canvas

import (
	"testing"
	"time"

	"dot/internal/document"
	"dot/internal/pdf"
)

// User, 23 Dec: a note margin never moves the printed words. A PDF page
// with a margin keeps its text boxes where they are (pinned to the left
// edge) and scales them to the PDF's own size, not the wider page; the
// note margin is all on the right.
func TestFindBoxesStayWithPDFMargin(t *testing.T) {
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
	// Without a margin the box starts around x=152.75..; with a note margin
	// it must stay there (not be shifted right, not be stretched).
	b := bs[0]
	if b.Min.X < 152.75-2 || b.Min.X > 152.75+2 {
		t.Fatalf("box %v moved with the margin (want x≈152.75)", b)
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
