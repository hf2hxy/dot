package canvas

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/text"

	"dot/internal/document"
)

// pipRenderTest renders the area r of p through the floating-window path.
func pipRenderTest(t *testing.T, p *document.Page, r document.Rect) (*image.RGBA, image.Point) {
	t.Helper()
	job := pipJob{key: p, snap: p, rect: r, ver: p.Version, pxPer: 2}
	var win *headless.Window
	var sz image.Point
	out, got := pipRender(&win, &sz, text.NewShaper(text.WithCollection(collection())), job)
	if out == nil {
		t.Fatalf("pipRender returned nil")
	}
	return out, got
}

// Plan 78 follow-up (user, 25 Dec): the floating-window snapshot must show
// picture items on the page, not just the paper (a picture used to be lost
// because the area offset was folded into the scale and fell off-window).
func TestPipRenderShowsPictureItem(t *testing.T) {
	p := &document.Page{Width: 400, Height: 300,
		Background: document.Background{Type: "solid", Color: document.White}}
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < 16; i++ {
		img.SetNRGBA(i%4, i/4, color.NRGBA{10, 40, 200, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	pic := &document.RawElement{Name: "image", Inner: base64.StdEncoding.EncodeToString(buf.Bytes())}
	for k, v := range map[string]string{"left": "100", "top": "80", "right": "200", "bottom": "160"} {
		pic.SetAttr(k, v)
	}
	p.TopLayer().Items = []document.Item{pic}

	out, sz := pipRenderTest(t, p, document.Rect{Min: f32.Pt(80, 60), Max: f32.Pt(240, 200)})
	if sz.X != 320 || sz.Y != 280 {
		t.Fatalf("rendered size %v, want 320×280", sz)
	}
	// Page point (160,87) is 80×27 pt inside the area; at 2 px/pt that is
	// pixel (160,54) — it lies inside the picture (100..200 × 80..160).
	px := out.RGBAAt(160, 54)
	if px.R != 10 || px.G != 40 || px.B != 200 {
		t.Fatalf("picture pixel = %v, want (10,40,200)", px)
	}
	// A point outside the picture is bare paper.
	if paper := out.RGBAAt(8, 8); paper.R != 255 || paper.G != 255 || paper.B != 255 {
		t.Fatalf("outside the picture = %v, want paper white", paper)
	}
}

// A stroke drawn in the area is in the snapshot too.
func TestPipRenderShowsStroke(t *testing.T) {
	p := &document.Page{Width: 400, Height: 300,
		Background: document.Background{Type: "solid", Color: document.White}}
	p.TopLayer().Items = []document.Item{&document.Stroke{
		Tool: document.ToolPen, Width: 10, Color: color.NRGBA{255, 0, 0, 255},
		Points: []f32.Point{{X: 120, Y: 100}, {X: 220, Y: 100}},
	}}
	out, _ := pipRenderTest(t, p, document.Rect{Min: f32.Pt(80, 60), Max: f32.Pt(240, 200)})
	// The stroke runs through page (170,100) -> pixel (180, 80).
	found := false
	for dy := -6; dy <= 6 && !found; dy++ {
		for dx := -6; dx <= 6; dx++ {
			px := out.RGBAAt(180+dx, 80+dy)
			if px.R > 180 && px.G < 80 && px.B < 80 {
				found = true
				break
			}
		}
	}
	if !found {
		px := out.RGBAAt(180, 80)
		t.Fatalf("no red stroke in the snapshot near (180,80): pixel %v", px)
	}
}

// textPDF writes a one-page (612×792 pt) PDF with "Hello dot search" at
// (100, 700) in 20 pt Helvetica (PDF space, y up = 92 pt from the top).
func textPDF(t *testing.T) string {
	t.Helper()
	content := "BT /F1 40 Tf 100 700 Td (Hello) Tj ET"
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	path := filepath.Join(t.TempDir(), "text.pdf")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// Plan 90: a floating snapshot of a PDF page must show the printed PDF (not
// the bare white paper). The PDF printing is not an item — it is a rendered
// page image the canvas requests through syncPDFs; pip renders off that path
// and used to get an empty cache. The PDF image must be rendered on demand.
func TestPipRenderShowsPDFPage(t *testing.T) {
	pdfs.Lock()
	pdfs.m = map[pdfKey]*pdfEntry{}
	pdfs.Unlock()
	t.Cleanup(func() {
		pdfs.Lock()
		pdfs.m = map[pdfKey]*pdfEntry{}
		pdfs.Unlock()
	})

	path := textPDF(t)
	bg := document.Background{Type: "pdf", Color: document.White, PDFPath: path, PDFPage: 0, PDFMargin: document.PDFMarginDefault}
	p := &document.Page{Width: 612 * (1 + document.PDFMarginDefault), Height: 792, Background: bg}

	// The whole page, at 2 px/pt: the "Hello" text must leave dark pixels.
	out, sz := pipRenderTest(t, p, document.Rect{Min: f32.Pt(0, 0), Max: f32.Pt(p.Width, p.Height)})
	if abs32(float32(sz.X)-p.Width*2) > 2 || abs32(float32(sz.Y)-1584) > 2 {
		t.Fatalf("rendered size %v, want about %v", sz, image.Pt(int(p.Width*2), 1584))
	}
	dark := 0
	for y := 0; y < out.Bounds().Dy(); y++ {
		for x := 0; x < out.Bounds().Dx(); x++ {
			if px := out.RGBAAt(x, y); px.R < 128 && px.G < 128 && px.B < 128 {
				dark++
			}
		}
	}
	if dark == 0 {
		t.Fatal("PDF snapshot is blank: no dark pixel from the printed text")
	}
}

// Plan 90 (coordinates): a Shift-drag lasso rectangle is in page ITEM
// coordinates (plan 85: x=0 at the PDF's left edge, PDFLeftMargin in from
// the paper's left). The snapshot renders in page-origin coordinates, so the
// rectangle must be put back on the page origin before rendering, or the
// pick is PDFLeftMargin off — a left-half pick lands on blank paper and a
// right-half pick shows the page's left side.
func TestPipRenderPDFPickLandsInWindow(t *testing.T) {
	path := textPDF(t)
	bg := document.Background{Type: "pdf", Color: document.White, PDFPath: path, PDFPage: 0, PDFMargin: document.PDFMarginDefault}
	p := &document.Page{Width: 612 * (1 + document.PDFMarginDefault), Height: 792, Background: bg}
	left := bg.PDFLeftMargin(p.Width)

	// The printed text "Hello" sits at PDF (100, 700) up, i.e. page x
	// left+100.., top 92 pt. Frame a selection around it the way the user
	// does: the lasso is in item coordinates, so x is (page x - left).
	r := document.Rect{Min: f32.Pt(left+100, 55), Max: f32.Pt(left+250, 130)}
	out, _ := pipRenderTest(t, p, r)
	// The text must appear INSIDE the window, not pushed off to the left:
	// count dark pixels in the left half vs the right half of the frame.
	darkLeft, darkRight := 0, 0
	mid := out.Bounds().Dx() / 2
	for y := 0; y < out.Bounds().Dy(); y++ {
		for x := 0; x < out.Bounds().Dx(); x++ {
			if px := out.RGBAAt(x, y); px.R < 128 && px.G < 128 && px.B < 128 {
				if x < mid {
					darkLeft++
				} else {
					darkRight++
				}
			}
		}
	}
	if darkLeft+darkRight == 0 {
		t.Fatal("item-coordinate pick around the printed text renders a blank snapshot (PDFLeftMargin offset)")
	}
	// The word starts at the very left of the frame; without the offset it
	// would start ~left px to the left of the window (i.e. nowhere).
	if darkRight == 0 {
		t.Fatalf("all ink in the far-left half (left=%d right=%d): pick is offset by PDFLeftMargin", darkLeft, darkRight)
	}
}
