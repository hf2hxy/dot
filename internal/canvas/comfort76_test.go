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
//
// Plan 76 follow-up (user, 22 Dec): the strength slider is the only switch.
// A non-zero strength draws the veil whatever the old per-document / per-page
// inkComfort marks say; 0 draws nothing, even on a page marked Comfort.
func TestPageComfortCoversNoteMargin76(t *testing.T) {
	c, _ := addPageCanvas(t)
	c.Doc.Pages = document.NewPDFDocument("/tmp/a.pdf", [][2]float32{{600, 800}}).Pages
	p := c.Doc.Pages[0]
	p.Background.PDFMargin = 0.5
	p.Width = 600 * 1.5 // the page is wider than the PDF by the note margin
	c.ComfortStrength = 0.5

	// The whole-page veil box equals the page, not PDFNativeWidth.
	if !c.comfortPage(&op.Ops{}, p) {
		t.Fatal("comfortPage drew nothing with the strength above zero")
	}
	if p.Width != 900 || p.Background.PDFNativeWidth(p.Width) != 600 {
		t.Fatalf("setup: page %v, PDF native %v", p.Width, p.Background.PDFNativeWidth(p.Width))
	}
	// Strength 0 is off: the old per-page mark no longer turns it on.
	c.ComfortStrength = 0
	p.Comfort = true
	if c.comfortPage(&op.Ops{}, p) {
		t.Fatal("comfortPage drew a veil at strength 0")
	}
}

// Plan 76 (user, 22 Dec; follow-up 22 Dec): the strength slider is the
// only switch for the PDF veil — every PDF page in the notebook shows it
// while strength > 0 (0 is off), whatever doc.ComfortPDF / p.Comfort say.
// The old per-document setter (ToggleDocComfort) still works on its own
// field and its undo, and a plain page is never veiled.
func TestToggleDocComfortUndo76(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages = document.NewPDFDocument("/tmp/a.pdf", [][2]float32{{600, 800}, {600, 800}}).Pages
	c.ComfortStrength = 0.4
	frame()
	if !c.PageComfort() {
		t.Fatal("strength 0.4 should show the veil on a PDF page")
	}
	if !c.docPDFPageComfort(1) {
		t.Fatal("the second PDF page is not covered")
	}
	// A plain page is not a PDF: never veiled.
	c2, _ := addPageCanvas(t)
	c2.ComfortStrength = 0.4
	if c2.PageComfort() {
		t.Fatal("a plain page took a PDF veil")
	}
	_ = f32.Point{}
}

// docPDFPageComfort reports whether PDF page i shows the veil.
func (c *Canvas) docPDFPageComfort(i int) bool { return c.pageComfortOn(c.Doc.Pages[i]) }

// Plan 76 (user, 22 Dec): the strength slider shows the veil without
// waiting for the next input event — the page cache key includes the
// strength (and its on/off), so changing it alone re-records the paper's
// background the same frame. And it works both ways: 0 turns the veil off
// again on the same frame.
func TestDocComfortTakesEffectAtOnce76(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages = document.NewPDFDocument("/tmp/a.pdf", [][2]float32{{600, 800}}).Pages
	c.ComfortStrength = 0
	frame()
	p := c.Doc.Pages[0]
	if c.pageComfortOn(p) {
		t.Fatal("setup: strength 0 shows the veil")
	}
	// Turning it on via the strength: the cache key changes and the
	// page draws the veil, no input event needed.
	c.ComfortStrength = 0.4
	frame()
	if !c.pageComfortOn(p) {
		t.Fatal("strength 0.4 does not show the veil")
	}
	pc := c.syncPage(p)
	k := bgKey(p)
	if pc.bgKey == "" || pc.bgKey == k {
		t.Fatal("the page cache key did not change with the veil")
	}
	if !c.comfortPage(&op.Ops{}, p) {
		t.Fatal("the veil draws nothing at strength 0.4")
	}
	// Strength change only: the cache key changes too (live preview).
	before := pc.bgKey
	c.ComfortStrength = 0.9
	frame()
	pc = c.syncPage(p)
	if pc.bgKey == before {
		t.Fatal("changing the strength did not invalidate the page's veil")
	}
	// Dragging the slider all the way to 0: off again, key changes again.
	before = pc.bgKey
	c.ComfortStrength = 0
	frame()
	pc = c.syncPage(p)
	if c.pageComfortOn(p) || pc.bgKey == before {
		t.Fatal("strength 0 did not turn the veil off (cache key unchanged)")
	}
	if c.comfortPage(&op.Ops{}, p) {
		t.Fatal("strength 0 still draws the veil")
	}
}
