package canvas

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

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

// Plan 85: annotations share the PDF's left origin (PDFLeftMargin), so
// widening the Note margin moves neither the printed words nor the ink on
// screen. Hit testing round-trips through the same origin.
func TestPDFInkOriginMovesWithMargin(t *testing.T) {
	d := document.New()
	p := d.Pages[0]
	p.Width, p.Height = 1000, 800
	p.Background.Type = "pdf"
	p.Background.PDFMargin = 0
	c := &Canvas{Doc: d, Zoom: 1, view: image.Pt(1200, 800), scale: 1}
	gtx := layout.Context{Ops: &op.Ops{}, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	c.layoutPages()
	c.updateTransform(gtx)

	// A point in PDF coordinates: both a printed word and ink on it.
	at := f32.Pt(500, 200)
	before, _ := c.PageToScreen(0, at)
	if abs32(before.X-600) > 0.75 { // (1200-1000)/2 + 500
		t.Fatalf("before: screen x %v, want 600", before.X)
	}

	p.Background.PDFMargin = 0.5
	p.Width = 1500
	c.layoutPages()
	c.updateTransform(gtx)
	after, _ := c.PageToScreen(0, at)
	if abs32(after.X-before.X) > 0.75 {
		t.Fatalf("after: screen x %v, want %v (unchanged)", after.X, before.X)
	}
	if l := p.Background.PDFLeftMargin(p.Width); abs32(l-250) > 0.5 {
		t.Fatalf("left margin %v, want 250", l)
	}
	if got := c.local(p, after); abs32(got.X-at.X) > 0.75 || abs32(got.Y-at.Y) > 0.75 {
		t.Fatalf("local round-trip %v, want %v", got, at)
	}
	if gotPage, lp, ok := c.pageAt(after); !ok || gotPage != p || abs32(lp.X-at.X) > 0.75 || abs32(lp.Y-at.Y) > 0.75 {
		t.Fatalf("pageAt(%v) = %v, %v, %v; want %v, %v", after, gotPage, lp, ok, p, at)
	}

	// A non-PDF page has PDFLeftMargin == 0: inkOrigin == pageOrigin.
	p.Background.Type = "solid"
	p.Background.PDFMargin = 0
	if got := p.Background.PDFLeftMargin(p.Width); got != 0 {
		t.Fatalf("non-PDF page left margin %v, want 0", got)
	}
}
