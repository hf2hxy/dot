package plot

import (
	"math"
	"strings"
	"testing"

	"dot/internal/document"
)

func spec3(formulas ...string) Spec {
	return Spec{Dim: 3, Formulas: formulas, XMin: -3, XMax: 3, YMin: -3, YMax: 3, AutoZ: true, Az: DefaultAz, El: DefaultEl}
}

// tiles counts a 3D graph's shaded tiles.
func tiles(items []document.Item) (n int) {
	for _, it := range items {
		if s, ok := it.(*document.Stroke); ok && s.Fill.A == 0xff && s.Width == 0.25 {
			n++
		}
	}
	return n
}

// A surface is a mesh of shaded tiles inside the graph's box, with the
// spec (angle included) kept on the graph.
func TestBuild3DSurface(t *testing.T) {
	sp := spec3("z = sin(x)cos(y)")
	sp.Az, sp.El = -50, 40
	items, problems, err := Build(sp, Width, Height3D, StyleFor(document.White))
	if err != nil || problems[0] != "" {
		t.Fatal(err, problems)
	}
	if n := tiles(items); n < mesh*mesh*9/10 {
		t.Fatalf("%d tiles, want about %d", n, mesh*mesh)
	}
	for _, it := range items {
		s, ok := it.(*document.Stroke)
		if !ok {
			continue
		}
		for _, p := range s.Points {
			if p.X < -0.01 || p.X > Width+0.01 || p.Y < -0.01 || p.Y > Height3D+0.01 {
				t.Fatalf("a point %v is outside the graph", p)
			}
		}
	}
	got, ok := DecodeSpec(graphSpecOf(items))
	if !ok || got.Dim != 3 || got.Az != -50 || got.El != 40 || got.Formulas[0] != "z = sin(x)cos(y)" {
		t.Fatalf("kept %+v", got)
	}
	texts := strings.Join(textsOf(items), "|")
	for _, want := range []string{"|x|", "|y|", "|z|", "z = sin(x)cos(y)"} {
		if !strings.Contains("|"+texts+"|", want) {
			t.Errorf("no %q in %s", want, texts)
		}
	}
}

func graphSpecOf(items []document.Item) string {
	for _, it := range items {
		if s, ok := it.(*document.Stroke); ok {
			for _, a := range s.Extra {
				if a.Name.Local == SpecAttr {
					return a.Value
				}
			}
		}
	}
	return ""
}

// The angle decides the picture: the same graph turned looks different.
func TestBuild3DAngle(t *testing.T) {
	a, _, _ := Build(spec3("x^2 + y^2"), Width, Height3D, StyleFor(document.White))
	sp := spec3("x^2 + y^2")
	sp.Az = 120
	b, _, _ := Build(sp, Width, Height3D, StyleFor(document.White))
	same := 0
	for i := range min(len(a), len(b)) {
		sa, ok1 := a[i].(*document.Stroke)
		sb, ok2 := b[i].(*document.Stroke)
		if ok1 && ok2 && len(sa.Points) > 0 && len(sb.Points) > 0 && sa.Points[0] == sb.Points[0] {
			same++
		}
	}
	if same > len(a)/4 {
		t.Fatalf("turning the graph changed little: %d of %d strokes the same", same, len(a))
	}
}

// Several things in one graph, each in its own colour: two surfaces,
// an upright plane and a curve.
func TestBuild3DMany(t *testing.T) {
	items, problems, err := Build(spec3("sin(x)cos(y)", "0.3", "x = 1", "(2cos t, 2sin t, t/4)"), Width, Height3D, StyleFor(document.White))
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range problems {
		if p != "" {
			t.Fatalf("formula %d: %s", i, p)
		}
	}
	st := StyleFor(document.White)
	seen := map[int]bool{}
	for _, it := range items {
		s, ok := it.(*document.Stroke)
		if !ok {
			continue
		}
		for k := 0; k < 4; k++ {
			c := st.Curves[k]
			if s.Color == c && s.Width == 1.6 { // the curve is drawn in its colour
				seen[k] = true
			}
			if s.Fill.A == 0xff && s.Width == 0.25 && near(s.Fill, c) {
				seen[k] = true
			}
		}
	}
	if len(seen) != 4 {
		t.Fatalf("only %d of the 4 shapes found in their own colours: %v", len(seen), seen)
	}
}

// near reports whether a shaded tile is a shade of colour c.
func near(a, c interface{ RGBA() (r, g, b, a uint32) }) bool {
	ar, ag, ab, _ := a.RGBA()
	cr, cg, cb, _ := c.RGBA()
	// Shading keeps the hue: the strongest channel stays the strongest.
	maxOf := func(r, g, b uint32) int {
		switch {
		case r >= g && r >= b:
			return 0
		case g >= b:
			return 1
		}
		return 2
	}
	return maxOf(ar, ag, ab) == maxOf(cr, cg, cb)
}

// A surface that stops (a hemisphere) has a smooth rim: its edge tiles
// are cut to the part that exists, not dropped.
func TestBuild3DRim(t *testing.T) {
	items, _, err := Build(spec3("sqrt(9 - x^2 - y^2)"), Width, Height3D, StyleFor(document.White))
	if err != nil {
		t.Fatal(err)
	}
	cut := 0
	for _, it := range items {
		if s, ok := it.(*document.Stroke); ok && s.Width == 0.25 && len(s.Points) != 5 {
			cut++ // not a four-cornered tile (closed: 5 points)
		}
	}
	if cut < 20 {
		t.Fatalf("only %d rim tiles cut to shape", cut)
	}
}

func TestBuild3DMistakes(t *testing.T) {
	_, problems, err := Build(spec3("x + y", "(t, t)", "x = 9", "z + 1", "foo"), Width, Height3D, StyleFor(document.White))
	if err != nil {
		t.Fatal(err)
	}
	if problems[0] != "" || !strings.Contains(problems[1], "three parts") || !strings.Contains(problems[2], "outside") ||
		problems[3] == "" || problems[4] == "" {
		t.Fatalf("problems %q", problems)
	}
	bad := spec3("x")
	bad.YMin, bad.YMax = 1, 1
	if _, _, err := Build(bad, Width, Height3D, StyleFor(document.White)); err == nil {
		t.Fatal("an empty y range")
	}
	if _, _, err := Build(spec3("sqrt(-1 - x^2)"), Width, Height3D, StyleFor(document.White)); err == nil {
		t.Fatal("a surface with nowhere to be")
	}
}

// The reader knows which letters each kind of formula may use.
func TestVariables(t *testing.T) {
	if f, err := ParseIn("x y + t", "xyt"); err != nil || f(Vars{X: 2, Y: 3, T: 1}) != 7 {
		t.Fatal("x, y and t together", err)
	}
	for _, c := range []struct{ src, vars, want string }{
		{"y + 1", "x", "2D graph"}, {"t", "xy", "surface"}, {"x", "t", "curve"}, {"x", "", "number"},
	} {
		if _, err := ParseIn(c.src, c.vars); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q with %q: %v", c.src, c.vars, err)
		}
	}
	if parts, ok := Tuple(" (cos t, sin(t), t/2) "); !ok || len(parts) != 3 || strings.TrimSpace(parts[1]) != "sin(t)" {
		t.Fatalf("Tuple: %q %v", parts, ok)
	}
	for _, s := range []string{"(x+1)(x-1)", "(x+1)", "x, y", "sin(x, y)"} {
		if _, ok := Tuple(s); ok {
			t.Errorf("%q read as a tuple", s)
		}
	}
	if LHS("f(x) = x^2") != "f(x)" || RHS("y = 2x") != " 2x" || LHS("2x") != "" {
		t.Fatal("LHS/RHS")
	}
	if math.Abs(newCamera(0, 0).view(vec{1, 0, 0}).x-1) > 1e-12 {
		t.Fatal("seen from the front, x goes right")
	}
}

// In 2D, x = 3 is a line straight up (not y = 3), and (x(t), y(t)) is a
// curve, cut where it leaves the box.
func TestBuild2DLinesAndCurves(t *testing.T) {
	items, problems, err := Build(Spec{Formulas: []string{"x = 3", "(6cos t, 6sin t)"}, XMin: -5, XMax: 5, YMin: -5, YMax: 5},
		Width, Height, StyleFor(document.White))
	if err != nil || problems[0] != "" || problems[1] != "" {
		t.Fatal(err, problems)
	}
	curves := strokesOf(items, 1.6)
	vertical := curves[0]
	if len(vertical.Points) != 2 || vertical.Points[0].X != vertical.Points[1].X || vertical.Points[0].Y == vertical.Points[1].Y {
		t.Fatalf("x = 3 drew %v", vertical.Points)
	}
	if want := float32(8) / 10 * Width; math.Abs(float64(vertical.Points[0].X-want)) > 0.01 {
		t.Fatalf("x = 3 is at %v, want %v", vertical.Points[0].X, want)
	}
	if len(curves) < 5 { // a circle of radius 6 in a 10-wide box: cut into 4 arcs (and the line)
		t.Fatalf("the clipped circle is in %d pieces", len(curves)-1)
	}
	for _, c := range curves[1:] {
		for _, p := range c.Points {
			if p.X < -0.01 || p.X > Width+0.01 || p.Y < -0.01 || p.Y > Height+0.01 {
				t.Fatalf("the circle leaves the box at %v", p)
			}
		}
	}
	if _, problems, _ := Build(Spec{Formulas: []string{"x", "x = 50", "(t, t, t)"}, XMin: -5, XMax: 5, AutoY: true}, Width, Height, StyleFor(document.White)); !strings.Contains(problems[1], "outside") || !strings.Contains(problems[2], "two parts") {
		t.Fatalf("problems %q", problems)
	}
}
