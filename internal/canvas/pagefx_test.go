package canvas

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"

	"dot/internal/document"
)

func TestPagesGrowInFoldAwayAndGlide(t *testing.T) {
	defer func(v bool) { NoMotion = v }(NoMotion)
	NoMotion = false
	c := &Canvas{}
	d := document.New()
	d.Pages = append(d.Pages, d.Pages[0].Clone(), d.Pages[0].Clone())
	c.Doc = d
	start := time.Now()
	var ops op.Ops
	frame := func(at time.Duration) {
		ops.Reset()
		c.layoutPages()
		c.trackPages(layout.Context{Ops: &ops, Now: start.Add(at), Constraints: layout.Exact(image.Pt(800, 600))})
	}
	frame(0)
	if len(c.pfx.born) != 0 {
		t.Fatal("a notebook's own pages animated in")
	}
	gone := d.Pages[1]
	d.Pages = append(d.Pages[:1], d.Pages[2:]...) // delete the middle page
	frame(16 * time.Millisecond)
	if len(c.pfx.gone) != 1 || c.pfx.gone[0].p != gone {
		t.Fatal("the deleted page didn't fold away")
	}
	if c.pageShift(1) <= 0 {
		t.Fatal("the page after didn't start from where it was")
	}
	d.Pages = append(d.Pages, d.Pages[0].Clone()) // add one
	frame(32 * time.Millisecond)
	if _, ok := c.pfx.born[d.Pages[2]]; !ok {
		t.Fatal("the new page didn't grow in")
	}
	for at := 48 * time.Millisecond; at < time.Second; at += 16 * time.Millisecond {
		frame(at)
	}
	if c.pageShift(1) != 0 || len(c.pfx.gone) != 0 || len(c.pfx.born) != 0 {
		t.Fatal("didn't settle")
	}
}

func TestUndoLightsUpWhatChanged(t *testing.T) {
	defer func(v bool) { NoMotion = v }(NoMotion)
	NoMotion = false
	c := &Canvas{Doc: document.New()}
	p := c.Doc.Pages[0]
	s := &document.Stroke{Tool: document.ToolPen, Width: 2, Points: []f32.Point{{X: 10, Y: 10}, {X: 50, Y: 30}}}
	before := c.ItemsNow()
	p.TopLayer().Items = append(p.TopLayer().Items, s)
	c.FlashChanges(before)
	if len(c.flashes) != 1 || c.flashes[0].p != p || c.flashes[0].r.Max.X < 50 {
		t.Fatalf("lit up %+v", c.flashes)
	}
	NoMotion = true
	c.flashes = nil
	c.FlashChanges(c.ItemsNow())
	if len(c.flashes) != 0 {
		t.Fatal("lit up with motion off, or with nothing changed")
	}
}

// Erasing a stroke leaves a puff; putting items on the page bounces them
// in and then hands them back to the page; with motion off, neither.
func TestPuffAndBounce(t *testing.T) {
	defer func(v bool) { NoMotion = v }(NoMotion)
	NoMotion = false
	c := &Canvas{Doc: document.New(), skip: map[document.Item]bool{}}
	p := c.Doc.Pages[0]
	s := &document.Stroke{Tool: document.ToolPen, Width: 2, Points: []f32.Point{{X: 10, Y: 10}, {X: 50, Y: 30}}}
	c.now = time.Now()
	c.puffStroke(p, s, f32.Pt(20, 15), true)
	if len(c.puffs) != 1 || c.puffs[0].ink == nil {
		t.Fatal("no puff")
	}
	c.bounceIn(p, []document.Item{s})
	if c.bnc == nil || !c.skip[s] {
		t.Fatal("didn't take it off the page to bounce it")
	}
	var ops op.Ops
	c.updateItemFX(layout.Context{Ops: &ops, Now: c.now.Add(time.Second)})
	if c.bnc != nil || c.skip[s] || len(c.puffs) != 0 {
		t.Fatal("didn't finish")
	}
	NoMotion = true
	c.puffStroke(p, s, f32.Pt(20, 15), true)
	c.bounceIn(p, []document.Item{s})
	if len(c.puffs) != 0 || c.bnc != nil {
		t.Fatal("animated with motion off")
	}
}
