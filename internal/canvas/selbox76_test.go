package canvas

import (
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
)

// Plan 76 (user, 21 Dec): after a lasso hold selects a rectangle and arms a
// move (gesture gMove, no displacement yet), the selection box gets the same
// dotted outline as the Select tool — even if the selection holds no stroke.
func TestSelectionBoxDotted76(t *testing.T) {
	c, _ := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	txt := &document.RawElement{Name: "text"}
	txt.SetAttr("x", "10")
	txt.SetAttr("y", "10")
	txt.SetText("hello")

	// Text-only selection at rest: no dotted box (plan 68).
	c.sel = newSelection(page, []selItem{{layer, txt}})
	c.gesture = gNone
	if c.selectionBoxDotted(false) {
		t.Fatal("text-only at rest must not get the dotted box (plan 68)")
	}
	// Lasso hold armed a move with no displacement: box shows.
	c.gesture = gMove
	c.sel.move = f32.Point{}
	if !c.selectionBoxDotted(false) {
		t.Fatal("lasso-hold selection (gMove, zero move) must show the dotted box")
	}
	// Actually dragging (move non-zero): box hides.
	c.sel.move = f32.Pt(3, 0)
	if c.selectionBoxDotted(false) {
		t.Fatal("dragging selection (move != 0) must hide the dotted box")
	}
	// Stroke selection at rest: box shows (plan 68).
	s := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
		Points: []f32.Point{{X: 100, Y: 100}, {X: 200, Y: 120}}}
	c.sel = newSelection(page, []selItem{{layer, s}})
	c.gesture = gNone
	if !c.selectionBoxDotted(false) {
		t.Fatal("stroke selection at rest must show the dotted box")
	}
}
