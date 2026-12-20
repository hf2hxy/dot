package ui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
)

// Plan 55 end-to-end, through the same Click path the UI uses: a black text
// on a light page turns white when the dark paper preset is used, and back
// when a light preset is used again.
func TestTextFlipThroughPaperPresetClick(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	p := k.doc.Pages[0]
	el := &document.RawElement{Name: "text"}
	el.SetAttr("color", document.ColorString(color.NRGBA{0x10, 0x10, 0x10, 0xff}))
	el.SetAttr("x", "30")
	el.SetAttr("y", "30")
	el.SetAttr("size", "18")
	el.SetText("black")
	p.TopLayer().Items = []document.Item{el}

	findPreset := func(c color.NRGBA) int {
		for i, pc := range paperPresets {
			if pc.c == c {
				return i
			}
		}
		t.Fatalf("no paper preset %v", c)
		return -1
	}
	darkIdx := findPreset(color.NRGBA{0x1b, 0x1b, 0x1e, 0xff}) // Charcoal
	lightIdx := findPreset(color.NRGBA{0xf8, 0xf3, 0xe6, 0xff}) // Cream
	colorOf := func() color.NRGBA {
		for _, l := range p.Layers {
			for _, it := range l.Items {
				if e, ok := it.(*document.RawElement); ok && e.Name == "text" {
					return e.Color()
				}
			}
		}
		t.Fatal("text gone")
		return color.NRGBA{}
	}

	click := func() {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
			Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
		k.handleClicks(gtx)
		k.r.Frame(&ops)
	}
	// Dark preset clicked (as clicks.go does).
	k.paperPresetBtns[darkIdx].Click()
	click()
	if got := colorOf(); got != (color.NRGBA{0xff, 0xff, 0xff, 0xff}) {
		t.Fatalf("after dark preset: text %v, want white", got)
	}
	if !document.IsDark(p.Background.Color) {
		t.Fatalf("paper not dark: %v", p.Background.Color)
	}
	// Back to a light preset: white text → dark again.
	k.paperPresetBtns[lightIdx].Click()
	click()
	if got := colorOf(); got != (color.NRGBA{0x10, 0x10, 0x10, 0xff}) {
		t.Fatalf("after light preset: text %v, want dark", got)
	}
}
