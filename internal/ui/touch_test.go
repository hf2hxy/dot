package ui

import (
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// A finger held still on a notebook card starts its long press; moving it
// (a scroll) or lifting it ends it. (The menu opening is on for tablets
// only: touchUI.)
func TestNoteHold(t *testing.T) {
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Now()}
	n := &noteInfo{path: "a.dott"}
	ev := func(k pointer.Kind, x, y float32) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Touch, Position: f32.Pt(x, y)}
	}
	var h noteHold
	h.track(gtx, n, ev(pointer.Press, 100, 100))
	h.track(gtx, n, ev(pointer.Drag, 104, 103)) // a wobble
	if h.n != n || h.since != gtx.Now {
		t.Fatal("a held finger that wobbled isn't a hold")
	}
	h.track(gtx, n, ev(pointer.Drag, 100, 140)) // 20 dp: a scroll
	if h.n != nil {
		t.Fatal("scrolling still counted as a hold")
	}
	h.track(gtx, n, ev(pointer.Press, 100, 100))
	h.track(gtx, n, ev(pointer.Release, 100, 100))
	if h.n != nil {
		t.Fatal("a tap counted as a hold")
	}
}
