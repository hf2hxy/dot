package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"gioui.org/op"

	"dot/internal/document"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = []byte{10, 120, 220, 255}[i%4]
	}
	img.Set(0, 0, color.NRGBA{A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func imageItems(p *document.Page) []*document.RawElement {
	var out []*document.RawElement
	for _, l := range p.Layers {
		for _, it := range l.Items {
			if el, ok := it.(*document.RawElement); ok && el.Name == "image" {
				out = append(out, el)
			}
		}
	}
	return out
}

// Plan 53: several pictures on an unlimited canvas become one strip, top
// to bottom, edge to edge.
func TestInsertPicturesUnlimitedMakesStrip(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	k.makeUnlimited()
	p := k.doc.Pages[0]
	var ops op.Ops
	scrollFrameApp(k, &ops) // lay the canvas out so the strip has a view to start from

	k.insertPictures([][]byte{pngBytes(t, 200, 100), pngBytes(t, 100, 400), pngBytes(t, 300, 50)})
	els := imageItems(p)
	if len(els) != 3 {
		t.Fatalf("%d images on the page, want 3", len(els))
	}
	var prevBottom float32
	for i, el := range els {
		r, _ := document.ItemBounds(el)
		if i > 0 {
			if r.Min.X != els[0].Float("left") {
				t.Errorf("image %d not left-aligned: left=%v", i, r.Min.X)
			}
			if r.Min.Y != prevBottom {
				t.Errorf("image %d top %v, want previous bottom %v", i, r.Min.Y, prevBottom)
			}
		}
		prevBottom = r.Max.Y
	}
}

// Plan 53: on an ordinary page several pictures are inserted one by one in
// the middle of the page (no strip).
func TestInsertPicturesOrdinaryPageCentred(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	p := k.doc.Pages[0]
	if p.Infinite {
		t.Fatal("setup: page is unlimited")
	}
	var ops op.Ops
	scrollFrameApp(k, &ops) // lay the canvas out: InsertImage needs a view
	k.insertPictures([][]byte{pngBytes(t, 200, 100), pngBytes(t, 100, 400)})
	els := imageItems(p)
	if len(els) != 2 {
		t.Fatalf("%d images on the page, want 2", len(els))
	}
	r0, _ := document.ItemBounds(els[0])
	r1, _ := document.ItemBounds(els[1])
	if r0.Min.X == r1.Min.X && r0.Min.Y == r1.Min.Y {
		t.Fatal("ordinary page stacked the pictures instead of centring each")
	}
	// Plan 81 (user, 22 Dec): with no pointer over the page, pictures land
	// at the visible centre of the current page and cascade a little...
	// the first sits on the view's centre (page y ≈ 269 at the default zoom).
	// (The old rule required the page's geometric middle; the view centre is
	// what InsertImage has always used and what "paste where I look" means.)
	if mid := (r0.Min.Y + r0.Max.Y) / 2; mid < p.Height*0.1 || mid > p.Height*0.9 {
		t.Errorf("first picture mid y %v is not on the page %v", mid, p.Height/2)
	}
}

// Plan 53: a single picture still goes through the old centred InsertImage.
func TestInsertPicturesSingleUnchanged(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	k.makeUnlimited()
	p := k.doc.Pages[0]
	var ops op.Ops
	scrollFrameApp(k, &ops)
	k.insertPictures([][]byte{pngBytes(t, 200, 100)})
	els := imageItems(p)
	if len(els) != 1 {
		t.Fatalf("%d images on the page, want 1", len(els))
	}
}
