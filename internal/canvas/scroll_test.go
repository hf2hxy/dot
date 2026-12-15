package canvas

import (
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
)

func TestScrollPageGrowsOnlyDownwards(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	a4 := document.PaperSizes[0]
	page.Width, page.Height, page.Infinite, page.Scroll = a4.W, a4.H, true, true
	page.TopLayer().Items = []document.Item{
		&document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
			Points: []f32.Point{{X: a4.W - 5, Y: a4.H * 3}, {X: a4.W - 2, Y: a4.H*3 + 40}}},
	}
	page.Touch()
	frame()
	if page.Width != a4.W {
		t.Fatalf("scroll width changed to %v", page.Width)
	}
	if page.Height < a4.H*3 {
		t.Fatalf("didn't grow downwards: height %v", page.Height)
	}
	// Height is a whole number of A4 pages so the dividers line up.
	if n := page.Height / a4.H; float32(int(n+0.5))*a4.H != page.Height {
		t.Fatalf("height %v isn't a whole number of A4 pages", page.Height)
	}
}

func TestScrollPagesHaveNoGap(t *testing.T) {
	c, frame := addPageCanvas(t)
	a4 := document.PaperSizes[0]
	p0 := document.NewPage(a4.W, a4.H, document.StyleRuled, document.White)
	p0.Infinite, p0.Scroll = true, true
	p1 := document.NewPage(a4.W, a4.H, document.StyleRuled, document.White)
	p1.Infinite, p1.Scroll = true, true
	c.Doc.Pages = []*document.Page{p0, p1}
	frame()
	if c.tops[1] != a4.H {
		t.Fatalf("second scroll page starts at %v, want %v (no gap)", c.tops[1], a4.H)
	}
}
