package canvas

import (
	"gioui.org/f32"
	"gioui.org/layout"

	"dot/internal/document"
)

// room is how close (pt) content may come to an unlimited page's right or
// bottom edge before the page grows: always more than a screen's worth.
const room = 3000

// ceilA4 rounds h up to a whole number of A4 heights (at least one).
func ceilA4(h float32) float32 {
	a4 := document.A4Height
	n := float32(int((h + a4 - 1) / a4))
	if n < 1 {
		n = 1
	}
	return n * a4
}

type pagePoint struct {
	page *document.Page
	pt   f32.Point
}

// growUnlimited enlarges unlimited pages whose content nears the right or
// bottom edge, so there's always space to carry on. Growing doesn't move
// anything already drawn, and the view stays where it is.
//
// A scroll page grows downwards only: its width stays fixed (a sheet of
// paper's width) and its height is rounded up to a whole number of A4
// heights, so its A4 divider lines line up from one page to the next.
func (c *Canvas) growUnlimited() {
	oldW := c.contentW
	grew := false
	for _, p := range c.Doc.Pages {
		if !p.Infinite || c.grown[p] == p.Version {
			continue
		}
		if b, ok := p.ContentBounds(); ok {
			if !p.Scroll && b.Max.X+room > p.Width {
				p.Width, grew = b.Max.X+2*room, true
			}
			if b.Max.Y+room > p.Height {
				h := b.Max.Y + 2*room
				if p.Scroll { // whole A4 heights so the dividers stay aligned
					h = ceilA4(h)
				}
				p.Height, grew = h, true
			}
		}
		c.grown[p] = p.Version
	}
	if grew {
		c.layoutPages()
		// Pages are centred across the widest one: keep the view still.
		c.pan.X -= (c.contentW - oldW) * c.scale / 2
	}
}

// CentreOn brings pt on page p to the middle of the view.
func (c *Canvas) CentreOn(p *document.Page, pt f32.Point) {
	c.centreOn = &pagePoint{p, pt}
}

func (c *Canvas) applyCentre(gtx layout.Context) {
	if c.centreOn == nil || c.pageIndex(c.centreOn.page) < 0 {
		c.centreOn = nil
		return
	}
	s := c.toScreen(c.centreOn.page, c.centreOn.pt)
	c.pan = c.pan.Add(s.Sub(c.center()))
	c.centreOn = nil
	c.updateTransform(gtx)
}

// unlimitedHome is where to look on an unlimited page: the top of its
// content, or its middle when empty. A scroll page starts at its top
// (the first A4) whether or not there is content there yet.
func unlimitedHome(p *document.Page) f32.Point {
	if p.Scroll {
		if b, ok := p.ContentBounds(); ok && b.Min.Y < p.Height {
			return f32.Pt(p.Width/2, b.Min.Y+250)
		}
		return f32.Pt(p.Width/2, 250)
	}
	if b, ok := p.ContentBounds(); ok {
		return f32.Pt((b.Min.X+b.Max.X)/2, b.Min.Y+250)
	}
	return f32.Pt(p.Width/2, p.Height/2)
}
