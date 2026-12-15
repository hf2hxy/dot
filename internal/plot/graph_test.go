package plot

import (
	"math"
	"strings"
	"testing"

	"dot/internal/document"
)

func strokesOf(items []document.Item, width float32) []*document.Stroke {
	var out []*document.Stroke
	for _, it := range items {
		if s, ok := it.(*document.Stroke); ok && s.Width == width {
			out = append(out, s)
		}
	}
	return out
}

func textsOf(items []document.Item) []string {
	var out []string
	for _, it := range items {
		if r, ok := it.(*document.RawElement); ok && r.Name == "text" {
			out = append(out, r.Text())
		}
	}
	return out
}

// A graph is grid, axes, numbers, curves and a legend, all inside its
// box, with its spec kept on it to edit later.
func TestBuildGraph(t *testing.T) {
	spec := Spec{Formulas: []string{"y = sin(x)", "x/4"}, XMin: -2 * math.Pi, XMax: 2 * math.Pi, AutoY: true}
	items, problems, err := Build(spec, Width, Height, StyleFor(document.White))
	if err != nil || problems[0] != "" || problems[1] != "" {
		t.Fatal(err, problems)
	}
	curves := strokesOf(items, 1.6)
	if len(curves) != 2 {
		t.Fatalf("%d curve strokes, want 2", len(curves))
	}
	if curves[0].Color == curves[1].Color {
		t.Fatal("two curves in one colour")
	}
	for _, c := range curves {
		for _, p := range c.Points {
			if p.X < -0.01 || p.X > Width+0.01 || p.Y < -0.01 || p.Y > Height+0.01 {
				t.Fatalf("a curve point %v is outside the box", p)
			}
		}
	}
	texts := strings.Join(textsOf(items), "|")
	for _, want := range []string{"y = sin(x)", "y = x/4", "|x|", "|y|", "|0|"} { // the legend, the axes' names, 0
		if !strings.Contains("|"+texts+"|", want) {
			t.Errorf("no %q in the labels: %s", want, texts)
		}
	}
	found := false
	for _, s := range strokesOf(items, 0.9) {
		for _, a := range s.Extra {
			if a.Name.Local == SpecAttr {
				got, ok := DecodeSpec(a.Value)
				found = ok && got.Formulas[1] == "x/4" && got.XMax == spec.XMax && got.AutoY
			}
		}
	}
	if !found {
		t.Fatal("the spec isn't kept with the graph")
	}
}

// tan(x) is cut at each asymptote instead of drawn straight down it.
func TestTanBreaks(t *testing.T) {
	items, _, err := Build(Spec{Formulas: []string{"tan(x)"}, XMin: -5, XMax: 5, AutoY: true}, Width, Height, StyleFor(document.White))
	if err != nil {
		t.Fatal(err)
	}
	curves := strokesOf(items, 1.6)
	if len(curves) < 4 { // asymptotes at ±π/2, ±3π/2: four or more branches
		t.Fatalf("tan(x) drawn in %d pieces", len(curves))
	}
	for _, c := range curves {
		for i := 1; i < len(c.Points); i++ {
			a, b := c.Points[i-1], c.Points[i]
			if math.Abs(float64(b.Y-a.Y)) > Height*0.9 && math.Abs(float64(b.X-a.X)) < 2 {
				t.Fatalf("a line straight down an asymptote at x = %v", a.X)
			}
		}
	}
}

// A steep line that crosses the whole box between two samples is still
// drawn; a formula with nothing in range says so; the others still draw.
func TestBuildEdges(t *testing.T) {
	items, _, err := Build(Spec{Formulas: []string{"10000x"}, XMin: -1, XMax: 1, YMin: -5, YMax: 5}, Width, Height, StyleFor(document.Black))
	if err != nil {
		t.Fatal(err)
	}
	if steep := strokesOf(items, 1.6); len(steep) != 1 || steep[0].Points[0].Y < Height-0.01 || steep[0].Points[len(steep[0].Points)-1].Y > 0.01 {
		t.Fatal("the steep line should run from the bottom edge to the top")
	}
	_, problems, err := Build(Spec{Formulas: []string{"x", "sqrt(x)", "oops("}, XMin: -10, XMax: -1, AutoY: true}, Width, Height, StyleFor(document.Black))
	if err != nil {
		t.Fatal(err)
	}
	if problems[0] != "" || !strings.Contains(problems[1], "nothing to draw") || problems[2] == "" {
		t.Fatalf("problems %q", problems)
	}
	if _, _, err := Build(Spec{Formulas: []string{"x"}, XMin: 3, XMax: 1, AutoY: true}, Width, Height, StyleFor(document.White)); err == nil {
		t.Fatal("a backwards x range")
	}
	if _, _, err := Build(Spec{Formulas: []string{"x"}, XMin: 0, XMax: 1, YMin: 2, YMax: 2}, Width, Height, StyleFor(document.White)); err == nil {
		t.Fatal("an empty y range")
	}
	if _, _, err := Build(Spec{Formulas: []string{"", "sin("}, XMin: 0, XMax: 1, AutoY: true}, Width, Height, StyleFor(document.White)); err == nil {
		t.Fatal("a graph with nothing to draw")
	}
	if _, _, err := Build(Spec{Formulas: []string{"5"}, XMin: 0, XMax: 1, AutoY: true}, Width, Height, StyleFor(document.White)); err != nil {
		t.Fatalf("a flat line: %v", err)
	}
}

func TestRangesAndLabels(t *testing.T) {
	if lo, hi := autoRange([]float64{2, 3, 10}); lo != 0 || hi <= 10 {
		t.Fatalf("2…10 shows %v…%v: should reach down to 0 and leave room above", lo, hi)
	}
	for span, want := range map[float64]float64{10: 2, 1: 0.2, 100: 20, 7: 1, 0.03: 0.005} {
		if got := niceStep(span, 6); math.Abs(got-want) > 1e-12 {
			t.Errorf("niceStep(%v) = %v, want %v", span, got, want)
		}
	}
	if got := ticks(-1, 1, 0.5); len(got) != 5 || got[0] != -1 || got[4] != 1 {
		t.Fatalf("ticks %v", got)
	}
	for _, c := range []struct {
		v, step float64
		want    string
	}{{2, 1, "2"}, {0.5, 0.5, "0.5"}, {-0.0000001, 0.2, "0"}, {1.25, 0.05, "1.25"}, {-3, 1, "-3"}} {
		if got := label(c.v, c.step); got != c.want {
			t.Errorf("label(%v, %v) = %q, want %q", c.v, c.step, got, c.want)
		}
	}
	for src, want := range map[string]string{"sin(x)": "y = sin(x)", "f(x) =   x": "f(x) = x", "x^2 - 3": "y = x² - 3",
		"2*pi*x^3": "y = 2·π·x³", "x^23": "y = x^23", "sqrt(x)": "y = √(x)"} {
		if got := Label(src); got != want {
			t.Errorf("Label(%q) = %q, want %q", src, got, want)
		}
	}
	if _, ok := DecodeSpec("not json"); ok {
		t.Fatal("junk read as a spec")
	}
}
