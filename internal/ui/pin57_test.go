package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// Plan 57 follow-up (user, 19 Dec 21:01): each panel carries a pin. Pinned,
// the panel stays open regardless of the pointer; unpinning returns it to
// the auto-hide rule; closing also drops the pin.
func TestPanelPinsKeepPanelsOpen(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	k.pagesPin, k.setupPin = false, false
	k.showPages, k.showSetup = false, false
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
	// Both panels start hidden with the pointer away.
	k.pointerAt = image.Pt(600, 400)
	frame()

	// --- Pages pin ---
	// Summon the panel from the left edge, then pin it and move the pointer
	// away: it must stay open past the linger.
	k.pointerAt = image.Pt(1, 400)
	frame()
	if !k.showPages {
		t.Fatal("pages panel didn't come out at the left edge")
	}
	k.pinPages.Click()
	frame()
	if !k.pagesPin || !k.showPages {
		t.Fatalf("after pin: pin=%v show=%v, want true/true", k.pagesPin, k.showPages)
	}
	k.pointerAt = image.Pt(900, 400)
	for i := 0; i < 60; i++ {
		frame()
	}
	if !k.showPages {
		t.Fatal("pinned pages panel auto-hid when the pointer left")
	}
	// Unpin with the pointer away: the linger countdown starts now, and
	// the panel closes after pagesLinger.
	k.pinPages.Click()
	frame()
	if k.pagesPin {
		t.Fatal("pin click did not unpin the pages panel")
	}
	for i := 0; i < 60 && k.showPages; i++ {
		frame()
	}
	if k.showPages {
		t.Fatal("unpinned pages panel stayed open with the pointer away")
	}
	// Pinned again, the close button closes the panel and drops the pin.
	k.pointerAt = image.Pt(1, 400)
	frame()
	k.pinPages.Click()
	frame()
	k.pointerAt = image.Pt(900, 400)
	k.closePages.Click()
	frame()
	if k.showPages || k.pagesPin {
		t.Fatalf("close button on a pinned panel: show=%v pin=%v, want false/false", k.showPages, k.pagesPin)
	}

	// --- Page-setup pin (mirror, right edge) ---
	k.pointerAt = image.Pt(1199, 400)
	frame()
	if !k.showSetup {
		t.Fatal("setup panel didn't come out at the right edge")
	}
	k.pinSetup.Click()
	frame()
	if !k.setupPin || !k.showSetup {
		t.Fatalf("after pin: pin=%v show=%v, want true/true", k.setupPin, k.showSetup)
	}
	k.pointerAt = image.Pt(200, 400)
	for i := 0; i < 60; i++ {
		frame()
	}
	if !k.showSetup {
		t.Fatal("pinned setup panel auto-hid when the pointer left")
	}
	// Unpin: it closes after the linger.
	k.pinSetup.Click()
	frame()
	if k.setupPin {
		t.Fatal("pin click did not unpin the setup panel")
	}
	for i := 0; i < 60 && k.showSetup; i++ {
		frame()
	}
	if k.showSetup {
		t.Fatal("unpinned setup panel stayed open with the pointer away")
	}
	// Close button while pinned drops the pin too.
	k.pointerAt = image.Pt(1199, 400)
	frame()
	k.pinSetup.Click()
	frame()
	k.pointerAt = image.Pt(200, 400)
	k.closeSetup.Click()
	frame()
	if k.showSetup || k.setupPin {
		t.Fatalf("close button on a pinned setup panel: show=%v pin=%v, want false/false", k.showSetup, k.setupPin)
	}
}

// The pins survive an apply/collect settings round trip: pinned open is
// remembered, exactly like the pages pin already was (ShowPages).
func TestPanelPinsPersist(t *testing.T) {
	k := newPaletteApp(t)
	k.pagesPin, k.setupPin = true, true
	s := k.collectSettings()
	if !s.ShowPages || !s.ShowSetup {
		t.Fatalf("collect: ShowPages=%v ShowSetup=%v, want true/true", s.ShowPages, s.ShowSetup)
	}
	k.pagesPin, k.setupPin = false, false
	k.cfg = s
	k.applySettings()
	if !k.pagesPin || !k.setupPin || !k.showPages || !k.showSetup {
		t.Fatalf("apply: pagesPin=%v setupPin=%v showPages=%v showSetup=%v, want all true",
			k.pagesPin, k.setupPin, k.showPages, k.showSetup)
	}
}
