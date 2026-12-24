package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/op"

	"dot/internal/document"
)

// Plan 85: on PDF pages annotations and printed words share the PDF's left
// origin (PDFLeftMargin). Widening the Note margin on both sides therefore
// moves neither on screen — on release and across undo/redo.
func TestNoteMarginKeepsPrintedWordsAndInkStill(t *testing.T) {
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

	// A printed word (PDF centre) and an ink point landing on it, both in
	// the PDF's own coordinates (x=0 at the PDF's left edge).
	word := f32.Pt(p.Background.PDFNativeWidth(p.Width)/2, p.Height/4)
	beforeWord, ok := k.cv.PageToScreen(0, word)
	if !ok {
		t.Fatal("no screen position for the page point")
	}
	beforeInk, _ := k.cv.PageToScreen(0, word)

	k.applyFormat(func(f *document.PageFormat) {
		if f.Background.Type == "pdf" {
			pdfW := f.W / (1 + f.Background.PDFMargin)
			f.Background.PDFMargin = 0.5
			f.W = pdfW * (1 + 0.5)
		}
	})
	frame()

	if abs32(p.Width-1500) > 0.5 || abs32(p.Background.PDFMargin-0.5) > 0.001 {
		t.Fatalf("page width %v margin %v, want 1500 / 0.5", p.Width, p.Background.PDFMargin)
	}
	if l := p.Background.PDFLeftMargin(p.Width); abs32(l-250) > 0.5 {
		t.Fatalf("left margin %v, want 250 (half of 1000*0.5)", l)
	}
	afterWord, _ := k.cv.PageToScreen(0, word)
	afterInk := afterWord
	if abs32(afterWord.X-beforeWord.X) > 0.75 {
		t.Fatalf("printed words moved on screen: x %v -> %v", beforeWord.X, afterWord.X)
	}
	if abs32(afterInk.X-beforeInk.X) > 0.75 || abs32(afterInk.X-afterWord.X) > 0.75 {
		t.Fatalf("ink drifted from the printed words: %v -> %v (word %v)", beforeInk.X, afterInk.X, afterWord.X)
	}
	// The page itself is centred: its middle sits at the view's middle.
	mid, _ := k.cv.PageToScreen(0, f32.Pt(500, p.Height/4)) // page centre in PDF coords
	if abs32(mid.X-600) > 0.75 {
		t.Fatalf("page centre at x %v after widening, want 600", mid.X)
	}

	k.undo()
	frame()
	if abs32(p.Width-1000) > 0.5 || p.Background.PDFMargin != 0 {
		t.Fatalf("undo left width %v margin %v", p.Width, p.Background.PDFMargin)
	}
	undoWord, _ := k.cv.PageToScreen(0, word)
	if abs32(undoWord.X-beforeWord.X) > 0.75 {
		t.Fatalf("undo moved the words: x %v -> %v", beforeWord.X, undoWord.X)
	}

	k.redo()
	frame()
	redoWord, _ := k.cv.PageToScreen(0, word)
	if abs32(redoWord.X-beforeWord.X) > 0.75 {
		t.Fatalf("redo moved the words: x %v -> %v", beforeWord.X, redoWord.X)
	}
}

// Plan 85: the Note margin belongs to the whole imported PDF, so the
// slider widens every PDF page in one undo step — even when the Page setup
// scope is "This page". Non-PDF pages are untouched, and no page's printed
// words or ink drift on screen.
func TestNoteMarginAppliesToWholeDocument(t *testing.T) {
	d := pdfNotebook(t)
	p0 := d.Pages[0]
	p0.Width, p0.Height = 1000, 800
	p0.Background.PDFMargin = 0
	p1 := &document.Page{Width: 800, Height: 800,
		Background: document.Background{Type: "pdf", PDFPath: "x.pdf", PDFPage: 1}}
	p2 := &document.Page{Width: 600, Height: 800,
		Background: document.Background{Type: "solid", Color: document.White}}
	d.Pages = append(d.Pages, p1, p2)

	k := newKeyApp(t, d)
	k.results, k.isPane = make(chan func(), 64), true
	k.cfg.KeepButtons = true
	k.cv.Zoom = 1
	k.allPages = false // the "This page" scope must not limit Note margin
	var ops op.Ops
	frame := func() { k.fullFrame(&ops, image.Pt(1200, 800), 1) }
	frame()
	frame()

	word0 := f32.Pt(500, 200)
	word1 := f32.Pt(400, 200)
	before0, _ := k.cv.PageToScreen(0, word0)
	before1, _ := k.cv.PageToScreen(1, word1)
	before2, _ := k.cv.PageToScreen(2, f32.Pt(300, 200))

	k.applyPDFMargin(0.5)
	frame()

	if abs32(p0.Width-1500) > 0.5 || abs32(p0.Background.PDFMargin-0.5) > 0.001 {
		t.Fatalf("page 0: width %v margin %v, want 1500 / 0.5", p0.Width, p0.Background.PDFMargin)
	}
	if abs32(p1.Width-1200) > 0.5 || abs32(p1.Background.PDFMargin-0.5) > 0.001 {
		t.Fatalf("page 1: width %v margin %v, want 1200 / 0.5", p1.Width, p1.Background.PDFMargin)
	}
	if p2.Width != 600 || p2.Background.PDFMargin != 0 {
		t.Fatalf("non-PDF page changed: width %v margin %v", p2.Width, p2.Background.PDFMargin)
	}
	after0, _ := k.cv.PageToScreen(0, word0)
	after1, _ := k.cv.PageToScreen(1, word1)
	after2, _ := k.cv.PageToScreen(2, f32.Pt(300, 200))
	if abs32(after0.X-before0.X) > 0.75 || abs32(after1.X-before1.X) > 0.75 {
		t.Fatalf("words drifted: p0 %v -> %v, p1 %v -> %v", before0.X, after0.X, before1.X, after1.X)
	}
	if abs32(after2.X-before2.X) > 0.75 {
		t.Fatalf("non-PDF page drifted: %v -> %v", before2.X, after2.X)
	}

	k.undo()
	frame()
	if abs32(p0.Width-1000) > 0.5 || abs32(p1.Width-800) > 0.5 || p0.Background.PDFMargin != 0 || p1.Background.PDFMargin != 0 {
		t.Fatalf("one undo did not restore every PDF page: p0 %v/%v, p1 %v/%v",
			p0.Width, p0.Background.PDFMargin, p1.Width, p1.Background.PDFMargin)
	}
}
