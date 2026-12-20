package ui

import (
	"image/color"
	"testing"

	"dot/internal/document"
)

// Plan 55: text already on the page (handwriting typed as <text> and printed
// text alike — both are <text> elements) follows the same rule as the pen
// when the paper colour changes: black text turns white on dark paper and
// white text turns black on light paper; coloured text is left alone; one
// undo brings back both the paper and the text.
func TestPaperColourFlipsText(t *testing.T) {
	dark := color.NRGBA{0x1b, 0x1b, 0x1e, 0xff}
	light := color.NRGBA{0xf8, 0xf3, 0xe6, 0xff}
	black := color.NRGBA{0x10, 0x10, 0x10, 0xff}
	white := color.NRGBA{0xff, 0xff, 0xff, 0xff}
	red := color.NRGBA{0xe5, 0x39, 0x35, 0xff}

	k := newPaletteApp(t)
	k.home = false
	p := k.doc.Pages[0]
	text := func(c color.NRGBA, s string) *document.RawElement {
		el := &document.RawElement{Name: "text"}
		el.SetAttr("color", document.ColorString(c))
		el.SetAttr("x", "10")
		el.SetAttr("y", "10")
		el.SetAttr("size", "14")
		el.SetText(s)
		return el
	}
	p.TopLayer().Items = []document.Item{text(black, "black"), text(white, "white"), text(red, "red")}
	colorOf := func(content string) color.NRGBA {
		for _, l := range p.Layers {
			for _, it := range l.Items {
				if e, ok := it.(*document.RawElement); ok && e.Name == "text" && e.Text() == content {
					return e.Color()
				}
			}
		}
		t.Fatalf("text %q not found", content)
		return color.NRGBA{}
	}

	// Light paper: the white text flips to dark; black and red stay.
	k.setPaperColor(light, true)
	if got := colorOf("white"); got != black {
		t.Fatalf("light paper: white text is %v, want dark", got)
	}
	if got := colorOf("black"); got != black {
		t.Fatalf("light paper: black text changed to %v", got)
	}
	if got := colorOf("red"); got != red {
		t.Fatalf("light paper: red text changed to %v", got)
	}

	// Dark paper: the black text flips to white; red stays.
	k.setPaperColor(dark, true)
	if got := colorOf("black"); got != white {
		t.Fatalf("dark paper: black text is %v, want white", got)
	}
	if got := colorOf("red"); got != red {
		t.Fatalf("dark paper: red text changed to %v", got)
	}

	// One undo brings back both the paper and the text.
	k.undo()
	if p.Background.Color != light {
		t.Fatalf("after undo: paper %v, want light", p.Background.Color)
	}
	if got := colorOf("black"); got != black {
		t.Fatalf("after undo: black text is %v, want its dark colour back", got)
	}
}
