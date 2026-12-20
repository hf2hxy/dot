package document

import (
	"image/color"

	"gioui.org/f32"
)

// Ruling geometry follows Xournal++'s defaults; screen and PDF export
// both draw from this.
const (
	RuleSpacing = 24.0
	RuleTop     = 80.0
	MarginX     = 72.0
	GridSpacing = 14.17 // 5 mm
	RuleWidth   = 0.5
)

type Ruling struct {
	Lines     [][2]f32.Point
	LineColor color.NRGBA
	Margin    [][2]f32.Point
	Dots      []f32.Point
	DotColor  color.NRGBA
}

// IsDark reports whether c is a dark paper colour (light ruling on top).
func IsDark(c color.NRGBA) bool {
	return int(c.R)*299+int(c.G)*587+int(c.B)*114 < 128*1000
}

func (p *Page) Ruling() Ruling {
	return p.RulingIn(Rect{Max: f32.Pt(p.Width, p.Height)})
}

// RulingIn is the ruling within view (page pt): unlimited pages are far
// too big to rule all at once, so they are ruled where they're seen.
func (p *Page) RulingIn(view Rect) Ruling {
	var r Ruling
	if p.Background.Type != "solid" {
		return r
	}
	dark := IsDark(p.Background.Color)
	// Plan 51: Ruled/Lined lines are a soft grey on both papers (used to be
	// blue — the user asked for no blue). Graph keeps its grey.
	grey, rule := color.NRGBA{0xbd, 0xbd, 0xbd, 0xff}, color.NRGBA{0xbd, 0xbd, 0xbd, 0xff}
	if dark {
		grey, rule = color.NRGBA{0x40, 0x40, 0x40, 0xff}, color.NRGBA{0x6a, 0x6a, 0x6e, 0xff}
	}
	w, h := p.Width, p.Height
	x0, y0 := max(0, view.Min.X), max(0, view.Min.Y)
	x1, y1 := min(w, view.Max.X), min(h, view.Max.Y)
	// first is the first line (start + k·step) at or after v.
	first := func(start, step, v float32) float32 {
		if v <= start {
			return start
		}
		return start + float32(int((v-start)/step+0.999))*step
	}
	switch p.Background.Style {
	case StyleRuled, StyleLined:
		r.LineColor = rule
		for y := first(RuleTop, RuleSpacing, y0); y < y1; y += RuleSpacing {
			r.Lines = append(r.Lines, [2]f32.Point{{X: x0, Y: y}, {X: x1, Y: y}})
		}
		if p.Background.Style == StyleLined && MarginX >= x0 && MarginX <= x1 {
			r.Margin = [][2]f32.Point{{{X: MarginX, Y: y0}, {X: MarginX, Y: y1}}}
		}
	case StyleGraph:
		r.LineColor = grey
		for x := first(GridSpacing, GridSpacing, x0); x < x1; x += GridSpacing {
			r.Lines = append(r.Lines, [2]f32.Point{{X: x, Y: y0}, {X: x, Y: y1}})
		}
		for y := first(GridSpacing, GridSpacing, y0); y < y1; y += GridSpacing {
			r.Lines = append(r.Lines, [2]f32.Point{{X: x0, Y: y}, {X: x1, Y: y}})
		}
	case StyleDotted:
		r.DotColor = color.NRGBA{0x80, 0x80, 0x80, 0xff}
		if dark {
			// A light grey dot, faint on any dark paper.
			mix := func(v uint8) uint8 { return uint8(int(v) + (0xff-int(v))*3/10) }
			c := p.Background.Color
			r.DotColor = color.NRGBA{mix(c.R), mix(c.G), mix(c.B), 0xff}
		}
		for y := first(GridSpacing, GridSpacing, y0); y < y1; y += GridSpacing {
			for x := first(GridSpacing, GridSpacing, x0); x < x1; x += GridSpacing {
				r.Dots = append(r.Dots, f32.Pt(x, y))
			}
		}
	}
	return r
}

var MarginColor = color.NRGBA{0xff, 0x00, 0x80, 0xff}
