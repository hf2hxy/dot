package canvas

import (
	"image"
	"testing"

	"gioui.org/f32"

	"dot/internal/document"
)

// wobbly is a hand-drawn highlight from x0 to x1 around y.
func wobbly(x0, x1, y float32) []f32.Point {
	var pts []f32.Point
	for x := x0; x <= x1; x += 3 {
		d := float32(int(x)%7) - 3 // ±3 pt of wobble
		pts = append(pts, f32.Pt(x, y+d))
	}
	return pts
}

func TestSnapHighlightStraightens(t *testing.T) {
	p := document.NewPage(595, 842, document.StylePlain, document.White)
	pts, w, ok := snapHighlight(p, wobbly(100, 300, 200), 8.5)
	if !ok {
		t.Fatal("a wobbly line along the page didn't snap")
	}
	for _, q := range pts {
		if q.Y != pts[0].Y {
			t.Fatalf("not straight: %v", pts)
		}
	}
	if w != 8.5 || abs32(pts[0].Y-200) > 1 {
		t.Errorf("width %v at y %v, want 8.5 at about 200 (nothing under it)", w, pts[0].Y)
	}
}

func TestSnapHighlightLeavesShapes(t *testing.T) {
	p := document.NewPage(595, 842, document.StylePlain, document.White)
	circle := []f32.Point{{X: 100, Y: 100}, {X: 150, Y: 60}, {X: 200, Y: 100}, {X: 150, Y: 140}, {X: 100, Y: 100}}
	if _, _, ok := snapHighlight(p, circle, 8.5); ok {
		t.Error("a circle snapped to a line")
	}
	if _, _, ok := snapHighlight(p, wobbly(100, 110, 100), 8.5); ok {
		t.Error("a dab snapped to a line")
	}
}

func TestSnapHighlightFitsTypedText(t *testing.T) {
	p := document.NewPage(595, 842, document.StylePlain, document.White)
	txt := &document.RawElement{Name: "text"}
	txt.SetAttr("x", "120")
	txt.SetAttr("y", "180")
	txt.SetAttr("size", "14")
	txt.SetAttr("font", "Sans")
	txt.SetText("first line\nsecond line")
	p.TopLayer().Items = append(p.TopLayer().Items, txt)
	box, _ := document.ItemBounds(txt)
	lh := (box.Max.Y - box.Min.Y) / 2
	// Drawn a little low and long over the second line.
	second := box.Min.Y + 1.5*lh
	pts, w, ok := snapHighlight(p, wobbly(box.Min.X-20, box.Max.X+5, second+3), 8.5)
	if !ok {
		t.Fatal("didn't snap")
	}
	if y := pts[0].Y; abs32(y-second) > 1 {
		t.Errorf("centred at %v, want the second line's middle %v", y, second)
	}
	if w < lh || w > lh*1.3 {
		t.Errorf("width %v, want about the line height %v", w, lh)
	}
	if left := pts[0].X - w/2; left < box.Min.X-w*0.3 || left > box.Min.X+1 {
		t.Errorf("starts at %v, want near the text's left %v", left, box.Min.X)
	}
}

func TestSnapHighlightFitsPDFLetters(t *testing.T) {
	p := document.NewPage(612, 792, document.StylePlain, document.White)
	p.Background = document.Background{Type: "pdf", Color: document.White, PDFPath: "x.pdf", PDFPage: 0}
	key := pdfKey{"x.pdf", 0}
	// "Hello" and "dot" on a line from y=75 to y=97.
	var boxes []document.Rect
	for i := range 8 {
		x := 100 + float32(i)*12
		boxes = append(boxes, document.Rect{Min: f32.Pt(x, 75), Max: f32.Pt(x+11, 97)})
	}
	hlText.Lock()
	hlText.m[key] = &hlPage{boxes: boxes, ready: true}
	hlText.Unlock()
	defer func() { hlText.Lock(); delete(hlText.m, key); hlText.Unlock() }()

	pts, w, ok := snapHighlight(p, wobbly(96, 200, 90), 8.5)
	if !ok {
		t.Fatal("didn't snap")
	}
	if y := pts[0].Y; abs32(y-86) > 0.5 {
		t.Errorf("centred at %v, want the line's middle 86", y)
	}
	if w < 22 || w > 26 {
		t.Errorf("width %v, want the line's height (22) plus a little", w)
	}
	if right := pts[len(pts)-1].X + w/2; right < 192 || right > 198 {
		t.Errorf("ends at %v, want just past the last letter's right edge 195", right)
	}
}

func TestInkOnClear(t *testing.T) {
	// Every grey, and some colours: over white, mixed the way the GPU
	// mixes (in linear light), each must come back as it was.
	var src []uint8
	for v := range 256 {
		src = append(src, uint8(v), uint8(v), uint8(v), 255)
	}
	src = append(src, 200, 100, 100, 255, 0x9a, 0x1b, 0x1e, 255, 30, 144, 255, 255)
	img := image.NewRGBA(image.Rect(0, 0, len(src)/4, 1))
	copy(img.Pix, src)
	inkOnClear(img)
	lin, enc := srgbTables()
	for i := 0; i < len(src); i += 4 {
		if src[i] == 255 && src[i+1] == 255 && src[i+2] == 255 && img.Pix[i+3] != 0 {
			t.Errorf("white is not clear: %v", img.Pix[i:i+4])
		}
		if src[i] == 0 && img.Pix[i+3] != 255 {
			t.Errorf("black is not solid: %v", img.Pix[i:i+4])
		}
		white := uint32(linOne - uint32(img.Pix[i+3])*linOne/255)
		for c := range 3 {
			got := int(enc[min(lin[img.Pix[i+c]]+white, linOne)])
			if d := got - int(src[i+c]); d < -1 || d > 1 {
				t.Errorf("pixel %v over white comes out %d in channel %d (stored %v)", src[i:i+3], got, c, img.Pix[i:i+4])
			}
		}
	}
}
