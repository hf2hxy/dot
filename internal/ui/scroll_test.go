package ui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/document"
)

func scrollFrameApp(k *keyApp, ops *op.Ops) {
	ops.Reset()
	k.drainResults()
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
	k.layout(gtx)
	k.r.Frame(ops)
}

func TestAutoBlankPageIsSilentAndFocusStays(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	ops := new(op.Ops)
	page := k.doc.Pages[0]
	cur := k.cv.Current()
	// Write one stroke on the (only) page, as the pen would.
	page.TopLayer().Items = append(page.TopLayer().Items, &document.Stroke{
		Tool: document.ToolPen, Color: color.NRGBA{A: 255}, Width: 2,
		Points: []f32.Point{{X: 100, Y: 100}, {X: 140, Y: 130}},
	})
	page.Touch()
	scrollFrameApp(k, ops)
	if len(k.doc.Pages) != 2 {
		t.Fatalf("%d pages after writing on the last one, want 2", len(k.doc.Pages))
	}
	if k.cv.Current() != cur {
		t.Fatalf("focus moved from page %d to %d", cur, k.cv.Current())
	}
	// Running more frames adds nothing further.
	scrollFrameApp(k, ops)
	scrollFrameApp(k, ops)
	if len(k.doc.Pages) != 2 {
		t.Fatalf("%d pages after idle frames", len(k.doc.Pages))
	}
	// Undoing the auto-added page does not immediately re-add it.
	if !k.hist.CanUndo() {
		t.Fatal("nothing to undo")
	}
	k.hist.Undo(k.doc)
	if len(k.doc.Pages) != 1 {
		t.Fatalf("%d pages after undo", len(k.doc.Pages))
	}
	scrollFrameApp(k, ops)
	if len(k.doc.Pages) != 1 {
		t.Fatalf("the auto-added page came back after undo (%d pages)", len(k.doc.Pages))
	}
}

func TestPresetPaperDoesNotAutoAddPages(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	ops := new(op.Ops)
	page := k.doc.Pages[0]
	// A preset paper's decoration lives in its Paper layer, not the user's.
	paper := document.PaperLayer("Legal pad")
	paper.Items = []document.Item{&document.Stroke{
		Tool: document.ToolPen, Color: color.NRGBA{A: 255}, Width: 2,
		Points: []f32.Point{{X: 10, Y: 10}, {X: 40, Y: 40}}, Locked: true,
	}}
	page.Layers = append([]*document.Layer{paper}, page.Layers...)
	page.Touch()
	scrollFrameApp(k, ops)
	scrollFrameApp(k, ops)
	scrollFrameApp(k, ops)
	if len(k.doc.Pages) != 1 {
		t.Fatalf("%d pages after idle frames on a preset paper, want 1", len(k.doc.Pages))
	}
	// A real stroke on top still gets its fresh page below.
	page.TopLayer().Items = append(page.TopLayer().Items, &document.Stroke{
		Tool: document.ToolPen, Color: color.NRGBA{A: 255}, Width: 2,
		Points: []f32.Point{{X: 100, Y: 100}, {X: 140, Y: 130}},
	})
	page.Touch()
	scrollFrameApp(k, ops)
	if len(k.doc.Pages) != 2 {
		t.Fatalf("%d pages after writing on a preset page, want 2", len(k.doc.Pages))
	}
}

func TestExportSlicesScrollIntoA4(t *testing.T) {
	a := exportTestApp(1)
	a4 := document.PaperSizes[0]
	p := a.doc.Pages[0]
	p.Width, p.Height, p.Infinite, p.Scroll = a4.W, a4.H*2, true, true
	p.TopLayer().Items = []document.Item{&document.Stroke{
		Tool: document.ToolPen, Color: color.NRGBA{A: 255}, Width: 2,
		Points: []f32.Point{{X: 50, Y: a4.H + 100}, {X: 120, Y: a4.H + 140}},
	}}
	a.exportUI.a4slice.Value = true
	d := a.exportJob([]int{0}, "").document()
	if len(d.Pages) != 2 {
		t.Fatalf("scroll of two A4s exported as %d pages, want 2", len(d.Pages))
	}
	for i, s := range d.Pages {
		if s.Width != a4.W || s.Height != a4.H {
			t.Errorf("export page %d is %v × %v, want A4", i, s.Width, s.Height)
		}
	}
	// With the option off the scroll stays one long page.
	a.exportUI.a4slice.Value = false
	d = a.exportJob([]int{0}, "").document()
	if len(d.Pages) != 1 || d.Pages[0].Height == a4.H {
		t.Fatalf("unsliced scroll exported as %d pages", len(d.Pages))
	}
}

func TestMakeScrollTurnsPageIntoScroll(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	k.makeScroll()
	p := k.doc.Pages[0]
	a4 := document.PaperSizes[0]
	if !p.Scroll || !p.Infinite || p.Width != a4.W {
		t.Fatalf("scroll=%v infinite=%v width=%v", p.Scroll, p.Infinite, p.Width)
	}
	if p.Background.Color != scrollPaper {
		t.Fatalf("paper colour %v, want Cream", p.Background.Color)
	}
	// Making it a free unlimited canvas again clears Scroll.
	k.makeUnlimited()
	if p.Scroll || !p.Infinite {
		t.Fatalf("after makeUnlimited: scroll=%v infinite=%v", p.Scroll, p.Infinite)
	}
}
