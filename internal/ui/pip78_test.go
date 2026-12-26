package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
)

// pipTestApp builds an App in a notebook (page 1000×800 pt) laid out at
// 1200×800 with 3 pages so the view can scroll.
func pipTestApp(t *testing.T) (*keyApp, *document.Page, func()) {
	t.Helper()
	d := document.New()
	p := d.Pages[0]
	p.Width, p.Height = 1000, 800
	p.Background.Type = "solid"
	k := newKeyApp(t, d)
	k.cfg.KeepButtons = true
	k.cv.Zoom = 1
	k.doc.Pages = append(k.doc.Pages,
		&document.Page{Width: 1000, Height: 800},
		&document.Page{Width: 1000, Height: 800})
	var ops op.Ops
	now := time.Now()
	frame := func() {
		now = now.Add(16 * time.Millisecond)
		ops.Reset()
		k.drainResults()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
			Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
		k.layout(gtx)
		k.r.Frame(&ops)
	}
	k.cv.SetTool(canvas.Select)
	frame()
	frame()
	return k, p, frame
}

// shiftDrag drags from a to b with Shift held: press, a move, release.
func shiftDrag(k *keyApp, frame func(), a, b f32.Point) {
	k.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Modifiers: key.ModShift, Position: a})
	frame()
	k.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: b})
	frame()
	k.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: b})
	frame()
	frame()
}

// Plan 78: a Shift-dragged rectangle in the Select tool is kept at the exact
// size dragged (not tightened to what is inside), stays as the live "lasso
// rect" after release, and pinning floats a window of it at the drawn spot
// that does not follow the page when the view scrolls.
func TestShiftDragPinsFloatingWindow(t *testing.T) {
	k, _, frame := pipTestApp(t)
	shiftDrag(k, frame, f32.Pt(200, 200), f32.Pt(500, 400))

	if !k.cv.LassoRectOn() {
		t.Fatal("no live lasso rectangle after a Shift-drag")
	}
	r, _ := k.cv.LassoRect()
	if abs32((r.Max.X-r.Min.X)-300) > 2 || abs32((r.Max.Y-r.Min.Y)-200) > 2 {
		t.Fatalf("rectangle %v..%v, want 300×200 px", r.Min, r.Max)
	}
	sr, _ := k.cv.LassoRectScreen()
	if abs32(float32(sr.Min.X)-200) > 2 || abs32(float32(sr.Min.Y)-200) > 2 || abs32(float32(sr.Dx())-300) > 2 {
		t.Fatalf("screen rectangle %v, want at (200,200) 300×200", sr)
	}

	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
	k.onFloatWindow(gtx)
	frame()
	if !k.pipOn() {
		t.Fatal("Float window didn't pin")
	}
	pr := k.pipRect()
	if pr.Min.X != 200 || pr.Min.Y != 200 {
		t.Fatalf("pip at %v, want the framed spot (200,200)", pr.Min)
	}
	before := pr

	// Scroll the page: the window stays put in the viewport.
	k.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(600, 400), Scroll: f32.Pt(0, 120)})
	frame()
	frame()
	if got := k.pipRect(); got != before {
		t.Fatalf("pip moved on scroll: %v -> %v", before, got)
	}
}

// Plan 78: the window closes when another notebook is opened.
func TestPipClearedOnNewDocument(t *testing.T) {
	k, p, frame := pipTestApp(t)
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
	k.pinPip(p, document.Rect{Min: f32.Pt(0, 0), Max: f32.Pt(100, 80)}, image.Rect(200, 200, 300, 280), gtx.Constraints.Max)
	frame()
	if !k.pipOn() {
		t.Fatal("pin failed")
	}
	k.setDocument(document.New(), "")
	if k.pipOn() {
		t.Fatal("pip survived a document change")
	}
}

// Plan 78: a Shift-drag with nothing inside still offers the bar (only
// "Float window"); the bar's rect is the rectangle itself.
func TestLassoRectOffersBarWithoutSelection(t *testing.T) {
	k, _, frame := pipTestApp(t)
	shiftDrag(k, frame, f32.Pt(150, 150), f32.Pt(350, 300))
	if !k.cv.LassoRectOn() {
		t.Fatal("no lasso rect")
	}
	if k.cv.HasSelection() {
		t.Fatal("selection appeared in an empty rectangle")
	}
	if _, ok := k.cv.SelectionBarRect(); !ok {
		t.Fatal("the bar should show for the rectangle even with nothing selected")
	}
}

// Plan 78: a press on the floating window is eaten (the canvas sees nothing),
// and dragging it moves the window.
func TestPipEatsPointerAndDrags(t *testing.T) {
	k, p, frame := pipTestApp(t)
	k.pinPip(p, document.Rect{Min: f32.Pt(0, 0), Max: f32.Pt(100, 80)}, image.Rect(200, 200, 300, 280), image.Pt(1200, 800))
	frame()
	before := k.pipRect()
	if !k.takePipPointer(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(250, 240)}) {
		t.Fatal("press on the pip was not taken")
	}
	k.takePipPointer(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(300, 290)})
	k.takePipPointer(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(300, 290)})
	frame()
	if got := k.pipRect(); got.Min != image.Pt(250, 250) {
		t.Fatalf("pip dragged to %v, want (250,250)", got.Min)
	}
	if k.takePipPointer(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(900, 600)}) {
		t.Fatal("press outside the pip was taken")
	}
	_ = before
}

// Plan 88: dragging the floating window with the pen (a source.Mouse
// ButtonPrimary press, as macOS reports a tablet) must not leave a stroke
// on the page underneath. Before plan 88 the press reached the canvas and
// started gInk; only the window moved and the page gained a dot.
func TestPipDragWithPenLeavesNoStroke(t *testing.T) {
	k, p, frame := pipTestApp(t)
	// newKeyApp builds the App directly, without newApp's wiring; the real
	// app sets this in newApp, so the test must too (same for TakePipPointer).
	k.cv.TakePipPointer = k.takePipPointer
	k.pinPip(p, document.Rect{Min: f32.Pt(0, 0), Max: f32.Pt(100, 80)}, image.Rect(200, 200, 300, 280), image.Pt(1200, 800))
	frame()
	k.cv.SetTool(canvas.Pen)
	before := len(p.TopLayer().Items)

	k.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(250, 240)})
	frame()
	k.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(330, 320)})
	frame()
	k.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(330, 320)})
	frame()
	frame()

	if got := k.pipRect(); got.Min != image.Pt(280, 280) {
		t.Fatalf("pip dragged to %v, want (280,280)", got.Min)
	}
	if after := len(p.TopLayer().Items); after != before {
		t.Fatalf("pen drag on the pip left %d stroke(s) on the page", after-before)
	}
}

// Plan 90 (coordinates): pinPip receives the Shift-drag lasso rectangle in
// page ITEM coordinates (plan 85: x=0 at the PDF's left edge). The snapshot
// renders in page-origin coordinates, so pinPip must add PDFLeftMargin back
// or the float shows a region shifted left of what was framed. On a PDF page
// with margin 0.2 that is 1/11 of the page width.
func TestPinPipShiftsLassoRectByPDFLeftMargin(t *testing.T) {
	k, p, _ := pipTestApp(t)
	p.Width = 612 * (1 + document.PDFMarginDefault)
	p.Height = 792
	p.Background = document.Background{Type: "pdf", Color: document.White, PDFPath: "/tmp/x.pdf", PDFPage: 0, PDFMargin: document.PDFMarginDefault}
	left := p.Background.PDFLeftMargin(p.Width)

	// A Shift-drag around the printed text: item coordinates, x measured
	// from the PDF's left edge.
	r := document.Rect{Min: f32.Pt(100, 55), Max: f32.Pt(250, 130)}
	k.pinPip(p, r, image.Rect(200, 200, 350, 275), image.Pt(1200, 800))
	if got, want := k.pip.rect.Min.X, float32(100)+left; abs32(got-want) > 0.01 {
		t.Fatalf("pip.rect.Min.X = %v, want %v (item %v + PDFLeftMargin %v)", got, want, r.Min.X, left)
	}
	if got, want := k.pip.rect.Max.X, float32(250)+left; abs32(got-want) > 0.01 {
		t.Fatalf("pip.rect.Max.X = %v, want %v", got, want)
	}
	if k.pip.rect.Min.Y != 55 || k.pip.rect.Max.Y != 130 {
		t.Fatalf("y must not move: got %v..%v", k.pip.rect.Min.Y, k.pip.rect.Max.Y)
	}

	// A non-PDF page has no margin: the rectangle is stored untouched.
	q := &document.Page{Width: 1000, Height: 800, Background: document.Background{Type: "solid", Color: document.White}}
	k.pinPip(q, document.Rect{Min: f32.Pt(10, 20), Max: f32.Pt(100, 120)}, image.Rect(0, 0, 90, 100), image.Pt(1200, 800))
	if k.pip.rect.Min.X != 10 || k.pip.rect.Max.X != 100 {
		t.Fatalf("non-PDF rect changed: %v..%v", k.pip.rect.Min, k.pip.rect.Max)
	}
}
