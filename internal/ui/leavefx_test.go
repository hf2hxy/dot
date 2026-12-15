package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

// Going Home, the notebook's picture slides away and then is let go; with
// motion off there's none.
func TestPageSlidesAwayGoingHome(t *testing.T) {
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
		l := &a.leave
		if off {
			a.captureEditor(at(0))
			if l.on {
				t.Fatal("slid with motion off")
			}
			continue
		}
		l.at, l.on = start, true // as captureEditor leaves it
		a.leaving(at(leaveFor / 2))
		if !l.on {
			t.Fatal("stopped halfway")
		}
		a.leaving(at(leaveFor))
		if l.on {
			t.Fatal("never let the picture go")
		}
	}
}
