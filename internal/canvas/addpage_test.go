package canvas

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/document"
	inp "dot/internal/input"
)

// addPageCanvas is a canvas with ink on its only page and a frame
// function that feeds it events through a real router.
func addPageCanvas(t *testing.T) (*Canvas, func(evs ...pointer.Event)) {
	doc := document.New()
	doc.Pages[0].Layers[0].Items = append(doc.Pages[0].Layers[0].Items,
		&document.Stroke{Width: 1, Points: []f32.Point{{X: 10, Y: 10}, {X: 50, Y: 50}}})
	hist := &document.History{}
	th := material.NewTheme()
	c := New(doc, hist, inp.NewProvider(), th)
	add := func() {
		hist.Do(doc, &document.InsertPage{Index: len(doc.Pages), Page: document.NewPage(100, 100, document.StylePlain, document.White)})
	}
	c.OnScrollPastEnd, c.OnAddPage = add, add
	var r input.Router
	now := time.Now()
	frame := func(evs ...pointer.Event) {
		for _, e := range evs {
			r.Queue(e)
		}
		var ops op.Ops
		now = now.Add(16 * time.Millisecond)
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: now,
			Constraints: layout.Exact(image.Pt(1000, 1600)), Source: r.Source()}
		c.Layout(gtx)
		r.Frame(&ops)
	}
	frame()
	return c, frame
}

func TestScrollPastEndAddsPage(t *testing.T) {
	c, frame := addPageCanvas(t)
	at := f32.Pt(500, 800)
	for i := 0; i < 200 && len(c.Doc.Pages) == 1; i++ {
		// Trackpads mix in events with no vertical movement.
		frame(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, 40)},
			pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(2, 0)})
	}
	if len(c.Doc.Pages) != 2 {
		t.Fatalf("scrolling past the end: %d pages", len(c.Doc.Pages))
	}
	frame()
}

// Plan 56: the plan-46 one-page rule for unlimited canvases is gone — the +
// under an unlimited page shows and adds another page, and scrolling past the
// end adds one too.
func TestUnlimitedPageAddsPage(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].Infinite = true
	c.Doc.Pages[0].Width, c.Doc.Pages[0].Height = 12000, 12000
	frame()
	at := f32.Pt(500, 800)
	// Jump to the end of the tall page first (a huge sheet: ~30 000 px at
	// 2.5×), then keep scrolling past it.
	margin := float32(marginDp) * (c.scale / c.Zoom)
	c.pan.Y = c.clampPanY(1e9, margin, float32(c.view.Y))
	c.lastManualScroll = time.Time{}
	frame()
	for i := 0; i < 200 && len(c.Doc.Pages) == 1; i++ {
		frame(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, 40)})
	}
	if len(c.Doc.Pages) != 2 {
		t.Fatalf("unlimited page, scrolling past the end: %d pages, want 2", len(c.Doc.Pages))
	}
}

func TestClickPlusAddsPage(t *testing.T) {
	c, frame := addPageCanvas(t)
	for i := 0; i < 100; i++ { // scroll to the end
		frame(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(500, 800), Scroll: f32.Pt(0, 40)})
		if c.addRadius > 0 && c.addCenter.Y+c.addRadius < float32(c.view.Y) {
			break
		}
	}
	if c.addRadius == 0 {
		t.Fatal("+ never on screen")
	}
	n := len(c.Doc.Pages)
	at := c.addCenter
	frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at})
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at})
	frame()
	if len(c.Doc.Pages) != n+1 {
		t.Fatalf("click: %d pages, want %d", len(c.Doc.Pages), n+1)
	}
}

func TestDragPastEndAddsPage(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.pan.Y = 1e6 // at the end, without scrolling past it
	frame()
	// With the pen, a drag that starts below the last page moves the view.
	for swipe := 0; swipe < 5 && len(c.Doc.Pages) == 1; swipe++ {
		frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(300, 1550)})
		for y := float32(1550); y > 1300; y -= 20 {
			frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(300, y)})
		}
		frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(300, 1300)})
	}
	if len(c.Doc.Pages) != 2 {
		t.Fatalf("dragging past the end: %d pages", len(c.Doc.Pages))
	}
	if items := len(c.Doc.Pages[0].Layers[0].Items); items != 1 {
		t.Fatalf("the drag drew: %d items", items)
	}
	frame()
}

// Plan 56 (reverses plan 46): an unlimited canvas / long scroll page shows
// the + under the last page like any page, and scrolling past the end asks
// for a new page.
func TestUnlimitedPageHasAddButton(t *testing.T) {
	c, frame := addPageCanvas(t)
	res := 0
	c.OnScrollPastEnd, c.OnAddPage = func() { res++ }, func() { res++ }
	p := c.Doc.Pages[0]
	p.Infinite, p.Scroll = true, true // long scroll
	// Give it ink so overscroll isn't short-circuited by a blank page.
	p.TopLayer().Items = append(p.TopLayer().Items, &document.Stroke{Width: 1, Points: []f32.Point{{X: 10, Y: 10}, {X: 50, Y: 50}}})
	for i := 0; i < 200; i++ {
		frame(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(500, 1300), Scroll: f32.Pt(0, 40)})
	}
	if c.addRadius == 0 {
		t.Fatalf("unlimited page: the + button is gone")
	}
	if res == 0 {
		t.Fatalf("unlimited page never asked for a new page")
	}
	// An ordinary page still gets the + button.
	c2, frame2 := addPageCanvas(t)
	c2.OnScrollPastEnd, c2.OnAddPage = func() { res++ }, func() { res++ }
	for i := 0; i < 100; i++ {
		frame2(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(500, 1300), Scroll: f32.Pt(0, 40)})
		if c2.addRadius > 0 && c2.addCenter.Y+c2.addRadius < float32(c2.view.Y) {
			break
		}
	}
	if c2.addRadius == 0 {
		t.Fatal("ordinary page: the + button is gone")
	}
}
