package canvas

import (
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
)

// Plan 95: Copy/Cut on one notebook, SetDocument to another, then PasteAt
// drops the ink centred on the pointer — not at the source page's coordinates.
func TestCrossNoteCopyCutPasteAtPointer95(t *testing.T) {
	c, frame := addPageCanvas(t)
	d1 := c.Doc
	p1 := d1.Pages[0]
	p1.Layers[0].Items = nil
	p1.Width, p1.Height = 600, 800
	c.Zoom = 1
	frame()

	s := &document.Stroke{Width: 2, Points: []f32.Point{{100, 100}, {140, 120}}}
	c.addAndSelect(p1, s)
	items := c.Copy()
	if len(items) != 1 {
		t.Fatalf("Copy returned %d items, want 1", len(items))
	}

	// Switch to a different notebook (as Home → open another note does).
	d2 := document.New()
	d2.Pages[0].Layers[0].Items = nil
	d2.Pages[0].Width, d2.Pages[0].Height = 600, 800
	c.SetDocument(d2)
	c.Zoom = 1
	frame()
	p2 := d2.Pages[0]
	c.SetClipboard(items)
	c.hover, c.hovering = c.toScreen(p2, f32.Pt(400, 600)), true
	c.PasteAt()

	got := p2.TopLayer().Items
	if len(got) != 1 {
		t.Fatalf("%d items pasted on the second notebook, want 1", len(got))
	}
	r, _ := document.ItemBounds(got[0])
	mid := r.Min.Add(r.Max).Mul(0.5)
	if abs32(mid.X-400) > 0.1 || abs32(mid.Y-600) > 0.1 {
		t.Fatalf("pasted centre %v, want the pointer's page point (400,600)", mid)
	}

	// Another paste at the same pointer cascades so copies don't stack.
	c.PasteAt()
	if len(p2.TopLayer().Items) != 2 {
		t.Fatalf("%d items after second paste, want 2", len(p2.TopLayer().Items))
	}
	r2, _ := document.ItemBounds(p2.TopLayer().Items[1])
	if abs32(r2.Min.X-(r.Min.X+14)) > 0.1 || abs32(r2.Min.Y-(r.Min.Y+14)) > 0.1 {
		t.Fatalf("second paste at %v, want first + (14,14) from %v", r2.Min, r.Min)
	}

	// Cut on the source notebook removes the stroke and one undo restores it.
	c.SetDocument(d1)
	frame()
	p1 = d1.Pages[0]
	if len(p1.TopLayer().Items) != 1 {
		t.Fatalf("source note has %d items, want 1", len(p1.TopLayer().Items))
	}
	c.sel = newSelection(p1, []selItem{{p1.TopLayer(), p1.TopLayer().Items[0]}})
	cut := c.Cut()
	if len(cut) != 1 || len(p1.TopLayer().Items) != 0 {
		t.Fatalf("Cut returned %d items and left %d on the source page", len(cut), len(p1.TopLayer().Items))
	}
	if !c.History.Undo(d1) || len(p1.TopLayer().Items) != 1 {
		t.Fatalf("one undo did not restore the cut stroke")
	}
}
