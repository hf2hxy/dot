package ui

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"dot/internal/canvas"
	"dot/internal/document"
)

var inkColorTest = color.NRGBA{0x10, 0x10, 0x10, 0xff}

// dragStylePanel finds the style panel's handle (scanning the top band
// of the panel) and drags it by (dx, dy).
func dragStylePanel(t *testing.T, k *keyApp, dx, dy float32) bool {
	t.Helper()
	var ops op.Ops
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	// The handle is the band across the panel's top; press its middle.
	// Any press outside the panel would close it (a backdrop click), so
	// aim at the drawn rect rather than scanning the window.
	r := k.panelDrag.styleRect
	p := f32.Pt(float32((r.Min.X+r.Max.X)/2), float32(r.Min.Y+gtx_dp(handleH)/2))
	k.panelDrag.styleOn = false
	k.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p})
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	if !k.panelDrag.styleOn {
		k.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		k.fullFrame(&ops, image.Pt(1200, 800), 1)
		return false
	}
	k.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p.Add(f32.Pt(dx, dy))})
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	k.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p.Add(f32.Pt(dx, dy))})
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	return true
}

// gtx_dp is the test's px-per-dp: 1.
func gtx_dp(dp int) int { return dp }

func TestStylePanelCanBeDragged(t *testing.T) {
	k := newPaletteApp(t)
	k.cv.Tool = canvas.Select
	k.showStyle = true
	// On the notebook screen, not Home.
	k.home = false
	k.fullFrame(new(op.Ops), image.Pt(1200, 800), 1)
	t.Logf("after frame: showStyle=%v quick=%v", k.showStyle, k.quickFor())
	if !dragStylePanel(t, k, 120, 60) {
		t.Fatal("couldn't find the style panel's drag handle")
	}
	if k.panelDrag.style.X < 100 || k.panelDrag.style.Y < 40 {
		t.Fatalf("dragging the handle moved the panel by %v, want about (120, 60)", k.panelDrag.style)
	}
	// Closing the panel resets the offset.
	k.showStyle = false
	k.fullFrame(new(op.Ops), image.Pt(1200, 800), 1)
	if k.panelDrag.style != (f32.Point{}) {
		t.Fatalf("offset survived closing the panel: %v", k.panelDrag.style)
	}
}

func TestActionBarGripDrags(t *testing.T) {
	k := newPaletteApp(t)
	k.cv.Tool = canvas.Select
	k.showStyle = false
	page := k.doc.Pages[0]
	page.TopLayer().Items = append(page.TopLayer().Items, &document.Stroke{
		Tool: document.ToolPen, Color: inkColorTest, Width: 2,
		Points: []f32.Point{{X: 100, Y: 100}, {X: 300, Y: 100}, {X: 300, Y: 220}, {X: 100, Y: 220}, {X: 100, Y: 100}},
	})
	var ops op.Ops
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	k.cv.SelectAll()
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	r, ok := k.cv.SelectionRect()
	if !ok {
		t.Fatal("no selection rect")
	}
	// Double-click the selection's left border (in the 8px pad, outside
	// the shape, so it doesn't start typing inside) to ask for the bar.
	q := f32.Pt(float32(r.Min.X)+1, float32(r.Min.Y)+1)
	for range 2 {
		k.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: q})
		k.fullFrame(&ops, image.Pt(1200, 800), 1)
		k.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: q})
		k.fullFrame(&ops, image.Pt(1200, 800), 1)
	}
	_, ok = k.cv.SelectionBarRect()
	if !ok {
		t.Fatal("double-clicking the selection border didn't open the action bar")
	}
	// The pill floats above or below the selection; its grab grip is a
	// small dot at the left end. Drag it by (60, 40).
	bar := k.panelDrag.barRect
	if bar.Empty() {
		t.Fatal("the action bar wasn't drawn")
	}
	p := f32.Pt(float32(bar.Min.X)+8, float32(bar.Min.Y+bar.Dy()/2))
	// Let the grip's event region settle for a frame first.
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	k.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p})
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	if !k.panelDrag.barOn {
		t.Fatal("pressing the grab grip didn't start a bar drag")
	}
	k.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p.Add(f32.Pt(60, 40))})
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	k.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p.Add(f32.Pt(60, 40))})
	k.fullFrame(&ops, image.Pt(1200, 800), 1)
	if k.panelDrag.bar.X < 20 || k.panelDrag.bar.Y < 10 {
		t.Fatalf("bar offset %v, want about (60, 40)", k.panelDrag.bar)
	}
}
