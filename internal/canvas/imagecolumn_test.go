package canvas

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
)

// makePNG builds a w×h PNG for InsertImageColumn tests.
func makePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = []byte{200, 30, 60, 255}[i%4]
	}
	img.Set(0, 0, color.NRGBA{0, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Plan 53: several pictures on an unlimited canvas form one strip, top to
// bottom, edge to edge: same width, same left edge, each one's top equals
// the previous one's bottom. One undo removes the whole strip.
func TestInsertImageColumnStacksEdgeToEdge(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.Width, page.Height, page.Infinite = 6000, 6000, true
	page.TopLayer().Items = nil // an empty canvas for the strip
	frame()

	imgs := [][]byte{makePNG(t, 200, 100), makePNG(t, 400, 400), makePNG(t, 300, 50)}
	if err := c.InsertImageColumn(imgs); err != nil {
		t.Fatal(err)
	}
	items := page.TopLayer().Items
	if len(items) != len(imgs) {
		t.Fatalf("%d items on the page, want %d", len(items), len(imgs))
	}
	// Plan 81 (user, 22 Dec): the strip's width is the widest picture's
	// screen-pixel width at this zoom (400 px at scale 2 → 200 pt), not the
	// whole canvas width.
	wantW := float32(400) / c.scale
	var prevBottom float32
	for i, it := range items {
		el, ok := it.(*document.RawElement)
		if !ok || el.Name != "image" {
			t.Fatalf("item %d is not an image: %T", i, it)
		}
		r, ok := document.ItemBounds(el)
		if !ok {
			t.Fatalf("item %d has no bounds", i)
		}
		if got := r.Max.X - r.Min.X; got != wantW {
			t.Errorf("image %d width %v, want %v", i, got, wantW)
		}
		if i > 0 {
			if r.Min.X != items[0].(*document.RawElement).Float("left") {
				t.Errorf("image %d is not left-aligned: x=%v", i, r.Min.X)
			}
			if r.Min.Y != prevBottom {
				t.Errorf("image %d top %v, want %v (edge to edge)", i, r.Min.Y, prevBottom)
			}
		}
		prevBottom = r.Max.Y
	}
	// Same aspect ratios as the originals.
	if r0, _ := document.ItemBounds(items[0]); r0.Max.Y-r0.Min.Y != wantW*100.0/200.0 {
		t.Errorf("first image height %v, want %v", r0.Max.Y-r0.Min.Y, wantW*100.0/200.0)
	}
	// Everything is selected, and it is all one undo step.
	if c.sel == nil || len(c.sel.items) != len(imgs) {
		t.Fatalf("selection has %d items, want %d", len(c.sel.items), len(imgs))
	}
	c.History.Undo(c.Doc)
	if len(page.TopLayer().Items) != 0 {
		t.Fatalf("one undo left %d items", len(page.TopLayer().Items))
	}
}

// Plan 53: bad picture data is an error and adds nothing.
func TestInsertImageColumnBadData(t *testing.T) {
	c, _ := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.Width, page.Height, page.Infinite = 6000, 6000, true
	page.TopLayer().Items = nil
	if err := c.InsertImageColumn([][]byte{[]byte("not a picture")}); err == nil {
		t.Fatal("bad data was accepted")
	}
	if len(page.TopLayer().Items) != 0 {
		t.Fatal("bad data added an item")
	}
}

// Plan 53: the strip starts at the top of the visible area and never above
// the top of the page.
func TestInsertImageColumnStartsAtViewTop(t *testing.T) {
	for _, tc := range []struct {
		name  string
		panTo f32.Point // what to centre on first
		wantY float32
	}{
		{"view at page top", f32.Pt(3000, 0), 0},
		{"view lower down", f32.Pt(3000, 2000), 1680}, // view is 800 px tall, zoomed to 0.25: it shows 1600 pt, so top = 2000-800
	} {
		c, frame := addPageCanvas(t)
		page := c.Doc.Pages[0]
		page.Width, page.Height, page.Infinite = 6000, 6000, true
		page.TopLayer().Items = nil
		frame()
		c.CentreOn(page, tc.panTo)
		frame()
		if err := c.InsertImageColumn([][]byte{makePNG(t, 100, 100), makePNG(t, 100, 100)}); err != nil {
			t.Fatal(err)
		}
		r, _ := document.ItemBounds(page.TopLayer().Items[0])
		if r.Min.Y < tc.wantY-1 || r.Min.Y > tc.wantY+1 {
			t.Errorf("%s: strip top %v, want about %v", tc.name, r.Min.Y, tc.wantY)
		}
	}
}
