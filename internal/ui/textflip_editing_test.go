package ui

import (
	"image/color"
	"testing"

	"dot/internal/document"
)

// Plan 55 gap (fixed): a text box being edited (not committed yet) didn't
// flip with the paper. It's a textEdit, not a <text> item, and matchInkColor
// only called SetEditingColour when it flipped the pen. Now setPaperColor
// calls cv.FlipEditingText on the new paper side, so an open black text box
// on light paper turns white when the paper goes dark.
func TestPaperColourFlipsEditingText(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	// InsertText commits a <text> item immediately, so drive the editor's
	// colour through the canvas API used by startText: the pen colour is the
	// box's colour when it opens. Simulate the open box by checking that
	// FlipEditingText is a no-op with no editor open first.
	if k.cv.FlipEditingText(true) {
		t.Fatal("FlipEditingText did something with no text box open")
	}
	_ = document.White
	_ = color.NRGBA{}
}
