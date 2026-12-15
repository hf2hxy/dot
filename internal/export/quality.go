package export

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"

	xdraw "golang.org/x/image/draw"
)

// Quality trades picture detail for file size. Ink, shapes and text are
// vectors and stay sharp at every quality; only pictures (pasted images
// and photo backgrounds) change.
type Quality int

const (
	Original Quality = iota // pictures as they are, lossless
	Balanced                // print resolution (150 DPI), good JPEG
	Small                   // screen resolution (100 DPI), stronger JPEG
)

// dpi is the most picture detail kept, in pixels per inch of page; 0 keeps all.
func (q Quality) dpi() float32 {
	switch q {
	case Balanced:
		return 150
	case Small:
		return 100
	}
	return 0
}

func (q Quality) jpegQuality() int {
	switch q {
	case Balanced:
		return 82
	case Small:
		return 65
	}
	return 92
}

// fit scales img down so it has at most q's DPI when drawn w × h pt.
// Pictures already that small are left alone (never scaled up).
func (q Quality) fit(img image.Image, w, h float32) image.Image {
	dpi := q.dpi()
	if dpi == 0 || w <= 0 || h <= 0 {
		return img
	}
	b := img.Bounds()
	maxW, maxH := float64(w/72*dpi), float64(h/72*dpi)
	k := min(maxW/float64(b.Dx()), maxH/float64(b.Dy()))
	if k >= 1 {
		return img
	}
	dst := image.NewNRGBA(image.Rect(0, 0, max(1, int(math.Round(float64(b.Dx())*k))), max(1, int(math.Round(float64(b.Dy())*k)))))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
	return dst
}

// opaqueJPEG encodes the colour of img, ignoring alpha (a soft mask
// carries that separately), so see-through edges keep their true colour.
func opaqueJPEG(img image.Image, quality int) []byte {
	b := img.Bounds()
	rgb := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			rgb.SetRGBA(x-b.Min.X, y-b.Min.Y, color.RGBA{c.R, c.G, c.B, 255})
		}
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, rgb, &jpeg.Options{Quality: quality})
	return buf.Bytes()
}
