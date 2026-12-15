package canvas

import (
	"image/color"
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
)

// Only solid ink of one colour, close together, is filled as one shape.
func TestStrokesJoin(t *testing.T) {
	ink := func(x float32, c color.NRGBA) *document.Stroke {
		return &document.Stroke{Color: c, Width: 2, Points: []f32.Point{{X: x, Y: 100}, {X: x + 20, Y: 130}}}
	}
	blue, red := color.NRGBA{B: 255, A: 255}, color.NRGBA{R: 255, A: 255}
	var run strokeRun
	run.add(ink(100, blue))
	if !run.takes(ink(125, blue)) {
		t.Error("the next letter should join")
	}
	if run.takes(ink(125, red)) {
		t.Error("another colour joined")
	}
	if run.takes(ink(500, blue)) {
		t.Error("ink across the page joined")
	}
	long := ink(125, blue)
	long.Points = make([]f32.Point, 5000)
	if run.takes(long) {
		t.Error("a very long stroke joined")
	}
	clear, filled := ink(0, color.NRGBA{R: 255, A: 128}), ink(0, blue)
	filled.Fill = red
	if joinable(clear) || joinable(filled) || !joinable(ink(0, blue)) {
		t.Error("only plain solid ink joins")
	}
}
