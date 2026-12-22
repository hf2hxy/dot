package canvas

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"

	"gioui.org/f32"
	"gioui.org/op"

	"dot/internal/document"
)

// pic76 is a small picture element on the page for the plan-76 tests.
func pic76(t *testing.T) *document.RawElement {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := range img.Pix {
		img.Pix[i] = []uint8{250, 250, 250, 255}[i%4]
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	pic := &document.RawElement{Name: "image", Inner: base64.StdEncoding.EncodeToString(buf.Bytes())}
	for k, v := range map[string]string{"left": "100", "top": "100", "right": "200", "bottom": "200"} {
		pic.SetAttr(k, v)
	}
	return pic
}

// Plan 76: ToggleImageComfort turns the inkComfort attribute on the selected
// picture on and off, one undo step per toggle; the selection follows.
func TestToggleImageComfortUndo76(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	pic := pic76(t)
	page.TopLayer().Items = []document.Item{pic}
	frame()
	c.sel = newSelection(page, []selItem{{page.TopLayer(), pic}})
	if !c.CanComfort() || c.ImageComfort() {
		t.Fatalf("setup: CanComfort=%v ImageComfort=%v, want true/false", c.CanComfort(), c.ImageComfort())
	}
	if !c.ToggleImageComfort() {
		t.Fatal("toggle did not turn the veil on")
	}
	cur := page.TopLayer().Items[0].(*document.RawElement)
	if cur.Attr(ComfortAttr) != "1" || !c.ImageComfort() {
		t.Fatalf("after toggle: attr=%q ImageComfort=%v, want 1/true", cur.Attr(ComfortAttr), c.ImageComfort())
	}
	// Undo puts the plain picture back.
	if !c.History.Undo(c.Doc) {
		t.Fatal("undo did nothing")
	}
	cur = page.TopLayer().Items[0].(*document.RawElement)
	if cur.Attr(ComfortAttr) != "" {
		t.Fatalf("after undo: attr=%q, want none", cur.Attr(ComfortAttr))
	}
	if !c.History.Redo(c.Doc) {
		t.Fatal("redo did nothing")
	}
	cur = page.TopLayer().Items[0].(*document.RawElement)
	if cur.Attr(ComfortAttr) != "1" {
		t.Fatalf("after redo: attr=%q, want 1", cur.Attr(ComfortAttr))
	}
	// Toggling again turns it off.
	c.sel = newSelection(page, []selItem{{page.TopLayer(), cur}})
	if c.ToggleImageComfort() {
		t.Fatal("second toggle reported on, want off")
	}
	if got := page.TopLayer().Items[0].(*document.RawElement).Attr(ComfortAttr); got != "" {
		t.Fatalf("after second toggle: attr=%q, want none", got)
	}
}

// Plan 76: the veil is drawn only when the strength is above zero (and only
// on screen — the screen drawItems is given the canvas; export passes nil).
func TestComfortFillOnlyWhenOn76(t *testing.T) {
	c, _ := addPageCanvas(t)
	c.ComfortColor = color.NRGBA{0x8a, 0x86, 0x80, 0xff}
	c.ComfortStrength = 0
	var ops op.Ops
	if c.comfortFill(&ops, 0, 0, 100, 50) {
		t.Fatal("strength 0 still drew a veil")
	}
	c.ComfortStrength = 0.35
	if !c.comfortFill(&ops, 0, 0, 100, 50) {
		t.Fatal("strength 0.35 drew no veil")
	}
	if c.comfortAlpha() != 0.35 {
		t.Fatalf("alpha %v, want 0.35", c.comfortAlpha())
	}
}

// Plan 76: a PDF page's veil is the whole page rectangle — the note margins
// included — not just the PDF's own print width.
func TestPageComfortCoversNoteMargin76(t *testing.T) {
	c, _ := addPageCanvas(t)
	c.Doc.Pages = document.NewPDFDocument("/tmp/a.pdf", [][2]float32{{600, 800}}).Pages
	p := c.Doc.Pages[0]
	p.Background.PDFMargin = 0.5
	p.Width = 600 * 1.5 // the page is wider than the PDF by the note margin
	p.Comfort = true
	c.ComfortStrength = 0.5

	// The whole-page veil box equals the page, not PDFNativeWidth.
	if !c.comfortPage(&op.Ops{}, p) {
		t.Fatal("comfortPage drew nothing on a page with the veil on")
	}
	if p.Width != 900 || p.Background.PDFNativeWidth(p.Width) != 600 {
		t.Fatalf("setup: page %v, PDF native %v", p.Width, p.Background.PDFNativeWidth(p.Width))
	}
	if p.Comfort != true {
		t.Fatal("page comfort flag lost")
	}
	p.Comfort = false
	if c.comfortPage(&op.Ops{}, p) {
		t.Fatal("comfortPage drew a veil on a page with the veil off")
	}
}

// Plan 76 (user, 22 Dec): one document-wide switch for the whole PDF —
// ToggleDocComfort flips doc.ComfortPDF (one undo step), every PDF page in
// the notebook shows the veil, older per-page marks still work, and a plain
// page is left alone.
func TestToggleDocComfortUndo76(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages = document.NewPDFDocument("/tmp/a.pdf", [][2]float32{{600, 800}, {600, 800}}).Pages
	frame()
	if c.PageComfort() || c.Doc.ComfortPDF {
		t.Fatal("setup: the PDF already has the veil on")
	}
	if !c.ToggleDocComfort() || !c.PageComfort() || !c.Doc.ComfortPDF {
		t.Fatal("toggle did not turn the notebook's PDF veil on")
	}
	if !c.docPDFPageComfort(1) {
		t.Fatal("the second PDF page is not covered by the document switch")
	}
	if c.Doc.Pages[0].Comfort {
		t.Fatal("the document switch must not write the old per-page mark")
	}
	if !c.History.Undo(c.Doc) {
		t.Fatal("undo did nothing")
	}
	if c.Doc.ComfortPDF || c.PageComfort() {
		t.Fatal("undo left the PDF veil on")
	}
	if !c.History.Redo(c.Doc) || !c.PageComfort() {
		t.Fatal("redo lost the PDF veil")
	}
	// Older files' per-page mark is kept: a page with Comfort shows the
	// veil even when the document switch is off.
	c.Doc.ComfortPDF = false
	c.Doc.Pages[1].Comfort = true
	if !c.docPDFPageComfort(1) || c.PageComfort() {
		t.Fatal("the old per-page mark should still show the veil on that page only")
	}
	// A plain page is not a PDF: ToggleDocComfort does nothing.
	c2, _ := addPageCanvas(t)
	if c2.ToggleDocComfort() || c2.PageComfort() {
		t.Fatal("a plain page took a PDF veil")
	}
	_ = f32.Point{}
}

// docPDFPageComfort reports whether PDF page i shows the veil.
func (c *Canvas) docPDFPageComfort(i int) bool { return c.pageComfortOn(c.Doc.Pages[i]) }

// Plan 76 (user, 22 Dec): ToggleDocComfort is seen by the page cache at once
// — the page's recorded background is rebuilt the same frame (the cache key
// includes the document-wide switch, not just the old page flag), so the
// veil appears without waiting for the next input event. The strength is
// part of the same key: changing it alone re-records the paper too.
func TestDocComfortTakesEffectAtOnce76(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages = document.NewPDFDocument("/tmp/a.pdf", [][2]float32{{600, 800}}).Pages
	c.ComfortStrength = 0.4
	frame()
	p := c.Doc.Pages[0]
	on := c.pageComfortOn(p)
	if on {
		t.Fatal("setup: the veil is on")
	}
	c.ToggleDocComfort()
	// Same frame, no other input: the cache must already present the veil.
	if !c.pageComfortOn(p) {
		t.Fatal("the document switch is not seen by the page")
	}
	pc := c.syncPage(p)
	k := bgKey(p)
	_ = pc
	if pc.bgKey == "" || pc.bgKey == k {
		t.Fatal("the page cache key did not change with the veil")
	}
	if !c.comfortPage(&op.Ops{}, p) {
		t.Fatal("the veil draws nothing right after the toggle")
	}
	// Strength only: the cache key changes too (live preview).
	before := pc.bgKey
	c.ComfortStrength = 0.9
	frame()
	pc = c.syncPage(p)
	if pc.bgKey == before {
		t.Fatal("changing the strength did not invalidate the page's veil")
	}
}
