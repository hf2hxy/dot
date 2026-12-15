package canvas

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
)

func TestLockedCantBeSelectedOrErased(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	box := boxAt(f32.Pt(200, 100), f32.Pt(300, 160))
	layer.Items = []document.Item{box}
	c.Tool = Select
	c.sel = newSelection(page, []selItem{{layer, box}})
	c.LockSelection()
	if c.sel != nil || !document.IsLocked(layer.Items[0]) {
		t.Fatal("not locked")
	}
	frame()
	p := c.toScreen(page, f32.Pt(250, 130))
	drag(frame, p, p)
	c.SelectAll()
	if c.sel != nil {
		t.Fatal("a locked box got selected")
	}
	c.Tool, c.EraserMode = Eraser, EraseStroke
	edge := c.toScreen(page, f32.Pt(200, 130))
	drag(frame, edge, edge.Add(f32.Pt(0, 20)))
	if len(layer.Items) != 1 {
		t.Fatal("a locked box got erased")
	}
	if c.LockedCount() != 1 {
		t.Fatal("LockedCount")
	}
	c.UnlockAll()
	if document.IsLocked(layer.Items[0]) || c.sel == nil {
		t.Fatal("unlock all didn't unlock and select")
	}
}

func TestUnlimitedPageGrowsAndCrops(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.Width, page.Height, page.Infinite = 6000, 6000, true
	s := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2, Points: []f32.Point{{X: 5000, Y: 5500}, {X: 5600, Y: 5800}}}
	page.TopLayer().Items = []document.Item{s}
	page.Touch()
	frame()
	if page.Width < 5600+room || page.Height < 5800+room {
		t.Fatalf("didn't grow: %v × %v", page.Width, page.Height)
	}
	cp := page.Cropped(36)
	if cp.Infinite || cp.Width != 600+72+2 || cp.Height != 300+72+2 { // +2: the stroke's half-width each side
		t.Fatalf("cropped to %v × %v", cp.Width, cp.Height)
	}
	if page.Width < 6000 || page.TopLayer().Items[0] != s {
		t.Fatal("cropping changed the page")
	}
	// Dots are drawn only where they're seen.
	page.Background.Style = document.StyleDotted
	if n := len(page.RulingIn(document.Rect{Min: f32.Pt(1000, 1000), Max: f32.Pt(1200, 1100)}).Dots); n > 100 || n == 0 {
		t.Fatalf("%d dots in a small view", n)
	}
}

func TestEyedropperPicksInkFillAndPicture(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	red := color.NRGBA{220, 30, 30, 255}
	green := color.NRGBA{20, 180, 60, 255}
	box := boxAt(f32.Pt(200, 100), f32.Pt(300, 160))
	box.Color, box.Fill = red, green
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range img.Pix {
		img.Pix[i] = []uint8{10, 40, 200, 255}[i%4]
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	pic := &document.RawElement{Name: "image", Inner: base64.StdEncoding.EncodeToString(buf.Bytes())}
	for k, v := range map[string]string{"left": "350", "top": "100", "right": "400", "bottom": "150"} {
		pic.SetAttr(k, v)
	}
	page.TopLayer().Items = []document.Item{box, pic}
	frame()
	var got color.NRGBA
	for _, tc := range []struct {
		at   f32.Point
		want color.NRGBA
	}{
		{f32.Pt(200, 130), red},                           // the outline
		{f32.Pt(250, 130), green},                         // the fill
		{f32.Pt(375, 125), color.NRGBA{10, 40, 200, 255}}, // a pixel of the picture
		{f32.Pt(300, 400), page.Background.Color},         // bare paper
	} {
		c.StartPick(func(col color.NRGBA) { got = col })
		p := c.toScreen(page, tc.at)
		frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		if got != tc.want || c.Picking() {
			t.Fatalf("at %v picked %v, want %v", tc.at, got, tc.want)
		}
	}
}

func TestZoomWindowWritesOnTheBoxAndMovesAlong(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.TopLayer().Items = nil
	c.Tool = Pen
	frame()
	c.ToggleZoomWindow()
	frame()
	z := c.zoom
	z.box, z.lineX = f32.Pt(100, 200), 100
	frame()
	start := z.box
	// A stroke across the right of the panel.
	pr := z.panel
	a := f32.Pt(float32(pr.Min.X)+float32(pr.Dx())*0.6, float32(pr.Min.Y+pr.Dy()/2))
	drag(frame, a, a.Add(f32.Pt(float32(pr.Dx())*0.3, 10)))
	items := page.TopLayer().Items
	if len(items) != 1 {
		t.Fatalf("%d strokes", len(items))
	}
	b := items[0].(*document.Stroke).Bounds()
	if b.Min.X < start.X || b.Max.X > start.X+z.w || b.Min.Y < start.Y || b.Max.Y > start.Y+z.h() {
		t.Fatalf("stroke %v isn't inside the box at %v (w %v)", b, start, z.w)
	}
	if z.box.X <= start.X {
		t.Fatal("writing at the right didn't move the box along")
	}
	c.ZoomStep(2)
	if z.box.X != 100 || z.box.Y <= start.Y {
		t.Fatalf("new line went to %v", z.box)
	}
}

func TestTapLockedOffersUnlockForJustThatOne(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	layer := page.TopLayer()
	a, b := boxAt(f32.Pt(200, 100), f32.Pt(260, 140)), boxAt(f32.Pt(300, 100), f32.Pt(360, 140))
	layer.Items = []document.Item{document.WithLock(a, true), document.WithLock(b, true)}
	c.Tool = Select
	frame()
	p := c.toScreen(page, f32.Pt(230, 120))
	drag(frame, p, p)
	if _, ok := c.LockHintRect(); !ok {
		t.Fatal("tapping a locked box offered nothing")
	}
	c.UnlockHinted()
	if document.IsLocked(layer.Items[0]) || !document.IsLocked(layer.Items[1]) {
		t.Fatal("should unlock only the tapped box")
	}
	if c.sel == nil || len(c.sel.items) != 1 {
		t.Fatal("the unlocked box should be selected")
	}
	// Tapping empty paper drops the offer.
	c.sel = nil
	drag(frame, p, p)
	q := c.toScreen(page, f32.Pt(330, 300))
	drag(frame, q, q)
	if _, ok := c.LockHintRect(); ok {
		t.Fatal("hint stayed after tapping elsewhere")
	}
}

func TestLinkBadgeJumpsToLinkedPage(t *testing.T) {
	c, frame := addPageCanvas(t)
	c.Doc.Pages = append(c.Doc.Pages, document.NewPage(595, 842, document.StylePlain, document.White))
	page := c.Doc.Pages[0]
	box := boxAt(f32.Pt(200, 100), f32.Pt(300, 160))
	page.TopLayer().Items = []document.Item{box}
	c.sel = newSelection(page, []selItem{{page.TopLayer(), box}})
	link, _ := c.LinkToPage(2)
	c.SetSelectionLink(link)
	c.ClearSelection()
	if c.LinkTargetLabel(document.LinkOf(page.TopLayer().Items[0])) != "Page 2" {
		t.Fatal("link isn't to page 2")
	}
	frame()
	if len(c.badges) != 1 {
		t.Fatalf("%d link badges", len(c.badges))
	}
	b := c.badges[0].r
	at := f32.Pt(float32(b.Min.X+b.Max.X)/2, float32(b.Min.Y+b.Max.Y)/2)
	drag(frame, at, at)
	if !c.scrolling {
		t.Fatal("clicking the badge didn't go to the page")
	}
	// Web links go to OnOpenLink.
	var opened string
	c.OnOpenLink = func(l string) { opened = l }
	c.sel = newSelection(page, []selItem{{page.TopLayer(), page.TopLayer().Items[0]}})
	c.SetSelectionLink("https://example.com")
	c.ClearSelection()
	c.scrolling, c.pan = false, f32.Point{} // back to page 1
	frame()
	b = c.badges[0].r
	at = f32.Pt(float32(b.Min.X+b.Max.X)/2, float32(b.Min.Y+b.Max.Y)/2)
	drag(frame, at, at)
	if opened != "https://example.com" {
		t.Fatalf("opened %q", opened)
	}
}

func TestStickerRoundTripInsertsAsGroup(t *testing.T) {
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	a, b := boxAt(f32.Pt(200, 100), f32.Pt(240, 130)), boxAt(f32.Pt(260, 100), f32.Pt(300, 130))
	page.TopLayer().Items = []document.Item{a, b}
	c.sel = newSelection(page, []selItem{{page.TopLayer(), a}, {page.TopLayer(), b}})
	items := c.SelectedItems()
	if r, _ := document.ItemBounds(items[0]); r.Min.X > 1 || r.Min.Y > 1 {
		t.Fatalf("sticker not moved to the origin: %v", r)
	}
	frame()
	c.InsertItems(items)
	if n := len(page.TopLayer().Items); n != 4 {
		t.Fatalf("%d items after dropping the sticker", n)
	}
	if !c.SelectionGrouped() || len(c.sel.items) != 2 {
		t.Fatal("dropped sticker should be selected as one group")
	}
}
