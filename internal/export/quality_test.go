package export

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
	"dot/internal/pdf"
)

// photoDoc is one page holding a photo-sized (2400×1600) picture drawn
// 300×200 pt, plus some ink.
func photoDoc(t *testing.T) *document.Document {
	img := image.NewNRGBA(image.Rect(0, 0, 2400, 1600))
	for y := range 1600 {
		for x := range 2400 { // smooth gradients with fine detail, like a photo
			img.SetNRGBA(x, y, color.NRGBA{uint8(x / 10), uint8(y / 7), uint8((x*y)>>9 + x%7), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	el := &document.RawElement{Name: "image", Inner: base64.StdEncoding.EncodeToString(buf.Bytes())}
	for k, v := range map[string]string{"left": "50", "top": "60", "right": "350", "bottom": "260"} {
		el.SetAttr(k, v)
	}
	d := document.New()
	d.Pages[0].TopLayer().Items = []document.Item{el,
		&document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2, Points: []f32.Point{{X: 50, Y: 300}, {X: 300, Y: 320}}}}
	return d
}

func TestQualityShrinksPicturesAndStillOpens(t *testing.T) {
	d := photoDoc(t)
	sizes := map[Quality]int{}
	for _, q := range []Quality{Original, Balanced, Small} {
		var buf bytes.Buffer
		if err := FinalPDFQuality(&buf, d, q); err != nil {
			t.Fatal(err)
		}
		sizes[q] = buf.Len()
		path := filepath.Join(t.TempDir(), "out.pdf")
		os.WriteFile(path, buf.Bytes(), 0o644)
		img, err := pdf.Render(path, 0, 72)
		if err != nil {
			t.Fatalf("quality %d: PDF doesn't open: %v", q, err)
		}
		// The picture is there: its middle isn't the white paper.
		if c := img.RGBAAt(200, 160); c.R > 240 && c.G > 240 && c.B > 240 {
			t.Fatalf("quality %d: picture missing", q)
		}
	}
	t.Logf("original %d KB, balanced %d KB, small %d KB", sizes[Original]/1000, sizes[Balanced]/1000, sizes[Small]/1000)
	if !(sizes[Small] < sizes[Balanced] && sizes[Balanced]*4 < sizes[Original]) {
		t.Fatalf("sizes don't shrink enough: %v", sizes)
	}
}
