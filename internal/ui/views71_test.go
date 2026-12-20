package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
	"dot/internal/settings"
)

func emptyViewBook() settings.ViewBook {
	return settings.ViewBook{ByKey: map[string]settings.ViewState{}}
}

// Plan 71: setDocument restores the saved reading position of the path
// (via the canvas pending view), and recordView files the position under
// the open path. A notebook with no path is never recorded.
func TestViewRestoreRecordRoundTrip(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	k.viewBook = emptyViewBook()
	k.cfg.KeepButtons = true
	k.cfg.OpenLast = false
	size := image.Pt(1200, 800)
	now := time.Now()
	frame := func() {
		now = now.Add(16 * time.Millisecond)
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
			Constraints: layout.Exact(size), Source: k.r.Source()}
		k.handleClicks(gtx)
		k.canvasArea(gtx)
		k.r.Frame(&ops)
	}

	// A 3-page notebook opened by path: no saved view yet -> starts at top.
	path := "/tmp/plan71-note.dott"
	doc3 := document.New()
	for range 2 {
		p := document.NewPage(doc3.Pages[0].Width, doc3.Pages[0].Height, document.StyleLined, document.White)
		doc3.Pages = append(doc3.Pages, p)
	}
	k.setDocument(doc3, path)
	frame()
	frame()

	// Scroll down to page 2 (middle of the last page), then record.
	k.cv.ScrollToPage(2)
	for range 80 {
		frame()
	}
	k.recordView()
	rec, ok := k.viewBook.ByKey[path]
	if !ok || rec.Page != 2 {
		t.Fatalf("recorded %+v ok %v, want page 2", rec, ok)
	}

	// Reopen the same path: the view must land back on the recorded page.
	k.setDocument(document.New(), "/tmp/other.dott")
	frame()
	k.setDocument(doc3, path)
	frame()
	frame()
	if cur := k.cv.Current(); cur != 2 {
		t.Fatalf("after reopen: current page %d, want 2 (the saved position)", cur)
	}

	// An untitled notebook (no path) records nothing new.
	k.setDocument(document.New(), "")
	frame()
	before := len(k.viewBook.Order)
	k.cv.ScrollToPage(0)
	frame()
	k.recordView()
	if len(k.viewBook.Order) != before {
		t.Fatalf("untitled notebook wrote a view: %v", k.viewBook.Order)
	}
}
