package canvas

import (
	"image/color"
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
)

// Plan 55: RecolorPageText flips black/white text on a page the same way
// the pen flips (dark text on dark paper → white; light text on light paper
// → dark), leaves coloured text and locked text alone.
func TestRecolorPageText(t *testing.T) {
	black := color.NRGBA{0x10, 0x10, 0x10, 0xff}
	white := color.NRGBA{0xff, 0xff, 0xff, 0xff}
	red := color.NRGBA{0xe5, 0x39, 0x35, 0xff}
	mk := func(c color.NRGBA, s string) *document.RawElement {
		e := &document.RawElement{Name: "text"}
		e.SetAttr("color", document.ColorString(c))
		e.SetText(s)
		return e
	}
	doc := document.New()
	p := doc.Pages[0]
	p.TopLayer().Items = []document.Item{mk(black, "b"), mk(white, "w"), mk(red, "r")}

	// Light page: white → dark; black/red unchanged.
	p.Background.Color = color.NRGBA{0xf8, 0xf3, 0xe6, 0xff}
	b := RecolorPageText(p)
	if len(b) != 1 {
		t.Fatalf("light page: %d flips, want 1", len(b))
	}
	b.Apply(doc)
	got := func(s string) color.NRGBA {
		for _, it := range p.TopLayer().Items {
			if e, ok := it.(*document.RawElement); ok && e.Text() == s {
				return e.Color()
			}
		}
		t.Fatalf("text %q gone", s)
		return color.NRGBA{}
	}
	if got("w") != black || got("b") != black || got("r") != red {
		t.Fatalf("light: b=%v w=%v r=%v", got("b"), got("w"), got("r"))
	}

	// Dark page: after the light step the black text is now dark-on-dark and
	// the red is untouched; the previously-flipped white text is read as dark
	// too. Flipping on dark paper turns black → white (the dark text that was
	// there), red unchanged.
	p.Background.Color = color.NRGBA{0x1b, 0x1b, 0x1e, 0xff}
	b = RecolorPageText(p)
	if len(b) == 0 {
		t.Fatal("dark page: nothing flipped")
	}
	b.Apply(doc)
	if got("b") != white {
		t.Fatalf("dark: b=%v, want white", got("b"))
	}
	if got("r") != red {
		t.Fatalf("dark: red changed to %v", got("r"))
	}

	// A fresh light page flips white text back to dark.
	doc2 := document.New()
	p2 := doc2.Pages[0]
	p2.Background.Color = color.NRGBA{0xff, 0xff, 0xff, 0xff}
	p2.TopLayer().Items = []document.Item{mk(white, "w")}
	b = RecolorPageText(p2)
	if len(b) != 1 {
		t.Fatalf("white page: %d flips, want 1", len(b))
	}
	b.Apply(doc2)
	if c := p2.TopLayer().Items[0].(*document.RawElement).Color(); c != black {
		t.Fatalf("white page: w=%v, want dark", c)
	}
	// A fresh dark page flips black text to white.
	doc3 := document.New()
	p3 := doc3.Pages[0]
	p3.Background.Color = color.NRGBA{0x1b, 0x1b, 0x1e, 0xff}
	p3.TopLayer().Items = []document.Item{mk(black, "b")}
	b = RecolorPageText(p3)
	if len(b) != 1 {
		t.Fatalf("dark page: %d flips, want 1", len(b))
	}
	b.Apply(doc3)
	if c := p3.TopLayer().Items[0].(*document.RawElement).Color(); c != white {
		t.Fatalf("dark page: b=%v, want white", c)
	}
}

// Plan 55 follow-up: handwritten strokes follow the same rule as the pen and
// text: black ink turns white on dark paper, white ink turns dark on light
// paper; coloured ink, locked ink and rainbow strokes keep their colour; a
// filled stroke's fill flips with its outline.
func TestRecolorPageStrokes(t *testing.T) {
	black := color.NRGBA{0x10, 0x10, 0x10, 0xff}
	white := color.NRGBA{0xff, 0xff, 0xff, 0xff}
	red := color.NRGBA{0xe5, 0x39, 0x35, 0xff}
	stroke := func(c color.NRGBA) *document.Stroke {
		return &document.Stroke{Tool: document.ToolPen, Color: c, Width: 2,
			Points: []f32.Point{{X: 10, Y: 10}, {X: 50, Y: 40}}}
	}
	mb := stroke(black)
	mw := stroke(white)
	mr := stroke(red)
	ml := stroke(black)
	ml.Locked = true
	mrb := stroke(black)
	mrb.Rainbow = true
	mf := stroke(black)
	mf.Fill = black
	doc := document.New()
	p := doc.Pages[0]
	p.TopLayer().Items = []document.Item{mb, mw, mr, ml, mrb, mf}

	// Light paper: white ink → dark; black/red/locked/rainbow unchanged.
	p.Background.Color = color.NRGBA{0xff, 0xff, 0xff, 0xff}
	b := RecolorPageText(p)
	if len(b) != 1 {
		t.Fatalf("light paper: %d flips, want 1 (only the white stroke)", len(b))
	}
	b.Apply(doc)
	if got := p.TopLayer().Items[1].(*document.Stroke).Color; got != black {
		t.Fatalf("light paper: white ink → %v, want dark", got)
	}
	if got := p.TopLayer().Items[2].(*document.Stroke).Color; got != red {
		t.Fatalf("light paper: red ink changed to %v", got)
	}
	if got := p.TopLayer().Items[3].(*document.Stroke).Color; got != black {
		t.Fatalf("light paper: locked ink changed to %v", got)
	}
	if got := p.TopLayer().Items[4].(*document.Stroke).Color; got != black {
		t.Fatalf("light paper: rainbow ink changed to %v", got)
	}

	// Dark paper: black ink → white; fill follows; red, locked, rainbow stay.
	// On a fresh page so the previously flipped white stroke (now dark) is
	// not counted: the flip is decided by ink + paper, not by history.
	doc = document.New()
	p = doc.Pages[0]
	p.Background.Color = color.NRGBA{0x1b, 0x1b, 0x1e, 0xff}
	p.TopLayer().Items = []document.Item{mb, mr, ml, mrb, mf}
	b = RecolorPageText(p)
	if len(b) != 2 { // the black stroke + the filled black stroke
		t.Fatalf("dark paper: %d flips, want 2", len(b))
	}
	b.Apply(doc)
	if got := p.TopLayer().Items[0].(*document.Stroke).Color; got != white {
		t.Fatalf("dark paper: black ink → %v, want white", got)
	}
	if got := p.TopLayer().Items[4].(*document.Stroke); got.Color != white || got.Fill != white {
		t.Fatalf("dark paper: filled ink color=%v fill=%v, want white/white", got.Color, got.Fill)
	}
	if got := p.TopLayer().Items[1].(*document.Stroke).Color; got != red {
		t.Fatalf("dark paper: red ink changed to %v", got)
	}
}
