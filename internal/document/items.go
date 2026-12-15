package document

import (
	"bytes"
	"encoding/xml"
	"image/color"
	"math"
	"strconv"
	"strings"

	"gioui.org/f32"
)

// Text elements stay RawElements so unknown attributes survive; these
// helpers read and build the Xournal++ <text> form:
//
//	<text font="Sans" size="12" x="188.3" y="290.8" color="#00c0ffff">Hello</text>

func NewText(pos f32.Point, size float32, c color.NRGBA, s string) *RawElement {
	r := &RawElement{Name: "text"}
	r.SetAttr("font", "Sans")
	r.SetAttr("size", num(size))
	r.SetAttr("x", num(pos.X))
	r.SetAttr("y", num(pos.Y))
	r.SetAttr("color", colorString(c))
	r.SetText(s)
	return r
}

func (r *RawElement) SetAttr(name, value string) {
	for i, a := range r.Attrs {
		if a.Name.Local == name {
			r.Attrs[i].Value = value
			return
		}
	}
	r.Attrs = append(r.Attrs, xml.Attr{Name: xml.Name{Local: name}, Value: value})
}

func (r *RawElement) Float(name string) float32 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(r.Attr(name)), 32)
	return float32(v)
}

func (r *RawElement) Color() color.NRGBA {
	c, ok := parseColor(r.Attr("color"))
	if !ok {
		return Black
	}
	return c
}

// Text returns the unescaped character data of the element.
func (r *RawElement) Text() string {
	var out strings.Builder
	d := xml.NewDecoder(strings.NewReader("<t>" + r.Inner + "</t>"))
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		if cd, ok := tok.(xml.CharData); ok {
			out.Write(cd)
		}
	}
	return out.String()
}

func (r *RawElement) SetText(s string) {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	r.Inner = b.String()
}

// Clone copies the element (not its decoded image cache).
func (r *RawElement) Clone() *RawElement {
	return &RawElement{Name: r.Name, Attrs: append([]xml.Attr(nil), r.Attrs...), Inner: r.Inner}
}

// ItemBounds returns an item's bounding box in page pt. Text size is
// estimated from its font size (no shaper here), which is close enough
// for hit-testing and selection.
func ItemBounds(it Item) (Rect, bool) {
	switch it := it.(type) {
	case *Stroke:
		return it.Bounds(), len(it.Points) > 0
	case *RawElement:
		r, ok := rawBox(it)
		if !ok {
			return r, false
		}
		if rot := Rotation(it); rot != 0 { // a turned box: the box around its corners
			m := f32.AffineId().Rotate(r.Min.Add(r.Max).Mul(0.5), rot)
			ps := []f32.Point{m.Transform(r.Min), m.Transform(r.Max), m.Transform(f32.Pt(r.Min.X, r.Max.Y)), m.Transform(f32.Pt(r.Max.X, r.Min.Y))}
			r = Rect{ps[0], ps[0]}
			for _, p := range ps[1:] {
				r.Min = f32.Pt(min(r.Min.X, p.X), min(r.Min.Y, p.Y))
				r.Max = f32.Pt(max(r.Max.X, p.X), max(r.Max.Y, p.Y))
			}
		}
		return r, true
	}
	return Rect{}, false
}

// Rotation is a text's or picture's turn in radians (clockwise on the
// page) about the middle of its box.
func Rotation(e *RawElement) float32 { return e.Float("inkRot") }

// RawBox is a text's or picture's box before any rotation.
func RawBox(e *RawElement) Rect {
	r, _ := rawBox(e)
	return r
}

func rawBox(it *RawElement) (Rect, bool) {
	switch it.Name {
	case "image", "teximage":
		r := Rect{f32.Pt(it.Float("left"), it.Float("top")), f32.Pt(it.Float("right"), it.Float("bottom"))}
		return r, r.Max.X > r.Min.X
	case "text":
		size := it.Float("size")
		lines := strings.Split(it.Text(), "\n")
		longest := 0
		for _, l := range lines {
			longest = max(longest, len([]rune(l)))
		}
		p := f32.Pt(it.Float("x"), it.Float("y"))
		if IsRich(it) && RichSize != nil { // formatted: measured as it's laid out
			w, h := RichSize(it)
			return Rect{p, p.Add(f32.Pt(w, h))}, true
		}
		if w := it.Float("inkWidth"); w > 0 { // wrapped label: estimate wrapped lines
			n := 0
			for _, l := range lines {
				n += max(1, int(math.Ceil(float64(float32(len([]rune(l)))*size*0.56/w))))
			}
			return Rect{p, p.Add(f32.Pt(w, float32(n)*size*1.2))}, true
		}
		return Rect{p, p.Add(f32.Pt(float32(max(longest, 1))*size*0.56, float32(len(lines))*size*1.25))}, true
	}
	return Rect{}, false
}

// Turned returns a copy of it transformed by m, a move/scale that also
// turns things by rot radians. Strokes are simply transformed; texts and
// pictures keep an upright box (moved and scaled about its middle) and
// add rot to their rotation. A turned rectangle is just a shape now
// (its corners can't be re-rounded).
func Turned(it Item, m f32.Affine2D, s, rot float32) Item {
	switch it := it.(type) {
	case *Stroke:
		n := Transformed(it, m, s).(*Stroke)
		if rot != 0 && n.Shape == "Rectangle" {
			// A turned box is no longer upright: keep it as a polygon
			// through its four corners, so its corners can still be rounded.
			n.Shape, n.Verts = "", nil
			if len(it.Points) > 0 {
				lo, hi := it.Points[0], it.Points[0]
				for _, p := range it.Points {
					lo = f32.Pt(min(lo.X, p.X), min(lo.Y, p.Y))
					hi = f32.Pt(max(hi.X, p.X), max(hi.Y, p.Y))
				}
				for _, p := range []f32.Point{lo, {X: hi.X, Y: lo.Y}, hi, {X: lo.X, Y: hi.Y}} {
					n.Verts = append(n.Verts, m.Transform(p))
				}
			}
		}
		return n
	case *RawElement:
		b, ok := rawBox(it)
		if !ok || rot == 0 {
			return Transformed(it, m, s)
		}
		c := it.Clone()
		if img := it.Image(); img != nil {
			c.imgOnce.Do(func() { c.img = img })
		}
		mid := m.Transform(b.Min.Add(b.Max).Mul(0.5))
		half := b.Max.Sub(b.Min).Mul(s / 2)
		switch c.Name {
		case "text":
			p := mid.Sub(half)
			c.SetAttr("x", num(p.X))
			c.SetAttr("y", num(p.Y))
			c.SetAttr("size", num(c.Float("size")*s))
			if w := c.Float("inkWidth"); w > 0 {
				c.SetAttr("inkWidth", num(w*s))
			}
		default:
			c.SetAttr("left", num(mid.X-half.X))
			c.SetAttr("top", num(mid.Y-half.Y))
			c.SetAttr("right", num(mid.X+half.X))
			c.SetAttr("bottom", num(mid.Y+half.Y))
		}
		r := float64(Rotation(it) + rot)
		r = math.Remainder(r, 2*math.Pi)
		if math.Abs(r) < 1e-4 {
			c.DelAttr("inkRot")
		} else {
			c.SetAttr("inkRot", num(float32(r)))
		}
		return c
	}
	return it
}

// Transformed returns a copy of it moved/scaled by m; widths and font
// sizes scale by s.
func Transformed(it Item, m f32.Affine2D, s float32) Item {
	switch it := it.(type) {
	case *Stroke:
		c := it.Clone()
		for i, p := range c.Points {
			c.Points[i] = m.Transform(p)
		}
		c.Width *= s
		c.Corner *= s
		for i := range c.Widths {
			c.Widths[i] *= s
		}
		for i, p := range c.Ctrl {
			c.Ctrl[i] = m.Transform(p)
		}
		for i, p := range c.Verts {
			c.Verts[i] = m.Transform(p)
		}
		c.boundsOK = false
		return c
	case *RawElement:
		c := it.Clone()
		switch c.Name {
		case "text":
			p := m.Transform(f32.Pt(c.Float("x"), c.Float("y")))
			if mirrored(m) { // text can't be mirrored: its box moves to the mirrored place
				if b, ok := rawBox(it); ok {
					q := m.Transform(b.Max)
					p = f32.Pt(min(p.X, q.X), min(p.Y, q.Y))
				}
				if Rotation(it) != 0 {
					c.SetAttr("inkRot", num(-Rotation(it)))
				}
			}
			c.SetAttr("x", num(p.X))
			c.SetAttr("y", num(p.Y))
			c.SetAttr("size", num(c.Float("size")*s))
			if w := c.Float("inkWidth"); w > 0 {
				c.SetAttr("inkWidth", num(w*s))
			}
		case "image", "teximage":
			a := m.Transform(f32.Pt(c.Float("left"), c.Float("top")))
			b := m.Transform(f32.Pt(c.Float("right"), c.Float("bottom")))
			// A flip turns the box inside out; keep left < right, top < bottom.
			c.SetAttr("left", num(min(a.X, b.X)))
			c.SetAttr("top", num(min(a.Y, b.Y)))
			c.SetAttr("right", num(max(a.X, b.X)))
			c.SetAttr("bottom", num(max(a.Y, b.Y)))
			if mirrored(m) && Rotation(it) != 0 {
				c.SetAttr("inkRot", num(-Rotation(it)))
			}
			// The decoded image is reused; only the box changed.
			if img := it.Image(); img != nil {
				c.imgOnce.Do(func() { c.img = img })
			}
		}
		return c
	}
	return it
}

// mirrored reports whether m flips (one axis turned inside out).
func mirrored(m f32.Affine2D) bool {
	a, b, _, d, e, _ := m.Elems()
	return a*e-b*d < 0
}

// GroupOf is the group an item belongs to, or "".
func GroupOf(it Item) string {
	switch it := it.(type) {
	case *Stroke:
		return it.Group
	case *RawElement:
		return it.Attr("inkGroup")
	}
	return ""
}

// Grouped returns a copy of it in group g ("" takes it out of its group).
func Grouped(it Item, g string) Item {
	switch it := it.(type) {
	case *Stroke:
		n := it.Clone()
		n.Group = g
		return n
	case *RawElement:
		n := it.Clone()
		if img := it.Image(); img != nil {
			n.imgOnce.Do(func() { n.img = img })
		}
		if g == "" {
			n.DelAttr("inkGroup")
		} else {
			n.SetAttr("inkGroup", g)
		}
		return n
	}
	return it
}

// DelAttr removes an attribute.
func (r *RawElement) DelAttr(name string) {
	for i, a := range r.Attrs {
		if a.Name.Local == name {
			r.Attrs = append(r.Attrs[:i:i], r.Attrs[i+1:]...)
			return
		}
	}
}

// Faded returns a copy of it at opacity a (0–255): ink and text through
// their colour's alpha (a fill keeps its own transparency relative to
// the outline), images through an inkOpacity attribute. Highlighters are
// already see-through and stay as they are.
func Faded(it Item, a uint8) Item {
	switch it := it.(type) {
	case *Stroke:
		if it.Tool == ToolHighlighter || it.Color.A == a {
			return it
		}
		n := it.Clone()
		if n.Fill.A > 0 && n.Color.A > 0 {
			n.Fill.A = uint8(max(1, min(255, int(n.Fill.A)*int(a)/int(n.Color.A))))
		}
		n.Color.A = a
		return n
	case *RawElement:
		n := it.Clone()
		switch it.Name {
		case "text":
			c := it.Color()
			c.A = a
			n.SetAttr("color", colorString(c))
		case "image":
			if img := it.Image(); img != nil {
				n.imgOnce.Do(func() { n.img = img })
			}
			if a == 255 {
				n.DelAttr("inkOpacity")
			} else {
				n.SetAttr("inkOpacity", num(float32(a)/255))
			}
		default:
			return it
		}
		return n
	}
	return it
}

// Opacity is an item's opacity, 0–255.
func Opacity(it Item) uint8 {
	switch it := it.(type) {
	case *Stroke:
		return it.Color.A
	case *RawElement:
		switch it.Name {
		case "text":
			return it.Color().A
		case "image":
			if v := it.Attr("inkOpacity"); v != "" {
				return uint8(max(0, min(1, it.Float("inkOpacity"))) * 255)
			}
		}
	}
	return 255
}

// Recolored returns a copy of it in colour c (highlighters keep their alpha).
func Recolored(it Item, c color.NRGBA) Item {
	switch it := it.(type) {
	case *Stroke:
		n := it.Clone()
		c.A = it.Color.A
		n.Color, n.Rainbow = c, false // a chosen colour replaces the rainbow
		return n
	case *RawElement:
		if it.Name == "text" {
			n := it.Clone()
			n.SetAttr("color", colorString(c))
			return n
		}
	}
	return it
}

// Piece is a solid run of a styled stroke.
type Piece struct {
	Points []f32.Point
	Widths []float32
	Dot    bool // a single dot (dotted lines)
}

// Pieces splits a dashed/dotted stroke into solid pieces along its length.
// Dash lengths scale with the line width so patterns look right at any
// thickness. Solid strokes return themselves as one piece.
func (s *Stroke) Pieces() []Piece {
	if s.Sketch && (s.Style == "" || s.Style == "plain") && len(s.Points) > 1 {
		return s.sketchPieces()
	}
	// Arrowheads stay solid on dashed/dotted arrows: pattern only the body.
	if s.Style != "" && len(s.Ctrl) == 3 && (s.Shape == "Arrow" || s.Shape == "Double arrow") {
		const body = 33 // points in an editable curve's body (ink.Curve)
		lo := 0
		if s.Shape == "Double arrow" {
			lo = 4
		}
		if len(s.Points) >= lo+body {
			solid := func(from, to int) Piece {
				ws := make([]float32, 0, to-from)
				for i := from; i < to; i++ {
					ws = append(ws, s.WidthAt(i))
				}
				return Piece{Points: s.Points[from:to], Widths: ws}
			}
			b := *s
			b.Points, b.Widths, b.Ctrl = s.Points[lo:lo+body], nil, nil
			if s.Widths != nil {
				b.Widths = s.Widths[lo : lo+body]
			}
			out := b.Pieces()
			if lo > 0 {
				out = append(out, solid(0, lo))
			}
			if lo+body < len(s.Points) {
				out = append(out, solid(lo+body-1, len(s.Points)))
			}
			return out
		}
	}
	if s.Style == "" || s.Style == "plain" || len(s.Points) < 2 {
		ws := make([]float32, len(s.Points))
		for i := range ws {
			ws[i] = s.WidthAt(i)
		}
		return []Piece{{Points: s.Points, Widths: ws}}
	}
	w := max(s.Width, 0.6)
	var pattern []float32 // on, off, on, off... (a 0 "on" is a dot)
	switch s.Style {
	case "dot":
		pattern = []float32{0, 2.6 * w}
	case "dashdot":
		pattern = []float32{4 * w, 2.4 * w, 0, 2.4 * w}
	default: // "dash" and Xournal++ custom patterns
		pattern = []float32{4.5 * w, 3 * w}
	}
	var out []Piece
	var cur Piece
	k, left := 0, pattern[0]
	on := true
	emit := func() {
		if len(cur.Points) > 1 {
			out = append(out, cur)
		}
		cur = Piece{}
	}
	if pattern[0] == 0 {
		out = append(out, Piece{Points: []f32.Point{s.Points[0]}, Widths: []float32{s.WidthAt(0)}, Dot: true})
		k, left, on = 1, pattern[1], false
	} else {
		cur.Points, cur.Widths = []f32.Point{s.Points[0]}, []float32{s.WidthAt(0)}
	}
	for i := 0; i+1 < len(s.Points); i++ {
		a, b := s.Points[i], s.Points[i+1]
		wa, wb := s.WidthAt(i), s.WidthAt(i+1)
		seg := b.Sub(a)
		l := float32(math.Hypot(float64(seg.X), float64(seg.Y)))
		t := float32(0)
		for l > 0 && (l-t) >= left {
			t += left
			p, pw := a.Add(seg.Mul(t/l)), wa+(wb-wa)*t/l
			if on {
				cur.Points, cur.Widths = append(cur.Points, p), append(cur.Widths, pw)
				emit()
			}
			k = (k + 1) % len(pattern)
			left, on = pattern[k], !on
			if on && left == 0 { // a dot
				out = append(out, Piece{Points: []f32.Point{p}, Widths: []float32{pw}, Dot: true})
				k = (k + 1) % len(pattern)
				left, on = pattern[k], false
			} else if on {
				cur.Points, cur.Widths = []f32.Point{p}, []float32{pw}
			}
		}
		left -= l - t
		if on {
			cur.Points, cur.Widths = append(cur.Points, b), append(cur.Widths, wb)
		}
	}
	if on {
		emit()
	}
	return out
}
