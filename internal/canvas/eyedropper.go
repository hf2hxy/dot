package canvas

import (
	"fmt"
	"image"
	"image/color"
	"sync"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/document"
	"dot/internal/pdf"
)

// ---- eyedropper: take a colour from anything on the page ----

// StartPick makes the next tap on a page sample the colour there and pass
// it to done (Esc or CancelPick gives up).
func (c *Canvas) StartPick(done func(color.NRGBA)) { c.onPick = done }

func (c *Canvas) CancelPick() { c.onPick = nil }

// Picking reports whether the eyedropper is waiting for a tap.
func (c *Canvas) Picking() bool { return c.onPick != nil }

// pick finishes the eyedropper at screen position at.
func (c *Canvas) pick(at f32.Point) {
	done := c.onPick
	c.onPick = nil
	if page, pt, ok := c.pageAt(at); ok {
		done(c.colorAt(page, pt))
	}
}

// colorAt is the colour showing at pt: the topmost ink, shape fill, text
// or picture pixel there, else the paper (or its photo or PDF).
func (c *Canvas) colorAt(page *document.Page, pt f32.Point) color.NRGBA {
	opaque := func(col color.NRGBA) color.NRGBA { col.A = 255; return col }
	for li := len(page.Layers) - 1; li >= 0; li-- {
		l := page.Layers[li]
		if l.Hidden {
			continue
		}
		for i := len(l.Items) - 1; i >= 0; i-- {
			switch it := l.Items[i].(type) {
			case *document.Stroke:
				if !it.Bounds().Expand(2 / c.scale).Contains(pt) {
					continue
				}
				if hits(it, pt, max(it.Width/2, 2/c.scale)) {
					if it.Rainbow {
						for _, seg := range it.RainbowStrokes() {
							if hits(seg, pt, max(it.Width/2, 2/c.scale)) {
								return opaque(seg.Color)
							}
						}
					}
					return opaque(it.Color)
				}
				if it.Fill.A > 0 && pointInPoly(pt, it.Points) {
					return opaque(it.Fill)
				}
			case *document.RawElement:
				b, ok := document.ItemBounds(it)
				if !ok || !b.Contains(pt) {
					continue
				}
				switch it.Name {
				case "text":
					return opaque(it.Color())
				case "image":
					if img := it.Image(); img != nil {
						if px := pixelAt(img, (pt.X-b.Min.X)/(b.Max.X-b.Min.X), (pt.Y-b.Min.Y)/(b.Max.Y-b.Min.Y)); px.A > 30 {
							return opaque(px)
						}
					}
				}
			}
		}
	}
	bg := page.Background
	switch {
	case bg.Type == "pixmap" && bg.ImagePath != "":
		if img := sampleImage("img:"+bg.ImagePath, func() (image.Image, error) { return LoadBackgroundImage(bg.ImagePath) }); img != nil {
			sz := img.Bounds().Size()
			x, y, dw, dh := CoverRect(sz.X, sz.Y, page.Width, page.Height)
			px := opaque(pixelAt(img, (pt.X-x)/dw, (pt.Y-y)/dh))
			s := min(0.95, bg.Soften) // the softening veil of paper colour
			mix := func(a, b uint8) uint8 { return uint8(float32(a)*(1-s) + float32(b)*s) }
			return color.NRGBA{mix(px.R, bg.Color.R), mix(px.G, bg.Color.G), mix(px.B, bg.Color.B), 255}
		}
	case bg.Type == "pdf" && bg.PDFPath != "":
		key := fmt.Sprintf("pdf:%s#%d", bg.PDFPath, bg.PDFPage)
		if img := sampleImage(key, func() (image.Image, error) { return pdf.Render(bg.PDFPath, bg.PDFPage, 72) }); img != nil {
			return opaque(pixelAt(img, pt.X/page.Width, pt.Y/page.Height))
		}
	}
	return opaque(bg.Color)
}

// pixelAt is img's colour at (u, v), each 0–1 across the picture.
func pixelAt(img image.Image, u, v float32) color.NRGBA {
	b := img.Bounds()
	x := b.Min.X + min(b.Dx()-1, max(0, int(u*float32(b.Dx()))))
	y := b.Min.Y + min(b.Dy()-1, max(0, int(v*float32(b.Dy()))))
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

// sampled keeps the last few pictures decoded for the eyedropper, so its
// live preview doesn't decode a photo or render a PDF on every move.
var sampled = struct {
	sync.Mutex
	m map[string]image.Image
}{m: map[string]image.Image{}}

func sampleImage(key string, load func() (image.Image, error)) image.Image {
	sampled.Lock()
	defer sampled.Unlock()
	if img, ok := sampled.m[key]; ok {
		return img
	}
	img, err := load()
	if err != nil {
		img = nil
	}
	if len(sampled.m) > 4 {
		clear(sampled.m)
	}
	sampled.m[key] = img
	return img
}

// drawPickPreview shows the colour under the pointer in a loupe beside it.
func (c *Canvas) drawPickPreview(gtx layout.Context) {
	if c.onPick == nil || !c.hovering {
		return
	}
	page, pt, ok := c.pageAt(c.hover)
	if !ok {
		return
	}
	col := c.colorAt(page, pt)
	r := float32(gtx.Dp(16))
	ctr := c.hover.Add(f32.Pt(r+float32(gtx.Dp(10)), -r-float32(gtx.Dp(10))))
	var ring clip.Path
	ring.Begin(gtx.Ops)
	circle(&ring, ctr, r+3)
	paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, 255}, clip.Outline{Path: ring.End()}.Op())
	var dot clip.Path
	dot.Begin(gtx.Ops)
	circle(&dot, ctr, r)
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: dot.End()}.Op())
	var edge clip.Path
	edge.Begin(gtx.Ops)
	circle(&edge, ctr, r+3)
	paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x60}, clip.Stroke{Path: edge.End(), Width: 1}.Op())
}
