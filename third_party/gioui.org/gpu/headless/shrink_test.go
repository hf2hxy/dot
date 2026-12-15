// SPDX-License-Identifier: Unlicense OR MIT

package headless

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/gpu"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// TestAtlasShrinks checks that the path atlas made for one busy frame is
// given back once later frames need much less of it.
func TestAtlasShrinks(t *testing.T) {
	w, err := NewWindow(1024, 1024)
	if err != nil {
		t.Skipf("headless windows not supported: %v", err)
	}
	defer w.Release()
	ellipses := func(n, size int) {
		t.Helper()
		var ops op.Ops
		for i := range n {
			r := image.Rect(i, i, i+size, i+size)
			paint.FillShape(&ops, color.NRGBA{R: 0xff, A: 0x80}, clip.Ellipse(r).Op(&ops))
		}
		if err := w.Frame(&ops); err != nil {
			t.Fatal(err)
		}
	}
	ellipses(1, 20)
	base := gpu.Stats().TextureBytes
	ellipses(8, 1000) // a busy frame: eight large paths
	busy := gpu.Stats().TextureBytes
	if busy <= base {
		t.Fatalf("busy frame used no more texture memory (%d -> %d)", base, busy)
	}
	for range 70 {
		ellipses(1, 20)
	}
	after := gpu.Stats().TextureBytes
	if after > base+(busy-base)/4 {
		t.Errorf("texture memory not given back: %d before, %d busy, %d after", base, busy, after)
	}
	t.Logf("texture bytes: %d before, %d busy, %d after", base, busy, after)
}
