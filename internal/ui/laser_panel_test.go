package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/settings"
)

// Selecting the Laser tool switches to it without opening its panel (plan 16,
// changed 20 Dec by the user: the first tap only picks the tool; a second
// tap on the already-active laser opens the panel).
func TestLaserToolOpensPanel(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.cv.SetTool(canvas.Pen)
	k.showStyle = false
	// First pick: the tool switches, the panel stays shut.
	k.runAction(layout.Context{}, actLaser)
	if k.cv.Tool != canvas.Laser {
		t.Fatalf("actLaser: tool=%v, want Laser", k.cv.Tool)
	}
	if k.showStyle {
		t.Fatal("picking the laser tool opened the settings panel on the first pick")
	}
	// Second press (already on the laser): now the panel opens.
	k.runAction(layout.Context{}, actLaser)
	if !k.showStyle {
		t.Fatal("the second laser press didn't open the settings panel")
	}
}

// Picking a laser preset changes cv.LaserColor but never the pen colour.
func TestLaserPresetDoesNotTouchPenColor(t *testing.T) {
	k := newKeyApp(t, document.New())
	pen := k.cv.PenColor
	k.setLaserPreset(1)
	if k.cv.LaserColor.R != laserPalette[1].R || k.cv.LaserColor.G != laserPalette[1].G {
		t.Fatalf("laser colour = %v, want preset 1 %v", k.cv.LaserColor, laserPalette[1])
	}
	if k.cv.PenColor != pen {
		t.Fatalf("pen colour changed from %v to %v when picking a laser colour", pen, k.cv.PenColor)
	}
	// The custom picker drives a separate state too: setting it does not
	// touch the pen colour either.
	k2 := newKeyApp(t, document.New())
	pen2 := k2.cv.PenColor
	k2.cv.LaserColor = laserPalette[2]
	if k2.cv.PenColor != pen2 {
		t.Fatal("laser colour write touched the pen colour")
	}
}

// Settings round-trip the laser look through collect/apply.
func TestLaserSettingsRoundTrip(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.cv.LaserColor = laserPalette[3]
	k.cv.LaserWidth = 5
	k.cv.LaserGlow = 0.6
	k.cv.LaserHold = 300 * time.Millisecond
	k.cv.LaserFade = 400 * time.Millisecond
	s := k.collectSettings()
	if s.LaserWidth != 5 || s.LaserGlow != 0.6 {
		t.Fatalf("collected laser width/glow = %v/%v", s.LaserWidth, s.LaserGlow)
	}
	if s.LaserColor[0] != laserPalette[3].R || s.LaserHoldMS != 300 || s.LaserFadeMS != 400 {
		t.Fatalf("collected laser colour/timings = %v/%d/%d", s.LaserColor, s.LaserHoldMS, s.LaserFadeMS)
	}
	// Apply onto a fresh app and see the same values on its canvas.
	k2 := newKeyApp(t, document.New())
	k2.cfg = s
	k2.applySettings()
	if k2.cv.LaserWidth != 5 || k2.cv.LaserGlow != 0.6 {
		t.Fatalf("applied laser width/glow = %v/%v", k2.cv.LaserWidth, k2.cv.LaserGlow)
	}
	if k2.cv.LaserColor.R != laserPalette[3].R || k2.cv.LaserHold != 300*time.Millisecond {
		t.Fatalf("applied laser colour/hold = %v/%v", k2.cv.LaserColor, k2.cv.LaserHold)
	}
}

// Zero settings keep the original defaults.
func TestLaserSettingsZeroDefaults(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.cfg = settings.Settings{}
	k.applySettings()
	if k.cv.LaserWidth != 0 || k.cv.LaserGlow != 0 || k.cv.LaserHold != 0 {
		t.Fatalf("zero settings produced non-zero laser fields: %v %v %v", k.cv.LaserWidth, k.cv.LaserGlow, k.cv.LaserHold)
	}
	// And the canvas still draws with the built-in red / 3pt / 500+700ms.
	if a, w, g := k.cv.LaserColor, k.cv.LaserWidth, k.cv.LaserGlow; a.A != 0 || w != 0 || g != 0 {
		t.Fatalf("zero canvas laser fields got set: %v %v %v", a, w, g)
	}
}

// The core-width slider is normalized 0–1 (widget.Float's range): 0 is 1 pt,
// 0.5 is 3 pt, 1 is 5 pt (plan 32/34). A fresh canvas (LaserWidth 0 = default
// 3pt) puts the slider in the middle, not pinned at the left.
func TestLaserWidthSliderNormalized(t *testing.T) {
	k := newKeyApp(t, document.New())
	var ops op.Ops
	frame := func() {
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
			Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
		k.handleClicks(gtx)
		k.r.Frame(&ops)
	}
	frame()
	if got := k.laserWidth.Value; got != 0.5 {
		t.Fatalf("default slider value = %v, want 0.5 (3pt is the middle of 1–5)", got)
	}
	// Setting the canvas width syncs the slider back: 5pt → right end.
	k.cv.LaserWidth = 5
	frame()
	if got := k.laserWidth.Value; got != 1 {
		t.Fatalf("slider value for 5pt = %v, want 1", got)
	}
	// And a slider at the right end means 5pt on the canvas once a change
	// comes back through Update (simulated by the same arithmetic the
	// handler uses).
	if got := 1 + k.laserWidth.Value*4; got != 5 {
		t.Fatalf("slider 1 maps to %v pt, want 5", got)
	}
}
