package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
)

// Plan 57 follow-up: the pulse is one cycle a second, bright at the start,
// dim at half way, bright again at the end; it stays within 0..1.
func TestMinimapPulseAt(t *testing.T) {
	base := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	if v := minimapPulseAt(base); v < 0.99 {
		t.Fatalf("pulse at the start of a cycle %v, want 1", v)
	}
	if v := minimapPulseAt(base.Add(minimapPulse / 2)); v > 0.01 {
		t.Fatalf("pulse at half a cycle %v, want 0", v)
	}
	if v := minimapPulseAt(base.Add(minimapPulse)); v < 0.99 {
		t.Fatalf("pulse after one cycle %v, want 1 again", v)
	}
	// monotone fade through the first half, then back up
	prev := minimapPulseAt(base)
	for i := 1; i <= 10; i++ {
		v := minimapPulseAt(base.Add(minimapPulse * time.Duration(i) / 20))
		if v > prev+1e-6 {
			t.Fatalf("pulse rose while fading: %v -> %v at step %d", prev, v, i)
		}
		prev = v
	}
	for i := 11; i <= 20; i++ {
		v := minimapPulseAt(base.Add(minimapPulse * time.Duration(i) / 20))
		if v < prev-1e-6 {
			t.Fatalf("pulse fell while brightening: %v -> %v at step %d", prev, v, i)
		}
		prev = v
	}
}

// Plan 57 follow-up: a page point maps into the thumbnail's local px as the
// inverse of thumbJump: page = area.Min + (local - border)/scale.
func TestMinimapMarkerAt(t *testing.T) {
	g := thumbGeom{area: document.Rect{Min: f32.Pt(10, 20), Max: f32.Pt(100, 220)}, scale: 0.5, border: 3}
	at, ok := minimapMarkerAt(g, f32.Pt(35, 120))
	if !ok {
		t.Fatal("no marker point")
	}
	want := f32.Pt((35-10)*0.5+3, (120-20)*0.5+3)
	if at != want {
		t.Fatalf("marker at %v, want %v", at, want)
	}
	// zero scale: nothing to draw
	if _, ok := minimapMarkerAt(thumbGeom{}, f32.Pt(1, 1)); ok {
		t.Fatal("marker for an undrawn thumbnail")
	}
}

// Plan 57 follow-up: Canvas.ViewCenter returns the point on the current page
// at the middle of the visible view, clamped to the page.
func TestViewCenterOnCurrentPage(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	k.cv.SetDocument(document.New())
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
	k.cv.Layout(gtx) // sets view and scale
	page, at, ok := k.cv.ViewCenter()
	if !ok || page != 0 {
		t.Fatalf("ViewCenter: page %d ok %v, want page 0 ok", page, ok)
	}
	p := k.doc.Pages[0]
	if at.X < 0 || at.X > p.Width || at.Y < 0 || at.Y > p.Height {
		t.Fatalf("view centre %v outside the page %vx%v", at, p.Width, p.Height)
	}
}
