package document

import (
	"strings"
	"unicode"
)

// Formatted text boxes. A text box made (or formatted) in dot! is marked
// RichAttr, and its text is read with a few markers, written as people
// write them in chat apps and markdown:
//
//	**bold**   *italic*   ***both***
//	- a bullet      (or "* " or "• ")
//	[ ] a task      [x] a task done
//
// Stored as plain text, so Xournal++ (and older dot!) show the words with
// their markers and nothing is lost. A text box with WrapAttr wraps its
// lines to that width (pt). Text boxes without RichAttr, from before, are
// shown exactly as written.

const (
	RichAttr = "inkRich"
	WrapAttr = "inkWrap"
)

// IsRich reports whether e is a formatted text box.
func IsRich(e *RawElement) bool { return e != nil && e.Name == "text" && e.Attr(RichAttr) == "1" }

// LineKind is what a line of formatted text starts with.
type LineKind int

const (
	PlainLine LineKind = iota
	BulletLine
	TaskLine     // [ ]
	TaskDoneLine // [x]
)

// RichSpan is a run of text in one style.
type RichSpan struct {
	Text         string
	Bold, Italic bool
}

// RichLine is one line as written (before wrapping): its kind, its text
// in spans, and which line of the source text it is.
type RichLine struct {
	Kind  LineKind
	Spans []RichSpan
	Src   int
}

// ParseRich reads formatted text into lines.
func ParseRich(text string) []RichLine {
	var out []RichLine
	for i, line := range strings.Split(text, "\n") {
		kind, rest := lineKind(line)
		out = append(out, RichLine{Kind: kind, Spans: parseSpans(rest), Src: i})
	}
	return out
}

// lineKind is a line's kind and the text after its marker.
func lineKind(line string) (LineKind, string) {
	for _, m := range []struct {
		prefix string
		kind   LineKind
	}{{"[ ] ", TaskLine}, {"[x] ", TaskDoneLine}, {"[X] ", TaskDoneLine}, {"- ", BulletLine}, {"* ", BulletLine}, {"• ", BulletLine}} {
		if strings.HasPrefix(line, m.prefix) {
			return m.kind, line[len(m.prefix):]
		}
	}
	if line == "[ ]" {
		return TaskLine, ""
	}
	if line == "[x]" || line == "[X]" {
		return TaskDoneLine, ""
	}
	return PlainLine, line
}

// parseSpans splits a line at its * and ** markers. A marker opens only
// at the start of a word and closes only at the end of one, so 2*3*4 and
// a lone * stay as they are.
func parseSpans(s string) []RichSpan {
	r := []rune(s)
	var out []RichSpan
	var cur strings.Builder
	bold, italic := false, false
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, RichSpan{Text: cur.String(), Bold: bold, Italic: italic})
			cur.Reset()
		}
	}
	wordChar := func(i int) bool { return i >= 0 && i < len(r) && !unicode.IsSpace(r[i]) && r[i] != '*' }
	isMark := func(i, n int) bool { // n stars at i, not part of a longer run
		if i+n > len(r) {
			return false
		}
		for k := 0; k < n; k++ {
			if r[i+k] != '*' {
				return false
			}
		}
		return (i+n >= len(r) || r[i+n] != '*') && (i == 0 || r[i-1] != '*')
	}
	opens := func(i, n int) bool { // at the start of a word, with a closing one later
		if !isMark(i, n) || !wordChar(i+n) || (i > 0 && wordChar(i-1)) {
			return false
		}
		for j := i + n + 1; j+n <= len(r); j++ {
			if isMark(j, n) && wordChar(j-1) && !wordChar(j+n) {
				return true
			}
		}
		return false
	}
	closes := func(i, n int) bool { return isMark(i, n) && wordChar(i-1) && !wordChar(i+n) }
	for i := 0; i < len(r); {
		switch {
		case !bold && !italic && opens(i, 3):
			flush()
			bold, italic = true, true
			i += 3
		case bold && italic && closes(i, 3):
			flush()
			bold, italic = false, false
			i += 3
		case !bold && opens(i, 2):
			flush()
			bold = true
			i += 2
		case bold && closes(i, 2):
			flush()
			bold = false
			i += 2
		case !italic && opens(i, 1):
			flush()
			italic = true
			i++
		case italic && closes(i, 1):
			flush()
			italic = false
			i++
		default:
			cur.WriteRune(r[i])
			i++
		}
	}
	flush()
	return out
}

// ToggleTask ticks the task on source line i of text, or unticks it.
func ToggleTask(text string, i int) string {
	lines := strings.Split(text, "\n")
	if i < 0 || i >= len(lines) {
		return text
	}
	switch kind, rest := lineKind(lines[i]); kind {
	case TaskLine:
		lines[i] = "[x] " + rest
	case TaskDoneLine:
		lines[i] = "[ ] " + rest
	}
	return strings.Join(lines, "\n")
}

// RichSize, set by the canvas, measures a formatted text box (wrapping
// needs the fonts, which this package doesn't have).
var RichSize func(e *RawElement) (w, h float32)
