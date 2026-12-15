package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// A trashed notebook breaks apart before it leaves Home; with motion off
// it goes at once. Either way the others close the gap.
func TestTrashedNotebookBreaksApartThenGoes(t *testing.T) {
	defer func(v bool) { motionOff = v }(motionOff)
	for _, off := range []bool{false, true} {
		motionOff = off
		a := &App{}
		h := &a.homeUI
		n, m := &noteInfo{path: "a"}, &noteInfo{path: "b"}
		h.notes, h.all = []*noteInfo{n, m}, []*noteInfo{n, m}
		if off {
			a.dropNote(n)
		} else {
			n.dying = time.Now()
			h.fading = []*noteInfo{n}
		}
		var ops op.Ops
		gtx := func(at time.Duration) C {
			ops.Reset()
			return layout.Context{Ops: &ops, Now: n.dying.Add(at), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(800, 600))}
		}
		if !off {
			a.reapTrashed(gtx(trashFor / 2))
			if len(h.notes) != 2 {
				t.Fatal("went before it finished breaking apart")
			}
			a.shatterCard(gtx(trashFor/2), n, 150) // draws without trouble
			a.reapTrashed(gtx(trashFor))
		}
		if len(h.notes) != 1 || h.notes[0] != m || len(h.all) != 1 || len(h.fading) != 0 {
			t.Fatalf("motion off=%v: still on Home: %v", off, h.notes)
		}
	}
}

// After one goes, a card glides from where it was to its new place.
func TestCardsGlideIntoTheGap(t *testing.T) {
	defer func(v bool) { motionOff = v }(motionOff)
	motionOff = false
	a := &App{}
	m := &noteInfo{path: "b"}
	start := time.Now()
	var ops op.Ops
	gtx := func(at time.Duration) C {
		ops.Reset()
		return layout.Context{Ops: &ops, Now: start.Add(at)}
	}
	old, now := f32.Pt(400, 0), f32.Pt(200, 0)
	if d := a.cardShift(gtx(0), m, old); d != (image.Point{}) {
		t.Fatal("moved before anything went")
	}
	a.homeUI.reflowAt = start.Add(16 * time.Millisecond)
	first := a.cardShift(gtx(32*time.Millisecond), m, now)
	if first.X <= 0 || first.X >= 200 {
		t.Fatalf("didn't start from its old place: %v", first)
	}
	var d image.Point
	for at := 48 * time.Millisecond; at < reflowFor; at += 16 * time.Millisecond {
		d = a.cardShift(gtx(at), m, now)
	}
	if d != (image.Point{}) {
		t.Fatalf("didn't arrive: %v", d)
	}
}
