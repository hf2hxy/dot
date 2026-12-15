package canvas

import (
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// testGtx is a layout context at 1 px per dp, so Dp(n) == n.
func testGtx() layout.Context {
	return layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
}

func TestPenDotImageHasSeeThroughGlow(t *testing.T) {
	red := color.NRGBA{0xd0, 0x20, 0x20, 0xff}
	d := penDot{r: 6, halo: 6 * 2.6, col: red, ring: color.NRGBA{0xff, 0xff, 0xff, 0xd0}}
	img := d.image()
	n := img.Bounds().Dx()
	if n != img.Bounds().Dy() || n < 20 {
		t.Fatalf("image is %d × %d", n, img.Bounds().Dy())
	}
	mid := n / 2
	// The centre is the solid core: mostly opaque, in the ink colour.
	c := img.NRGBAAt(mid, mid)
	if c.A < 180 || c.A > 255 {
		t.Fatalf("core alpha %d, want about 200", c.A)
	}
	if c.R != red.R || c.G != red.G || c.B != red.B {
		t.Fatalf("core colour %v, want the pen colour %v", c, red)
	}
	// A little out from the core: the glow, see-through, in the ink colour.
	g := img.NRGBAAt(mid+int(d.r*1.6), mid)
	if g.A == 0 {
		t.Fatal("no glow beside the core")
	}
	if g.A >= c.A {
		t.Fatalf("glow alpha %d should be fainter than the core %d", g.A, c.A)
	}
	if g.R != red.R || g.B != red.B {
		t.Fatalf("glow colour %v, want the pen colour %v", g, red)
	}
	// Far from the centre the glow has faded to nothing.
	if e := img.NRGBAAt(0, 0); e.A != 0 {
		t.Fatalf("corner alpha %d, want 0", e.A)
	}
	// The outer glow is much fainter than near the core.
	far := img.NRGBAAt(mid+int(d.halo*0.9), mid)
	if far.A >= g.A {
		t.Fatalf("glow doesn't fade: %d near, %d far", g.A, far.A)
	}
}

func TestPenDotWithoutGlowHasNoHalo(t *testing.T) {
	d := penDot{r: 6, col: color.NRGBA{0x20, 0x40, 0xd0, 0xff}, ring: color.NRGBA{0xff, 0xff, 0xff, 0xd0}}
	img := d.image()
	// Without a halo the image is just the core and its ring.
	if n := img.Bounds().Dx(); n > 2*int(d.r)+6 {
		t.Fatalf("no-glow image is %d px across", n)
	}
	mid := img.Bounds().Dx() / 2
	if g := img.NRGBAAt(mid+int(d.r)+3, mid); g.A != 0 {
		t.Fatalf("alpha %d beyond the ring without a glow", g.A)
	}
}

func TestPenDotFollowsTheInkColour(t *testing.T) {
	c := &Canvas{PenDotGlow: true}
	c.Tool, c.PenColor = Pen, color.NRGBA{0x10, 0x80, 0x30, 0xff}
	if d := c.penDot(testGtx()); d.col != c.PenColor || d.halo <= d.r {
		t.Fatalf("pen dot: colour %v, r %v halo %v", d.col, d.r, d.halo)
	}
	// The highlighter's dot takes the highlighter colour.
	c.Tool, c.HighlighterColor = Highlighter, color.NRGBA{0xff, 0x20, 0x20, 0x7f}
	if d := c.penDot(testGtx()); d.col.R != 0xff || d.col.G != 0x20 || d.col.A != 0xff {
		t.Fatalf("highlighter dot: %v", d.col)
	}
	// PenCrosshair and other tools get no dot at all.
	c.Tool, c.PenCrosshair = Pen, true
	if d := c.penDot(testGtx()); d.r != 0 {
		t.Fatal("a dot with PenCrosshair on")
	}
	c.PenCrosshair, c.Tool = false, Eraser
	if d := c.penDot(testGtx()); d.r != 0 {
		t.Fatal("a dot for the eraser")
	}
}

func TestPenDotSizeSettingAndGlowSwitch(t *testing.T) {
	c := &Canvas{Tool: Pen, PenColor: color.NRGBA{0, 0, 0, 0xff}, PenDotGlow: true}
	// Default size (0 in the setting) is the 3 dp core.
	if d := c.penDot(testGtx()); d.r != 3 {
		t.Fatalf("default radius %v px at 1 px/dp", d.r)
	}
	if d := c.penDot(testGtx()); d.halo <= d.r {
		t.Fatal("no glow by default")
	}
	c.PenDotSize = 5
	if d := c.penDot(testGtx()); d.r != 5 {
		t.Fatalf("radius %v, want 5", d.r)
	}
	c.PenDotSize, c.PenDotGlow = 3, false
	if d := c.penDot(testGtx()); d.halo != 0 {
		t.Fatalf("halo %v with the glow off", d.halo)
	}
}
