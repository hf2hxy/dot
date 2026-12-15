package ui

import (
	"testing"

	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/input"
	"dot/internal/settings"
)

func TestDecorateAddsHeaderDateAndNumber(t *testing.T) {
	p := document.NewPage(595, 842, document.StylePlain, document.White)
	decorate(p, "Physics", "29 Nov 2026", "3", &export.PDFTextMetrics{})
	items := p.Layers[len(p.Layers)-1].Items
	if len(items) != 3 {
		t.Fatalf("%d items", len(items))
	}
	num := items[2].(*document.RawElement)
	if num.Text() != "3" || num.Float("y") < 800 || num.Float("x") < 280 || num.Float("x") > 300 {
		t.Fatalf("page number at %v,%v", num.Float("x"), num.Float("y"))
	}
	if date := items[1].(*document.RawElement); date.Float("x") < 450 || date.Float("y") > 20 {
		t.Fatal("date should be top right")
	}
	q := document.NewPage(595, 842, document.StylePlain, document.White)
	decorate(q, "", "", "", &export.PDFTextMetrics{})
	if len(q.Layers) != 1 {
		t.Fatal("nothing asked for, nothing added")
	}
}

func TestInsertPagesGoAfterCurrentAsOneUndo(t *testing.T) {
	th := material.NewTheme()
	doc := document.New()
	doc.Pages = append(doc.Pages, document.NewPage(595, 842, document.StylePlain, document.White))
	in, hist := input.NewProvider(), &document.History{}
	a := &App{th: th, doc: doc, hist: hist, in: in, cv: canvas.New(doc, hist, in, th), cfg: settings.Default()}
	last := doc.Pages[1]
	a.insertPages([]*document.Page{document.NewPage(100, 100, document.StylePlain, document.White), document.NewPage(200, 200, document.StylePlain, document.White)})
	if len(doc.Pages) != 4 || doc.Pages[1].Width != 100 || doc.Pages[2].Width != 200 || doc.Pages[3] != last {
		t.Fatal("pages not inserted after the current one")
	}
	hist.Undo(doc)
	if len(doc.Pages) != 2 {
		t.Fatal("one undo should remove both")
	}
}
