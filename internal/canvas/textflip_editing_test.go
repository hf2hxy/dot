package canvas

import (
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/widget/material"

	"dot/internal/document"
	inp "dot/internal/input"
)

// Plan 55: FlipEditingText flips an open text box (being typed) under a
// paper colour change: black on dark paper → white; white on light paper →
// dark; coloured text stays.
func TestFlipEditingText(t *testing.T) {
	doc := document.New()
	c := New(doc, &document.History{}, inp.NewProvider(), material.NewTheme())
	p := doc.Pages[0]
	if c.FlipEditingText(true) {
		t.Fatal("no text box open: FlipEditingText did something")
	}
	c.PenColor = color.NRGBA{0x10, 0x10, 0x10, 0xff}
	c.startText(p, f32.Pt(100, 100))
	c.SetEditingColour(color.NRGBA{0x10, 0x10, 0x10, 0xff})
	// dark paper: black → white
	if !c.FlipEditingText(true) {
		t.Fatal("black text box on dark paper didn't flip")
	}
	if c.editing.color != (color.NRGBA{0xff, 0xff, 0xff, 0xff}) {
		t.Fatalf("open box colour %v, want white", c.editing.color)
	}
	// light paper: white → dark
	if !c.FlipEditingText(false) {
		t.Fatal("white text box on light paper didn't flip")
	}
	if c.editing.color != (color.NRGBA{0x10, 0x10, 0x10, 0xff}) {
		t.Fatalf("open box colour %v, want dark", c.editing.color)
	}
	// coloured box stays
	c.SetEditingColour(color.NRGBA{0xe5, 0x39, 0x35, 0xff})
	if c.FlipEditingText(true) {
		t.Fatal("red text box was flipped")
	}
	if c.editing.color != (color.NRGBA{0xe5, 0x39, 0x35, 0xff}) {
		t.Fatalf("red box colour %v", c.editing.color)
	}
}

// FlipEditingText is idempotent per paper side: a dragged colour wheel may
// call it every frame without flipping the open box back and forth.
func TestFlipEditingTextIdempotent(t *testing.T) {
	doc := document.New()
	c := New(doc, &document.History{}, inp.NewProvider(), material.NewTheme())
	p := doc.Pages[0]
	c.PenColor = color.NRGBA{0x10, 0x10, 0x10, 0xff}
	c.startText(p, f32.Pt(100, 100))
	c.SetEditingColour(color.NRGBA{0x10, 0x10, 0x10, 0xff})
	c.FlipEditingText(true)
	first := c.editing.color
	for i := 0; i < 3; i++ {
		if c.FlipEditingText(true) {
			t.Fatal("same paper side flipped the box again")
		}
	}
	if c.editing.color != first {
		t.Fatalf("colour changed on repeat: %v → %v", first, c.editing.color)
	}
}
