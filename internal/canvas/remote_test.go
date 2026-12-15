package canvas

import (
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/widget/material"

	"dot/internal/document"
	inp "dot/internal/input"
)

// Text being typed shows as it is, for the others in a live room; text
// being changed stands in for the old one, and nothing's left once done.
func TestPreviewText(t *testing.T) {
	doc := document.New()
	c := New(doc, &document.History{}, inp.NewProvider(), material.NewTheme())
	p := doc.Pages[0]

	if pg, _, _ := c.Preview(); pg != nil || c.PreviewMark() != (PreviewMark{}) {
		t.Fatal("a preview with nothing being done")
	}
	c.startText(p, f32.Pt(100, 100))
	empty := c.PreviewMark()
	if empty == (PreviewMark{}) {
		t.Fatal("an open text box isn't something being done")
	}
	if pg, show, _ := c.Preview(); pg != p || len(show) != 0 {
		t.Fatal("an empty text box shows something")
	}
	c.editor.SetText("Hel")
	if c.PreviewMark() == empty {
		t.Fatal("typing didn't change the mark")
	}
	_, show, hide := c.Preview()
	if len(show) != 1 || len(hide) != 0 || show[0].(*document.RawElement).Text() != "Hel" {
		t.Fatalf("typing shows %v, hides %v", show, hide)
	}
	c.editor.SetText("Hello")
	c.commitText()
	if pg, _, _ := c.Preview(); pg != nil {
		t.Fatal("still a preview after the text was done")
	}
	items := p.TopLayer().Items
	old, ok := items[len(items)-1].(*document.RawElement)
	if !ok || old.Text() != "Hello" {
		t.Fatalf("the text wasn't added: %v", items)
	}

	// Changing it: the new words show, in place of the old.
	c.startText(p, f32.Pt(old.Float("x")+2, old.Float("y")+2))
	if c.editing == nil || c.editing.old != old {
		t.Fatal("didn't open the text to change it")
	}
	c.editor.SetText("Hello there")
	_, show, hide = c.Preview()
	if len(show) != 1 || len(hide) != 1 || hide[0] != old || show[0].(*document.RawElement).Text() != "Hello there" {
		t.Fatalf("changing shows %v, hides %v", show, hide)
	}
}

// What someone else is moving is hidden where it was, and shown where it
// is now.
func TestRemoteHides(t *testing.T) {
	doc := document.New()
	c := New(doc, &document.History{}, inp.NewProvider(), material.NewTheme())
	p := doc.Pages[0]
	a := document.NewText(f32.Pt(10, 10), 12, color.NRGBA{A: 255}, "a")
	b := document.NewText(f32.Pt(50, 50), 12, color.NRGBA{A: 255}, "a")
	p.TopLayer().Items = append(p.TopLayer().Items, a)
	c.Others = func() map[*document.Page]Remote {
		return map[*document.Page]Remote{p: {Show: []document.Item{b}, Hide: []document.Item{a}}}
	}
	c.takeRemote()
	if !c.hidden(a) || c.hidden(b) {
		t.Fatal("the moved item isn't hidden where it was")
	}
	c.Others = nil
	c.takeRemote()
	if c.hidden(a) || len(c.remote) != 0 {
		t.Fatal("still hidden after they're done")
	}
}
