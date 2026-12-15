package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/input"
	"dot/internal/plot"
	"dot/internal/settings"
)

func graphApp() (*App, layout.Context) {
	th := material.NewTheme()
	th.Shaper = canvas.Shaper()
	doc := document.New()
	hist := &document.History{}
	in := input.NewProvider()
	a := &App{th: th, doc: doc, hist: hist, in: in, cv: canvas.New(doc, hist, in, th),
		cfg: settings.Default(), penPicker: newColorPicker(), paperPicker: newColorPicker(), fillPicker: newColorPicker()}
	a.cv.History = hist
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(1200, 900))}
	a.cv.Layout(gtx) // the canvas knows its view
	return a, gtx
}

func pageItems(a *App) []document.Item { return a.doc.Pages[0].Layers[0].Items }

// Insert › Graph puts the graph on the page as one group, selected, in
// one undo step; its formulas go with it.
func TestInsertGraph(t *testing.T) {
	a, gtx := graphApp()
	a.openGraphDialog(gtx)
	s := &a.graphUI
	if !s.on || s.editing || s.formulas.Text() != "sin(x)" || !s.autoY.Value {
		t.Fatalf("a new graph starts as sin(x), auto y: %+v", s.formulas.Text())
	}
	s.formulas.SetText("x^2 - 3\n\n2x + 1")
	s.xFrom.SetText("-2π")
	s.xTo.SetText("4")
	a.saveGraph()
	if s.on || s.problem != "" {
		t.Fatalf("not inserted: %q", s.problem)
	}
	items := pageItems(a)
	if len(items) < 20 {
		t.Fatalf("only %d items on the page", len(items))
	}
	g := document.GroupOf(items[0])
	for _, it := range items {
		if document.GroupOf(it) != g || g == "" {
			t.Fatal("the graph isn't one group")
		}
	}
	if !a.cv.HasSelection() {
		t.Fatal("the new graph isn't selected")
	}
	spec, ok := plot.DecodeSpec(a.cv.SelectionAttr(plot.SpecAttr))
	if !ok || len(spec.Formulas) != 2 || spec.Formulas[1] != "2x + 1" || spec.XMin > -6.28 || spec.XMin < -6.29 {
		t.Fatalf("the graph keeps %+v", spec)
	}
	a.hist.Undo(a.doc)
	if len(pageItems(a)) != 0 {
		t.Fatal("one undo should take the whole graph away")
	}
}

// Mistakes are shown in the dialog in words, and nothing is inserted.
func TestGraphMistakes(t *testing.T) {
	a, gtx := graphApp()
	a.openGraphDialog(gtx)
	s := &a.graphUI
	for _, c := range []struct{ f, from, to, want string }{
		{"sin(x", "-10", "10", "missing"},
		{"", "-10", "10", "formula"},
		{"x", "10", "-10", "smaller"},
		{"x", "abc", "10", "x from"},
		{"x", "x", "10", "number"},
	} {
		s.formulas.SetText(c.f)
		s.xFrom.SetText(c.from)
		s.xTo.SetText(c.to)
		a.saveGraph()
		if !s.on || !strings.Contains(strings.ToLower(s.problem), c.want) {
			t.Errorf("%q from %q to %q: problem %q, want something about %q", c.f, c.from, c.to, s.problem, c.want)
		}
	}
	if len(pageItems(a)) != 0 {
		t.Fatal("a broken graph was inserted")
	}
	// One bad line among good ones: the good ones are drawn, and it says which.
	s.formulas.SetText("sin(x)\nfoo(x)")
	s.xFrom.SetText("-10")
	s.xTo.SetText("10")
	if items, issue := a.buildGraph(); len(items) == 0 || !strings.Contains(issue, "foo") {
		t.Fatalf("issue %q with %d items", issue, len(items))
	}
}

// Edit graph opens with the graph's own formulas and puts the changed
// graph in the same place, the same size.
func TestEditGraph(t *testing.T) {
	a, gtx := graphApp()
	a.openGraphDialog(gtx)
	a.graphUI.formulas.SetText("sin(x)")
	a.saveGraph()
	before, _ := a.cv.SelectionBox()

	a.openGraphDialog(gtx) // with the graph selected: editing it
	s := &a.graphUI
	if !s.editing || s.formulas.Text() != "sin(x)" || s.xFrom.Text() != "-10" {
		t.Fatalf("editing opened with %q from %q", s.formulas.Text(), s.xFrom.Text())
	}
	s.formulas.SetText("cos(x)\nx/5")
	a.saveGraph()
	spec, _ := plot.DecodeSpec(a.cv.SelectionAttr(plot.SpecAttr))
	if len(spec.Formulas) != 2 || spec.Formulas[0] != "cos(x)" {
		t.Fatalf("after editing the graph keeps %+v", spec)
	}
	after, _ := a.cv.SelectionBox()
	near := func(p, q float32) bool { return p-q < 12 && q-p < 12 }
	if !near(before.Min.X, after.Min.X) || !near(before.Max.X, after.Max.X) || !near(before.Min.Y, after.Min.Y) || !near(before.Max.Y, after.Max.Y) {
		t.Fatalf("the edited graph moved: %v → %v", before, after)
	}
	g := document.GroupOf(pageItems(a)[0])
	for _, it := range pageItems(a) {
		if document.GroupOf(it) != g {
			t.Fatal("old and new graph items mixed on the page")
		}
	}
	a.hist.Undo(a.doc) // back to the sine graph, in one step
	old, _ := plot.DecodeSpec(graphSpecOn(pageItems(a)))
	if len(old.Formulas) != 1 || old.Formulas[0] != "sin(x)" {
		t.Fatalf("undo gave %+v", old)
	}
}

func graphSpecOn(items []document.Item) string {
	for _, it := range items {
		if s, ok := it.(*document.Stroke); ok {
			for _, x := range s.Extra {
				if x.Name.Local == plot.SpecAttr {
					return x.Value
				}
			}
		}
	}
	return ""
}

func TestGraphShortcutAndMenu(t *testing.T) {
	if keyOf(actGraph) != kb(kShift, "G") || scopeOf(actGraph) != inNotebook {
		t.Fatal("⇧G should open Graph in a notebook")
	}
	found := false
	for _, m := range menus(menuState{}, false) {
		for _, it := range m.Items {
			found = found || it.ID == "act:"+string(actGraph)
		}
	}
	if !found {
		t.Fatal("Graph… isn't in the menus")
	}
}

// A 3D graph goes in at the angle it was turned to; Edit graph opens it
// on the 3D tab at that angle, and switching tabs keeps each tab's text.
func TestGraph3D(t *testing.T) {
	a, gtx := graphApp()
	a.openGraphDialog(gtx)
	s := &a.graphUI
	s.formulas.SetText("sin(x)\nx = 2")
	a.setGraphMode(true)
	if !s.dim3 || s.formulas.Text() != "z = sin(x)cos(y)" {
		t.Fatalf("the 3D tab opened with %q", s.formulas.Text())
	}
	a.setGraphMode(false)
	if s.formulas.Text() != "sin(x)\nx = 2" {
		t.Fatalf("back on 2D the text is %q", s.formulas.Text())
	}
	a.setGraphMode(true)
	s.formulas.SetText("x^2 + y^2\n(cos t, sin t, t)")
	s.az, s.el = -70, 50 // as if dragged
	if !a.hasCurve() {
		t.Fatal("a curve in t should show t's range")
	}
	a.saveGraph()
	if s.on || s.problem != "" {
		t.Fatalf("not inserted: %q", s.problem)
	}
	// One picture on the page, the graph's size, not a thousand tiles.
	items := pageItems(a)
	if len(items) != 1 {
		t.Fatalf("a 3D graph went in as %d items, want 1 picture", len(items))
	}
	pic, ok := items[0].(*document.RawElement)
	if !ok || pic.Name != "image" || pic.Image() == nil {
		t.Fatalf("a 3D graph went in as %T, not a picture", items[0])
	}
	if b := pic.Image().Bounds(); b.Dx() != plot.Width*graphPictureScale || b.Dy() != plot.Height3D*graphPictureScale {
		t.Fatalf("the picture is %v px", b.Size())
	}
	if box, _ := document.ItemBounds(pic); box.Max.X-box.Min.X != plot.Width || box.Max.Y-box.Min.Y != plot.Height3D {
		t.Fatalf("the picture is %v on the page", box)
	}
	spec, ok := plot.DecodeSpec(a.cv.SelectionAttr(plot.SpecAttr))
	if !ok || spec.Dim != 3 || spec.Az != -70 || spec.El != 50 || spec.TMax < 6.28 || spec.TMax > 6.29 {
		t.Fatalf("kept %+v", spec)
	}
	a.openGraphDialog(gtx) // edit it
	if !s.editing || !s.dim3 || s.az != -70 || s.el != 50 || s.formulas.Text() != "x^2 + y^2\n(cos t, sin t, t)" {
		t.Fatalf("editing opened: 3D %v at %v/%v with %q", s.dim3, s.az, s.el, s.formulas.Text())
	}
	s.resetView.Click()
	a.graphClicks(gtx)
	if s.az != plot.DefaultAz || s.el != plot.DefaultEl {
		t.Fatalf("Reset view gave %v/%v", s.az, s.el)
	}
	s.formulas.SetText("x + y")
	a.saveGraph() // the edited picture takes the old one's place
	if items := pageItems(a); len(items) != 1 {
		t.Fatalf("after editing there are %d items", len(items))
	}
	if spec, _ := plot.DecodeSpec(a.cv.SelectionAttr(plot.SpecAttr)); spec.Formulas[0] != "x + y" {
		t.Fatalf("the edited picture keeps %+v", spec)
	}
}

// The 2D and 3D buttons work when clicked for real: a click goes to the
// button itself, not a copy of it.
func TestGraphTabsClick(t *testing.T) {
	a, gtx := graphApp()
	a.openGraphDialog(gtx)
	s := &a.graphUI
	var r gioinput.Router
	now := time.Now()
	frame := func(evs ...pointer.Event) {
		for _, e := range evs {
			r.Queue(e)
		}
		var ops op.Ops
		now = now.Add(20 * time.Millisecond)
		g := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now,
			Constraints: layout.Exact(image.Pt(1200, 900)), Source: r.Source()}
		a.graphClicks(g)
		a.graphBody(g)
		r.Frame(&ops)
	}
	frame()
	// The tabs are at the dialog's top right: try down from the top, on
	// the 3D button's side, until a click lands on it.
	x := float32((1200+560)/2 - 50)
	for y := float32(0); y < 300 && !s.dim3 && s.on; y += 4 {
		p := f32.Pt(x, y)
		frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p})
		frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		frame()
	}
	if !s.dim3 || !s.on {
		t.Fatalf("clicking 3D didn't switch (3D %v, open %v)", s.dim3, s.on)
	}
}

// Dragging the 3D preview turns the graph: sideways round, up and down
// tilts, and the tilt stops short of straight over the top.
func TestGraphDragTurns(t *testing.T) {
	a, gtx := graphApp()
	a.openGraphDialog(gtx)
	a.setGraphMode(true)
	s := &a.graphUI
	var r gioinput.Router
	frame := func(evs ...pointer.Event) {
		for _, e := range evs {
			r.Queue(e)
		}
		var ops op.Ops
		g := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
			Constraints: layout.Constraints{Max: image.Pt(500, 400)}, Source: r.Source()}
		s.preview, s.issue = a.buildGraph()
		a.graphPreview(g)
		r.Frame(&ops)
	}
	frame()
	az0, el0 := s.az, s.el
	at := func(x, y float32) f32.Point { return f32.Pt(x, y) }
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(200, 150)})
	frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(250, 170)})
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(250, 170)})
	if s.az == az0 || s.el <= el0 {
		t.Fatalf("dragging right and down: %v/%v → %v/%v", az0, el0, s.az, s.el)
	}
	frame(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 2, Position: at(200, 50)}) // a finger, far down
	frame(pointer.Event{Kind: pointer.Move, Source: pointer.Touch, PointerID: 2, Position: at(200, 390)})
	frame(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 2, Position: at(200, 390)})
	if s.el > 89 {
		t.Fatalf("tilted over the top: %v", s.el)
	}
}

// Edit graph on a graph's selection bar opens the dialog, for 2D and 3D
// graphs, in a frame run in the app's real order: clicks handled, then
// the page and its bar drawn, then the dialog.
func TestEditGraphButton(t *testing.T) {
	for _, dim3 := range []bool{false, true} {
		a, gtx := graphApp()
		a.openGraphDialog(gtx)
		a.setGraphMode(dim3)
		a.saveGraph()
		if a.graphUI.on || a.cv.SelectionAttr(plot.SpecAttr) == "" {
			t.Fatal("the graph should be on the page, selected")
		}
		frame := func() {
			var ops op.Ops
			g := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
				Constraints: layout.Exact(image.Pt(1200, 900))}
			a.handleClicks(g)
			a.canvasArea(g) // draws the bar with Edit graph on it
			a.graphDialog(g)
		}
		frame()
		a.graphUI.edit.Click()
		frame()
		if !a.graphUI.on || !a.graphUI.editing || a.graphUI.dim3 != dim3 {
			t.Fatalf("3D %v: Edit graph didn't open the graph (open %v, editing %v)", dim3, a.graphUI.on, a.graphUI.editing)
		}
	}
}
