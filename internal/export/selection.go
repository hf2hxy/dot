package export

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/op"

	"dot/internal/canvas"
	"dot/internal/document"
)

// Exporting a selection: a picture of just those items, to drop into
// slides or documents. PNG has a transparent background; SVG keeps
// everything as sharp vectors.

const selPad = 6 // pt of space around the items

func itemsBounds(items []document.Item) (document.Rect, bool) {
	return (&document.Page{Layers: []*document.Layer{{Items: items}}}).ContentBounds()
}

// ItemsPNG draws items on a transparent background at scale px per pt.
func ItemsPNG(items []document.Item, scale float32) ([]byte, error) {
	b, ok := itemsBounds(items)
	if !ok {
		return nil, fmt.Errorf("nothing to export")
	}
	w, h := b.Max.X-b.Min.X+2*selPad, b.Max.Y-b.Min.Y+2*selPad
	// Keep the picture a sensible size (graphics cards cap textures).
	scale = min(scale, 8000/max(w, h))
	size := image.Pt(int(w*scale+0.5), int(h*scale+0.5))
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		return nil, err
	}
	defer win.Release()
	var ops op.Ops
	t := op.Affine(f32.AffineId().Offset(f32.Pt(selPad, selPad).Sub(b.Min)).Scale(f32.Point{}, f32.Pt(scale, scale))).Push(&ops)
	for _, it := range items {
		canvas.DrawItem(&ops, it)
	}
	t.Pop()
	if err := win.Frame(&ops); err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	err = png.Encode(&buf, img)
	return buf.Bytes(), err
}

// ItemsSVG writes items as an SVG drawing in pt.
func ItemsSVG(items []document.Item) ([]byte, error) {
	b, ok := itemsBounds(items)
	if !ok {
		return nil, fmt.Errorf("nothing to export")
	}
	w, h := b.Max.X-b.Min.X+2*selPad, b.Max.Y-b.Min.Y+2*selPad
	var s strings.Builder
	fmt.Fprintf(&s, `<svg xmlns="http://www.w3.org/2000/svg" width="%spt" height="%spt" viewBox="0 0 %s %s">`+"\n", f(w), f(h), f(w), f(h))
	fmt.Fprintf(&s, `<g transform="translate(%s %s)">`+"\n", f(selPad-b.Min.X), f(selPad-b.Min.Y))
	for _, it := range items {
		switch it := it.(type) {
		case *document.Stroke:
			svgStroke(&s, it)
		case *document.RawElement:
			switch it.Name {
			case "text":
				svgText(&s, it)
			case "image":
				svgImage(&s, it)
			}
		}
	}
	s.WriteString("</g>\n</svg>\n")
	return []byte(s.String()), nil
}

func svgColor(c color.NRGBA) string {
	out := fmt.Sprintf(`fill="#%02x%02x%02x"`, c.R, c.G, c.B)
	if c.A < 255 {
		out += fmt.Sprintf(` fill-opacity="%.3f"`, float64(c.A)/255)
	}
	return out
}

// svgPath collects an outline as SVG path data.
type svgPath struct{ strings.Builder }

func (p *svgPath) MoveTo(to f32.Point) { fmt.Fprintf(p, "M%s %s", f(to.X), f(to.Y)) }
func (p *svgPath) LineTo(to f32.Point) { fmt.Fprintf(p, "L%s %s", f(to.X), f(to.Y)) }
func (p *svgPath) Close()              { p.WriteString("Z") }
func (p *svgPath) CubeTo(a, b, to f32.Point) {
	fmt.Fprintf(p, "C%s %s %s %s %s %s", f(a.X), f(a.Y), f(b.X), f(b.Y), f(to.X), f(to.Y))
}

func polyPath(pts []f32.Point) string {
	var p svgPath
	p.MoveTo(pts[0])
	for _, q := range pts[1:] {
		p.LineTo(q)
	}
	p.Close()
	return p.String()
}

func svgStroke(s *strings.Builder, st *document.Stroke) {
	if len(st.Points) == 0 {
		return
	}
	if st.Fill.A > 0 && len(st.Points) > 2 {
		fmt.Fprintf(s, `<path d="%s" %s/>`+"\n", polyPath(st.Points), svgColor(st.Fill))
	}
	switch {
	case st.Rainbow:
		for _, seg := range st.RainbowStrokes() {
			svgStroke(s, seg)
		}
		return
	case st.Glitter:
		base := st.Clone()
		base.Glitter, base.Fill, base.Color = false, color.NRGBA{}, st.GlitterBase()
		svgStroke(s, base)
		for _, sp := range st.Sparkles() {
			fmt.Fprintf(s, `<path d="%s" %s/>`+"\n", polyPath(sp.Poly), svgColor(sp.Color))
		}
		return
	}
	// The ink is filled as its outline (with pressure and dashes), as on
	// screen, so it looks the same.
	var p svgPath
	canvas.StrokeOutline(&p, st)
	fmt.Fprintf(s, `<path d="%s" %s/>`+"\n", p.String(), svgColor(st.Color))
}

func svgText(s *strings.Builder, e *document.RawElement) {
	size := e.Float("size")
	if size <= 0 {
		size = 12
	}
	fam, bold, italic := canvas.ParseFont(e.Attr("font"))
	if document.IsRich(e) && e.Attr("inkBg") == "" && e.Float("inkWidth") == 0 {
		svgRich(s, e, size)
		return
	}
	style := fmt.Sprintf(`font-family="%s" font-size="%s"`, xmlEscape(fam), f(size))
	if bold {
		style += ` font-weight="bold"`
	}
	if italic {
		style += ` font-style="italic"`
	}
	x, y := e.Float("x"), e.Float("y")
	fmt.Fprintf(s, `<text %s %s%s>`, style, svgColor(e.Color()), svgRotate(e))
	for i, ln := range textLines(e, size) {
		fmt.Fprintf(s, `<tspan x="%s" y="%s">%s</tspan>`, f(x+ln.dx), f(y+size*0.9+float32(i)*size*1.15), xmlEscape(ln.text))
	}
	s.WriteString("</text>\n")
}

// svgRich writes a formatted text box from the screen's layout.
func svgRich(s *strings.Builder, e *document.RawElement, size float32) {
	x, y := e.Float("x"), e.Float("y")
	fam, boxBold, boxItalic := canvas.ParseFont(e.Attr("font"))
	lay := canvas.LayoutRich(e, canvas.MeasureLine)
	fmt.Fprintf(s, `<g%s>`+"\n", svgRotate(e))
	for _, r := range lay.Runs {
		style := fmt.Sprintf(`font-family="%s" font-size="%s"`, xmlEscape(fam), f(size))
		if boxBold || r.Bold {
			style += ` font-weight="bold"`
		}
		if boxItalic || r.Italic {
			style += ` font-style="italic"`
		}
		if r.Done {
			style += ` text-decoration="line-through" opacity="0.5"`
		}
		fmt.Fprintf(s, `<text x="%s" y="%s" %s %s>%s</text>`+"\n", f(x+r.X), f(y+r.Y+size*0.9), style, svgColor(e.Color()), xmlEscape(r.Text))
	}
	col := svgColor(e.Color())
	for _, mk := range lay.Marks {
		sz, mx, my := mk.Size, x+mk.X, y+mk.Y
		switch mk.Kind {
		case document.BulletLine:
			fmt.Fprintf(s, `<circle cx="%s" cy="%s" r="%s" %s/>`+"\n", f(mx+sz*0.45), f(my+sz*0.5), f(sz*0.2), col)
		case document.TaskLine:
			fmt.Fprintf(s, `<rect x="%s" y="%s" width="%s" height="%s" rx="%s" fill="none" stroke="%s" stroke-width="%s"/>`+"\n",
				f(mx), f(my), f(sz), f(sz), f(sz*0.18), document.ColorString(e.Color())[:7], f(max(0.8, sz*0.09)))
		case document.TaskDoneLine:
			fmt.Fprintf(s, `<rect x="%s" y="%s" width="%s" height="%s" rx="%s" %s/>`+"\n", f(mx), f(my), f(sz), f(sz), f(sz*0.18), col)
			fmt.Fprintf(s, `<polyline points="%s,%s %s,%s %s,%s" fill="none" stroke="#ffffff" stroke-width="%s"/>`+"\n",
				f(mx+sz*0.24), f(my+sz*0.52), f(mx+sz*0.43), f(my+sz*0.72), f(mx+sz*0.78), f(my+sz*0.3), f(max(0.8, sz*0.13)))
		}
	}
	s.WriteString("</g>\n")
}

func svgImage(s *strings.Builder, e *document.RawElement) {
	img := e.Image()
	if img == nil {
		return
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return
	}
	l, t, r, btm := e.Float("left"), e.Float("top"), e.Float("right"), e.Float("bottom")
	op := ""
	if a := document.Opacity(e); a < 255 {
		op = fmt.Sprintf(` opacity="%.3f"`, float64(a)/255)
	}
	fmt.Fprintf(s, `<image x="%s" y="%s" width="%s" height="%s" preserveAspectRatio="none"%s%s href="data:image/png;base64,%s"/>`+"\n",
		f(l), f(t), f(r-l), f(btm-t), op, svgRotate(e), base64.StdEncoding.EncodeToString(buf.Bytes()))
}

// svgRotate is the transform for a rotated text or picture, about the
// middle of its box.
func svgRotate(e *document.RawElement) string {
	rot := document.Rotation(e)
	if rot == 0 {
		return ""
	}
	c := document.RawBox(e)
	m := c.Min.Add(c.Max).Mul(0.5)
	return fmt.Sprintf(` transform="rotate(%s %s %s)"`, f(float32(float64(rot)*180/math.Pi)), f(m.X), f(m.Y))
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
