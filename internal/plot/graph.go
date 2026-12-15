package plot

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image/color"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"gioui.org/f32"

	"dot/internal/document"
)

// Spec is what a graph shows. It is kept with the graph (as SpecAttr on
// its x-axis), so a graph on the page can be opened and changed later.
//
// A flat graph (Dim 2) shows y over x from XMin to XMax, with y fitted
// (AutoY) or from YMin to YMax. A 3D one (Dim 3) shows z over x and y,
// both ranges given, z fitted (AutoZ) or from ZMin to ZMax, seen from
// Az degrees round and El degrees up. Curves in t run from TMin to TMax.
type Spec struct {
	Formulas   []string `json:"f"`
	Dim        int      `json:"dim,omitempty"` // 2 (or 0) or 3
	XMin, XMax float64
	AutoY      bool    `json:"auto"`
	YMin, YMax float64 // when not AutoY; in 3D, y's range
	AutoZ      bool    `json:"autoZ,omitempty"`
	ZMin, ZMax float64 `json:",omitempty"`
	TMin, TMax float64 `json:",omitempty"`
	Az, El     float64 `json:",omitempty"`
}

// tRange is the range curves in t run over: 0 to 2π unless given.
func (s Spec) tRange() (float64, float64) {
	if s.TMin < s.TMax && !isBad(s.TMin) && !isBad(s.TMax) {
		return s.TMin, s.TMax
	}
	return 0, 2 * math.Pi
}

// SpecAttr is the attribute a graph's spec is kept in.
const SpecAttr = "inkGraph"

// New graphs are this size on the page, in pt: about 11 × 8 cm.
const Width, Height = 320, 230

func (s Spec) Encode() string {
	b, _ := json.Marshal(s)
	return string(b)
}

// DecodeSpec reads a spec kept with a graph.
func DecodeSpec(v string) (Spec, bool) {
	var s Spec
	if err := json.Unmarshal([]byte(v), &s); err != nil || len(s.Formulas) == 0 {
		return Spec{}, false
	}
	return s, true
}

// Style is a graph's colours.
type Style struct {
	Paper, Ink, Grid color.NRGBA
	Curves           []color.NRGBA // one each, in turn
}

func rgb(v uint32) color.NRGBA { return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff} }

// StyleFor is the style for a page of this paper colour: dark ink and
// deep colours on light paper, light ones on dark.
func StyleFor(paper color.NRGBA) Style {
	mix := func(a, b color.NRGBA, k float32) color.NRGBA {
		l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*k) }
		return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 0xff}
	}
	if document.IsDark(paper) {
		ink := rgb(0xeeeef2)
		return Style{Paper: paper, Ink: ink, Grid: mix(paper, ink, 0.17),
			Curves: []color.NRGBA{rgb(0x60a5fa), rgb(0xfb7185), rgb(0x4ade80), rgb(0xc084fc), rgb(0xfb923c)}}
	}
	ink := rgb(0x1d1d22)
	return Style{Paper: paper, Ink: ink, Grid: mix(paper, ink, 0.15),
		Curves: []color.NRGBA{rgb(0x2563eb), rgb(0xe11d48), rgb(0x16a34a), rgb(0x9333ea), rgb(0xea580c)}}
}

// samples is how many points each curve is worked out at.
const samples = 600

// Build draws spec in a w×h pt box with its top-left at the origin. It
// returns the graph as page items, and for each formula why it couldn't
// be drawn ("" when it was). err is a problem with the whole graph.
func Build(spec Spec, w, h float32, st Style) (items []document.Item, problems []string, err error) {
	if spec.Dim == 3 {
		return build3D(spec, w, h, st)
	}
	if !(spec.XMin < spec.XMax) || isBad(spec.XMin) || isBad(spec.XMax) {
		return nil, nil, errors.New("x has to go from a smaller number to a bigger one")
	}
	if !spec.AutoY && (!(spec.YMin < spec.YMax) || isBad(spec.YMin) || isBad(spec.YMax)) {
		return nil, nil, errors.New("y has to go from a smaller number to a bigger one")
	}
	// Work out every curve: y = f(x), a line x = c, or (x(t), y(t)).
	xs := make([]float64, samples)
	for i := range xs {
		xs[i] = spec.XMin + (spec.XMax-spec.XMin)*float64(i)/(samples-1)
	}
	t0, t1 := spec.tRange()
	type curve struct {
		label    string
		f        Func         // y = f(x)
		ys       []float64    // f at xs
		vertical bool         // x = at
		at       float64      //
		pts      [][2]float64 // (x(t), y(t))
	}
	var curves []curve
	var all []float64
	problems = make([]string, len(spec.Formulas))
	for i, src := range spec.Formulas {
		if strings.TrimSpace(src) == "" {
			continue
		}
		c := curve{label: Label(src)}
		switch parts, isTuple := Tuple(RHS(src)); {
		case isTuple:
			if len(parts) != 2 {
				problems[i] = fmt.Sprintf("a curve in a 2D graph has two parts, (x(t), y(t)); this has %d", len(parts))
				continue
			}
			fx, err := ParseIn(parts[0], "t")
			if err == nil {
				var fy Fn
				if fy, err = ParseIn(parts[1], "t"); err == nil {
					for k := range samples {
						t := t0 + (t1-t0)*float64(k)/(samples-1)
						p := [2]float64{fx(Vars{T: t}), fy(Vars{T: t})}
						c.pts = append(c.pts, p)
						if !isBad(p[0]) && !isBad(p[1]) && p[0] >= spec.XMin && p[0] <= spec.XMax {
							all = append(all, p[1])
						}
					}
				}
			}
			if err != nil {
				problems[i] = err.Error()
				continue
			}
			c.label = strings.TrimSpace(src)
		case strings.EqualFold(LHS(src), "x"): // x = 3: a line straight up
			f, err := ParseIn(RHS(src), "")
			if err != nil {
				problems[i] = err.Error()
				continue
			}
			if c.at = f(Vars{}); isBad(c.at) || c.at < spec.XMin || c.at > spec.XMax {
				problems[i] = fmt.Sprintf("x = %s is outside x = %s to %s", label(c.at, 0.01), label(spec.XMin, 0), label(spec.XMax, 0))
				continue
			}
			c.vertical, c.label = true, "x = "+strings.TrimSpace(RHS(src))
		default:
			f, err := Parse(src)
			if err != nil {
				problems[i] = err.Error()
				continue
			}
			c.f, c.ys = f, make([]float64, samples)
			ok := false
			for k, x := range xs {
				c.ys[k] = f(x)
				if !isBad(c.ys[k]) {
					all, ok = append(all, c.ys[k]), true
				}
			}
			if !ok {
				problems[i] = fmt.Sprintf("nothing to draw between x = %s and %s", label(spec.XMin, 0), label(spec.XMax, 0))
				continue
			}
		}
		curves = append(curves, c)
	}
	if len(curves) == 0 {
		for _, p := range problems {
			if p != "" {
				return nil, problems, errors.New(p)
			}
		}
		return nil, problems, errors.New("type a formula of x, like sin(x)")
	}
	ylo, yhi := spec.YMin, spec.YMax
	if spec.AutoY {
		if len(all) == 0 { // only straight-up lines
			all = []float64{-5, 5}
		}
		ylo, yhi = autoRange(all)
	}
	xstep, ystep := niceStep(spec.XMax-spec.XMin, float64(w)/48), niceStep(yhi-ylo, float64(h)/36)
	if spec.AutoY { // the box's top and bottom on round numbers
		ylo, yhi = math.Floor(ylo/ystep)*ystep, math.Ceil(yhi/ystep)*ystep
	}
	px := func(x float64) float32 { return float32((x - spec.XMin) / (spec.XMax - spec.XMin) * float64(w)) }
	py := func(y float64) float32 { return float32((yhi - y) / (yhi - ylo) * float64(h)) }
	line := func(a, b f32.Point, width float32, c color.NRGBA) *document.Stroke {
		return &document.Stroke{Tool: document.ToolPen, Color: c, Width: width, Points: []f32.Point{a, b}}
	}

	// The paper behind it (so a ruled page's lines don't run through the
	// graph), framed; then the grid.
	items = append(items, &document.Stroke{Tool: document.ToolPen, Color: st.Grid, Width: 0.5, Fill: st.Paper,
		Points: []f32.Point{{}, {X: w}, {X: w, Y: h}, {Y: h}, {}}})
	for _, x := range ticks(spec.XMin, spec.XMax, xstep) {
		items = append(items, line(f32.Pt(px(x), 0), f32.Pt(px(x), h), 0.4, st.Grid))
	}
	for _, y := range ticks(ylo, yhi, ystep) {
		items = append(items, line(f32.Pt(0, py(y)), f32.Pt(w, py(y)), 0.4, st.Grid))
	}

	// The axes: through 0 when it's in view, along the edge when not.
	ax, ay := float32(0), h // where the y-axis and the x-axis are
	xAtZero, yAtZero := spec.XMin <= 0 && spec.XMax >= 0, ylo <= 0 && yhi >= 0
	if xAtZero {
		ax = px(0)
	}
	if yAtZero {
		ay = py(0)
	}
	xAxis := line(f32.Pt(0, ay), f32.Pt(w, ay), 0.9, st.Ink)
	xAxis.Extra = []xml.Attr{{Name: xml.Name{Local: SpecAttr}, Value: spec.Encode()}}
	items = append(items, xAxis, line(f32.Pt(ax, 0), f32.Pt(ax, h), 0.9, st.Ink))

	// The numbers along them.
	const size = 7
	width := func(s string) float32 { return float32(len(s)) * size * 0.56 }
	for _, x := range ticks(spec.XMin, spec.XMax, xstep) {
		if xAtZero && yAtZero && math.Abs(x) < xstep/2 {
			continue // 0 is written once, at the corner
		}
		s := label(x, xstep)
		items = append(items, document.NewText(f32.Pt(px(x)-width(s)/2, ay+1.5), size, st.Ink, s))
	}
	for _, y := range ticks(ylo, yhi, ystep) {
		if yAtZero && math.Abs(y) < ystep/2 {
			continue
		}
		s := label(y, ystep)
		items = append(items, document.NewText(f32.Pt(ax-2.5-width(s), py(y)-size*0.62), size, st.Ink, s))
	}
	if xAtZero && yAtZero {
		items = append(items, document.NewText(f32.Pt(ax-2.5-width("0"), ay+1.5), size, st.Ink, "0"))
	}
	items = append(items,
		document.NewText(f32.Pt(w+2, ay-size*0.7), size+1, st.Ink, "x"),
		document.NewText(f32.Pt(ax+3, -size*1.6), size+1, st.Ink, "y"))

	// The curves, then which is which, on a card of paper so a curve
	// passing behind doesn't hide it.
	for i, c := range curves {
		col := st.Curves[i%len(st.Curves)]
		var segs [][][2]float64
		switch {
		case c.vertical:
			segs = [][][2]float64{{{c.at, ylo}, {c.at, yhi}}}
		case c.pts != nil:
			segs = clipPath(c.pts, spec.XMin, spec.XMax, ylo, yhi)
		default:
			segs = pieces(xs, c.ys, c.f, ylo, yhi)
		}
		for _, seg := range segs {
			pts := make([]f32.Point, len(seg))
			for k, p := range seg {
				pts[k] = f32.Pt(px(p[0]), py(p[1]))
			}
			items = append(items, &document.Stroke{Tool: document.ToolPen, Color: col, Width: 1.6, Points: pts})
		}
	}
	var labels []string
	for _, c := range curves {
		labels = append(labels, c.label)
	}
	items = append(items, legendItems(labels, st)...)
	return items, problems, nil
}

// legendItems say which curve is which, each name in its curve's
// colour, on a card of paper so a curve passing behind doesn't hide it.
func legendItems(labels []string, st Style) []document.Item {
	const size, row = 8, 10.5
	var lw float32
	for _, l := range labels {
		lw = max(lw, float32(len([]rune(l)))*size*0.52)
	}
	bottom := 5 + float32(len(labels))*row
	card := &document.Stroke{Tool: document.ToolPen, Color: st.Grid, Width: 0.4, Fill: st.Paper,
		Points: []f32.Point{{X: 2, Y: 2}, {X: 10 + lw, Y: 2}, {X: 10 + lw, Y: bottom}, {X: 2, Y: bottom}, {X: 2, Y: 2}}}
	card.Fill.A = 0xe8
	out := []document.Item{card}
	for i, l := range labels {
		out = append(out, document.NewText(f32.Pt(5, 3+float32(i)*row), size, st.Curves[i%len(st.Curves)], l))
	}
	return out
}

// Label is a formula as the legend shows it: "y = …", written as in a
// maths book (x² for x^2, π for pi, · for *).
func Label(src string) string {
	s := strings.Join(strings.Fields(src), " ")
	if !strings.Contains(s, "=") {
		s = "y = " + s
	}
	s = strings.NewReplacer("**", "^", "*", "·", "sqrt", "√", "pi", "π").Replace(s)
	var b strings.Builder
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		if r[i] == '^' && i+1 < len(r) && (r[i+1] == '2' || r[i+1] == '3') && (i+2 == len(r) || !unicode.IsDigit(r[i+2]) && r[i+2] != '.') {
			b.WriteRune(map[rune]rune{'2': '²', '3': '³'}[r[i+1]])
			i++
			continue
		}
		b.WriteRune(r[i])
	}
	return b.String()
}

func isBad(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) }

// pieces cuts a curve into the runs that are inside y = lo…hi, ending
// each at the edge it leaves by, and breaking it where it jumps (as tan
// does at its asymptotes) instead of joining the two sides up.
func pieces(xs, ys []float64, f Func, lo, hi float64) [][][2]float64 {
	var out [][][2]float64
	var cur [][2]float64
	flush := func() {
		if len(cur) >= 2 {
			out = append(out, cur)
		}
		cur = nil
	}
	in := func(y float64) bool { return y >= lo && y <= hi }
	// edge is where the line from (xa, ya), inside, to (xb, yb), outside,
	// crosses the top or bottom.
	edge := func(xa, ya, xb, yb float64) [2]float64 {
		b := lo
		if yb > hi {
			b = hi
		}
		t := (b - ya) / (yb - ya)
		return [2]float64{xa + t*(xb-xa), b}
	}
	for i := range xs {
		x1, y1 := xs[i], ys[i]
		if isBad(y1) {
			flush()
			continue
		}
		if i == 0 || isBad(ys[i-1]) {
			if in(y1) {
				cur = append(cur, [2]float64{x1, y1})
			}
			continue
		}
		x0, y0 := xs[i-1], ys[i-1]
		// A jump bigger than the whole box: is it steep, or a break?
		if math.Abs(y1-y0) > hi-lo {
			m := f((x0 + x1) / 2)
			if isBad(m) || m < min(y0, y1) || m > max(y0, y1) {
				flush()
				if in(y1) {
					cur = append(cur, [2]float64{x1, y1})
				}
				continue
			}
		}
		switch {
		case in(y0) && in(y1):
			cur = append(cur, [2]float64{x1, y1})
		case in(y0): // leaving
			cur = append(cur, edge(x0, y0, x1, y1))
			flush()
		case in(y1): // coming in
			cur = append(cur, edge(x1, y1, x0, y0), [2]float64{x1, y1})
		case y0 < lo && y1 > hi || y0 > hi && y1 < lo: // straight across
			a, b := lo, hi
			if y0 > hi {
				a, b = hi, lo
			}
			ta, tb := (a-y0)/(y1-y0), (b-y0)/(y1-y0)
			out = append(out, [][2]float64{{x0 + ta*(x1-x0), a}, {x0 + tb*(x1-x0), b}})
		}
	}
	flush()
	return out
}

// clipPath cuts a path into the runs inside the box x0…x1 × y0…y1,
// ending each where it crosses the edge; a gap (NaN) or a jump across
// the whole box breaks it too.
func clipPath(pts [][2]float64, x0, x1, y0, y1 float64) [][][2]float64 {
	var out [][][2]float64
	var cur [][2]float64
	flush := func() {
		if len(cur) >= 2 {
			out = append(out, cur)
		}
		cur = nil
	}
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		if isBad(a[0]) || isBad(a[1]) || isBad(b[0]) || isBad(b[1]) {
			flush()
			continue
		}
		ca, cb, ok := clipSegment(a, b, x0, x1, y0, y1)
		if !ok {
			flush()
			continue
		}
		if len(cur) == 0 || cur[len(cur)-1] != ca {
			flush()
			cur = append(cur, ca)
		}
		cur = append(cur, cb)
		if cb != b { // left the box
			flush()
		}
	}
	flush()
	return out
}

// clipSegment is the part of a→b inside the box (Liang–Barsky).
func clipSegment(a, b [2]float64, x0, x1, y0, y1 float64) (ca, cb [2]float64, ok bool) {
	t0, t1 := 0.0, 1.0
	dx, dy := b[0]-a[0], b[1]-a[1]
	for _, e := range [4][2]float64{{-dx, a[0] - x0}, {dx, x1 - a[0]}, {-dy, a[1] - y0}, {dy, y1 - a[1]}} {
		p, q := e[0], e[1]
		if p == 0 {
			if q < 0 {
				return ca, cb, false
			}
			continue
		}
		r := q / p
		if p < 0 {
			t0 = max(t0, r)
		} else {
			t1 = min(t1, r)
		}
	}
	if t0 > t1 {
		return ca, cb, false
	}
	ca, cb = a, b
	if t0 > 0 {
		ca = [2]float64{a[0] + t0*dx, a[1] + t0*dy}
	}
	if t1 < 1 {
		cb = [2]float64{a[0] + t1*dx, a[1] + t1*dy}
	}
	return ca, cb, true
}

// autoRange is a y range that shows the values well: all of them, unless
// a few shoot off far (tan near its asymptotes), with a little room, and
// reaching 0 when it's nearly there anyway.
func autoRange(vals []float64) (lo, hi float64) {
	sort.Float64s(vals)
	n := len(vals)
	lo, hi = vals[0], vals[n-1]
	if p2, p98 := vals[n*2/100], vals[n*98/100]; p98 > p2 && hi-lo > 8*(p98-p2) {
		lo, hi = p2, p98
	}
	if hi-lo < 1e-9 {
		lo, hi = lo-1, hi+1
	}
	if lo > 0 && lo < 0.4*(hi-lo) {
		lo = 0
	}
	if hi < 0 && -hi < 0.4*(hi-lo) {
		hi = 0
	}
	pad := (hi - lo) * 0.06
	if lo != 0 {
		lo -= pad
	}
	if hi != 0 {
		hi += pad
	}
	return lo, hi
}

// niceStep is a round step (1, 2 or 5 × a power of ten) that cuts span
// into about n parts.
func niceStep(span, n float64) float64 {
	raw := span / max(1, n)
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	switch r := raw / mag; {
	case r < 1.5:
		return mag
	case r < 3.5:
		return 2 * mag
	case r < 7.5:
		return 5 * mag
	}
	return 10 * mag
}

// ticks are the multiples of step from lo to hi.
func ticks(lo, hi, step float64) []float64 {
	var out []float64
	for k := math.Ceil(lo/step - 1e-9); k*step <= hi+step*1e-9 && len(out) < 200; k++ {
		out = append(out, k*step)
	}
	return out
}

// label writes a tick's number with as many decimals as its step needs.
func label(v, step float64) string {
	dec := 0
	if step > 0 && step < 1 {
		dec = int(math.Ceil(-math.Log10(step) - 1e-9))
	}
	s := strconv.FormatFloat(v, 'f', dec, 64)
	if s == "-0" || strings.Trim(s, "-0.") == "" {
		return "0"
	}
	return s
}
