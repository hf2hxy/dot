package gpu

import (
	"image"
	"testing"
)

func imagePoint(x, y int) image.Point { return image.Pt(x, y) }
func rect(x0, y0, x1, y1 int) image.Rectangle { return image.Rect(x0, y0, x1, y1) }

// Plan 58: drawLayers must not panic when an opacity layer's op range is out
// of bounds (an unclosed PushOpacity leaves opEnd == 0 with opStart > 0);
// malformed layers are dropped and the rest are drawn.
func TestDrawLayersDropsBadLayers(t *testing.T) {
	ops := make([]imageOp, 3)
	layers := []opacityLayer{
		{opacity: 1, parent: -1, depth: 0, opStart: 0, opEnd: 1, clip: rect(0, 0, 10, 10)},
		{opacity: 0.5, parent: 0, depth: 1, opStart: 1, opEnd: 2, clip: rect(10, 10, 20, 20)},
		{opacity: 0.5, parent: 1, depth: 2, opStart: 422, opEnd: 0, clip: rect(0, 0, 10, 10)},
		{opacity: 0.5, parent: 2, depth: 3, opStart: 2, opEnd: 99, clip: rect(0, 0, 10, 10)},
	}
	kept, dropped := filterLayers(layers, ops)
	if !dropped {
		t.Fatal("dropped = false, want true")
	}
	if len(kept) != 2 {
		t.Fatalf("kept %d layers, want 2: %+v", len(kept), kept)
	}
	if kept[1].parent != 0 {
		t.Errorf("parent of layer 1 = %d, want 0 (remapped)", kept[1].parent)
	}
	for _, l := range kept {
		if l.opStart < 0 || l.opEnd < l.opStart || l.opEnd > len(ops) {
			t.Errorf("bad layer survived: %+v", l)
		}
	}
}
