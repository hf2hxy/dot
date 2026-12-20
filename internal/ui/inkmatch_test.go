package ui

import (
	"image/color"
	"testing"
)

// Plan 47: the pen follows the paper's dark/light side — a white pen on a
// paper that turns light goes back to dark (and a dark pen on a dark paper
// to white), live while the colour picker is dragged, not only on commit.
func TestPaperColourSwitchesPenColourBack(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	dark := color.NRGBA{0x1b, 0x1b, 0x1e, 0xff}
	light := color.NRGBA{0xf8, 0xf3, 0xe6, 0xff}
	k.setPaperColor(dark, true)
	if k.cv.PenColor != penPalette[1] {
		t.Fatalf("dark paper: pen %v, want white", k.cv.PenColor)
	}
	k.setPaperColor(light, true)
	if k.cv.PenColor != penPalette[0] {
		t.Fatalf("back to light paper: pen %v, want dark", k.cv.PenColor)
	}
	// The live preview (the wheel dragged, not yet committed) follows too.
	k2 := newPaletteApp(t)
	k2.home = false
	k2.setPaperColor(dark, true)
	k2.setPaperColor(light, false)
	if k2.cv.PenColor != penPalette[0] {
		t.Fatalf("light paper preview: pen %v, want dark", k2.cv.PenColor)
	}
	// A deliberately coloured pen (not dark/light) is left alone.
	k3 := newPaletteApp(t)
	k3.home = false
	k3.cv.PenColor = penPalette[5] // yellow: a light pen
	k3.setPaperColor(dark, true)
	if k3.cv.PenColor != penPalette[5] {
		t.Fatalf("a yellow pen was changed on a dark paper: %v", k3.cv.PenColor)
	}
}
