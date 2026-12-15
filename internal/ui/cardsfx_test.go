package ui

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

// Reordering Home's cards (a pin, sort or search) makes them glide; just
// opening a folder doesn't.
func TestCardsGlideWhenReordered(t *testing.T) {
	defer func(v bool) { motionOff = v }(motionOff)
	motionOff = false
	a := &App{}
	a.cfg.SaveDir = t.TempDir()
	h := &a.homeUI
	x, y := &noteInfo{path: "x"}, &noteInfo{path: "y"}
	now := time.Now()
	gtx := layout.Context{Ops: new(op.Ops), Now: now}
	a.watchOrder(gtx, []*noteInfo{x, y})
	if !h.reflowAt.IsZero() {
		t.Fatal("glided when Home first showed")
	}
	a.watchOrder(gtx, []*noteInfo{y, x}) // pinned y
	if h.reflowAt != now {
		t.Fatal("a reorder didn't glide")
	}
	h.reflowAt = time.Time{}
	h.dir = filepath.Join(a.cfg.SaveDir, "Work")
	a.watchOrder(gtx, []*noteInfo{{path: "z"}})
	if !h.reflowAt.IsZero() {
		t.Fatal("opening a folder glided its cards")
	}
}

// Switching the theme lays the old frame over the new one while it fades.
func TestThemeCrossFades(t *testing.T) {
	defer func(v bool) { motionOff = v }(motionOff)
	defer applyTheme(lightTheme, nil)
	motionOff = false
	var f frameFX
	now := time.Now()
	frame := func(d time.Duration) {
		ops := f.next()
		gtx := layout.Context{Ops: ops, Now: now.Add(d), Constraints: layout.Exact(image.Pt(100, 100))}
		m := op.Record(ops)
		call := m.Stop()
		f.finish(gtx, call)
	}
	frame(0)
	frame(16 * time.Millisecond)
	if f.fade != nil {
		t.Fatal("faded without a switch")
	}
	applyTheme(!lightTheme, nil)
	frame(32 * time.Millisecond)
	if f.fade == nil {
		t.Fatal("the switch didn't cross-fade")
	}
	frame(32*time.Millisecond + themeFadeFor)
	if f.fade != nil {
		t.Fatal("the old look never went")
	}
}
