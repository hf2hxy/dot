package canvas

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
)

// eraseAt erases the stroke on the page around pt with a drag.
func eraseStroke(c *Canvas, frame func(...pointer.Event), at f32.Point) {
	p := c.toScreen(c.Doc.Pages[0], at)
	drag(frame, p, p.Add(f32.Pt(2, 2)))
}

func TestEraserPickedFromToolbarRevertsAfterErase(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	s := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
		Points: []f32.Point{{X: 200, Y: 200}, {X: 300, Y: 200}}}
	page.TopLayer().Items = []document.Item{s}
	frame()
	c.Tool = Pen
	c.SetTool(Eraser) // picked from the tool bar
	if c.Tool != Eraser {
		t.Fatalf("tool %v after SetTool(Eraser)", c.Tool)
	}
	eraseStroke(c, frame, f32.Pt(250, 200))
	if len(page.TopLayer().Items) != 0 {
		t.Fatal("the stroke wasn't erased")
	}
	if c.Tool != Pen {
		t.Fatalf("after erasing, tool %v, want Pen back", c.Tool)
	}
}

func TestEraserEmptyTapStaysEraser(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Tool = Pen
	c.SetTool(Eraser)
	eraseStroke(c, frame, f32.Pt(250, 250)) // nothing there
	frame()
	if c.Tool != Eraser {
		t.Fatalf("an empty eraser tap left tool %v, want Eraser", c.Tool)
	}
}

func TestEraserSwitchOffStaysEraser(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.TopLayer().Items = []document.Item{&document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
		Points: []f32.Point{{X: 200, Y: 200}, {X: 300, Y: 200}}}}
	c.EraserRevert = false
	c.Tool = Pen
	c.SetTool(Eraser)
	eraseStroke(c, frame, f32.Pt(250, 200))
	if c.Tool != Eraser {
		t.Fatalf("with the setting off, tool %v, want Eraser to stay", c.Tool)
	}
}

func TestEraserRevertsToHighlighterNotJustPen(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.TopLayer().Items = []document.Item{&document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2,
		Points: []f32.Point{{X: 200, Y: 200}, {X: 300, Y: 200}}}}
	c.Tool = Highlighter
	c.SetTool(Eraser)
	eraseStroke(c, frame, f32.Pt(250, 200))
	if c.Tool != Highlighter {
		t.Fatalf("tool %v after erasing, want Highlighter back", c.Tool)
	}
}
