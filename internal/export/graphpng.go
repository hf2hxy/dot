package export

import (
	"bytes"
	"errors"
	"image"
	"image/png"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/op"

	"dot/internal/canvas"
	"dot/internal/document"
)

// GraphPNG renders a graph's items, drawn in a w × h pt box at the
// origin, as one PNG picture of that box, scale pixels per pt: how a 3D
// graph goes on the page, a single picture instead of a thousand tiles.
func GraphPNG(items []document.Item, w, h, scale float32) ([]byte, error) {
	if w <= 0 || h <= 0 || len(items) == 0 {
		return nil, errors.New("nothing to draw")
	}
	scale = min(scale, 8000/max(w, h)) // graphics cards cap picture sizes
	size := image.Pt(int(w*scale+0.5), int(h*scale+0.5))
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		return nil, err
	}
	defer win.Release()
	var ops op.Ops
	t := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale))).Push(&ops)
	for _, it := range items {
		canvas.DrawItem(&ops, it)
	}
	t.Pop()
	if err := win.Frame(&ops); err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
