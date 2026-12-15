package export

import (
	"bytes"
	"image/png"
	"strings"
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
	"dot/internal/ink"
)

func TestSelectionPNGAndSVG(t *testing.T) {
	items := []document.Item{
		&document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2, Points: ink.Build(ink.Rect, f32.Pt(0, 0), f32.Pt(100, 50))},
		document.NewText(f32.Pt(10, 10), 12, document.Black, "Hi <there>"),
	}
	data, err := ItemsPNG(items, 2)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := img.At(img.Bounds().Dx()/2, img.Bounds().Dy()/2).RGBA(); a != 0 {
		t.Fatal("the inside of the box should be transparent")
	}
	if _, _, _, a := img.At(int(6*2+1), img.Bounds().Dy()/2).RGBA(); a == 0 {
		t.Fatal("the box's edge is missing")
	}
	svg, err := ItemsSVG(items)
	if err != nil {
		t.Fatal(err)
	}
	s := string(svg)
	if !strings.HasPrefix(s, "<svg") || !strings.Contains(s, "<path d=\"M") || !strings.Contains(s, "Hi &lt;there&gt;") {
		t.Fatalf("SVG missing parts:\n%.400s", s)
	}
}
