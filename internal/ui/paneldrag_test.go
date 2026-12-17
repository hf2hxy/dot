package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
)

func TestClampOffsetKeepsPanelInWindow(t *testing.T) {
	win := image.Pt(1000, 800)
	sz := image.Pt(300, 200)
	base := f32.Pt(350, 64)
	// A small offset passes through unchanged.
	if got := clampOffset(f32.Pt(40, -20), base, sz, win); got != f32.Pt(40, -20) {
		t.Fatalf("small offset changed: %v", got)
	}
	// Dragging far right stops at the window's right edge.
	got := clampOffset(f32.Pt(5000, 0), base, sz, win)
	if x := base.X + got.X; x != float32(win.X-sz.X) {
		t.Fatalf("right clamp: x=%v, want %v", x, float32(win.X-sz.X))
	}
	// Dragging far left/top stops at 0.
	got = clampOffset(f32.Pt(-5000, -5000), base, sz, win)
	if base.X+got.X != 0 || base.Y+got.Y != 0 {
		t.Fatalf("left/top clamp: %v", got)
	}
	// Dragging far down stops at the bottom edge.
	got = clampOffset(f32.Pt(0, 5000), base, sz, win)
	if y := base.Y + got.Y; y != float32(win.Y-sz.Y) {
		t.Fatalf("bottom clamp: y=%v, want %v", y, float32(win.Y-sz.Y))
	}
}
