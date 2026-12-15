package canvas

import (
	"image"
	"image/color"
	"strings"
	"sync"
	"unicode"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"dot/internal/document"
)

// ---- formatted text boxes (see document/richtext.go) ----
//
// LayoutRich places a formatted text box's words, bullets and checkboxes,
// wrapping its lines to its width. The screen, PDF and SVG all draw from
// the same layout, so they match.

// RichRun is a piece of text in one style, at X, Y (its line's top, pt
// from the box's corner).
type RichRun struct {
	X, Y         float32
	Text         string
	Bold, Italic bool
	Done         bool // on a ticked task: drawn faded
}

// RichMark is a line's bullet or checkbox, in a Size square at X, Y.
type RichMark struct {
	Kind       document.LineKind
	X, Y, Size float32
	Src        int // the source line, to tick
}

// RichLayout is a formatted text box, laid out.
type RichLayout struct {
	Runs  []RichRun
	Marks []RichMark
	W, H  float32
	LineH float32
}

// LayoutRich lays out e, measuring with measure (a font attribute, size
// and text give a width in pt).
func LayoutRich(e *document.RawElement, measure func(fontAttr string, size float32, s string) float32) RichLayout {
	size := e.Float("size")
	if size <= 0 {
		size = 12
	}
	fam, boxBold, boxItalic := ParseFont(e.Attr("font"))
	wrap := e.Float(document.WrapAttr)
	lh := size * 1.15 * 1.08 // the line height labels use, with a little air
	indent := size * 1.35
	var out RichLayout
	out.LineH = lh
	y := float32(0)
	attr := func(b, i bool) string { return FontAttr(fam, boxBold || b, boxItalic || i) }
	for _, line := range document.ParseRich(e.Text()) {
		x0 := float32(0)
		if line.Kind != document.PlainLine {
			out.Marks = append(out.Marks, RichMark{Kind: line.Kind, X: size * 0.1, Y: y + (lh-size*0.8)/2, Size: size * 0.8, Src: line.Src})
			x0 = indent
		}
		done := line.Kind == document.TaskDoneLine
		// Words (with the space after each), in their spans' styles.
		type word struct {
			text         string
			bold, italic bool
		}
		var words []word
		for _, sp := range line.Spans {
			for _, w := range splitKeepSpaces(sp.Text) {
				words = append(words, word{w, sp.Bold, sp.Italic})
			}
		}
		x := x0
		var cur *RichRun
		newLine := func() {
			if x > out.W {
				out.W = x
			}
			y += lh
			x, cur = x0, nil
		}
		for _, w := range words {
			a := attr(w.bold, w.italic)
			ww := measure(a, size, w.text)
			if wrap > 0 && x > x0 && x+measure(a, size, strings.TrimRight(w.text, " ")) > wrap {
				newLine()
				if strings.TrimSpace(w.text) == "" {
					continue // no space at the start of a wrapped line
				}
			}
			if cur != nil && cur.Bold == w.bold && cur.Italic == w.italic {
				cur.Text += w.text
			} else {
				out.Runs = append(out.Runs, RichRun{X: x, Y: y, Text: w.text, Bold: w.bold, Italic: w.italic, Done: done})
				cur = &out.Runs[len(out.Runs)-1]
			}
			x += ww
		}
		if x > out.W {
			out.W = x
		}
		y += lh
	}
	if wrap > 0 {
		out.W = max(out.W, wrap)
	}
	out.H = max(y, lh)
	for i := range out.Runs { // runs end without their trailing space
		out.Runs[i].Text = strings.TrimRight(out.Runs[i].Text, " ")
	}
	return out
}

// splitKeepSpaces splits s into words, each keeping the spaces after it.
func splitKeepSpaces(s string) []string {
	var out []string
	start := 0
	r := []rune(s)
	for i := 1; i <= len(r); i++ {
		if i == len(r) || unicode.IsSpace(r[i-1]) && !unicode.IsSpace(r[i]) {
			out = append(out, string(r[start:i]))
			start = i
		}
	}
	return out
}

// richCache keeps layouts for the screen: a text box is laid out once,
// not every time it's drawn or hit-tested (edits make a new box).
var richCache = struct {
	sync.Mutex
	m map[*document.RawElement]richEntry
}{m: map[*document.RawElement]richEntry{}}

type richEntry struct {
	key string
	lay RichLayout
}

// richLayout is e's layout for the screen, cached.
func richLayout(e *document.RawElement) RichLayout {
	key := e.Inner + "\x00" + e.Attr("font") + "\x00" + e.Attr("size") + "\x00" + e.Attr(document.WrapAttr)
	richCache.Lock()
	if c, ok := richCache.m[e]; ok && c.key == key {
		richCache.Unlock()
		return c.lay
	}
	richCache.Unlock()
	lay := LayoutRich(e, MeasureLine)
	richCache.Lock()
	if len(richCache.m) > 4000 {
		richCache.m = map[*document.RawElement]richEntry{}
	}
	richCache.m[e] = richEntry{key, lay}
	richCache.Unlock()
	return lay
}

func init() {
	document.RichSize = func(e *document.RawElement) (float32, float32) {
		l := richLayout(e)
		return l.W, l.H
	}
}

// drawRich draws a formatted text box at its place (the caller has
// turned it): its runs in their styles, then its bullets and checkboxes.
func drawRich(ops *op.Ops, e *document.RawElement, sh *text.Shaper) {
	size := e.Float("size")
	if size <= 0 {
		size = 12
	}
	lay := richLayout(e)
	defer op.Affine(f32.AffineId().Offset(f32.Pt(e.Float("x"), e.Float("y")))).Push(ops).Pop()
	fam, boxBold, boxItalic := ParseFont(e.Attr("font"))
	ink := e.Color()
	faded := ink
	faded.A = uint8(float32(ink.A) * 0.5)
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(1<<20, 1<<20)}}
	for _, r := range lay.Runs {
		col := ink
		if r.Done {
			col = faded
		}
		m := op.Record(ops)
		paint.ColorOp{Color: col}.Add(ops)
		c := m.Stop()
		at := op.Affine(f32.AffineId().Offset(f32.Pt(r.X, r.Y))).Push(ops)
		widget.Label{LineHeightScale: 1.15}.Layout(gtx, sh, GioFont(fam, boxBold || r.Bold, boxItalic || r.Italic), unit.Sp(size), r.Text, c)
		at.Pop()
		if r.Done { // a ticked task is struck through too
			w := MeasureLine(FontAttr(fam, boxBold || r.Bold, boxItalic || r.Italic), size, r.Text)
			ly := r.Y + lay.LineH*0.52
			paint.FillShape(ops, faded, clip.Rect{Min: image.Pt(int(r.X), int(ly)), Max: image.Pt(int(r.X+w), int(ly+max(1, size*0.07)))}.Op())
		}
	}
	for _, mk := range lay.Marks {
		drawMark(ops, mk, ink)
	}
}

// drawMark draws a bullet (a dot) or a checkbox (a rounded square, with
// a tick when done) in the ink's colour.
func drawMark(ops *op.Ops, mk RichMark, ink color.NRGBA) {
	s := mk.Size
	switch mk.Kind {
	case document.BulletLine:
		r := s * 0.2
		c := f32.Pt(mk.X+s*0.45, mk.Y+s*0.5)
		var p clip.Path
		p.Begin(ops)
		circle(&p, c, r)
		paint.FillShape(ops, ink, clip.Outline{Path: p.End()}.Op())
	case document.TaskLine, document.TaskDoneLine:
		w := max(0.8, s*0.09)
		box := clip.RRect{Rect: image.Rect(int(mk.X*64), int(mk.Y*64), int((mk.X+s)*64), int((mk.Y+s)*64)), NW: int(s * 64 * 0.18), NE: int(s * 64 * 0.18), SW: int(s * 64 * 0.18), SE: int(s * 64 * 0.18)}
		t := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(1.0/64, 1.0/64))).Push(ops)
		if mk.Kind == document.TaskDoneLine {
			paint.FillShape(ops, ink, box.Op(ops))
		} else {
			paint.FillShape(ops, ink, clip.Stroke{Path: box.Path(ops), Width: w * 64}.Op())
		}
		t.Pop()
		if mk.Kind == document.TaskDoneLine { // a white tick on the filled box
			var p clip.Path
			p.Begin(ops)
			p.MoveTo(f32.Pt(mk.X+s*0.24, mk.Y+s*0.52))
			p.LineTo(f32.Pt(mk.X+s*0.43, mk.Y+s*0.72))
			p.LineTo(f32.Pt(mk.X+s*0.78, mk.Y+s*0.3))
			paint.FillShape(ops, color.NRGBA{0xff, 0xff, 0xff, ink.A}, clip.Stroke{Path: p.End(), Width: w * 1.4}.Op())
		}
	}
}

// taskAt is the formatted text box with a checkbox under pt on page, and
// which source line the checkbox is on.
func taskAt(page *document.Page, pt f32.Point) (*document.RawElement, *document.Layer, int, bool) {
	for li := len(page.Layers) - 1; li >= 0; li-- {
		l := page.Layers[li]
		if l.Hidden {
			continue
		}
		for i := len(l.Items) - 1; i >= 0; i-- {
			e, ok := l.Items[i].(*document.RawElement)
			if !ok || !document.IsRich(e) || document.IsLocked(e) {
				continue
			}
			b, _ := document.ItemBounds(e)
			if !b.Expand(4).Contains(pt) {
				continue
			}
			// Into the box's own (unturned) coordinates.
			r := document.RawBox(e)
			local := f32.AffineId().Rotate(r.Min.Add(r.Max).Mul(0.5), -document.Rotation(e)).Transform(pt).
				Sub(f32.Pt(e.Float("x"), e.Float("y")))
			for _, mk := range richLayout(e).Marks {
				if mk.Kind != document.TaskLine && mk.Kind != document.TaskDoneLine {
					continue
				}
				pad := mk.Size * 0.35
				if local.X >= mk.X-pad && local.X <= mk.X+mk.Size+pad && local.Y >= mk.Y-pad && local.Y <= mk.Y+mk.Size+pad {
					return e, l, mk.Src, true
				}
			}
		}
	}
	return nil, nil, 0, false
}

// toggleTaskAt ticks (or unticks) a checkbox tapped at pt, as one undo
// step. It reports whether there was one.
func (c *Canvas) toggleTaskAt(page *document.Page, pt f32.Point) bool {
	e, l, line, ok := taskAt(page, pt)
	if !ok {
		return false
	}
	n := e.Clone()
	n.SetText(document.ToggleTask(e.Text(), line))
	c.History.Do(c.Doc, &document.Splice{Page: page, Layer: l, Old: e, New: []document.Item{n}})
	return true
}

// textTargetAt reports whether a click at pt with the Text tool edits
// something there (a text box) or labels it (a shape, an arrow), rather
// than starting a new box.
func (c *Canvas) textTargetAt(page *document.Page, pt f32.Point) bool {
	for _, l := range page.Layers {
		for _, it := range l.Items {
			if r, ok := it.(*document.RawElement); ok && r.Name == "text" && !document.IsLocked(r) {
				if b, _ := document.ItemBounds(r); b.Expand(3).Contains(pt) {
					return true
				}
			}
		}
	}
	if c.arrowAt(page, pt) != nil {
		return true
	}
	_, _, ok := c.shapeAt(page, pt)
	return ok
}

// minWrap is the narrowest box a drag makes; a shorter drag is a click.
const minWrap = 36

// finishTextBox starts typing where the Text tool was clicked, or, after
// a drag, in a box as wide as the drag, its text wrapping inside it.
func (c *Canvas) finishTextBox() {
	page, a, b := c.gPage, c.gStart, c.gLast
	if page == nil {
		return
	}
	w := b.X - a.X
	if w < 0 {
		w = -w
	}
	if w < minWrap {
		c.startText(page, a)
		return
	}
	c.startText(page, a)
	if te := c.editing; te != nil && te.old == nil {
		te.wrap = w
		te.pos = f32.Pt(min(a.X, b.X), min(a.Y, b.Y))
	}
}

// drawTextBoxDrag shows the box being dragged out with the Text tool.
func (c *Canvas) drawTextBoxDrag(ops *op.Ops, p *document.Page) {
	if c.gesture != gTextBox || c.gPage != p {
		return
	}
	a, b := c.gStart, c.gLast
	if d := b.X - a.X; d < minWrap && d > -minWrap {
		return
	}
	r := document.Rect{Min: f32.Pt(min(a.X, b.X), min(a.Y, b.Y)), Max: f32.Pt(max(a.X, b.X), max(a.Y, b.Y)+c.TextSize*1.3)}
	var path clip.Path
	path.Begin(ops)
	path.MoveTo(r.Min)
	path.LineTo(f32.Pt(r.Max.X, r.Min.Y))
	path.LineTo(r.Max)
	path.LineTo(f32.Pt(r.Min.X, r.Max.Y))
	path.Close()
	paint.FillShape(ops, Accent, clip.Stroke{Path: path.End(), Width: 1.2 / c.scale}.Op())
}

// FormatText formats the text being typed. "bold" and "italic" wrap the
// selected words in their markers, or unwrap them (false when no words
// are selected: the caller styles the whole box instead); "bullet" and
// "task" put their marker at the start of the selected lines, or take it
// off when they all have it.
func (c *Canvas) FormatText(kind string) bool {
	te := c.editing
	if te == nil {
		return false
	}
	r := []rune(c.editor.Text())
	s, e := c.editor.Selection()
	if s > e {
		s, e = e, s
	}
	s, e = max(0, min(s, len(r))), max(0, min(e, len(r)))
	switch kind {
	case "bold", "italic":
		if s == e {
			return false
		}
		m := []rune("**")
		if kind == "italic" {
			m = []rune("*")
		}
		n := len(m)
		sel := string(r[s:e])
		var out []rune
		if s >= n && e+n <= len(r) && string(r[s-n:s]) == string(m) && string(r[e:e+n]) == string(m) {
			out = append(append(append([]rune{}, r[:s-n]...), r[s:e]...), r[e+n:]...) // unwrap
			c.editor.SetText(string(out))
			c.editor.SetCaret(s-n, e-n)
		} else {
			out = append(append(append(append(append([]rune{}, r[:s]...), m...), []rune(sel)...), m...), r[e:]...)
			c.editor.SetText(string(out))
			c.editor.SetCaret(s+n, e+n)
		}
	case "bullet", "task":
		prefix := "- "
		if kind == "task" {
			prefix = "[ ] "
		}
		lines := strings.Split(string(r), "\n")
		// Which lines the selection covers.
		first, last, at := -1, -1, 0
		for i, l := range lines {
			end := at + len([]rune(l))
			if first < 0 && s <= end {
				first = i
			}
			if e <= end || i == len(lines)-1 {
				last = i
				break
			}
			at = end + 1
		}
		if first < 0 {
			first = last
		}
		all := true
		for i := first; i <= last; i++ {
			k, _ := richKind(lines[i])
			if (kind == "bullet") != (k == document.BulletLine) || kind == "task" && k != document.TaskLine && k != document.TaskDoneLine {
				all = false
			}
		}
		delta := 0
		for i := first; i <= last; i++ {
			_, rest := richKind(lines[i])
			before := len([]rune(lines[i]))
			if all {
				lines[i] = rest
			} else {
				lines[i] = prefix + rest
			}
			delta += len([]rune(lines[i])) - before
		}
		c.editor.SetText(strings.Join(lines, "\n"))
		end := max(0, e+delta)
		c.editor.SetCaret(end, end)
	default:
		return false
	}
	te.rich, te.focus = true, true
	return true
}

// richKind is a line's list marker kind and the text after it.
func richKind(line string) (document.LineKind, string) {
	ls := document.ParseRich(line)
	if len(ls) == 0 || ls[0].Kind == document.PlainLine {
		return document.PlainLine, line
	}
	for _, p := range []string{"[ ] ", "[x] ", "[X] ", "- ", "* ", "• "} {
		if strings.HasPrefix(line, p) {
			return ls[0].Kind, line[len(p):]
		}
	}
	return ls[0].Kind, strings.TrimLeft(line, "[]xX-*• ")
}
