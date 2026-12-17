package canvas

import (
	"testing"

	"gioui.org/f32"
)

// dialTicks is a slice of the Gaomon dial log the wheel filter was tuned
// from: turning one way, the hardware reports big alternating spikes.
func dialTicks() []f32.Point {
	return []f32.Point{
		{X: 0, Y: 64}, {X: 0, Y: 46}, {X: 0, Y: 54}, {X: 0, Y: 44}, {X: 0, Y: 40},
		{X: 0, Y: 18}, {X: 0, Y: 30}, {X: 0, Y: 32}, {X: 0, Y: 50}, {X: 0, Y: 18},
		{X: 0, Y: 22}, {X: 0, Y: 10}, {X: 0, Y: 58}, {X: 0, Y: 86}, {X: 0, Y: 72},
		{X: 0, Y: 28}, {X: 0, Y: 64}, {X: 0, Y: 6}, {X: 0, Y: 44}, {X: 0, Y: 54},
		{X: 0, Y: 54}, {X: 0, Y: -6}, {X: 0, Y: 16}, {X: 0, Y: 18}, {X: 0, Y: 12},
		{X: 0, Y: 26}, {X: 0, Y: 10}, {X: 0, Y: 18}, {X: 0, Y: 12},
	}
}

// A turn of the dial moves the page one way only: no glitch tick is applied
// in the opposite direction, however big it is.
func TestWheelFilterDialTurnStaysOneWay(t *testing.T) {
	var w wheelFilter
	pos, neg := float32(0), float32(0)
	for _, tick := range dialTicks() {
		d := w.feed(tick)
		pos += max(0, d.Y)
		neg += max(0, -d.Y)
	}
	if pos == 0 {
		t.Fatal("dial turn produced no movement")
	}
	if neg > 0 {
		t.Errorf("dial turn moved the wrong way by %.1f px", neg)
	}
}

// The real log starts with a few -18/-14 spikes before the forward turn; a
// reversal needs consecutive ticks, so those openings must not lock the page
// into the wrong direction.
func TestWheelFilterOpeningSpikesDoNotLockWrongDirection(t *testing.T) {
	var w wheelFilter
	var sum float32
	for _, tick := range append([]f32.Point{{X: 0, Y: -18}, {X: 0, Y: -14}}, dialTicks()...) {
		sum += w.feed(tick).Y
	}
	if sum < 500 {
		t.Errorf("forward turn only moved %.1f px after -18/-14 spikes", sum)
	}
}

// Turning the dial back the other way: the page follows once the reversal is
// real (2 ticks in a row), not after waiting.
func TestWheelFilterFollowsARealReversal(t *testing.T) {
	var w wheelFilter
	for _, tick := range dialTicks() {
		w.feed(tick)
	}
	var back float32
	for _, tick := range []f32.Point{{X: 0, Y: -30}, {X: 0, Y: -40}, {X: 0, Y: -30}, {X: 0, Y: -40}} {
		back += w.feed(tick).Y
	}
	if back >= 0 {
		t.Fatalf("reversal moved forward %.1f px", back)
	}
	if back > -90 {
		t.Errorf("reversal only moved %.1f px; want the page to follow at once", -back)
	}
}

// A proper mouse wheel: every tick the same sign, so it passes through as-is.
func TestWheelFilterPassesMouseWheelThrough(t *testing.T) {
	var w wheelFilter
	var sum float32
	for i := 0; i < 6; i++ {
		sum += w.feed(f32.Pt(0, 40)).Y
	}
	if sum != 240 {
		t.Errorf("mouse wheel of 6×40px produced %.1f px, want 240", sum)
	}
}

// A lone opposite glitch tick while turning one way must be ignored.
func TestWheelFilterIgnoresLoneGlitchTick(t *testing.T) {
	var w wheelFilter
	for _, tick := range dialTicks()[:10] {
		w.feed(tick)
	}
	if d := w.feed(f32.Pt(0, -38)); d.Y != 0 {
		t.Errorf("a lone opposite tick moved the page: %v", d)
	}
	// One glitch must not stop the next real tick either.
	if d := w.feed(f32.Pt(0, 30)); d.Y <= 0 {
		t.Errorf("forward tick after a glitch was dropped: %v", d)
	}
}
