package canvas

import (
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
)

func richBox(text string, wrap float32) *document.RawElement {
	e := document.NewText(f32.Pt(100, 100), 14, document.Black, text)
	e.SetAttr(document.RichAttr, "1")
	if wrap > 0 {
		e.SetAttr(document.WrapAttr, document.FormatNum(wrap))
	}
	return e
}

// Lines wrap to the box's width, with a hanging indent after a bullet or
// a checkbox, and each line has its mark.
func TestLayoutRich(t *testing.T) {
	e := richBox("**Title** *here*\n- a bullet that is long enough to wrap onto more lines than one\n[ ] task\n[x] done", 160)
	lay := LayoutRich(e, MeasureLine)
	if lay.W != 160 {
		t.Fatalf("width %v, want the box's 160", lay.W)
	}
	if len(lay.Marks) != 3 || lay.Marks[0].Kind != document.BulletLine || lay.Marks[2].Kind != document.TaskDoneLine || lay.Marks[2].Src != 3 {
		t.Fatalf("marks %+v", lay.Marks)
	}
	var title, here bool
	indent, wrapped := float32(0), 0
	for _, r := range lay.Runs {
		if r.Text == "Title" && r.Bold && !r.Italic {
			title = true
		}
		if r.Text == "here" && r.Italic {
			here = true
		}
		if r.X+MeasureLine(FontAttr("Sans", r.Bold, r.Italic), 14, r.Text) > 160+0.5 {
			t.Errorf("%q runs past the box's edge", r.Text)
		}
		if r.Y > lay.LineH*0.5 && r.Y < lay.LineH*4 && !strings.Contains(r.Text, "task") {
			indent = r.X
			wrapped++
		}
		if r.Done != (r.Text == "done") {
			t.Errorf("%q done = %v", r.Text, r.Done)
		}
	}
	if !title || !here {
		t.Fatal("bold or italic lost")
	}
	if wrapped < 2 || indent < 14 {
		t.Fatalf("the bullet's text should wrap with an indent (%d lines, indent %v)", wrapped, indent)
	}
	if b, _ := document.ItemBounds(e); b.Max.X-b.Min.X != 160 || b.Max.Y-b.Min.Y != lay.H {
		t.Fatalf("bounds %v don't match the layout %vx%v", b, lay.W, lay.H)
	}
}

// Tapping a checkbox ticks it (one undo step); tapping again unticks it;
// a plain text box's "[ ]" is just text.
func TestTickTask(t *testing.T) {
	c, frame := addPageCanvas(t)
	d := document.New()
	page := d.Pages[0]
	box := richBox("[ ] milk\n[ ] eggs", 0)
	plain := document.NewText(f32.Pt(100, 300), 14, document.Black, "[ ] not a task")
	page.TopLayer().Items = append(page.TopLayer().Items, box, plain)
	c.SetDocument(d)
	c.CentreOn(page, f32.Pt(200, 200))
	frame()
	c.SetTool(Pen)
	tap := func(at f32.Point) {
		for _, k := range []pointer.Kind{pointer.Press, pointer.Release} {
			frame(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: c.toScreen(page, at), Time: time.Second})
		}
	}
	mk := richLayout(box).Marks[1] // eggs
	tap(f32.Pt(100+mk.X+mk.Size/2, 100+mk.Y+mk.Size/2))
	got := page.Layers[0].Items[0].(*document.RawElement) // replaced where it was
	if got.Text() != "[ ] milk\n[x] eggs" {
		t.Fatalf("after tapping eggs: %q", got.Text())
	}
	for _, it := range page.Layers[0].Items {
		if s, ok := it.(*document.Stroke); ok {
			t.Fatalf("the tap drew a stroke %v", s.Points)
		}
	}
	c.History.Undo(c.Doc)
	if box := page.Layers[0].Items[0].(*document.RawElement); box.Text() != "[ ] milk\n[ ] eggs" {
		t.Fatalf("undo gave %q", box.Text())
	}
	if _, _, _, ok := taskAt(page, f32.Pt(105, 307)); ok {
		t.Fatal("a plain text box's [ ] counted as a checkbox")
	}
}

// With the Text tool, a drag makes a box that wraps at the drag's width;
// a click makes one that doesn't. New boxes are formatted boxes.
func TestTextBoxDrag(t *testing.T) {
	c, frame := addPageCanvas(t)
	d := document.New()
	page := d.Pages[0]
	c.SetDocument(d)
	c.CentreOn(page, f32.Pt(300, 300))
	frame()
	c.SetTool(Text)
	ev := func(k pointer.Kind, at f32.Point) {
		frame(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: c.toScreen(page, at), Time: time.Second})
	}
	ev(pointer.Press, f32.Pt(100, 200))
	ev(pointer.Move, f32.Pt(200, 210))
	ev(pointer.Move, f32.Pt(300, 220))
	ev(pointer.Release, f32.Pt(300, 220))
	if c.editing == nil || c.editing.wrap != 200 || !c.editing.rich {
		t.Fatalf("a 200 pt drag: editing %+v", c.editing)
	}
	c.editor.SetText("some words")
	c.FinishText()
	e := page.Layers[0].Items[0].(*document.RawElement)
	if !document.IsRich(e) || e.Float(document.WrapAttr) != 200 || e.Float("x") != 100 {
		t.Fatalf("the new box: rich %v wrap %v x %v", document.IsRich(e), e.Float(document.WrapAttr), e.Float("x"))
	}
	ev(pointer.Press, f32.Pt(100, 400))
	ev(pointer.Release, f32.Pt(102, 400))
	if c.editing == nil || c.editing.wrap != 0 {
		t.Fatal("a click should make a box that doesn't wrap")
	}
}

// The format buttons: bold and italic wrap the selection (and unwrap
// it); bullet and task put their marker on the selected lines (and take
// it off).
func TestFormatText(t *testing.T) {
	c, frame := addPageCanvas(t)
	d := document.New()
	c.SetDocument(d)
	frame()
	c.startText(d.Pages[0], f32.Pt(100, 100))
	set := func(s string, a, b int) { c.editor.SetText(s); c.editor.SetCaret(a, b) }
	set("make this bold", 5, 9)
	if !c.FormatText("bold") || c.editor.Text() != "make **this** bold" {
		t.Fatalf("bold: %q", c.editor.Text())
	}
	if s, e := c.editor.Selection(); min(s, e) != 7 || max(s, e) != 11 {
		t.Fatalf("the word should stay selected (%d..%d)", s, e)
	}
	c.FormatText("bold")
	if c.editor.Text() != "make this bold" {
		t.Fatalf("bold again should unwrap: %q", c.editor.Text())
	}
	set("nothing selected", 3, 3)
	if c.FormatText("italic") {
		t.Fatal("italic with nothing selected should style the whole box instead")
	}
	set("milk\neggs\nbread", 0, 9)
	c.FormatText("bullet")
	if c.editor.Text() != "- milk\n- eggs\nbread" {
		t.Fatalf("bullets: %q", c.editor.Text())
	}
	c.editor.SetCaret(0, 12)
	c.FormatText("bullet")
	if c.editor.Text() != "milk\neggs\nbread" {
		t.Fatalf("bullets off: %q", c.editor.Text())
	}
	set("call mum", 2, 2)
	c.FormatText("task")
	if c.editor.Text() != "[ ] call mum" {
		t.Fatalf("task: %q", c.editor.Text())
	}
}
