package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

// A dialog eases in, stays drawn while open, and after closing fades
// out from its last picture before letting go; with motion off it's at
// once.
func TestDialogsEaseInAndOut(t *testing.T) {
	defer func(v bool) { motionOff = v }(motionOff)
	start := time.Now()
	var ops op.Ops
	at := func(d time.Duration) C {
		ops.Reset()
		return layout.Context{Ops: &ops, Now: start.Add(d), Constraints: layout.Exact(image.Pt(800, 600))}
	}
	for _, off := range []bool{false, true} {
		motionOff = off
		a := &App{}
		open, drawn := true, 0
		draw := func(C) { drawn++ }
		look := popDialog(at(0))
		a.pop(at(0), "d", popOpen(&open), look, draw)
		p := a.popFX["d"]
		if p == nil || drawn != 1 {
			t.Fatal("didn't draw it")
		}
		if off != (p.v == 1) {
			t.Fatalf("motion off=%v: starts at %v", off, p.v)
		}
		for d := 16 * time.Millisecond; d < 300*time.Millisecond; d += 16 * time.Millisecond {
			a.pop(at(d), "d", popOpen(&open), look, draw)
		}
		if p.v != 1 {
			t.Fatalf("never fully in: %v", p.v)
		}
		open = false
		before := drawn
		a.pop(at(300*time.Millisecond), "d", popOpen(&open), look, draw)
		if drawn != before {
			t.Fatal("drew a closed dialog's code")
		}
		if !off && a.popFX["d"] == nil {
			t.Fatal("vanished instead of fading out")
		}
		for d := 316 * time.Millisecond; d < 700*time.Millisecond; d += 16 * time.Millisecond {
			a.pop(at(d), "d", popOpen(&open), look, draw)
		}
		if a.popFX["d"] != nil {
			t.Fatal("never let go")
		}
	}
}
