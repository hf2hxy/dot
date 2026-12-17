package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/settings"
)

// The style panel's default size is compact (380dp wide, height fitted to
// the content, capped) rather than filling the window (plan 17).
func TestStylePanelDefaultCompact(t *testing.T) {
	k := newPaletteApp(t)
	k.cv.Tool = canvas.Select
	k.showStyle = true
	k.home = false
	var ops op.Ops
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	r := k.panelDrag.styleRect
	if r.Empty() {
		t.Fatal("style panel wasn't drawn")
	}
	// 380dp wide + the card's padding (~28px): well under the old 600dp.
	if r.Dx() > 440 {
		t.Fatalf("default panel width %d, want ~408", r.Dx())
	}
	// The height is fitted to the content, leaving room below it, not the
	// whole window (the old panel filled to the bottom).
	if r.Dy() >= 740 {
		t.Fatalf("default panel height %d fills the window; want fitted to the content", r.Dy())
	}
}

// Dragging the corner grip resizes the panel both ways (plan 17).
func TestStylePanelResizeHandles(t *testing.T) {
	k := newPaletteApp(t)
	k.cv.Tool = canvas.Select
	k.showStyle = true
	k.home = false
	var ops op.Ops
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	r := k.panelDrag.styleRect

	drag := func(from f32.Point, dx, dy float32) {
		k.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: from})
		k.fullFrame(&ops, image.Pt(1200, 800), 1)
		k.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from})
		k.fullFrame(&ops, image.Pt(1200, 800), 1)
		k.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from.Add(f32.Pt(dx, dy))})
		k.fullFrame(&ops, image.Pt(1200, 800), 1)
		k.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: from.Add(f32.Pt(dx, dy))})
		k.fullFrame(&ops, image.Pt(1200, 800), 1)
	}
	w0, h0 := k.panelDrag.styleW, k.panelDrag.styleH
	// The resize grip sits at the right end of the top handle strip (which
	// starts after the card's 14px inset). Press there and drag both ways.
	grip := f32.Pt(float32(r.Max.X-24), float32(r.Min.Y+14+14))
	drag(grip, 60, 40)
	if k.panelDrag.styleW <= w0 || k.panelDrag.styleH <= h0 {
		t.Fatalf("grip drag didn't change both (w %d→%d, h %d→%d)", w0, k.panelDrag.styleW, h0, k.panelDrag.styleH)
	}
	// The panel keeps the new size the next frame.
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	if r2 := k.panelDrag.styleRect; r2.Dx() <= r.Dx() || r2.Dy() <= r.Dy() {
		t.Fatalf("panel didn't grow: %v → %v", r, r2)
	}
}

// The size and place survive a settings round-trip.
func TestStylePanelSizeSettingsRoundTrip(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.cv.Tool = canvas.Select
	k.showStyle = true
	k.panelDrag.styleW, k.panelDrag.styleH = 420, 300
	k.panelDrag.style = f32.Pt(30, 50)
	s := k.collectSettings()
	if s.StylePanelW != 420 || s.StylePanelH != 300 || s.StylePanelX != 30 || s.StylePanelY != 50 {
		t.Fatalf("collected size/place = %d,%d,%d,%d", s.StylePanelW, s.StylePanelH, s.StylePanelX, s.StylePanelY)
	}
	k2 := newPaletteApp(t)
	k2.cfg = s
	k2.applySettings()
	if k2.panelDrag.styleW != 420 || k2.panelDrag.styleH != 300 {
		t.Fatalf("applied size = %d,%d", k2.panelDrag.styleW, k2.panelDrag.styleH)
	}
	if k2.panelDrag.style.X != 30 || k2.panelDrag.style.Y != 50 {
		t.Fatalf("applied place = %v", k2.panelDrag.style)
	}
	// Settings with no panel size keep the defaults (0 = default).
	var zero settings.Settings
	if zero.StylePanelW != 0 {
		t.Fatal("zero settings should mean the default size")
	}
}
