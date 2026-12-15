package document

import (
	"bytes"
	"strings"
	"testing"

	"gioui.org/f32"
)

func scrollPage() *Page {
	a4 := PaperSizes[0]
	p := NewPage(a4.W, a4.H, StyleRuled, White)
	p.Infinite, p.Scroll = true, true
	return p
}

func TestSliceA4SplitsScroll(t *testing.T) {
	p := scrollPage()
	a4 := PaperSizes[0]
	// A stroke at the top of slice 1, one spanning slices 1 and 2, one in slice 3.
	top := &Stroke{Tool: ToolPen, Color: Black, Width: 2, Points: []f32.Point{{X: 50, Y: 50}, {X: 100, Y: 60}}}
	mid := &Stroke{Tool: ToolPen, Color: Black, Width: 2, Points: []f32.Point{{X: 50, Y: a4.H - 10}, {X: 100, Y: a4.H + 10}}}
	low := &Stroke{Tool: ToolPen, Color: Black, Width: 2, Points: []f32.Point{{X: 50, Y: a4.H*2 + 100}, {X: 100, Y: a4.H*2 + 120}}}
	p.TopLayer().Items = []Item{top, mid, low}

	slices := p.SliceA4()
	if len(slices) != 3 {
		t.Fatalf("%d slices, want 3", len(slices))
	}
	for i, s := range slices {
		if s.Scroll || s.Infinite {
			t.Errorf("slice %d is still a scroll page", i)
		}
		if s.Width != a4.W || s.Height != a4.H {
			t.Errorf("slice %d is %v × %v, want A4", i, s.Width, s.Height)
		}
	}
	// Slice 1 has the top stroke and the start of the spanning one.
	if n := len(slices[0].TopLayer().Items); n != 2 {
		t.Errorf("slice 1 has %d items, want 2", n)
	}
	// Slice 2 has the spanning stroke (which is shifted up by A4H) and the low
	// one only if it reaches — the low stroke starts in slice 3, so just the
	// spanning stroke.
	if n := len(slices[1].TopLayer().Items); n != 1 {
		t.Errorf("slice 2 has %d items, want 1", n)
	}
	// The slice-2 copy of the spanning stroke starts at y=H-10-A4H = -10.
	s2 := slices[1].TopLayer().Items[0].(*Stroke)
	if s2.Points[0].Y != -10 {
		t.Errorf("slice 2 stroke starts at %v, want -10", s2.Points[0].Y)
	}
	if n := len(slices[2].TopLayer().Items); n != 1 {
		t.Errorf("slice 3 has %d items, want 1", n)
	}
	// The scroll page itself is unchanged.
	if len(p.TopLayer().Items) != 3 || !p.Scroll {
		t.Error("SliceA4 changed the scroll page")
	}
}

func TestSliceA4EmptyAndShort(t *testing.T) {
	p := scrollPage()
	if s := p.SliceA4(); len(s) != 1 || s[0].Height != PaperSizes[0].H {
		t.Fatalf("an empty scroll slices to %d pages", len(s))
	}
}

func TestScrollXoppRoundTrip(t *testing.T) {
	p := scrollPage()
	p.TopLayer().Items = []Item{&Stroke{Tool: ToolPen, Color: Black, Width: 2, Points: []f32.Point{{X: 10, Y: 20}}}}
	var buf bytes.Buffer
	if err := Encode(&buf, &Document{Pages: []*Page{p}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `inkScroll="1"`) {
		t.Fatal("xopp has no inkScroll attribute")
	}
	d, err := Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	gp := d.Pages[0]
	if !gp.Scroll || !gp.Infinite {
		t.Fatalf("scroll=%v infinite=%v after load", gp.Scroll, gp.Infinite)
	}
	// A scroll page is also unlimited when loaded, even if the file only
	// says inkScroll.
	if !gb(t, `<page width="595" height="841" inkScroll="1"><background type="solid" style="ruled"/><layer/></page>`) {
		t.Fatal("inkScroll alone should mark the page Infinite")
	}
}

func gb(t *testing.T, page string) bool {
	t.Helper()
	d, err := Load(strings.NewReader(`<?xml version="1.0"?><xournal creator="test" fileversion="4">` + page + `</xournal>`))
	if err != nil || len(d.Pages) != 1 {
		t.Fatalf("load: %v", err)
	}
	return d.Pages[0].Infinite
}
