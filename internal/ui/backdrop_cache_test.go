package ui

import (
	"image"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// The tablet's backdrop (its ink ribbon a picture) looks like the
// desktop's, in both themes.
func TestBackdropPictureLooksTheSame(t *testing.T) {
	defer applyTheme(false, nil)
	for _, light := range []bool{false, true} {
		applyTheme(light, nil)
		size := image.Pt(2560, 1600)
		win, err := headless.NewWindow(size.X, size.Y)
		if err != nil {
			t.Skip(err)
		}
		shot := func(f func(gtx C)) *image.RGBA {
			var ops op.Ops
			f(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Constraints: layout.Exact(size)})
			win.Frame(&ops)
			img := image.NewRGBA(image.Rectangle{Max: size})
			win.Screenshot(img)
			return img
		}
		want := shot(func(gtx C) { backdrop(gtx, true) })
		var bc backdropCache
		got := shot(func(gtx C) { bc.draw(gtx, true) })
		win.Release()
		off := 0 // pixels more than a shade apart (the lines' soft edges fall a little differently)
		for i := 0; i < len(want.Pix); i += 4 {
			for c := range 3 {
				if d := int(want.Pix[i+c]) - int(got.Pix[i+c]); d > 5 || d < -5 {
					off++
					break
				}
			}
		}
		if n := size.X * size.Y; off > 3*n/100 {
			t.Errorf("light %v: %d of %d pixels differ", light, off, n)
		}
	}
}
