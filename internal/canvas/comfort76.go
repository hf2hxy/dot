package canvas

import (
	"image"
	"image/color"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/document"
)

// ---- eye-comfort veil (plan 76) ----
//
// A very simple idea: lay one see-through colour over an image or a PDF
// page — never invert, never rewrite pixels. Each image carries its own
// switch (the "inkComfort" attribute on the <image> element); a PDF page
// carries one on the page (<page inkComfort="1">). The colour and strength
// come from the settings (Canvas.ComfortColor / ComfortStrength).
//
// Everything here is optional and additive: no data is migrated, old
// versions ignore the attributes and the settings, export/printing are
// untouched (veil is drawn on screen only), and deleting this file plus its
// call sites leaves the app exactly as before. comfortEnabled is the
// one-switch kill: false draws no veil anywhere (the attributes stay on
// disk and come back when it is true again).

// comfortEnabled is the kill switch (plan 76 §六 6.2): false turns the
// whole eye-comfort feature off at runtime without touching any data.
const comfortEnabled = true

// ComfortAttr is the attribute that turns the veil on: on an <image>
// element ("1"), or on the <page> of a PDF page (xopp inkComfort="1").
const ComfortAttr = "inkComfort"

// comfortOn reports whether a veil may be drawn at all: the kill switch
// is on and the strength is above zero.
func (c *Canvas) comfortOn() bool {
	return comfortEnabled && c.ComfortStrength > 0
}

// comfortAlpha is the veil's opacity, 0–1.
func (c *Canvas) comfortAlpha() float32 {
	if !c.comfortOn() {
		return 0
	}
	return min(1, c.ComfortStrength)
}

// comfortFill paints the veil over the box x0,y0–x1,y1 in page pt.
func (c *Canvas) comfortFill(ops *op.Ops, x0, y0, x1, y1 float32) bool {
	a := c.comfortAlpha()
	if a <= 0 || x1 <= x0 || y1 <= y0 {
		return false
	}
	col := c.ComfortColor
	col.A = uint8(a*255 + 0.5)
	fillBox(ops, col, x0, y0, x1, y1)
	return true
}

// imageVeil lays the veil over a picture of w × h pixels, in the affine
// drawImage has pushed (image pixel space), so it follows the picture's
// scale and turn. Called on screen only (drawItem's veil is nil otherwise).
func (c *Canvas) imageVeil(ops *op.Ops, w, h int) {
	a := c.comfortAlpha()
	if a <= 0 || w <= 0 || h <= 0 {
		return
	}
	col := c.ComfortColor
	col.A = uint8(a*255 + 0.5)
	paint.FillShape(ops, col, clip.Rect{Max: image.Pt(w, h)}.Op())
}

// peComfortOn reports whether a PDF page shows the veil: the document-wide
// switch (this notebook's PDF pages, user 22 Dec: one switch for the whole
// PDF) or the page's own older mark (kept for compatibility).
func (c *Canvas) pageComfortOn(p *document.Page) bool {
	return p.Comfort || (c.Doc != nil && c.Doc.ComfortPDF)
}

// comfortPage draws the PDF page's veil over the whole page (including
// the note margins, plan 76 §二.4) when its switch is on.
func (c *Canvas) comfortPage(ops *op.Ops, p *document.Page) bool {
	if !c.pageComfortOn(p) {
		return false
	}
	return c.comfortFill(ops, 0, 0, p.Width, p.Height)
}

// ComfortColorOf returns the current veil colour (for tests).
func (c *Canvas) ComfortColorOf() color.NRGBA { return c.ComfortColor }

// ComfortOn reports whether the veil is active (tests).
func (c *Canvas) ComfortOn() bool { return c.comfortOn() }

// ImageComfort reports whether the selected picture has the veil on.
func (c *Canvas) ImageComfort() bool {
	if c.sel == nil || len(c.sel.items) != 1 {
		return false
	}
	el, ok := c.sel.items[0].item.(*document.RawElement)
	return ok && el.Name == "image" && imageComfortOn(el)
}

func imageComfortOn(el *document.RawElement) bool {
	return el != nil && el.Attr(ComfortAttr) == "1"
}

// CanComfort reports whether the selection is a single picture that can
// carry the veil (same scope as crop: one <image> with pixels).
func (c *Canvas) CanComfort() bool {
	if c.sel == nil || len(c.sel.items) != 1 {
		return false
	}
	el, ok := c.sel.items[0].item.(*document.RawElement)
	return ok && el.Name == "image" && el.Image() != nil
}

// ToggleImageComfort turns the selected picture's veil on or off, one undo
// step (a Splice, like a crop). It reports whether the picture now has it.
func (c *Canvas) ToggleImageComfort() bool {
	if c.sel == nil || len(c.sel.items) != 1 {
		return false
	}
	c.bake()
	si := c.sel.items[0]
	el, ok := si.item.(*document.RawElement)
	if !ok || el.Name != "image" {
		return false
	}
	n := el.Clone()
	on := !imageComfortOn(el)
	if on {
		n.SetAttr(ComfortAttr, "1")
	} else {
		n.DelAttr(ComfortAttr)
	}
	c.History.Do(c.Doc, &document.Splice{Page: c.sel.page, Layer: si.layer, Old: el, New: []document.Item{n}})
	c.sel = newSelection(c.sel.page, []selItem{{si.layer, n}})
	return on
}

// ToggleDocComfort flips this notebook's document-wide PDF eye-comfort
// switch (one switch for the whole PDF), as one undo step; it does nothing
// when the current page is not a PDF. It reports whether the veil is now
// on. Older per-page marks are kept as they are.
func (c *Canvas) ToggleDocComfort() bool {
	if p := c.Doc.Pages[c.Current()]; p.Background.Type != "pdf" {
		return false
	}
	old := c.Doc.ComfortPDF
	nf := !old
	var pdfs []*document.Page
	for _, p := range c.Doc.Pages { // the cached PDF backgrounds must re-record
		if p.Background.Type == "pdf" {
			pdfs = append(pdfs, p)
		}
	}
	c.History.Do(c.Doc, &document.SetDocComfort{Old: old, New: nf, PDFPages: pdfs})
	return nf
}

// PageComfort reports whether the current PDF page shows the veil: the
// document-wide switch or the page's own older mark.
func (c *Canvas) PageComfort() bool {
	p := c.Doc.Pages[c.Current()]
	return p.Background.Type == "pdf" && c.pageComfortOn(p)
}
