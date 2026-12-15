package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"dot/internal/live"
)

// clickAt clicks the mouse at p, as a person would.
func (k *keyApp) clickAt(ops *op.Ops, size image.Point, p f32.Point) {
	for _, e := range []pointer.Event{
		{Kind: pointer.Move, Source: pointer.Mouse, Position: p},
		{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p},
		{Kind: pointer.Release, Source: pointer.Mouse, Position: p},
	} {
		k.r.Queue(e)
		k.fullFrame(ops, size, 1)
	}
	k.fullFrame(ops, size, 1)
}

// The people button, clicked with the mouse, opens the panel, and its
// close button closes it. (Drawing a button uses up its clicks, so they
// must be looked at first: a button pressed in code doesn't show that.)
func TestLiveButtonClicks(t *testing.T) {
	k := newPaletteApp(t)
	k.home, k.cfg.KeepButtons = false, true
	ann := live.Person{ID: "ann", Name: "Ann", Email: "ann@example.com"}
	k.liveUI.who = func() (live.Person, bool) { return ann, true }
	var ops op.Ops
	size := image.Pt(1200, 800)
	for range 3 {
		k.fullFrame(&ops, size, 1)
	}
	r := k.tourUI.actions
	opened := false
	for x := r.Min.X + 18; x < r.Max.X && !opened; x += 36 {
		k.clickAt(&ops, size, f32.Pt(float32(x), float32(r.Min.Y+r.Dy()/2)))
		opened = k.liveUI.on
		if !opened {
			k.showPages, k.showSetup, k.stickerUI.on = false, false, false
			k.fullFrame(&ops, size, 1)
		}
	}
	if !opened {
		t.Fatal("no button in the top-right pill opens the live panel")
	}
	// The panel's ✕, clicked, once it has slid in.
	time.Sleep(400 * time.Millisecond)
	k.fullFrame(&ops, size, 1)
	panelRight := size.X - 10
	k.clickAt(&ops, size, f32.Pt(float32(panelRight-24), float32(r.Max.Y+8+24)))
	if k.liveUI.on {
		t.Error("the panel's close button didn't close it")
	}
}
