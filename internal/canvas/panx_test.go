package canvas

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/document"
	"dot/internal/input"
)

// Plan 03 (user, 23 Dec): the Note margin widens the page on both sides
// while the printed PDF words stay put on screen. The view does not stay
// "the page column is centred in the view": its offset U is pinned so the
// page's own middle (which the PDF is centred on) keeps its screen x, and
// U may sit past the slack the plain pan is clamped to while anchoring.
func TestNoteMarginAnchorsView(t *testing.T) {
	doc := document.New()
	doc.Pages[0].Width, doc.Pages[0].Height = 1000, 800
	doc.Pages[0].Background.Type = "pdf"
	doc.Pages[0].Background.PDFMargin = 0
	c := New(doc, &document.History{}, input.NewProvider(), material.NewTheme())
	c.Zoom = 1
	var o op.Ops
	gtx := layout.Context{Ops: &o, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1200, 800))}
	c.Layout(gtx)
	at := f32.Pt(500, 200) // the PDF middle: half of the PDF's width
	before, _ := c.PageToScreen(0, at)

	c.PinPDFCentre()
	doc.Pages[0].Background.PDFMargin = 0.5
	doc.Pages[0].Width = 1500
	c.Layout(gtx)
	after, _ := c.PageToScreen(0, at)
	if abs32(after.X-before.X) > 0.75 {
		t.Fatalf("words moved on screen: %v -> %v", before.X, after.X)
	}
	if doc.Pages[0].Width != 1500 || doc.Pages[0].Background.PDFLeftMargin(1500) != 250 {
		t.Fatalf("page width %v left margin %v", doc.Pages[0].Width, doc.Pages[0].Background.PDFLeftMargin(1500))
	}
	// Release: the pin is gone; the page is centred again.
	c.ReleasePDFCentre()
	c.Layout(gtx)
	mid, _ := c.PageToScreen(0, f32.Pt(750, 200))
	if abs32(mid.X-600) > 0.75 {
		t.Fatalf("page centre at %v after release, want 600", mid.X)
	}
}
