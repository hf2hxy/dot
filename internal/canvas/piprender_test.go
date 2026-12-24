package canvas

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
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
