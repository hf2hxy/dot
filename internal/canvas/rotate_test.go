package canvas

import (
	"math"
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
)

func TestRotateHandleTurnsShapesAndPictures(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	box := boxAt(f32.Pt(200, 200), f32.Pt(300, 240))
	pic := &document.RawElement{Name: "image"}
	for k, v := range map[string]string{"left": "220", "top": "260", "right": "280", "bottom": "290"} {
		pic.SetAttr(k, v)
	}
	layer.Items = []document.Item{box, pic}
	c.Tool = Select
	c.sel = newSelection(page, []selItem{{layer, box}, {layer, pic}})
	frame()
	h, ok := c.rotHandle()
	if !ok {
		t.Fatal("no rotate handle")
	}
	// Drag the knob a quarter turn around the selection's middle.
	b := c.sel.bounds
	mid := c.toScreen(page, b.Min.Add(b.Max).Mul(0.5))
	d := h.Sub(mid)
	quarter := mid.Add(f32.Pt(-d.Y, d.X))
	drag(frame, h, quarter)
	turned := layer.Items[0].(*document.Stroke)
	tb := turned.Bounds()
	if w, hh := tb.Max.X-tb.Min.X, tb.Max.Y-tb.Min.Y; hh < w {
		t.Fatalf("a wide box turned a quarter should be tall: %v × %v", w, hh)
	}
	r := document.Rotation(layer.Items[1].(*document.RawElement))
	if math.Abs(float64(r)-math.Pi/2) > 0.15 {
		t.Fatalf("picture turned %v rad, want ~π/2", r)
	}
	c.History.Undo(c.Doc)
	if document.Rotation(layer.Items[1].(*document.RawElement)) != 0 || layer.Items[0] != box {
		t.Fatal("one undo should put both back")
	}
}
