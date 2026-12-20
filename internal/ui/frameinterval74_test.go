package ui

import (
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
)

// Plan 74: continuous animations ask for the next frame every frameInterval
// (about 30 fps) instead of every frame (60 fps), so they cost half the
// frames. maxStep already matches it, so the motion looks the same.
func TestFrameInterval74(t *testing.T) {
	if frameInterval != 33*time.Millisecond {
		t.Fatalf("frameInterval = %v, want 33ms", frameInterval)
	}
	if frameInterval < maxStep-2*time.Millisecond || frameInterval > maxStep+2*time.Millisecond {
		t.Fatalf("frameInterval %v should sit around maxStep %v", frameInterval, maxStep)
	}
}

// Plan 74: with animations off, motion returns the target at once and never
// asks for another frame.
func TestFrameIntervalMotionOff74(t *testing.T) {
	defer func() { motionOff = false }()
	motionOff = true
	a := &App{}
	var c widget.Clickable
	gtx := layout.Context{Ops: new(op.Ops), Now: time.Now()}
	if _, _, on := a.motion(gtx, &c, true); on != 1 {
		t.Fatalf("motionOff: on = %v, want 1 (snap)", on)
	}
}
