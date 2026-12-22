package document

import (
	"bytes"
	"strings"
	"testing"
)

func TestPDFDocumentDefaultsToMargin(t *testing.T) {
	d := NewPDFDocument("/tmp/a.pdf", [][2]float32{{612, 792}})
	p := d.Pages[0]
	if p.Background.PDFMargin != PDFMarginDefault {
		t.Fatalf("margin %v, want %v", p.Background.PDFMargin, PDFMarginDefault)
	}
	if want := float32(612) * (1 + PDFMarginDefault); p.Width != want {
		t.Fatalf("width %v, want %v", p.Width, want)
	}
	if n := p.Background.PDFNativeWidth(p.Width); n != 612 {
		t.Fatalf("native width %v, want 612", n)
	}
	// User, 23 Dec: the PDF is pinned to the left edge, so the printed
	// words don't move when the margin changes — the note margin is all
	// on the right.
	if l := p.Background.PDFLeftMargin(p.Width); l != 0 {
		t.Fatalf("left margin %v, want 0 (PDF pinned to the left edge)", l)
	}
	if r := p.Background.PDFRightMargin(p.Width); r != 612*PDFMarginDefault {
		t.Fatalf("right margin %v, want %v", r, 612*PDFMarginDefault)
	}
	// No margin: the page is the PDF's own size and there is no inset.
	b := Background{PDFMargin: 0}
	if b.PDFLeftMargin(612) != 0 || b.PDFRightMargin(612) != 0 || b.PDFNativeWidth(612) != 612 {
		t.Fatal("a zero margin should inset nothing")
	}
}

func TestPDFMarginRoundTripsThroughXopp(t *testing.T) {
	d := NewPDFDocument("/tmp/a.pdf", [][2]float32{{612, 792}})
	d.Pages[0].Background.PDFMargin = 0.3
	d.Pages[0].Width = 612 * 1.3
	var buf bytes.Buffer
	if err := Encode(&buf, d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `inkPdfMargin="0.3"`) {
		t.Fatalf("xopp has no inkPdfMargin: %s", buf.String())
	}
	g, err := Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if m := g.Pages[0].Background.PDFMargin; m != 0.3 {
		t.Fatalf("margin %v after load, want 0.3", m)
	}
	if w := g.Pages[0].Width; w != 612*1.3 {
		t.Fatalf("width %v after load", w)
	}
}

func TestPDFMarginAllowsFullNoteMargin(t *testing.T) {
	d := NewPDFDocument("/tmp/a.pdf", [][2]float32{{612, 792}})
	p := d.Pages[0]
	p.Background.PDFMargin = PDFMarginMax
	p.Width = 612 * (1 + PDFMarginMax)
	if n := p.Background.PDFNativeWidth(p.Width); n != 612 {
		t.Fatalf("native width %v, want 612", n)
	}
	if l := p.Background.PDFLeftMargin(p.Width); l != 0 {
		t.Fatalf("left margin %v, want 0", l)
	}
	if r := p.Background.PDFRightMargin(p.Width); r != 612 {
		t.Fatalf("right margin %v, want 612 (100 percent of the PDF width)", r)
	}
	var buf bytes.Buffer
	if err := Encode(&buf, d); err != nil {
		t.Fatal(err)
	}
	g, err := Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if m := g.Pages[0].Background.PDFMargin; m != PDFMarginMax {
		t.Fatalf("margin %v after load, want %v", m, PDFMarginMax)
	}
}
