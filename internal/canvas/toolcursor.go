package canvas

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// Plan 69 (user, 19 Dec): the cursor takes the shape of the tool — an eraser
// when the Eraser is picked, a lasso loop when Select (lasso) is picked —
// instead of the plain system arrow. Both are drawn by the canvas at the
// pointer (like the pen dot), with the system cursor hidden (CursorNone).

// toolCursorDrawn reports whether the canvas draws the tool cursor at c.hover
// right now: the Eraser, or the Select tool in lasso mode, when no higher
// priority cursor applies (handles, links, pan … — whatever cursor() says).
// Plan 69 follow-up (user, 19 Dec 15:13): while a lasso selection is moving
// (dragged / reshaped by a handle), the lasso glyph is hidden — it would
// chase the dragged object around. The eraser glyph is unaffected.
func (c *Canvas) toolCursorDrawn() bool {
	if !c.hovering {
		return false
	}
	switch c.Tool {
	case Eraser:
		return c.cursor() == pointer.CursorNone
	case Select:
		if c.SelectBox || c.cursor() != pointer.CursorNone {
			return false
		}
		_, handleDragging := c.dragging()
		return !c.selectionMoving(handleDragging)
	}
	return false
}

// glyphCol is the cursor glyph's colour: white with an accent outline so it
// reads on any paper.
var glyphCol = color.NRGBA{0xff, 0xff, 0xff, 0xff}

// drawToolCursor draws the eraser or lasso glyph at c.hover (screen px).
// Drawn after the eraser's size ring so the glyph sits on top of it.
func (c *Canvas) drawToolCursor(gtx layout.Context) {
	if !c.toolCursorDrawn() {
		return
	}
	at := c.hover
	if c.Tool == Eraser {
		drawEraserCursor(gtx, at, float32(gtx.Dp(22)))
		return
	}
	drawLassoCursor(gtx, at, float32(gtx.Dp(24)))
}

// drawEraserCursor: a tilted two-tone eraser block (the tool bar's eraser
// glyph) around at, its middle at the pointer.
func drawEraserCursor(gtx layout.Context, at f32.Point, s float32) {
	defer op.Affine(f32.AffineId().Rotate(at, -0.75)).Push(gtx.Ops).Pop()
	w, h := s*0.82, s*0.42
	x0, y0 := at.X-w/2, at.Y-h/2
	body := image.Rect(int(x0), int(y0), int(x0+w), int(y0+h))
	// white body with a dark outline: visible on light and on dark paper
	paint.FillShape(gtx.Ops, glyphCol, clip.UniformRRect(body, int(s*0.08)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, Accent, clip.Stroke{Path: clip.UniformRRect(body, int(s*0.08)).Path(gtx.Ops), Width: s * 0.09}.Op())
	tip := image.Rect(int(x0), int(y0), int(x0+w*0.42), int(y0+h))
	paint.FillShape(gtx.Ops, Accent, clip.UniformRRect(tip, int(s*0.08)).Op(gtx.Ops))
}

// drawLassoCursor: a dashed loop with a little tail (the tool bar's lasso
// glyph) around at, with a small arrow tip at the pointer so the exact spot
// is clear.
func drawLassoCursor(gtx layout.Context, at f32.Point, s float32) {
	c := at.Add(f32.Pt(-s*0.04, -s*0.06))
	rx, ry := s*0.40, s*0.28
	const n = 24
	var p clip.Path
	p.Begin(gtx.Ops)
	for i := 0; i < n; i += 2 { // every other step: dashes
		a0 := 2 * math.Pi * float64(i) / n
		a1 := 2 * math.Pi * float64(i+1) / n
		p.MoveTo(c.Add(f32.Pt(rx*float32(math.Cos(a0)), ry*float32(math.Sin(a0)))))
		p.LineTo(c.Add(f32.Pt(rx*float32(math.Cos(a1)), ry*float32(math.Sin(a1)))))
	}
	start := c.Add(f32.Pt(rx*float32(math.Cos(2.4)), ry*float32(math.Sin(2.4))))
	p.MoveTo(start)
	p.QuadTo(at.Add(f32.Pt(-s*0.18, s*0.34)), at.Add(f32.Pt(-s*0.02, s*0.40)))
	// white under-stroke, accent over it: readable on any paper (one Path,
	// stroked twice — End() may only be called once)
	end := p.End()
	paint.FillShape(gtx.Ops, glyphCol, clip.Stroke{Path: end, Width: s * 0.15}.Op())
	paint.FillShape(gtx.Ops, Accent, clip.Stroke{Path: end, Width: s * 0.09}.Op())
	// the pointer tip: a small accent dot at the pointer
	var dot clip.Path
	dot.Begin(gtx.Ops)
	circle(&dot, at, s*0.10)
	paint.FillShape(gtx.Ops, Accent, clip.Outline{Path: dot.End()}.Op())
}
