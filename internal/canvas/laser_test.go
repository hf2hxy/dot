package canvas

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/document"
	inp "dot/internal/input"
)

func TestLaserLookDefaults(t *testing.T) {
	c := &Canvas{}
	base, width, glow := c.laserLook()
	if base.R != 0xff || base.G != 0x30 || base.B != 0x40 {
		t.Fatalf("default laser colour = %v, want the original red", base)
	}
	if width != 3 || glow != 1 {
		t.Fatalf("defaults width=%v glow=%v, want 3/1", width, glow)
	}
	hold, fade := c.laserTimings()
	if hold != 500*time.Millisecond || fade != 700*time.Millisecond {
		t.Fatalf("default timings hold=%v fade=%v, want 500/700ms", hold, fade)
	}
}

func TestLaserCoreLightens(t *testing.T) {
	// A dark custom colour still produces a clearly lighter core.
	dark := color.NRGBA{0x10, 0x20, 0x40, 0xff}
	core := LaserCoreColor(dark)
	if core.R <= dark.R || core.G <= dark.G || core.B <= dark.B {
		t.Fatalf("core %v not lighter than base %v", core, dark)
	}
	if core.A != 0xff {
		t.Fatalf("core alpha %d, want opaque", core.A)
	}
}

func TestLaserDrawUsesSetColour(t *testing.T) {
	// Render a shot with a green laser and check green pixels appear
	// (and not the old red).
	const W, H = 900, 600
	win, err := headless.NewWindow(W, H)
	if err != nil {
		t.Skip(err)
	}
	defer win.Release()
	doc := document.New()
	c := New(doc, &document.History{}, inp.NewProvider(), material.NewTheme())
	c.Zoom = 1
	c.LaserColor = color.NRGBA{0x34, 0xc7, 0x59, 0xff} // green preset
	page := doc.Pages[0]
	var pts []f32.Point
	for i := 0; i <= 20; i++ {
		pts = append(pts, f32.Pt(100+float32(i)*20, 400))
	}
	c.lasers = append(c.lasers, laserStroke{page: page, pts: pts})
	now := time.Now()
	c.now = now
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
		Constraints: layout.Exact(image.Pt(W, H))}
	c.Layout(gtx)
	win.Frame(&ops)

	img := image.NewRGBA(image.Rect(0, 0, W, H))
	if err := win.Screenshot(img); err != nil {
		t.Skip(err)
	}
	green, red := 0, 0
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			R, G, B := uint8(r>>8), uint8(g>>8), uint8(b>>8)
			if G > 120 && G > R+40 && G > B+40 {
				green++
			}
			if R > 150 && R > G+60 && R > B+40 {
				red++
			}
		}
	}
	if green == 0 {
		t.Fatal("no green laser pixels drawn for a green LaserColor")
	}
	if red > green {
		t.Fatalf("red pixels %d outnumber green %d: the old hard-coded red is still used", red, green)
	}
}
