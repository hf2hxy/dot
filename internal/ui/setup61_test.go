package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// Plan 61: the page-setup panel auto-hides like the pages panel (plan 57).
// The pointer near the right edge brings it out; leaving the hot strip and
// the panel closes it after setupLinger; the Page setup button just summons
// it (no pin); the close button always closes it.
func TestSetupPanelAutoHide(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	k.showSetup = false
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
	if k.showSetup {
		t.Fatal("setup panel shows with the pointer elsewhere")
	}
	// Plan 61 follow-up: the hot strip is edge-only — 8 px in from the right
	// (the old 48 dp strip) no longer summons the panel.
	k.pointerAt = image.Pt(1192, 400)
	frame()
	if k.showSetup {
		t.Fatal("pointer 8 px in from the right edge summoned the setup panel (hot strip should be edge-only)")
	}
	// Pointer at the very right edge: the panel comes out.
	k.pointerAt = image.Pt(1199, 400)
	frame()
	if !k.showSetup {
		t.Fatal("pointer at the right edge didn't bring the setup panel out")
	}
	// Pointer moves away: stays briefly (linger), then closes.
	k.pointerAt = image.Pt(200, 400)
	frame()
	if !k.showSetup {
		t.Fatal("panel closed at once (no linger)")
	}
	for i := 0; i < 60 && k.showSetup; i++ {
		frame()
	}
	if k.showSetup {
		t.Fatalf("panel didn't close after the pointer left (linger %v)", setupLinger)
	}
	// The Page setup button summons it (no pin): with the pointer away it
	// hides again after the linger.
	k.showSetup = true
	k.setupShownAt = now
	k.pointerAt = image.Pt(200, 400)
	for i := 0; i < 60 && k.showSetup; i++ {
		frame()
	}
	if k.showSetup {
		t.Fatal("setup panel summoned by the button didn't auto-hide")
	}
	// Reopen, then close with X while the pointer is away (as in plan 57:
	// with the pointer still on the panel/hot strip the hover summons it back).
	k.pointerAt = image.Pt(1199, 400)
	frame()
	if !k.showSetup {
		t.Fatal("panel didn't reopen at the right edge")
	}
	k.pointerAt = image.Pt(200, 400)
	frame()
	k.closeSetup.Click()
	frame()
	if k.showSetup {
		t.Fatal("close button didn't close the panel")
	}
	// Hovering while the pointer is over the panel itself keeps it open.
	k.pointerAt = image.Pt(1199, 400)
	frame()
	k.pointerAt = image.Pt(1000, 400) // inside the 300 dp panel, outside the edge hot strip
	frame()
	k.pointerAt = image.Pt(1000, 420)
	frame()
	if !k.showSetup {
		t.Fatal("panel closed while the pointer was over it")
	}
}

func TestSetupPanelRect(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
	r := setupPanelRect(gtx, image.Pt(1200, 800), 64, 10)
	// 300 dp wide, standing off 10 dp from the right edge, top 64, bottom 70.
	if r.Min.X != 1200-10-300 || r.Max.X != 1200-10 {
		t.Fatalf("setup panel x = [%d,%d], want [%d,%d]", r.Min.X, r.Max.X, 1200-10-300, 1200-10)
	}
	if r.Min.Y != 64 || r.Max.Y != 800-70 {
		t.Fatalf("setup panel y = [%d,%d], want [%d,%d]", r.Min.Y, r.Max.Y, 64, 800-70)
	}
}
