package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
)

// Plan 57: the pages panel auto-hides. The pointer near the left edge brings
// it out; leaving the hot strip and the panel closes it after pagesLinger;
// clicking Pages pins it open (and clicking again lets it hide); the close
// button always closes it.
func TestPagesPanelAutoHide(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	k.pagesPin, k.showPages = false, false
	k.cfg.KeepButtons = true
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
	frame()
	if k.showPages {
		t.Fatal("pages panel shows with the pointer elsewhere")
	}
	// Plan 57 follow-up: the hot strip is a thin sliver at the very edge —
	// 8 px in (the old 48 dp strip) no longer summons the panel.
	k.pointerAt = image.Pt(8, 400)
	frame()
	if k.showPages {
		t.Fatal("pointer 8 px in from the left edge summoned the pages panel (hot strip should be edge-only)")
	}
	// Pointer at the very left edge: the panel comes out.
	k.pointerAt = image.Pt(1, 400)
	frame()
	if !k.showPages {
		t.Fatal("pointer at the left edge didn't bring the pages panel out")
	}
	// Pointer moves away: stays briefly (linger), then closes.
	k.pointerAt = image.Pt(900, 400)
	frame()
	if !k.showPages {
		t.Fatal("panel closed at once (no linger)")
	}
	for i := 0; i < 60 && k.showPages; i++ {
		frame()
	}
	if k.showPages {
		t.Fatalf("panel didn't close after the pointer left (linger %v)", pagesLinger)
	}
	// The Pages button summons it (no pin): with the pointer away it hides
	// again after the linger.
	k.showPages = true
	k.pagesShownAt = now
	k.pointerAt = image.Pt(900, 400)
	for i := 0; i < 60 && k.showPages; i++ {
		frame()
	}
	if k.showPages {
		t.Fatal("pages panel summoned by the button didn't auto-hide")
	}
	// A pinned panel (from a saved setting) stays open until X.
	k.pagesPin, k.showPages = true, true
	k.pointerAt = image.Pt(900, 400)
	for i := 0; i < 60; i++ {
		frame()
	}
	if !k.showPages {
		t.Fatal("pinned pages panel closed")
	}
	k.closePages.Click()
	frame()
	if k.showPages || k.pagesPin {
		t.Fatalf("close button: show=%v pin=%v, want false/false", k.showPages, k.pagesPin)
	}
	// Hovering while the pointer is over the panel itself keeps it open.
	k.pointerAt = image.Pt(1, 400)
	frame()
	k.pointerAt = image.Pt(100, 400)
	frame()
	k.pointerAt = image.Pt(100, 420)
	frame()
	if !k.showPages {
		t.Fatal("panel closed while the pointer was over it")
	}
}

// Plan 57: the pages panel sits flush at the left edge (no left inset), so
// the minimap has no white strip to its left.
func TestPagesPanelFlushLeft(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	k.pagesPin = true
	k.showPages = true
	k.cv.SetDocument(document.New())
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
	k.canvasArea(gtx)
	r := pagesPanelRect(gtx, 64)
	if r.Min.X != 0 {
		t.Fatalf("pages panel left %d, want 0 (flush with the window edge)", r.Min.X)
	}
	if r.Max.X != 184 {
		t.Fatalf("pages panel width %d, want 184", r.Max.X)
	}
}
