package ui

import (
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/plot"
	"dot/internal/stats"
)

// ---- graph plotter ----
//
// Insert › Graph (⇧G) draws formulas onto the page as ink grouped
// together, to move, resize and write on like anything else:
//
//   - 2D: y = f(x), lines x = c, and curves (x(t), y(t)), each in its
//     own colour, over a grid with numbered axes;
//   - 3D: surfaces z = f(x, y), upright planes x = c and y = c, and
//     curves (x(t), y(t), z(t)), shaded, in a box with numbered axes.
//     Dragging the preview turns the graph; Insert fixes it at that angle.
//
// The formulas (and the angle) are kept with the graph, so selecting it
// offers Edit graph.

// The examples are tapped to add a formula: a start for people who don't
// know what to type, and quick on a tablet.
var (
	graphExamples   = []string{"sin(x)", "x^2 - 3", "2x + 1", "1/x", "e^x", "x = 2", "(cos t, sin t)", "tan(x)"}
	graphExamples3D = []string{"sin(x)cos(y)", "x^2 + y^2", "x + y", "0", "x = 1", "sqrt(9 - x^2 - y^2)", "(cos 3t, sin 3t, t)", "(t, t, t)"}
)

const graphExampleCount = 8

type graphState struct {
	on      bool
	editing bool // changing the selected graph, not adding one
	dim3    bool // the 3D tab
	mode    [2]widget.Clickable
	// What's typed: the formulas (kept apart for 2D and 3D, so switching
	// tabs and back loses nothing), and the ranges.
	formulas, other            widget.Editor
	xFrom, xTo, yFrom, yTo     widget.Editor // 2D: x's range, y's when not auto
	x3From, x3To, y3From, y3To widget.Editor // 3D: x's and y's ranges
	zFrom, zTo, tFrom, tTo     widget.Editor // 3D z when not auto; t for curves
	autoY, autoZ               widget.Bool
	az, el                     float64 // the 3D view
	examples                   [graphExampleCount]widget.Clickable
	insert, cancel, resetView  widget.Clickable
	edit                       widget.Clickable // Edit graph, on a selected graph's bar (handled in clicks.go)
	problem                    string
	dragging                   bool
	dragAt                     f32.Point
	// The preview, rebuilt only when what's typed (or the angle) changes.
	built   string
	preview []document.Item
	issue   string
}

func (s *graphState) editors() []*widget.Editor {
	return []*widget.Editor{&s.formulas, &s.xFrom, &s.xTo, &s.yFrom, &s.yTo, &s.x3From, &s.x3To, &s.y3From, &s.y3To, &s.zFrom, &s.zTo, &s.tFrom, &s.tTo}
}

// openGraphDialog starts a new graph, or edits the selected one.
func (a *App) openGraphDialog(gtx C) {
	s := &a.graphUI
	for _, e := range s.editors()[1:] {
		e.SingleLine, e.Submit = true, true
	}
	spec, editing := plot.DecodeSpec(a.cv.SelectionAttr(plot.SpecAttr))
	// Both tabs start from their defaults; an edited graph fills its own.
	s.xFrom.SetText("-10")
	s.xTo.SetText("10")
	s.yFrom.SetText("-5")
	s.yTo.SetText("5")
	s.autoY.Value = true
	for _, e := range []*widget.Editor{&s.x3From, &s.y3From} {
		e.SetText("-3")
	}
	for _, e := range []*widget.Editor{&s.x3To, &s.y3To} {
		e.SetText("3")
	}
	s.zFrom.SetText("-2")
	s.zTo.SetText("2")
	s.autoZ.Value = true
	s.tFrom.SetText("0")
	s.tTo.SetText("2π")
	s.az, s.el = plot.DefaultAz, plot.DefaultEl
	text2D, text3D := "sin(x)", "z = sin(x)cos(y)"
	s.dim3 = editing && spec.Dim == 3
	if editing {
		text := strings.Join(spec.Formulas, "\n")
		if s.dim3 {
			text3D = text
			s.x3From.SetText(num(spec.XMin))
			s.x3To.SetText(num(spec.XMax))
			s.y3From.SetText(num(spec.YMin))
			s.y3To.SetText(num(spec.YMax))
			s.autoZ.Value = spec.AutoZ
			if !spec.AutoZ {
				s.zFrom.SetText(num(spec.ZMin))
				s.zTo.SetText(num(spec.ZMax))
			}
			s.az, s.el = spec.Az, spec.El
		} else {
			text2D = text
			s.xFrom.SetText(num(spec.XMin))
			s.xTo.SetText(num(spec.XMax))
			s.autoY.Value = spec.AutoY
			if !spec.AutoY {
				s.yFrom.SetText(num(spec.YMin))
				s.yTo.SetText(num(spec.YMax))
			}
		}
		if spec.TMin < spec.TMax {
			s.tFrom.SetText(num(spec.TMin))
			s.tTo.SetText(num(spec.TMax))
		}
	}
	if s.dim3 {
		s.formulas.SetText(text3D)
		s.other.SetText(text2D)
	} else {
		s.formulas.SetText(text2D)
		s.other.SetText(text3D)
	}
	s.editing, s.problem, s.built, s.dragging = editing, "", "\x00", false
	s.on = true
	a.showMenu, a.showHelp, a.showStyle = false, false, false
	gtx.Execute(key.FocusCmd{Tag: &s.formulas})
	s.formulas.SetCaret(s.formulas.Len(), s.formulas.Len())
}

// setGraphMode switches between the 2D and 3D tabs, each keeping its formulas.
func (a *App) setGraphMode(dim3 bool) {
	s := &a.graphUI
	if s.dim3 == dim3 {
		return
	}
	mine := s.formulas.Text()
	s.formulas.SetText(s.other.Text())
	s.other.SetText(mine)
	s.dim3 = dim3
	s.formulas.SetCaret(s.formulas.Len(), s.formulas.Len())
}

func num(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-9 {
		return fmt.Sprint(math.Round(v))
	}
	return fmt.Sprintf("%.4g", v)
}

// bound reads a range end: a number, or a little sum like -2π or pi/2.
func bound(e *widget.Editor, name string) (float64, error) {
	t := strings.TrimSpace(e.Text())
	if t == "" {
		return 0, fmt.Errorf("%s is empty", name)
	}
	f, err := plot.ParseIn(t, "")
	if err != nil {
		return 0, fmt.Errorf("%s: %v", name, err)
	}
	v := f(plot.Vars{})
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%s has to be a number", name)
	}
	return v, nil
}

// graphLines are the formulas typed, one a line.
func (a *App) graphLines() []string {
	var out []string
	for _, l := range strings.Split(a.graphUI.formulas.Text(), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// hasCurve reports whether a formula is a curve in t, which needs t's range.
func (a *App) hasCurve() bool {
	for _, l := range a.graphLines() {
		if _, ok := plot.Tuple(plot.RHS(l)); ok {
			return true
		}
	}
	return false
}

// graphSpec is what's typed, as a spec.
func (a *App) graphSpec() (plot.Spec, error) {
	s := &a.graphUI
	spec := plot.Spec{Formulas: a.graphLines()}
	type rng struct {
		from, to *widget.Editor
		lo, hi   *float64
		name     string
	}
	var ranges []rng
	if s.dim3 {
		spec.Dim, spec.AutoZ, spec.Az, spec.El = 3, s.autoZ.Value, s.az, s.el
		ranges = append(ranges, rng{&s.x3From, &s.x3To, &spec.XMin, &spec.XMax, "x"}, rng{&s.y3From, &s.y3To, &spec.YMin, &spec.YMax, "y"})
		if !spec.AutoZ {
			ranges = append(ranges, rng{&s.zFrom, &s.zTo, &spec.ZMin, &spec.ZMax, "z"})
		}
	} else {
		spec.AutoY = s.autoY.Value
		ranges = append(ranges, rng{&s.xFrom, &s.xTo, &spec.XMin, &spec.XMax, "x"})
		if !spec.AutoY {
			ranges = append(ranges, rng{&s.yFrom, &s.yTo, &spec.YMin, &spec.YMax, "y"})
		}
	}
	if a.hasCurve() {
		ranges = append(ranges, rng{&s.tFrom, &s.tTo, &spec.TMin, &spec.TMax, "t"})
	}
	for _, r := range ranges {
		var err error
		if *r.lo, err = bound(r.from, r.name+" from"); err != nil {
			return spec, err
		}
		if *r.hi, err = bound(r.to, r.name+" to"); err != nil {
			return spec, err
		}
	}
	if len(spec.Formulas) == 0 {
		if s.dim3 {
			return spec, fmt.Errorf("type a surface like sin(x)cos(y), or a curve like (cos t, sin t, t)")
		}
		return spec, fmt.Errorf("type a formula of x, like sin(x)")
	}
	return spec, nil
}

// graphPaper is the colour of the page the graph goes on.
func (a *App) graphPaper() color.NRGBA {
	if p := a.doc.Pages[a.cv.Current()]; p.Background.Type == "solid" {
		return p.Background.Color
	}
	return document.White
}

// graphSize is how big a new graph is on the page, in pt.
func (a *App) graphSize() (float32, float32) {
	if a.graphUI.dim3 {
		return plot.Width, plot.Height3D
	}
	return plot.Width, plot.Height
}

// buildGraph makes the graph from what's typed, with what's wrong (if
// anything) said in words.
func (a *App) buildGraph() ([]document.Item, string) {
	spec, err := a.graphSpec()
	if err != nil {
		return nil, capital(err.Error())
	}
	w, h := a.graphSize()
	items, problems, err := plot.Build(spec, w, h, plot.StyleFor(a.graphPaper()))
	if err != nil {
		return nil, capital(err.Error())
	}
	for i, p := range problems {
		if p != "" { // drawn, but one formula couldn't be
			return items, fmt.Sprintf("%s: %s", spec.Formulas[i], p)
		}
	}
	return items, ""
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// graphPictureScale is how sharp a 3D graph's picture is: pixels per pt,
// fine for printing and zooming in.
const graphPictureScale = 3

// saveGraph puts the graph on the page, or in place of the one edited.
// A 2D graph goes in as ink; a 3D one as one flat picture of the view
// chosen, carrying its formulas and angle so Edit graph can reopen it.
func (a *App) saveGraph() {
	s := &a.graphUI
	items, issue := a.buildGraph()
	if items == nil {
		s.problem = issue
		return
	}
	if s.dim3 {
		if pic := a.graphPicture(items); pic != nil {
			items = []document.Item{pic}
		} // without a picture (no graphics to draw it with), the ink will do
	}
	if s.editing && a.cv.SelectionAttr(plot.SpecAttr) != "" {
		a.cv.ReplaceSelection(items)
		a.notify("Graph changed")
	} else {
		a.cv.InsertItems(items)
		a.notify("Graph added: drag to move, pull a corner to resize")
		stats.Count("graph")
	}
	s.on = false
}

// graphPicture is the 3D graph's items as one picture of its box, with
// the spec kept on it; nil if it can't be drawn.
func (a *App) graphPicture(items []document.Item) *document.RawElement {
	w, h := a.graphSize()
	data, err := export.GraphPNG(items, w, h, graphPictureScale)
	if err != nil {
		return nil
	}
	spec, err := a.graphSpec()
	if err != nil {
		return nil
	}
	pic := &document.RawElement{Name: "image", Inner: base64.StdEncoding.EncodeToString(data)}
	for _, kv := range []struct {
		k string
		v float32
	}{{"left", 0}, {"top", 0}, {"right", w}, {"bottom", h}} {
		pic.SetAttr(kv.k, document.FormatNum(kv.v))
	}
	pic.SetAttr(plot.SpecAttr, spec.Encode())
	return pic
}

// graphTyping reports whether one of the dialog's fields has the keyboard.
func (a *App) graphTyping(gtx C) bool {
	s := &a.graphUI
	if !s.on {
		return false
	}
	for _, e := range s.editors() {
		if gtx.Source.Focused(e) {
			return true
		}
	}
	return false
}

func (a *App) graphClicks(gtx C) {
	s := &a.graphUI
	if !s.on {
		return
	}
	for _, e := range s.editors()[1:] {
		for {
			ev, ok := e.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				a.saveGraph()
			}
		}
	}
	for i := range s.mode {
		if s.mode[i].Clicked(gtx) {
			a.setGraphMode(i == 1)
		}
	}
	examples := graphExamples
	if s.dim3 {
		examples = graphExamples3D
	}
	for i := range s.examples {
		if s.examples[i].Clicked(gtx) {
			t := strings.TrimRight(s.formulas.Text(), "\n ")
			if t != "" {
				t += "\n"
			}
			s.formulas.SetText(t + examples[i])
			s.formulas.SetCaret(s.formulas.Len(), s.formulas.Len())
		}
	}
	if s.resetView.Clicked(gtx) {
		s.az, s.el = plot.DefaultAz, plot.DefaultEl
	}
	if s.insert.Clicked(gtx) {
		a.saveGraph()
	}
	if s.cancel.Clicked(gtx) {
		s.on = false
	}
}

func (a *App) graphDialog(gtx C) {
	a.graphClicks(gtx)
	a.pop(gtx, &a.graphUI, popOpen(&a.graphUI.on), popDialog(gtx), a.graphBody)
}

// sizedField is a rounded text box, width dp wide (0: all the room there is).
func (a *App) sizedField(gtx C, e *widget.Editor, hint string, width unit.Dp) D {
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 7, Bottom: 7, Left: 10, Right: 10}.Layout(gtx, func(gtx C) D {
		if width > 0 {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(width), gtx.Dp(width)
		} else {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
		}
		ed := material.Editor(a.th, e, hint)
		ed.Color, ed.HintColor, ed.TextSize = cText, cMuted, unit.Sp(14)
		return ed.Layout(gtx)
	})
	call := m.Stop()
	paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(8)).Op(gtx.Ops))
	call.Add(gtx.Ops)
	return dims
}

func (a *App) graphBody(gtx C) {
	s := &a.graphUI
	var key strings.Builder
	for _, e := range s.editors() {
		key.WriteString(e.Text() + "\x01")
	}
	fmt.Fprint(&key, s.dim3, s.autoY.Value, s.autoZ.Value, s.az, s.el, a.graphPaper())
	if key.String() != s.built {
		s.built = key.String()
		s.preview, s.issue = a.buildGraph()
		s.problem = ""
	}
	paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x70}, clip.Rect{Max: gtx.Constraints.Max}.Op())
	block(gtx, image.Rectangle{Max: gtx.Constraints.Max}, 0)
	at(gtx, layout.Center, layout.Inset{}, func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(560))
		gtx.Constraints.Min = image.Point{}
		return card(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, a.graphRows(gtx)...)
		})
	})
}

func (a *App) graphRows(gtx C) []layout.FlexChild {
	s := &a.graphUI
	label := func(txt string) layout.Widget {
		return func(gtx C) D {
			return layout.Inset{Left: 2, Right: 6}.Layout(gtx, func(gtx C) D { return a.text(gtx, txt, cMuted, 13) })
		}
	}
	rangeTo := func(name string, from, to *widget.Editor, hintFrom, hintTo string) []layout.FlexChild {
		return []layout.FlexChild{
			layout.Rigid(label(name + " from")),
			layout.Rigid(func(gtx C) D { return a.sizedField(gtx, from, hintFrom, 46) }),
			layout.Rigid(label(" to")),
			layout.Rigid(func(gtx C) D { return a.sizedField(gtx, to, hintTo, 46) }),
			layout.Rigid(layout.Spacer{Width: 14}.Layout),
		}
	}
	toggle := func(name string, b *widget.Bool, tip string) []layout.FlexChild {
		return []layout.FlexChild{
			layout.Rigid(label(name)),
			layout.Rigid(func(gtx C) D { return a.onOff(gtx, b, tip) }),
			layout.Rigid(layout.Spacer{Width: 14}.Layout),
		}
	}
	row := func(ch ...layout.FlexChild) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...) })
		})
	}
	title, hint := "Graph", "One per line, as on paper: 2x + 1, x² − 3, 3sin(2x), √x, |x|, ln(x); a line x = 2; a curve (cos t, sin t)."
	examples := graphExamples
	if s.dim3 {
		hint = "One per line: surfaces z = sin(x)cos(y) or x² + y², planes x = 1 or 2, curves (cos t, sin t, t)."
		examples = graphExamples3D
	}
	if s.editing {
		title = "Edit graph"
	}
	var ranges []layout.FlexChild
	var second []layout.FlexChild
	if s.dim3 {
		ranges = append(rangeTo("x", &s.x3From, &s.x3To, "-3", "3"), rangeTo("y", &s.y3From, &s.y3To, "-3", "3")...)
		second = toggle("z auto", &s.autoZ, "Fit z to the surfaces")
		if !s.autoZ.Value {
			second = append(append(second, layout.Rigid(layout.Spacer{Width: 14}.Layout)), rangeTo("z", &s.zFrom, &s.zTo, "-2", "2")...)
		}
	} else {
		ranges = append(rangeTo("x", &s.xFrom, &s.xTo, "-10", "10"), toggle("y auto", &s.autoY, "Fit y to the curves")...)
		if !s.autoY.Value {
			second = rangeTo("y", &s.yFrom, &s.yTo, "-5", "5")
		}
	}
	if a.hasCurve() {
		second = append(second, rangeTo("t", &s.tFrom, &s.tTo, "0", "2π")...)
	}
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					l := material.H6(a.th, title)
					l.Color = cText
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.mode[0], "2D", !s.dim3) }),
				layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.mode[1], "3D", s.dim3) }),
			)
		}),
		layout.Rigid(func(gtx C) D { return a.text(gtx, hint, cMuted, 13) }),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 8, Bottom: 6}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = gtx.Dp(56)
				return a.sizedField(gtx, &s.formulas, examples[0], 0)
			})
		}),
	}
	for _, half := range [][]int{{0, 1, 2, 3}, {4, 5, 6, 7}} { // examples to tap, in two rows
		var ch []layout.FlexChild
		for _, i := range half {
			ch = append(ch, layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.examples[i], "+ "+exampleLabel(examples[i], s.dim3), false) }))
		}
		rows = append(rows, layout.Rigid(func(gtx C) D { return layout.Flex{}.Layout(gtx, ch...) }))
	}
	rows = append(rows, row(ranges...))
	if len(second) > 0 {
		rows = append(rows, row(second...))
	}
	rows = append(rows, layout.Rigid(func(gtx C) D { return layout.Inset{Top: 10}.Layout(gtx, a.graphPreview) }))
	rows = append(rows, layout.Rigid(func(gtx C) D {
		msg, col := "π, e and sums like -2π work in the ranges too. Angles are in radians.", cMuted
		if s.dim3 {
			msg = fmt.Sprintf("Drag the picture to turn it (%.0f° round, %.0f° up). It's fixed at that angle when you insert it.", s.az, s.el)
		}
		if s.problem != "" {
			msg, col = s.problem, cDanger
		} else if s.issue != "" {
			msg, col = s.issue, cDanger
		}
		return layout.Inset{Top: 8}.Layout(gtx, func(gtx C) D { return a.text(gtx, msg, col, 12) })
	}))
	rows = append(rows, layout.Rigid(func(gtx C) D {
		return layout.Inset{Top: 12}.Layout(gtx, func(gtx C) D {
			verb := "Insert"
			if s.editing {
				verb = "Save"
			}
			var ch []layout.FlexChild
			if s.dim3 {
				ch = append(ch, layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.resetView, "Reset view", false) }))
			}
			ch = append(ch,
				layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
				layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.cancel, "Cancel", false) }),
				layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.insert, verb, true) }),
			)
			return layout.Flex{}.Layout(gtx, ch...)
		})
	}))
	return rows
}

// exampleLabel is how an example button reads: as in a maths book.
func exampleLabel(ex string, dim3 bool) string {
	if _, ok := plot.Tuple(ex); ok {
		return strings.TrimPrefix(plot.Label(ex), "y = ")
	}
	if plot.LHS(ex) != "" {
		return plot.Label(ex)
	}
	if dim3 {
		return strings.TrimPrefix(plot.Label3D(ex), "z = ")
	}
	return strings.TrimPrefix(plot.Label(ex), "y = ")
}

// graphPreview draws the graph as it will look, on the page's paper. A
// 3D one turns as it's dragged.
func (a *App) graphPreview(gtx C) D {
	s := &a.graphUI
	gw, gh := a.graphSize()
	if s.dim3 {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &s.dragAt, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
			if !ok {
				break
			}
			e, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			switch e.Kind {
			case pointer.Press:
				s.dragging, s.dragAt = true, e.Position
			case pointer.Drag:
				if s.dragging {
					d := e.Position.Sub(s.dragAt).Div(float32(gtx.Dp(1)))
					s.az = math.Mod(s.az-float64(d.X)*0.6+540, 360) - 180
					s.el = math.Max(-89, math.Min(89, s.el+float64(d.Y)*0.6))
					s.dragAt = e.Position
				}
			default:
				s.dragging = false
			}
		}
	}
	// As wide as the dialog, but not so tall it pushes the buttons off a
	// small screen.
	w := gtx.Constraints.Max.X
	k := min(float32(w)/(gw+40), float32(gtx.Dp(240))/(gh+30))
	h := int((gh + 30) * k)
	r := image.Rectangle{Max: image.Pt(w, h)}
	paint.FillShape(gtx.Ops, a.graphPaper(), clip.UniformRRect(r, gtx.Dp(8)).Op(gtx.Ops))
	cl := clip.UniformRRect(r, gtx.Dp(8)).Push(gtx.Ops)
	if len(s.preview) > 0 {
		x0 := (float32(w) - (gw+40)*k) / 2
		t := op.Affine(f32.AffineId().Offset(f32.Pt(18, 16)).Scale(f32.Point{}, f32.Pt(k, k)).Offset(f32.Pt(x0, 0))).Push(gtx.Ops)
		for _, it := range s.preview {
			canvas.DrawItem(gtx.Ops, it)
		}
		t.Pop()
	}
	if s.dim3 { // the whole picture is a handle to turn it by
		event.Op(gtx.Ops, &s.dragAt)
		cursor := pointer.CursorGrab
		if s.dragging {
			cursor = pointer.CursorGrabbing
		}
		cursor.Add(gtx.Ops)
	}
	cl.Pop()
	return D{Size: r.Max}
}
