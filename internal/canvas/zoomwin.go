package canvas

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/document"
)

// ---- zoom window: write big in a strip, ink lands small on the page ----
//
// A box on the page is shown magnified in a panel along the bottom of the
// view. Input in the panel is mapped onto the box, so every tool works
// there as on the page. Writing past the right of the panel moves the box
// along the line, and at the end of the line down to the next, like a
// typewriter.

type zoomWin struct {
	page  *document.Page
	box   f32.Point // top-left of the magnified area, page pt
	w     float32   // its width in pt; the height follows the panel's shape
	lineX float32   // where lines start (new line returns here)
	panel image.Rectangle

	inPanel  bool // the current gesture started in the panel
	moving   bool // the box is being dragged by its handle
	moveLast f32.Point
}

const advanceAt = 0.72 // writing past this much of the panel moves the box along

// ZoomWindowOn reports whether the zoom window is showing.
func (c *Canvas) ZoomWindowOn() bool { return c.zoom != nil }

// ToggleZoomWindow shows or hides the zoom window. It opens on the current
// page, near the left of what's in view.
func (c *Canvas) ToggleZoomWindow() {
	if c.zoom != nil {
		c.zoom = nil
		return
	}
	page := c.Doc.Pages[c.Current()]
	start := f32.Pt(document.MarginX+6, 80)
	if p, pt, ok := c.pageAt(f32.Pt(float32(c.view.X)*0.2, float32(c.view.Y)*0.3)); ok && p == page {
		start = pt
	}
	c.zoom = &zoomWin{page: page, box: start, w: 200, lineX: start.X}
	c.clampZoom()
}

// ZoomPanel is the zoom window's panel on screen (for its buttons).
func (c *Canvas) ZoomPanel() (image.Rectangle, bool) {
	if c.zoom == nil {
		return image.Rectangle{}, false
	}
	return c.zoom.panel, true
}

// ZoomStep moves the box: 0 back, 1 forward, 2 to the start of the next line.
func (c *Canvas) ZoomStep(dir int) {
	z := c.zoom
	if z == nil {
		return
	}
	switch dir {
	case 0:
		z.box.X -= z.w * 0.6
	case 1:
		c.zoomAdvance()
	case 2:
		c.zoomNewLine()
	}
	c.clampZoom()
}

// ZoomBy magnifies more (f < 1: a smaller box) or less.
func (c *Canvas) ZoomWindowScale(f float32) {
	if z := c.zoom; z != nil {
		z.w = max(60, min(600, z.w*f))
		c.clampZoom()
	}
}

func (z *zoomWin) h() float32 {
	if z.panel.Dx() == 0 {
		return z.w / 4
	}
	return z.w * float32(z.panel.Dy()) / float32(z.panel.Dx())
}

func (c *Canvas) zoomAdvance() {
	z := c.zoom
	z.box.X += z.w * 0.6
	if !z.page.Infinite && z.box.X+z.w > z.page.Width-4 {
		c.zoomNewLine()
	}
}

func (c *Canvas) zoomNewLine() {
	z := c.zoom
	z.box.X = z.lineX
	z.box.Y += z.h() * 0.85
}

// clampZoom keeps the box on its page.
func (c *Canvas) clampZoom() {
	z := c.zoom
	z.box.X = max(0, min(z.box.X, z.page.Width-z.w))
	z.box.Y = max(0, min(z.box.Y, z.page.Height-z.h()))
}

// toPage maps a point in the panel to the page.
func (z *zoomWin) toPage(p f32.Point) f32.Point {
	k := z.w / float32(z.panel.Dx())
	return z.box.Add(p.Sub(f32.Pt(float32(z.panel.Min.X), float32(z.panel.Min.Y))).Mul(k))
}

// boxOnScreen is the box's outline in the main view, and its drag handle.
func (c *Canvas) boxOnScreen() (box, handle image.Rectangle) {
	z := c.zoom
	a := c.toScreen(z.page, z.box)
	b := c.toScreen(z.page, z.box.Add(f32.Pt(z.w, z.h())))
	box = image.Rect(int(a.X), int(a.Y), int(b.X), int(b.Y))
	hw, hh := 34, 16
	handle = image.Rect(box.Min.X, box.Min.Y-hh, box.Min.X+hw, box.Min.Y)
	return box, handle
}

// zoomEvent routes a pointer event for the zoom window. It returns false
// when the event was used up (dragging the box); otherwise e may have been
// moved from the panel onto the page.
func (c *Canvas) zoomEvent(e *pointer.Event) bool {
	z := c.zoom
	if z == nil {
		return true
	}
	if c.pageIndex(z.page) < 0 { // its page was deleted
		c.zoom = nil
		return true
	}
	pt := image.Pt(int(e.Position.X), int(e.Position.Y))
	if e.Kind == pointer.Press {
		z.inPanel = pt.In(z.panel)
		if _, handle := c.boxOnScreen(); !z.inPanel && pt.In(handle.Inset(-4)) {
			z.moving, z.moveLast = true, e.Position
			return false
		}
	}
	if z.moving {
		switch e.Kind {
		case pointer.Drag:
			z.box = z.box.Add(e.Position.Sub(z.moveLast).Mul(1 / c.scale))
			z.lineX, z.moveLast = z.box.X, e.Position
			c.clampZoom()
		case pointer.Release, pointer.Cancel:
			z.moving = false
		}
		return false
	}
	switch e.Kind {
	case pointer.Press, pointer.Drag, pointer.Release, pointer.Cancel:
		if z.inPanel {
			e.Position = c.toScreen(z.page, z.toPage(e.Position))
		}
	case pointer.Move:
		if pt.In(z.panel) {
			e.Position = c.toScreen(z.page, z.toPage(e.Position))
		}
	case pointer.Scroll:
		return !pt.In(z.panel) // the panel doesn't scroll the page
	}
	return true
}

// zoomRelease runs when a gesture in the panel ends: ink written into the
// right of the panel moves the box along.
func (c *Canvas) zoomRelease(wrote *document.Stroke) {
	z := c.zoom
	if z == nil || !z.inPanel {
		return
	}
	z.inPanel = false
	if wrote != nil && wrote.Bounds().Max.X > z.box.X+z.w*advanceAt {
		c.zoomAdvance()
		c.clampZoom()
	}
}

// layoutZoom places and draws the panel, and outlines the box on the page.
func (c *Canvas) layoutZoom(gtx layout.Context) {
	z := c.zoom
	if z == nil || c.pageIndex(z.page) < 0 {
		c.zoom = nil
		return
	}
	m, bottom := gtx.Dp(10), gtx.Dp(64)
	h := min(c.view.Y*34/100, gtx.Dp(250))
	z.panel = image.Rect(m, c.view.Y-bottom-h, c.view.X-m, c.view.Y-bottom)
	c.clampZoom()

	// The box on the page, with a handle to drag it.
	box, handle := c.boxOnScreen()
	paint.FillShape(gtx.Ops, Accent, clip.Stroke{Path: clip.Rect(box).Path(), Width: 1.5}.Op())
	paint.FillShape(gtx.Ops, Accent, clip.UniformRRect(handle, gtx.Dp(3)).Op(gtx.Ops))
	for i := range 3 {
		y := handle.Min.Y + 4 + i*4
		paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, 0xd0}, clip.Rect{Min: image.Pt(handle.Min.X+8, y), Max: image.Pt(handle.Max.X-8, y+1)}.Op())
	}

	// The panel: a shadow, then the magnified page.
	r := gtx.Dp(12)
	paint.FillShape(gtx.Ops, shadowColor, clip.UniformRRect(z.panel.Add(image.Pt(0, 3)), r).Op(gtx.Ops))
	cl := clip.UniformRRect(z.panel, r).Push(gtx.Ops)
	paint.Fill(gtx.Ops, z.page.Background.Color)
	k := float32(z.panel.Dx()) / z.w
	t := op.Affine(f32.AffineId().Offset(z.box.Mul(-1)).Scale(f32.Point{}, f32.Pt(k, k)).
		Offset(f32.Pt(float32(z.panel.Min.X), float32(z.panel.Min.Y)))).Push(gtx.Ops)
	view := document.Rect{Min: z.box, Max: z.box.Add(f32.Pt(z.w, z.h()))}
	c.drawPageVisible(gtx.Ops, z.page, view)
	pc := pushBox(gtx.Ops, 0, 0, z.page.Width, z.page.Height)
	c.drawOverlay(gtx, z.page)
	pc.Pop()
	t.Pop()
	// A light tint where writing moves the box along.
	tint := Accent
	tint.A = 0x16
	x := z.panel.Min.X + int(float32(z.panel.Dx())*advanceAt)
	paint.FillShape(gtx.Ops, tint, clip.Rect{Min: image.Pt(x, z.panel.Min.Y), Max: z.panel.Max}.Op())
	cl.Pop()
	paint.FillShape(gtx.Ops, Accent, clip.Stroke{Path: clip.UniformRRect(z.panel, r).Path(gtx.Ops), Width: 2}.Op())
}
