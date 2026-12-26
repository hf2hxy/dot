package ui

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/canvas"
	"dot/internal/document"
)

// Plan 78: a floating window (PiP) pinned in the viewport.
//
// A Shift-dragged rectangle in the V (Select) tool offers "Float window" on
// its bar. Pinning renders that exact area of the page — paper, printed PDF
// words, ink, text, pictures — into a small picture (canvas.PipImage, the
// headless raster worker) and floats it at the place it was framed. It stays
// put while the page scrolls or ink is written, so one can keep looking at an
// earlier part of a page while writing further down. The picture is
// re-rendered lazily when the page's version changes. It never enters the
// document: export and printing do not see it.
//
// One window at a time; pinning another area replaces it.

// pipWin is the floating window's state.
type pipWin struct {
	page *document.Page
	rect document.Rect // page item coordinates
	ver  uint64        // page version the picture was last rendered from

	pos  f32.Point // top-left in window px
	size image.Point
	pxPer float32 // picture px per page pt

	// pointer state
	on        bool
	id        pointer.ID
	mode      int // 0 = move, 1 = resize from the bottom-right corner, 2 = close
	from, at  f32.Point
	startPos  f32.Point
	startSize image.Point
}

const (
	pipCloseW = 22 // dp, the close button's square
	pipMinSize = 72 // px, smallest window
)

// onPipRect is the canvas callback when a Shift-dragged rectangle is
// released (plan 78). The rectangle is already the live "lasso rect"; the
// bar offers "Float window" on it, which calls onFloatWindow.
func (a *App) onPipRect(page *document.Page, r document.Rect) {}

// pinPip floats the area r of page p, using the given on-screen rectangle
// as the start place (the framed spot, kept inside win).
func (a *App) pinPip(p *document.Page, r document.Rect, screen image.Rectangle, win image.Point) {
	if p == nil || r.Max.X <= r.Min.X || r.Max.Y <= r.Min.Y {
		return
	}
	// Plan 90: r is a Shift-drag lasso rectangle, i.e. in page ITEM
	// coordinates (plan 85: x=0 at the PDF's left edge, inkOrigin). The
	// snapshot renders in page-origin coordinates (drawPDFImage shifts the
	// PDF right by PDFLeftMargin itself), so put r back on the page origin
	// or the crop opens PDFLeftMargin to the left of what was framed (a
	// left-half pick lands on blank paper, a right-half pick shows the
	// page's left side). left is 0 on non-PDF pages.
	if left := p.Background.PDFLeftMargin(p.Width); left != 0 {
		r.Min.X += left
		r.Max.X += left
	}
	sz := screen.Size()
	if sz.X < pipMinSize {
		sz.X = pipMinSize
	}
	if sz.Y < pipMinSize {
		sz.Y = pipMinSize
	}
	pos := a.clampPipPos(f32.Pt(float32(screen.Min.X), float32(screen.Min.Y)), sz, win)
	px := a.cv.PxPerPt()
	if px < 1 {
		px = 1
	}
	a.pip = pipWin{page: p, rect: r, ver: p.Version, pos: pos, size: sz, pxPer: px}
	canvas.DropPip()
}

// onFloatWindow is the bar's "Float window" button (plan 78): pin the live
// rectangle as a viewport-fixed snapshot window, placed where it was drawn.
func (a *App) onFloatWindow(gtx C) {
	r, ok := a.cv.LassoRect()
	if !ok {
		return
	}
	p := a.cv.LassoRectPage()
	rect, ok := a.cv.LassoRectScreen()
	if p == nil || !ok {
		return
	}
	a.pinPip(p, r, rect, gtx.Constraints.Max)
	gtx.Execute(op.InvalidateCmd{})
}

// dropPip closes the window and forgets its picture.
func (a *App) dropPip() {
	if a.pip.page == nil {
		return
	}
	a.pip = pipWin{}
	canvas.DropPip()
}

func (a *App) pipOn() bool { return a.pip.page != nil }

func (a *App) clampPipPos(pos f32.Point, sz, win image.Point) f32.Point {
	x := max(0, min(pos.X, float32(max(0, win.X-sz.X))))
	y := max(0, min(pos.Y, float32(max(0, win.Y-sz.Y))))
	return f32.Pt(x, y)
}

// pipRect is where the floating window is drawn, in window px.
func (a *App) pipRect() image.Rectangle {
	pos := image.Pt(int(a.pip.pos.X), int(a.pip.pos.Y))
	return image.Rectangle{Min: pos, Max: pos.Add(a.pip.size)}
}

// pipAlive reports whether the page the window shows is still in the
// document: a deleted page (or a new document) takes the window down.
func (a *App) pipAlive() bool {
	if a.pip.page == nil || a.doc == nil {
		return false
	}
	for _, p := range a.doc.Pages {
		if p == a.pip.page {
			return true
		}
	}
	return false
}

// pipLayout draws the floating window: the picture (canvas.PipImage, the
// headless raster worker), a hairline frame, the close × and the resize
// grip. Pointer events are taken earlier in the frame by takePipPointer
// (the canvas asks it before handling its own) so a press on the window
// never reaches the page underneath (plan 78 §六 3).
func (a *App) pipLayout(gtx C) {
	if a.pip.page == nil {
		return
	}
	if !a.pipAlive() {
		a.dropPip()
		return
	}
	win := gtx.Constraints.Max
	if a.pip.size.X <= 0 || a.pip.size.Y <= 0 {
		return
	}
	// Keep the window inside the visible area (a resize may have shrunk it).
	a.pip.pos = a.clampPipPos(a.pip.pos, a.pip.size, win)
	r := a.pipRect()

	// The picture: the area rendered by the headless worker, re-rendered
	// lazily when the page's version moves; until the first one lands,
	// a plain paper-white rectangle holds the spot.
	img, isz, ok := a.cv.PipImage(a.pip.page, a.pip.rect, a.pip.pxPer)

	t := op.Offset(r.Min).Push(gtx.Ops)
	static := clip.Rect{Max: a.pip.size}.Push(gtx.Ops)
	if ok && isz.X > 0 && isz.Y > 0 {
		img.Filter = paint.FilterLinear
		sx, sy := float32(a.pip.size.X)/float32(isz.X), float32(a.pip.size.Y)/float32(isz.Y)
		sc := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(sx, sy))).Push(gtx.Ops)
		img.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		sc.Pop()
	} else {
		paint.FillShape(gtx.Ops, color.NRGBA{0xff, 0xff, 0xff, 0xff}, clip.Rect{Max: a.pip.size}.Op())
	}
	static.Pop()
	// Frame: a hairline border, and a resize grip in the corner.
	paint.FillShape(gtx.Ops, color.NRGBA{0x00, 0x00, 0x00, 0x45}, clip.Stroke{Path: clip.Rect{Max: a.pip.size}.Path(), Width: 1}.Op())
	// Close × at the top-right: a small disc with an × drawn on it.
	cs := gtx.Dp(pipCloseW)
	cx, cy := a.pip.size.X-cs-4, 4
	cdisc := image.Rect(cx, cy, cx+cs, cy+cs)
	paint.FillShape(gtx.Ops, color.NRGBA{0x20, 0x20, 0x20, 0xc0}, clip.Ellipse(cdisc).Op(gtx.Ops))
	a.glyph(gtx, gClose, gtx.Dp(12), cWhite, image.Pt(cx+cs/2-gtx.Dp(6), cy+cs/2-gtx.Dp(6)))
	// Resize grip, bottom-right.
	gs := gtx.Dp(12)
	gx, gy := a.pip.size.X-gs, a.pip.size.Y-gs
	paint.FillShape(gtx.Ops, color.NRGBA{0x00, 0x00, 0x00, 0x30}, clip.Rect{Min: image.Pt(gx, gy), Max: image.Pt(gx+gs, gy+gs)}.Op())
	t.Pop()
}

// takePipPointer lets the floating window eat pointer events before the
// canvas handles them (plan 78 §六 3): a press inside the window starts a
// move/resize/close drag that keeps eating events until release; events
// outside the window pass through untouched.
func (a *App) takePipPointer(e pointer.Event) bool {
	if a.pip.page == nil {
		return false
	}
	if a.pip.on {
		a.pipDrag(e)
		return true
	}
	if e.Kind != pointer.Press || e.Buttons&pointer.ButtonPrimary == 0 {
		return false
	}
	r := a.pipRect()
	pt := image.Pt(int(e.Position.X), int(e.Position.Y))
	if !pt.In(r) {
		return false
	}
	a.pip.on, a.pip.id = true, e.PointerID
	a.pip.from, a.pip.at = e.Position, e.Position
	a.pip.startPos, a.pip.startSize = a.pip.pos, a.pip.size
	a.pip.mode = 0
	// The close disc and the resize grip are told apart by where the press
	// landed; anywhere else on the window moves it.
	cs := 22 // px at 1 px/dp; matches pipCloseW
	if dp := a.winDP; dp > 0 {
		cs = int(float32(cs) * dp)
	}
	if pt.In(image.Rect(r.Max.X-cs-4, r.Min.Y+4, r.Max.X-4, r.Min.Y+4+cs)) {
		a.pip.mode = 2
	} else if pt.In(image.Rect(r.Max.X-cs*2, r.Max.Y-cs*2, r.Max.X, r.Max.Y)) {
		a.pip.mode = 1
	}
	return true
}

// pipDrag handles one pointer event of an active window drag.
func (a *App) pipDrag(e pointer.Event) {
	switch e.Kind {
	case pointer.Drag, pointer.Move:
		if e.PointerID != a.pip.id {
			return
		}
		d := e.Position.Sub(a.pip.from)
		win := a.winSize
		switch a.pip.mode {
		case 0:
			a.pip.pos = a.clampPipPos(a.pip.startPos.Add(d), a.pip.size, win)
		case 1:
			w := int(float32(a.pip.startSize.X) + d.X)
			h := int(float32(a.pip.startSize.Y) + d.Y)
			w = max(pipMinSize, min(w, max(pipMinSize, win.X-int(a.pip.pos.X))))
			h = max(pipMinSize, min(h, max(pipMinSize, win.Y-int(a.pip.pos.Y))))
			a.pip.size = image.Pt(w, h)
		}
		if a.w != nil {
			a.w.Invalidate()
		}
	case pointer.Release, pointer.Cancel:
		if e.PointerID != a.pip.id {
			return
		}
		a.pip.on = false
		if e.Kind == pointer.Release && a.pip.mode == 2 {
			a.dropPip()
		}
		a.pip.mode = 0
		if a.w != nil {
			a.w.Invalidate()
		}
	}
}

// glyph draws a pictogram at pos in a square of sz px.
func (a *App) glyph(gtx C, g glyph, sz int, col color.NRGBA, pos image.Point) {
	t := op.Offset(pos).Push(gtx.Ops)
	g(gtx, sz, col)
	t.Pop()
}

// pipHint draws a toast-ish label when the pointer is over the close button:
// kept minimal (no tooltip machinery) — the disc itself reads as ×.

var _ = layout.Widget(nil)
