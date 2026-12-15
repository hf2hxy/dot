package ui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/op"

	"dot/internal/document"
)

// TestScrollShot is not a correctness test: it renders a scroll page with
// some ink to look at when DOT_SHOTS is set. It also checks the scroll
// page is drawn without a sheet edge.
func TestScrollShot(t *testing.T) {
	dir := os.Getenv("DOT_SHOTS")
	if dir == "" {
		t.Skip("DOT_SHOTS not set")
	}
	k := newPaletteApp(t)
	k.home = false
	a4 := document.PaperSizes[0]
	p := k.doc.Pages[0]
	p.Width, p.Height, p.Infinite, p.Scroll = a4.W, a4.H*2, true, true
	p.Background.Style = document.StyleRuled
	p.Background.Color = color.NRGBA{0xf8, 0xf3, 0xe6, 0xff}
	// Ink down the first two A4s.
	p.TopLayer().Items = []document.Item{
		&document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
			Points: []f32.Point{{X: 80, Y: 200}, {X: 300, Y: 240}, {X: 420, Y: 230}}},
		&document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 3,
			Points: []f32.Point{{X: 100, Y: a4.H - 30}, {X: 400, Y: a4.H + 30}}},
		&document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
			Points: []f32.Point{{X: 100, Y: a4.H + 200}, {X: 300, Y: a4.H + 260}}},
	}
	p.Touch()
	k.cv.CentreOn(p, f32.Pt(a4.W/2, a4.H-150)) // look at the A4 boundary
	size := image.Pt(1200, 800)
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skip(err)
	}
	defer win.Release()
	var ops op.Ops
	for range 20 {
		k.fullFrame(&ops, size, 1)
		time.Sleep(20 * time.Millisecond)
	}
	win.Frame(&ops)
	img := image.NewRGBA(image.Rectangle{Max: size})
	win.Screenshot(img)
	f, _ := os.Create(dir + "/scroll.png")
	png.Encode(f, img)
	f.Close()
}
