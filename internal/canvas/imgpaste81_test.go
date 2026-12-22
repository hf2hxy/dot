package canvas

import (
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
)

// Plan 81 (user, 22 Dec): a picture pasted at 300% zoom comes in at its
// screen size — a 200×100 px image is 200/scale pt wide, not 100 pt blown
// up three times on screen. On a 2× display at 100% it is 200 pt (as
// before); at 300% it is a third of that on the page, so the same size on
// screen. Capped to the page (80% wide, 60% tall).
func TestImageSizeFollowsZoom81(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.TopLayer().Items = nil
	// addPageCanvas runs at PxPerDp 2.
	c.Zoom = 1
	frame()
	w, h := c.imageSize(200, 100, page)
	if w != 100 || h != 50 {
		t.Fatalf("zoom 100%%: image %v×%v pt, want 100×50 (200×100 px at 2 px/pt)", w, h)
	}
	c.Zoom = 3
	frame()
	w3, h3 := c.imageSize(200, 100, page)
	if w3 != float32(200)/c.scale || h3 != float32(100)/c.scale {
		t.Fatalf("zoom 300%%: image %v×%v pt, want %v×%v", w3, h3, 200/c.scale, 100/c.scale)
	}
	if w3 >= w {
		t.Fatalf("at 300%% the image is not smaller on the page: %v vs %v", w3, w)
	}
	// The screen size is the same at both zooms: pt × scale is the image's
	// own pixel count.
	if d := w * 2; d != 200 {
		t.Fatalf("100%%: %v screen px, want the 200 px of the image", d)
	}
	if d := w3 * c.scale; d != 200 {
		t.Fatalf("300%%: %v screen px, want the 200 px of the image", d)
	}
	// Still capped to the page.
	page.Width, page.Height = 100, 100
	if w, h := c.imageSize(4000, 2000, page); w > page.Width*0.8+0.01 || h > page.Height*0.6+0.01 {
		t.Fatalf("huge image %v×%v not capped to the page", w, h)
	}
}

// Plan 81: InsertImage puts the picture where the pointer is on the page
// (point and paste), its centre on the pointer, instead of always the
// middle of the view; with no pointer over a page it falls back to the
// view's centre.
func TestInsertImageAnchorsAtPointer81(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.TopLayer().Items = nil
	page.Width, page.Height = 600, 800
	c.Zoom = 1
	frame()
	// Put the pointer at page point (400, 600).
	at := c.toScreen(page, f32.Pt(400, 600))
	c.hover, c.hovering = at, true
	if err := c.InsertImage(makePNG(t, 200, 100)); err != nil {
		t.Fatal(err)
	}
	items := page.TopLayer().Items
	if len(items) != 1 {
		t.Fatalf("%d items, want 1", len(items))
	}
	r, _ := document.ItemBounds(items[0])
	mid := f32.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
	if mid.X != 400 || mid.Y != 600 {
		t.Fatalf("picture centre at %v, want the pointer's page point (400,600)", mid)
	}
	// Near the page's corner it is clamped onto the page, not pushed off it.
	page.TopLayer().Items = nil
	c.hover = c.toScreen(page, f32.Pt(20, 30))
	if err := c.InsertImage(makePNG(t, 200, 100)); err != nil {
		t.Fatal(err)
	}
	r, _ = document.ItemBounds(page.TopLayer().Items[0])
	if r.Min.X < 0 || r.Min.Y < 0 || r.Max.X > page.Width || r.Max.Y > page.Height {
		t.Fatalf("picture %v is not on the page", r)
	}
	// No pointer over a page: the middle of the view.
	page.TopLayer().Items = nil
	c.hovering = false
	if err := c.InsertImage(makePNG(t, 200, 100)); err != nil {
		t.Fatal(err)
	}
	r, _ = document.ItemBounds(page.TopLayer().Items[0])
	if r.Max.Y > page.Height || r.Max.X > page.Width {
		t.Fatalf("fallback picture %v is off the page", r)
	}
}

// Plan 81 (user, 22 Dec "贴到左上角去了"): the pointer only decides where a
// picture goes when it rests on a page. On the desk (the window edge, the
// gap between pages, or a never-moved (0,0) pointer) it says nothing: the
// picture goes to the centre of the view instead of being clamped to a
// page's corner.
func TestInsertImageDeskAnchorFallsBackToCentre81(t *testing.T) {
	c, frame := addPageCanvas(t)
	p0 := c.Doc.Pages[0]
	p0.TopLayer().Items = nil
	p0.Width, p0.Height = 600, 800
	c.Zoom = 1
	frame()
	// The pointer at screen (0,0), which is off the page: the old code
	// clamped the picture to the page corner.
	c.hover, c.hovering = f32.Pt(0, 0), true
	if _, _, ok := c.pageAt(c.hover); ok {
		t.Fatal("setup: screen (0,0) is on a page, want the desk")
	}
	if err := c.InsertImage(makePNG(t, 100, 100)); err != nil {
		t.Fatal(err)
	}
	r, _ := document.ItemBounds(p0.TopLayer().Items[0])
	mid := f32.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
	_, want := c.viewCenter()
	if abs32(mid.X-want.X) > 1 || abs32(mid.Y-want.Y) > 1 {
		t.Fatalf("desk-pointed picture centre %v, want the view centre %v", mid, want)
	}
	// On the page it still anchors at the pointer (already tested).
}
