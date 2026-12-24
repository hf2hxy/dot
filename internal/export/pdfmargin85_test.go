package export

import (
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
	"dot/internal/pdf"
)

// Plan 85: pdf.Merge shifts the printed PDF page right by LeftMargin; the
// overlay (annotations) must get the same shift so ink stays on its word.
func TestShiftOverlayXAllItemTypes(t *testing.T) {
	ov := pdf.Overlay{
		LeftMargin: 250,
		Fills:      []pdf.Fill{{Paths: [][][2]float32{{{10, 20}, {30, 40}}}}},
		Lines:      []pdf.Line{{Points: [][2]float32{{5, 6}, {7, 8}}}},
		Texts:      []pdf.Text{{X: 12, Y: 34, Centre: [2]float32{12, 34}}},
		Images:     []pdf.Image{{Box: [4]float32{1, 2, 51, 52}}},
	}
	shiftOverlayX(&ov, ov.LeftMargin)
	if got := ov.Fills[0].Paths[0][0][0]; got != 260 {
		t.Fatalf("fill x %v, want 260", got)
	}
	if got := ov.Lines[0].Points[0][0]; got != 255 {
		t.Fatalf("line x %v, want 255", got)
	}
	if got := ov.Texts[0].X; got != 262 {
		t.Fatalf("text x %v, want 262", got)
	}
	if got := ov.Texts[0].Centre[0]; got != 262 {
		t.Fatalf("text centre x %v, want 262", got)
	}
	if got := ov.Images[0].Box; got[0] != 251 || got[2] != 301 {
		t.Fatalf("image box %v, want [251 2 301 52]", got)
	}
}

func TestOverlayShiftsInkByPDFLeftMargin(t *testing.T) {
	d := document.New()
	p := d.Pages[0]
	p.Background.Type = "pdf"
	p.Background.PDFMargin = 0.5
	p.Width = 1000 * 1.5
	p.TopLayer().Items = append(p.TopLayer().Items,
		&document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
			Points: []f32.Point{f32.Pt(10, 20), f32.Pt(30, 40)}, Widths: []float32{1, 1}},
	)
	ov := overlay(p, Quality(0), nil)
	if ov.LeftMargin != 250 {
		t.Fatalf("overlay left margin %v, want 250", ov.LeftMargin)
	}
	if len(ov.Lines) == 0 {
		t.Fatal("no overlay lines")
	}
	if got := ov.Lines[0].Points[0][0]; got != 260 {
		t.Fatalf("overlay line x %v, want 260 (10 + PDFLeftMargin)", got)
	}
}
