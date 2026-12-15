package document

import (
	"bytes"
	"image/color"
	"testing"

	"gioui.org/f32"
)

func TestDesignAttrsRoundTrip(t *testing.T) {
	d := New()
	box := &Stroke{Tool: ToolPen, Color: Black, Width: 2, Shape: "Rectangle", Corner: 6, Sketch: true, Group: "g1",
		Points: []f32.Point{{X: 10, Y: 10}, {X: 50, Y: 10}, {X: 50, Y: 40}, {X: 10, Y: 40}, {X: 10, Y: 10}}}
	label := Grouped(NewText(f32.Pt(20, 20), 12, Black, "hi"), "g1")
	d.Pages[0].TopLayer().Items = []Item{box, label}
	var buf bytes.Buffer
	if err := Save(&buf, d); err != nil {
		t.Fatal(err)
	}
	got, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	items := got.Pages[0].TopLayer().Items
	s := items[0].(*Stroke)
	if s.Shape != "Rectangle" || s.Corner != 6 || !s.Sketch || s.Group != "g1" {
		t.Fatalf("stroke came back as shape=%q corner=%v sketch=%v group=%q", s.Shape, s.Corner, s.Sketch, s.Group)
	}
	if GroupOf(items[1]) != "g1" {
		t.Fatal("text lost its group")
	}
}

func TestSketchIsStableAndWobbly(t *testing.T) {
	s := &Stroke{Width: 1.5, Sketch: true, Points: []f32.Point{{X: 0, Y: 0}, {X: 200, Y: 0}}}
	a, b := s.Pieces(), s.Pieces()
	if len(a) != 2 {
		t.Fatalf("want two pencil passes, got %d", len(a))
	}
	off := float32(0)
	for i, p := range a[0].Points {
		if p != b[0].Points[i] {
			t.Fatal("sketch changes between draws")
		}
		off = max(off, p.Y, -p.Y)
	}
	if off < 0.3 || off > 4 {
		t.Fatalf("wobble %v pt: want visible but small", off)
	}
}

func TestFadedKeepsFillRatio(t *testing.T) {
	s := &Stroke{Color: Black, Fill: Black, Width: 1, Points: []f32.Point{{}, {X: 1}}}
	s.Fill.A = 128
	n := Faded(s, 51).(*Stroke)
	if n.Color.A != 51 || n.Fill.A != 25 {
		t.Fatalf("faded to %d/%d", n.Color.A, n.Fill.A)
	}
}

func TestRainbowStrokesCycleAndConnect(t *testing.T) {
	var pts []f32.Point
	for x := float32(0); x <= 240; x += 1.2 {
		pts = append(pts, f32.Pt(x, 0))
	}
	s := &Stroke{Color: Black, Width: 2, Rainbow: true, Points: pts}
	segs := s.RainbowStrokes()
	if len(segs) < 20 {
		t.Fatalf("only %d segments", len(segs))
	}
	hues := map[color.NRGBA]bool{}
	for i, seg := range segs {
		hues[seg.Color] = true
		if i > 0 && seg.Points[0] != segs[i-1].Points[len(segs[i-1].Points)-1] {
			t.Fatal("gap between rainbow segments")
		}
	}
	if len(hues) < 20 {
		t.Fatalf("only %d colours along a full cycle", len(hues))
	}
	if Recolored(s, White).(*Stroke).Rainbow {
		t.Fatal("recolouring should make it a plain colour")
	}
}

func TestRainbowBandsMatchSegmentsWithFewColours(t *testing.T) {
	var pts []f32.Point
	for x := float32(0); x <= 2000; x += 1.2 { // many cycles
		pts = append(pts, f32.Pt(x, 0))
	}
	s := &Stroke{Color: Black, Width: 2, Rainbow: true, Points: pts}
	segs, bands := s.RainbowBands(48)
	if want := len(s.RainbowStrokes()); len(segs) != want || len(bands) != want {
		t.Fatalf("%d segments, %d bands; want %d", len(segs), len(bands), want)
	}
	colour := map[int]color.NRGBA{}
	for i, b := range bands {
		if b < 0 || b >= 48 {
			t.Fatalf("band %d out of range", b)
		}
		if c, ok := colour[b]; ok && c != segs[i].Color {
			t.Fatal("one band, two colours")
		}
		colour[b] = segs[i].Color
	}
	if len(colour) < 40 {
		t.Fatalf("only %d of 48 bands used over many cycles", len(colour))
	}
}

func TestGlitterSparklesStayPutAndInside(t *testing.T) {
	var pts []f32.Point
	for x := float32(0); x <= 100; x += 1.2 {
		pts = append(pts, f32.Pt(x, 50))
	}
	s := &Stroke{Color: Black, Width: 4, Glitter: true, Points: pts}
	a, b := s.Sparkles(), s.Sparkles()
	if len(a) < 30 || len(a) != len(b) || a[7].Poly[0] != b[7].Poly[0] {
		t.Fatalf("%d sparkles, or they moved between draws", len(a))
	}
	for _, sp := range a {
		for _, p := range sp.Poly {
			if p.Y < 50-4 || p.Y > 50+4 {
				t.Fatalf("sparkle at y=%v strays off the 4 pt line", p.Y)
			}
		}
	}
}

func TestLockAndUnlimitedRoundTrip(t *testing.T) {
	d := New()
	p := d.Pages[0]
	p.Width, p.Height, p.Infinite = InfiniteSize, InfiniteSize, true
	s := &Stroke{Tool: ToolPen, Color: Black, Width: 1, Locked: true, Points: []f32.Point{{X: 1, Y: 1}, {X: 9, Y: 9}}}
	txt := WithLock(NewText(f32.Pt(5, 5), 12, Black, "x"), true)
	p.TopLayer().Items = []Item{s, txt}
	var buf bytes.Buffer
	if err := Save(&buf, d); err != nil {
		t.Fatal(err)
	}
	got, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	gp := got.Pages[0]
	if !gp.Infinite || !IsLocked(gp.TopLayer().Items[0]) || !IsLocked(gp.TopLayer().Items[1]) {
		t.Fatalf("infinite=%v locked=%v,%v", gp.Infinite, IsLocked(gp.TopLayer().Items[0]), IsLocked(gp.TopLayer().Items[1]))
	}
}
