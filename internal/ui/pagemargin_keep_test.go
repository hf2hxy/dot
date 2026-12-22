package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/op"

	"dot/internal/document"
)

// Plan 03 (user, 23 Dec): the Note margin slider widens the PDF page on both
// sides, but the printed words must not drift on screen. The canvas pins
// the page's own middle on screen for the length of the drag, so the page's
// left edge moves left by half the growth and the PDF (centred on the page)
// moves back the same amount: the words stay where they were.
func TestNoteMarginKeepsPrintedWordsStill(t *testing.T) {
	d := pdfNotebook(t)
	p := d.Pages[0]
	p.Width, p.Height = 1000, 800
	p.Background.PDFMargin = 0
	k := newKeyApp(t, d)
	k.results, k.isPane = make(chan func(), 64), true
	k.cfg.KeepButtons = true
	k.cv.Zoom = 1
	var ops op.Ops
	frame := func() { k.fullFrame(&ops, image.Pt(1200, 800), 1) }
	frame()
	frame()

	at := f32.Pt(p.Background.PDFNativeWidth(p.Width)/2, p.Height/4)
	before, ok := k.cv.PageToScreen(0, at)
	if !ok {
		t.Fatal("no screen position for the page point")
	}

	k.cv.PinPDFCentre()
	k.applyFormat(func(f *document.PageFormat) {
		if f.Background.Type == "pdf" {
			pdfW := f.W / (1 + f.Background.PDFMargin)
			f.Background.PDFMargin = 0.5
			f.W = pdfW * (1 + 0.5)
		}
	})
	frame()

	if abs32(p.Width-1500) > 0.5 {
		t.Fatalf("page width %v, want 1500 (widened on both sides)", p.Width)
	}
	if l := p.Background.PDFLeftMargin(p.Width); abs32(l-250) > 0.5 {
		t.Fatalf("left margin %v, want 250 (half of 1000*0.5)", l)
	}
	if r := p.Background.PDFLeftMargin(p.Width); abs32(r-250) > 0.5 { // symmetric: right = left
		t.Fatalf("right margin %v, want 250", r)
	}
	after, _ := k.cv.PageToScreen(0, at)
	if abs32(after.X-before.X) > 0.75 {
		t.Fatalf("printed words moved on screen while dragging: x %v -> %v", before.X, after.X)
	}

	k.cv.ReleasePDFCentre()
	frame()
	mid, _ := k.cv.PageToScreen(0, f32.Pt(p.Width/2, p.Height/4))
	if abs32(mid.X-600) > 0.75 {
		t.Fatalf("page centre at x %v after release, want 600 (centred)", mid.X)
	}
}
