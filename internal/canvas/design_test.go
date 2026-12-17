package canvas

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"

	"dot/internal/document"
)

func TestMoveSnapsToOtherBox(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	still, moving := boxAt(f32.Pt(200, 100), f32.Pt(260, 140)), boxAt(f32.Pt(300, 200), f32.Pt(360, 240))
	layer.Items = []document.Item{still, moving}
	c.Tool = Select
	c.sel = newSelection(page, []selItem{{layer, moving}})
	frame()
	// Drag so the left edge lands 1.5 pt short of the other box's.
	at := c.toScreen(page, f32.Pt(330, 220))
	dragMod(frame, at, c.toScreen(page, f32.Pt(330-98.5, 300)), key.ModAlt)
	got := page.TopLayer().Items[1].(*document.Stroke)
	if lo, _, _ := rectBox(got); lo.X != 200 {
		t.Fatalf("left edge at %v, want snapped to 200", lo.X)
	}
}

// Plan 28: snapping is off unless the modifier is held. The same move that
// snaps with ModAlt (TestMoveSnapsToOtherBox) must stay exact without it.
func TestMoveDoesNotSnapWithoutModifier(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	still, moving := boxAt(f32.Pt(200, 100), f32.Pt(260, 140)), boxAt(f32.Pt(300, 200), f32.Pt(360, 240))
	layer.Items = []document.Item{still, moving}
	c.Tool = Select
	c.sel = newSelection(page, []selItem{{layer, moving}})
	frame()
	at := c.toScreen(page, f32.Pt(330, 220))
	// Same 1.5 pt short landing as the snapping test, no ModAlt.
	drag(frame, at, c.toScreen(page, f32.Pt(330-98.5, 300)))
	got := page.TopLayer().Items[1].(*document.Stroke)
	if lo, _, _ := rectBox(got); abs32(lo.X-201.5) > 0.01 {
		t.Fatalf("left edge at %v, want unsnapped 201.5", lo.X)
	}
}

func TestGroupSelectsTogether(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	a, b := boxAt(f32.Pt(200, 100), f32.Pt(240, 130)), boxAt(f32.Pt(300, 100), f32.Pt(340, 130))
	layer.Items = []document.Item{a, b}
	c.Tool = Select
	c.sel = newSelection(page, []selItem{{layer, a}, {layer, b}})
	c.Group()
	if !c.SelectionGrouped() {
		t.Fatal("not grouped")
	}
	c.ClearSelection()
	frame()
	p := c.toScreen(page, f32.Pt(220, 115))
	drag(frame, p, p) // a tap on one box
	if c.sel == nil || len(c.sel.items) != 2 {
		t.Fatalf("tapping a grouped box selected %v", c.sel)
	}
	c.Ungroup()
	if c.SelectionGrouped() || document.GroupOf(page.TopLayer().Items[0]) != "" {
		t.Fatal("still grouped")
	}
}

func TestLiveRestyleIsOneUndo(t *testing.T) {
	c, _ := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	box := boxAt(f32.Pt(200, 100), f32.Pt(300, 160))
	layer.Items = []document.Item{box}
	c.sel = newSelection(page, []selItem{{layer, box}})
	for _, f := range []float32{0.2, 0.5, 1} { // a slider drag
		c.SetSelectionCorners(f, true)
	}
	c.CommitRestyle()
	got := layer.Items[0].(*document.Stroke)
	if got.Corner != 30 || len(got.Points) < 10 {
		t.Fatalf("corner %v with %d points", got.Corner, len(got.Points))
	}
	c.History.Undo(c.Doc)
	if layer.Items[0] != box {
		t.Fatal("one undo didn't restore the square box")
	}
}

func TestArrowLabelRidesAlong(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	a, b := boxAt(f32.Pt(200, 100), f32.Pt(260, 140)), boxAt(f32.Pt(400, 100), f32.Pt(460, 140))
	arrow := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 1.5, Shape: "Arrow",
		Ctrl: []f32.Point{{X: 230, Y: 120}, {X: 330, Y: 120}, {X: 430, Y: 120}}}
	aim(arrow, a, b)
	layer.Items = []document.Item{a, b, arrow}
	c.Tool = Select
	frame()
	// Double-click the arrow and type a label.
	mid := c.toScreen(page, arrowMid(arrow))
	drag(frame, mid.Add(f32.Pt(20, 0)), mid.Add(f32.Pt(20, 0)))
	drag(frame, mid.Add(f32.Pt(20, 0)), mid.Add(f32.Pt(20, 0)))
	if c.editing == nil || !c.editing.onArrow {
		t.Fatal("double-click on the arrow didn't start a label")
	}
	c.editor.SetText("yes")
	c.FinishText()
	lb, _ := arrowLabel(page, arrow)
	if lb == nil || lb.Attr("inkBg") == "" {
		t.Fatal("no label on the arrow")
	}
	// Move box b down: the arrow re-aims and its label follows.
	c.sel = newSelection(page, []selItem{{layer, b}})
	frame()
	at := c.toScreen(page, f32.Pt(430, 120))
	drag(frame, at, at.Add(f32.Pt(0, 300)))
	var moved *document.Stroke
	for _, it := range layer.Items {
		if s, ok := it.(*document.Stroke); ok && s.Shape == "Arrow" {
			moved = s
		}
	}
	if lb2, _ := arrowLabel(page, moved); lb2 == nil {
		t.Fatal("label was left behind")
	}
}

func TestArrangeFrontAndBack(t *testing.T) {
	c, _ := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	a, b, d := boxAt(f32.Pt(200, 100), f32.Pt(240, 130)), boxAt(f32.Pt(210, 110), f32.Pt(250, 140)), boxAt(f32.Pt(220, 120), f32.Pt(260, 150))
	layer.Items = []document.Item{a, b, d}
	c.sel = newSelection(page, []selItem{{layer, a}})
	c.Arrange(true)
	if layer.Items[2] != a {
		t.Fatal("not brought to front")
	}
	c.sel = newSelection(page, []selItem{{layer, d}})
	c.Arrange(false)
	if layer.Items[0] != d || layer.Items[1] != b || layer.Items[2] != a {
		t.Fatalf("send to back gave %v", layer.Items)
	}
	c.History.Undo(c.Doc)
	c.History.Undo(c.Doc)
	if layer.Items[0] != a || layer.Items[1] != b || layer.Items[2] != d {
		t.Fatal("undo didn't restore the order")
	}
}
