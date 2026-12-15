package export

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"dot/internal/canvas"
)

// PDFTextMetrics owns its shaper: a background PDF job can measure text
// while the canvas or other exports are using different shapers.
type PDFTextMetrics struct{ shaper *text.Shaper }

func (m *PDFTextMetrics) line(attr string, size float32, line string) layout.Dimensions {
	if m.shaper == nil {
		m.shaper = canvas.NewShaper()
	}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(1<<20, 1<<20)}}
	family, bold, italic := canvas.ParseFont(attr)
	return widget.Label{LineHeightScale: 1.15}.Layout(gtx, m.shaper, canvas.GioFont(family, bold, italic), unit.Sp(size), line, op.CallOp{})
}

func (m *PDFTextMetrics) Width(attr string, size float32, line string) float32 {
	return float32(m.line(attr, size, line).Size.X)
}

func (m *PDFTextMetrics) baseline(attr string, size float32) float32 {
	d := m.line(attr, size, "x")
	return float32(d.Size.Y - d.Baseline)
}
