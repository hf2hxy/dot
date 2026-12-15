package document

import (
	"reflect"
	"testing"

	"gioui.org/f32"
)

func TestParseRich(t *testing.T) {
	sp := func(text string, b, i bool) RichSpan { return RichSpan{Text: text, Bold: b, Italic: i} }
	for _, c := range []struct {
		in   string
		kind LineKind
		want []RichSpan
	}{
		{"plain words", PlainLine, []RichSpan{sp("plain words", false, false)}},
		{"a **bold** word", PlainLine, []RichSpan{sp("a ", false, false), sp("bold", true, false), sp(" word", false, false)}},
		{"*italic* and ***both***", PlainLine, []RichSpan{sp("italic", false, true), sp(" and ", false, false), sp("both", true, true)}},
		{"**bold with *italic* inside**", PlainLine, []RichSpan{sp("bold with ", true, false), sp("italic", true, true), sp(" inside", true, false)}},
		{"2*3*4 = 24", PlainLine, []RichSpan{sp("2*3*4 = 24", false, false)}},           // maths stays maths
		{"a * b and c * d", PlainLine, []RichSpan{sp("a * b and c * d", false, false)}}, // lone stars
		{"**not closed", PlainLine, []RichSpan{sp("**not closed", false, false)}},
		{"- milk", BulletLine, []RichSpan{sp("milk", false, false)}},
		{"* eggs", BulletLine, []RichSpan{sp("eggs", false, false)}},
		{"• **bread**", BulletLine, []RichSpan{sp("bread", true, false)}},
		{"[ ] call mum", TaskLine, []RichSpan{sp("call mum", false, false)}},
		{"[x] done", TaskDoneLine, []RichSpan{sp("done", false, false)}},
		{"[ ]", TaskLine, nil},
		{"-not a bullet", PlainLine, []RichSpan{sp("-not a bullet", false, false)}},
	} {
		got := ParseRich(c.in)
		if len(got) != 1 || got[0].Kind != c.kind || !reflect.DeepEqual(got[0].Spans, c.want) {
			t.Errorf("%q: %+v, want kind %v %+v", c.in, got, c.kind, c.want)
		}
	}
	lines := ParseRich("one\n\n- two")
	if len(lines) != 3 || lines[1].Spans != nil || lines[2].Src != 2 || lines[2].Kind != BulletLine {
		t.Fatalf("lines %+v", lines)
	}
}

func TestToggleTask(t *testing.T) {
	text := "Shopping\n[ ] milk\n[x] eggs"
	if got := ToggleTask(text, 1); got != "Shopping\n[x] milk\n[x] eggs" {
		t.Fatalf("ticking: %q", got)
	}
	if got := ToggleTask(text, 2); got != "Shopping\n[ ] milk\n[ ] eggs" {
		t.Fatalf("unticking: %q", got)
	}
	if ToggleTask(text, 0) != text || ToggleTask(text, 9) != text {
		t.Fatal("a line that isn't a task changed")
	}
	e := NewText(f32Zero(), 12, Black, "x")
	if IsRich(e) {
		t.Fatal("a plain text box read as formatted")
	}
	e.SetAttr(RichAttr, "1")
	if !IsRich(e) {
		t.Fatal("a formatted text box not recognised")
	}
}

func f32Zero() f32.Point { return f32.Point{} }
