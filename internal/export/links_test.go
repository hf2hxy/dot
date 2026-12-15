package export

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
	"dot/internal/ink"
)

func linkedDoc() *document.Document {
	d := document.New()
	d.Pages = append(d.Pages, document.NewPage(595, 842, document.StylePlain, document.White))
	web := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 1.5,
		Points: ink.Build(ink.Rect, f32.Pt(50, 50), f32.Pt(200, 120)), Link: "https://example.com/a b"}
	jump := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 1.5,
		Points: ink.Build(ink.Rect, f32.Pt(50, 200), f32.Pt(200, 260)), Link: document.LinkToPage(d.Pages[1])}
	d.Pages[0].TopLayer().Items = []document.Item{web, jump}
	return d
}

func TestLinksBecomeClickableInPDF(t *testing.T) {
	var buf bytes.Buffer
	if err := FinalPDF(&buf, linkedDoc()); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	if !strings.Contains(s, "/URI (https://example.com/a%20b)") {
		t.Fatal("web link missing")
	}
	if !strings.Contains(s, "/Dest [") {
		t.Fatal("page link missing")
	}
	// The box at x 50–200, y 50–120 (top-down) is the clickable area.
	if !strings.Contains(s, "/Rect [49.25 721.14 200.75 792.64]") {
		t.Fatalf("link area wrong:\n%s", s[strings.Index(s, "/Annots"):][:200])
	}
}

func TestLinksSurviveOnImportedPDFNotebooks(t *testing.T) {
	// A notebook mixing an imported PDF page with dot!'s own pages.
	src := filepath.Join(t.TempDir(), "src.pdf")
	var b bytes.Buffer
	PDF(&b, document.New())
	os.WriteFile(src, b.Bytes(), 0o644)
	d := linkedDoc()
	imported := document.NewPage(595, 842, document.StylePlain, document.White)
	imported.Background = document.Background{Type: "pdf", PDFPath: src, PDFPage: 0, Color: document.White}
	d.Pages = append(d.Pages, imported)
	var buf bytes.Buffer
	if err := FinalPDF(&buf, d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "example.com") {
		t.Fatal("web link lost when the notebook has imported PDF pages")
	}
	// Page jumps don't survive PDFium rebuilding such notebooks (a known
	// limit); web links do.
}
