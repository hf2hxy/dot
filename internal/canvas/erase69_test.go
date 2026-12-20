package canvas

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
)

// Plan 69 (user, 19 Dec): the eraser now removes text boxes too (it used to
// skip every RawElement). Touching the box removes the whole text element,
// and with EraserRevert on the tool switches back to the one before.
func TestEraserErasesText(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	txt := document.NewText(f32.Pt(200, 200), 20, document.Black, "hello")
	if _, ok := document.ItemBounds(txt); !ok {
		t.Fatal("text box has no bounds; the test cannot hit it")
	}
	page.TopLayer().Items = []document.Item{txt}
	frame()
	c.EraserRevert = true
	c.Tool = Pen
	c.SetTool(Eraser)
	b := document.RawBox(txt)
	at := b.Min.Add(b.Max).Mul(0.5)
	eraseStroke(c, frame, at)
	if len(page.TopLayer().Items) != 0 {
		t.Fatalf("text box not erased: %d items left", len(page.TopLayer().Items))
	}
	if c.Tool != Pen {
		t.Fatalf("after erasing a text box, tool %v, want Pen back (Eraser switches back)", c.Tool)
	}
}

func TestEraserSkipsLockedText(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	txt := document.WithLock(document.NewText(f32.Pt(200, 200), 20, document.Black, "hello"), true).(*document.RawElement)
	page.TopLayer().Items = []document.Item{txt}
	frame()
	c.Tool = Pen
	c.SetTool(Eraser)
	b := document.RawBox(txt)
	eraseStroke(c, frame, b.Min.Add(b.Max).Mul(0.5))
	if len(page.TopLayer().Items) != 1 {
		t.Fatal("a locked text box got erased")
	}
	if c.Tool != Eraser {
		t.Fatalf("nothing was erased, tool %v, want Eraser to stay", c.Tool)
	}
}

// Plan 69: the cursor takes the tool's shape — an eraser glyph in Eraser,
// a lasso glyph in Select (lasso) mode (the system cursor is hidden,
// CursorNone); Select objects (rectangle) keeps the plain arrow.
func TestToolCursorShape(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.hovering = true
	c.hover = f32.Pt(100, 100)

	c.Tool = Eraser
	if got := c.cursor(); got != pointer.CursorNone {
		t.Fatalf("eraser cursor %v, want CursorNone (canvas draws the eraser glyph)", got)
	}
	if !c.toolCursorDrawn() {
		t.Fatal("eraser glyph not drawn while hovering")
	}

	c.Tool, c.SelectBox = Select, false // lasso
	if got := c.cursor(); got != pointer.CursorNone {
		t.Fatalf("lasso cursor %v, want CursorNone (canvas draws the lasso glyph)", got)
	}
	if !c.toolCursorDrawn() {
		t.Fatal("lasso glyph not drawn while hovering")
	}

	// Plan 69 follow-up: while the lasso selection moves (dragged by the
	// lasso, or reshaped by a handle), the lasso glyph hides.
	page := c.Doc.Pages[0]
	sel := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
		Points: []f32.Point{{X: 100, Y: 100}, {X: 200, Y: 120}}}
	c.sel = newSelection(page, []selItem{{page.TopLayer(), sel}})
	c.gesture = gNone
	c.hover = f32.Pt(5, 500) // outside the selection rect, so cursor() stays CursorNone
	if c.cursor() != pointer.CursorNone {
		t.Fatalf("lasso cursor away from the selection %v, want CursorNone", c.cursor())
	}
	if !c.toolCursorDrawn() {
		t.Fatal("lasso glyph not drawn at rest with a selection")
	}
	c.gesture = gMove // dragging the object with the lasso
	if c.toolCursorDrawn() {
		t.Fatal("lasso glyph drawn while the selection is being dragged")
	}
	for _, g := range []gesture{gScale, gRotate, gStretch, gVertex} {
		c.gesture = g // reshaping by a handle
		if c.toolCursorDrawn() {
			t.Errorf("lasso glyph drawn while reshaping (%v)", g)
		}
	}
	c.gesture, c.sel = gNone, nil

	c.SelectBox = true // Select objects (rectangle): plain arrow
	if got := c.cursor(); got != pointer.CursorDefault {
		t.Fatalf("select-objects cursor %v, want CursorDefault", got)
	}
	if c.toolCursorDrawn() {
		t.Fatal("lasso glyph drawn in select-objects mode")
	}

	// The pen keeps its dot cursor (no tool glyph).
	c.Tool = Pen
	if c.toolCursorDrawn() {
		t.Fatal("tool glyph drawn for the pen")
	}
	frame()
}

// Plan 69 follow-up (user, 19 Dec 22:58): the eraser reverts to a writing
// tool only — pen or text. Picked while on the lasso (Select), it goes
// back to the writing tool used before the lasso; with no writing tool
// used yet there is nothing to revert to, so it stays an eraser.
func TestEraserRevertsPastLassoToWritingTool(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.TopLayer().Items = []document.Item{&document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
		Points: []f32.Point{{X: 200, Y: 200}, {X: 300, Y: 200}}}}
	frame()
	c.SetTool(Text)
	c.SetTool(Select) // lasso (Select is the lasso mode)
	c.SetTool(Eraser)
	if c.Tool != Eraser {
		t.Fatalf("tool %v after SetTool(Eraser)", c.Tool)
	}
	eraseStroke(c, frame, f32.Pt(250, 200))
	if len(page.TopLayer().Items) != 0 {
		t.Fatal("the stroke wasn't erased")
	}
	if c.Tool != Text {
		t.Fatalf("after erasing over a lasso, tool %v, want Text back (the writing tool before the lasso)", c.Tool)
	}
}

func TestEraserOverLassoWithNoWritingToolStaysEraser(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.TopLayer().Items = []document.Item{&document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
		Points: []f32.Point{{X: 200, Y: 200}, {X: 300, Y: 200}}}}
	frame()
	c.Tool = Select // fresh canvas: no writing tool has been picked
	c.SetTool(Eraser)
	if c.eraserRevert {
		t.Fatal("eraser revert armed with no writing tool to go back to")
	}
	eraseStroke(c, frame, f32.Pt(250, 200))
	if len(page.TopLayer().Items) != 0 {
		t.Fatal("the stroke wasn't erased")
	}
	if c.Tool != Eraser {
		t.Fatalf("after erasing with no prior writing tool, tool %v, want Eraser to stay", c.Tool)
	}
}
