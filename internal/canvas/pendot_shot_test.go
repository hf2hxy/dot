package canvas

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

// TestPenDotShot writes pen-dot images (with and without glow, on a
// typographic background) to DOT_SHOTS to look at. Skipped otherwise.
func TestPenDotShot(t *testing.T) {
	dir := os.Getenv("DOT_SHOTS")
	if dir == "" {
		t.Skip("DOT_SHOTS not set")
	}
	red := color.NRGBA{0xd6, 0x26, 0x2a, 0xff}
	blue := color.NRGBA{0x25, 0x6a, 0xd0, 0xff}
	dots := []penDot{
		{r: 6, halo: 6 * 2.6, col: red, ring: color.NRGBA{0xff, 0xff, 0xff, 0xd0}},
		{r: 6, halo: 6 * 2.6, col: blue, ring: color.NRGBA{0xff, 0xff, 0xff, 0xd0}},
		{r: 6, col: red, ring: color.NRGBA{0xff, 0xff, 0xff, 0xd0}}, // no glow
	}
	// A canvas with "text-like" bars behind the dots: the glow must let them show.
	const cell = 90
	out := image.NewNRGBA(image.Rect(0, 0, cell*len(dots), cell))
	for y := 0; y < 92; y++ {
		for x := 0; x < out.Bounds().Dx(); x++ {
			out.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
		}
	}
	for x := 0; x < out.Bounds().Dx(); x++ { // dark "text" lines every 10px
		if (x/3)%4 != 3 {
			for k := 20; k < 34; k++ {
				out.SetNRGBA(x, cell/2-8+k%14, color.NRGBA{30, 30, 40, 255})
			}
		}
	}
	for i, d := range dots {
		img := d.image()
		b := img.Bounds()
		off := image.Pt(cell*i+cell/2-b.Dx()/2, cell/2-b.Dy()/2)
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				c := img.NRGBAAt(x, y)
				if c.A == 0 {
					continue
				}
				bg := out.NRGBAAt(off.X+x, off.Y+y)
				a := float32(c.A) / 255
				blend := func(f, k uint8) uint8 { return uint8(float32(f)*a + float32(k)*(1-a) + 0.5) }
				out.SetNRGBA(off.X+x, off.Y+y, color.NRGBA{blend(c.R, bg.R), blend(c.G, bg.G), blend(c.B, bg.B), 255})
			}
		}
	}
	// enlarge 3× so it's easy to look at
	big := image.NewNRGBA(image.Rect(0, 0, out.Bounds().Dx()*3, out.Bounds().Dy()*3))
	for y := 0; y < big.Bounds().Dy(); y++ {
		for x := 0; x < big.Bounds().Dx(); x++ {
			big.SetNRGBA(x, y, out.NRGBAAt(x/3, y/3))
		}
	}
	f, err := os.Create(dir + "/pendot.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, big); err != nil {
		t.Fatal(err)
	}
}
