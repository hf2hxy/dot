package canvas

import (
	"testing"

	"dot/internal/document"
)

// docN makes a document with n A4 pages so the tests can scroll to a page
// in the middle of a real column.
func docN(n int) *document.Document {
	d := document.New()
	for i := 1; i < n; i++ {
		p := document.NewPage(d.Pages[0].Width, d.Pages[0].Height, document.StyleLined, document.White)
		d.Pages = append(d.Pages, p)
	}
	return d
}

// Plan 71: ViewSnapshot reports the reading position and SetPendingView
// puts the view back there — same page, same point on it, same zoom — and
// only once (the pending view is consumed; later scrolling stays).
func TestPendingViewRestoresSnapshot(t *testing.T) {
	doc := docN(40)
	c, frame := addPageCanvas(t) // real router + 1000x1600 @2x
	c.SetDocument(doc)
	frame() // settle: scale/view measured
	// Put the view at page 20, zoomed 150% (as a reader would have left it).
	c.ZoomTo(1.5)
	for range 40 {
		frame()
	}
	c.ScrollToPage(20)
	for range 60 {
		frame()
	}
	page, x, y, zoom, ok := c.ViewSnapshot()
	if !ok || page != 20 {
		t.Fatalf("ViewSnapshot: page %d ok %v, want page 20", page, ok)
	}
	if zoom < 1.49 {
		t.Fatalf("snapshot zoom %v, want ~1.5", zoom)
	}
	// Close and reopen: a fresh document, no position.
	c.SetDocument(docN(40))
	frame()
	// Restore the snapshot: the pending view is applied on the first
	// measured frame after SetDocument.
	c.SetPendingView(page, x, y, zoom)
	c.SetDocument(docN(40))
	frame()
	frame()
	gotPage, gx, gy, gotZoom, ok := c.ViewSnapshot()
	if !ok || gotPage != page {
		t.Fatalf("after restore: page %d ok %v, want %d", gotPage, ok, page)
	}
	if d := absf(gx-x) + absf(gy-y); d > 1.5 {
		t.Fatalf("after restore: view centre (%v,%v), want (%v,%v)", gx, gy, x, y)
	}
	if absf(gotZoom-zoom) > 0.01 {
		t.Fatalf("after restore: zoom %v, want %v", gotZoom, zoom)
	}
	// The restore must not apply a second time: scrolling away stays.
	c.ScrollToPage(3)
	for range 60 {
		frame()
	}
	if p2, _, _, _, _ := c.ViewSnapshot(); p2 != 3 {
		t.Fatalf("after scrolling away: page %d, want 3 (pending view applied again?)", p2)
	}
}

// Plan 71: a page index beyond the document clamps to the last page, a
// zero zoom keeps the current zoom, and nothing panics.
func TestPendingViewClamps(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.SetDocument(docN(3))
	frame()
	c.SetPendingView(99, 1e6, -5, 0)
	c.SetDocument(docN(3))
	frame()
	frame()
	page, x, y, zoom, ok := c.ViewSnapshot()
	if !ok || page != 2 {
		t.Fatalf("clamped page %d ok %v, want 2", page, ok)
	}
	if zoom != 1.25 {
		t.Fatalf("zoom %v, want the default 1.25 (zero in the snapshot keeps the current zoom)", zoom)
	}
	p := c.Doc.Pages[2]
	if x < 0 || x > p.Width || y < 0 || y > p.Height {
		t.Fatalf("point (%v,%v) outside clamped page", x, y)
	}
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
