package export

import (
	"image/color"

	"dot/internal/document"
)

// bigFill is the share of the page a locked fill covers to count as
// background that only wastes printer ink.
const bigFill = 0.05

// PrintFriendly is a copy of p that doesn't soak up printer ink: dark paper
// becomes white and big background fills are left out, keeping every line
// and word. Writing on dark paper is turned dark, as far from the white as
// it was from the paper. p is not changed.
func PrintFriendly(p *document.Page) *document.Page {
	cp := *p
	paper := p.Background.Color
	darkPaper := p.Background.Type == "solid" && document.IsDark(paper)
	flip := darkPaper && p.DarkGround()
	if darkPaper {
		cp.Background.Color = document.White
	}
	ink := func(c color.NRGBA, locked bool) color.NRGBA {
		if flip || darkPaper && !locked && lightness(c) > 0.85 { // white ink beside the cards of a pinboard
			return flipped(c, paper)
		}
		return c
	}
	cp.Layers = make([]*document.Layer, len(p.Layers))
	for i, l := range p.Layers {
		cl := *l
		cl.Items = make([]document.Item, len(l.Items))
		for j, it := range l.Items {
			switch s := it.(type) {
			case *document.Stroke:
				n := s.Clone()
				if s.Locked && s.FillArea() >= bigFill*p.Width*p.Height {
					n.Fill = color.NRGBA{}
					if lightness(n.Color) > 0.8 { // keep the edge visible
						n.Color = color.NRGBA{0xb8, 0xb8, 0xb8, 0xff}
					}
					n.Width = max(n.Width, 0.8)
				} else {
					if n.Tool != document.ToolHighlighter {
						n.Color = ink(n.Color, s.Locked)
					}
					if n.Fill.A > 0 {
						n.Fill = ink(n.Fill, true)
					}
				}
				it = n
			case *document.RawElement:
				if s.Name != "text" || !darkPaper {
					break
				}
				n := document.WithLock(s, document.IsLocked(s)).(*document.RawElement)
				n.SetAttr("color", document.ColorString(ink(s.Color(), document.IsLocked(s))))
				if c, ok := document.ParseColor(s.Attr("inkBg")); ok && c == paper {
					n.SetAttr("inkBg", document.ColorString(document.White))
				}
				it = n
			}
			cl.Items[j] = it
		}
		cp.Layers[i] = &cl
	}
	return &cp
}

// lightness is 0 (black) to 1 (white).
func lightness(c color.NRGBA) float32 {
	return (0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B)) / 255
}

// flipped is c, which is seen on dark paper, for white paper: what stood
// out still does, what was faint is still faint.
func flipped(c, paper color.NRGBA) color.NRGBA {
	l, lp := lightness(c), lightness(paper)
	contrast := (l - lp) / (1 - lp)
	if contrast < 0 {
		contrast = -contrast
	}
	want := 1 - min(1, contrast)
	// Grey of that lightness, with c's tint as far as it fits.
	grey, tint := want*255, want*(1-want)*4
	ch := func(x uint8) uint8 {
		return uint8(max(0, min(255, grey+(float32(x)-l*255)*tint)))
	}
	return color.NRGBA{ch(c.R), ch(c.G), ch(c.B), c.A}
}
