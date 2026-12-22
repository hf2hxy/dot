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

// Plan 76 follow-up (user, 22 Dec): the strength slider is the switch.
// Dragging it to 0 turns the PDF veil off, any value above 0 turns it on.
func TestComfortStrengthSliderIsTheSwitch(t *testing.T) {
	doc := document.New()
	doc.Pages[0].Background.Type = "pdf"
	k := newPaletteApp(t)
	k.home = false
	k.setupPin, k.showSetup = true, true
	k.cfg.KeepButtons = true
	k.applyComfort()
	now := time.Now()
	frame := func() {
		now = now.Add(16 * time.Millisecond)
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
			Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
		k.handleClicks(gtx)
		k.canvasArea(gtx)
		k.r.Frame(&ops)
	}
	frame()
	frame()
	// Start at 0: no veil.
	k.cfg.ComfortStrength = 0
	k.applyComfort()
	frame()
	if k.cv.ComfortOn() {
		t.Fatal("strength 0 should be off")
	}
	// Above zero: on.
	k.cfg.ComfortStrength = 0.5
	k.applyComfort()
	frame()
	if !k.cv.ComfortOn() {
		t.Fatal("strength 0.5 should be on")
	}
	if k.cv.ComfortStrength != 0.5 {
		t.Fatalf("canvas strength %v, want 0.5", k.cv.ComfortStrength)
	}
	// Back to 0: off.
	k.cfg.ComfortStrength = 0
	k.applyComfort()
	frame()
	if k.cv.ComfortOn() {
		t.Fatal("strength back to 0 should turn the veil off")
	}
}
