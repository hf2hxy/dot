package plot

import (
	"encoding/xml"
	"errors"
	"fmt"
	"image/color"
	"math"
	"sort"
	"strings"

	"gioui.org/f32"

	"dot/internal/document"
)

// 3D graphs: surfaces z = f(x, y), upright planes x = c or y = c, and
// curves (x(t), y(t), z(t)), seen from Az degrees round and El degrees
// up, drawn as flat ink. Surfaces are a shaded mesh of small tiles, the
// nearer drawn over the farther (a painter's sort), so they hide what's
// behind them and cross each other correctly; a curve is cut into short
// pieces sorted with the tiles, so it goes behind and in front of them.

// DefaultAz and DefaultEl are the angle a new 3D graph is seen from.
const DefaultAz, DefaultEl = 35, 25

// Height3D is a new 3D graph's height on the page, in pt (it's as wide
// as a flat one): a box seen at an angle needs a little more room.
const Height3D = 260

const (
	mesh       = 22  // tiles across each surface
	curveSteps = 260 // pieces in each curve
	zHalf      = 0.8 // the box is a little flatter than a cube
)

type vec struct{ x, y, z float64 }

func (a vec) sub(b vec) vec       { return vec{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a vec) dot(b vec) float64   { return a.x*b.x + a.y*b.y + a.z*b.z }
func (a vec) cross(b vec) vec     { return vec{a.y*b.z - a.z*b.y, a.z*b.x - a.x*b.z, a.x*b.y - a.y*b.x} }
func (a vec) scale(k float64) vec { return vec{a.x * k, a.y * k, a.z * k} }
func (a vec) unit() vec {
	if l := math.Sqrt(a.dot(a)); l > 0 {
		return a.scale(1 / l)
	}
	return a
}

// camera turns the box's coordinates (-1…1) into the view's: x to the
// right, y up the page, z into it (bigger is farther).
type camera struct{ ca, sa, ce, se float64 }

func newCamera(az, el float64) camera {
	a, e := az*math.Pi/180, el*math.Pi/180
	return camera{math.Cos(a), math.Sin(a), math.Cos(e), math.Sin(e)}
}

func (c camera) view(p vec) vec {
	x1 := p.x*c.ca - p.y*c.sa
	y1 := p.x*c.sa + p.y*c.ca
	return vec{x1, y1*c.se + p.z*c.ce, y1*c.ce - p.z*c.se}
}

// facet is one thing to draw in depth order: a tile, or a piece of curve.
type facet struct {
	depth float64
	pts   []vec // in view coordinates
	fill  color.NRGBA
	line  color.NRGBA
	width float32
	curve int // which curve a piece belongs to (-1: a tile)
	step  int // and where along it
}

func build3D(spec Spec, w, h float32, st Style) (items []document.Item, problems []string, err error) {
	for _, r := range [][2]float64{{spec.XMin, spec.XMax}, {spec.YMin, spec.YMax}} {
		if !(r[0] < r[1]) || isBad(r[0]) || isBad(r[1]) {
			return nil, nil, errors.New("x and y each have to go from a smaller number to a bigger one")
		}
	}
	if !spec.AutoZ && (!(spec.ZMin < spec.ZMax) || isBad(spec.ZMin) || isBad(spec.ZMax)) {
		return nil, nil, errors.New("z has to go from a smaller number to a bigger one")
	}
	t0, t1 := spec.tRange()

	// Read every formula, and work out the heights to fit z to.
	type shape struct {
		label  string
		height Fn   // z = f(x, y)
		upAxis byte // 'x' or 'y': the upright plane x = at or y = at
		at     float64
		curve  [3]Fn // (x(t), y(t), z(t))
		isCurv bool
	}
	var shapes []shape
	var zs []float64
	problems = make([]string, len(spec.Formulas))
	for i, src := range spec.Formulas {
		if strings.TrimSpace(src) == "" {
			continue
		}
		sh := shape{label: Label3D(src)}
		lhs := strings.ToLower(LHS(src))
		switch parts, isTuple := Tuple(RHS(src)); {
		case isTuple:
			if len(parts) != 3 {
				problems[i] = fmt.Sprintf("a curve in 3D has three parts, (x(t), y(t), z(t)); this has %d", len(parts))
				continue
			}
			for k := range 3 {
				if sh.curve[k], err = ParseIn(parts[k], "t"); err != nil {
					break
				}
			}
			if err != nil {
				problems[i], err = err.Error(), nil
				continue
			}
			sh.isCurv, sh.label = true, strings.TrimSpace(src)
			for k := range curveSteps + 1 {
				t := t0 + (t1-t0)*float64(k)/curveSteps
				if z := sh.curve[2](Vars{T: t}); !isBad(z) {
					zs = append(zs, z)
				}
			}
		case lhs == "x" || lhs == "y": // an upright plane
			f, err := ParseIn(RHS(src), "")
			if err != nil {
				problems[i] = err.Error()
				continue
			}
			sh.upAxis, sh.at = lhs[0], f(Vars{})
			lo, hi := spec.XMin, spec.XMax
			if lhs == "y" {
				lo, hi = spec.YMin, spec.YMax
			}
			if isBad(sh.at) || sh.at < lo || sh.at > hi {
				problems[i] = fmt.Sprintf("%s = %s is outside %s = %s to %s", lhs, label(sh.at, 0.01), lhs, label(lo, 0), label(hi, 0))
				continue
			}
			sh.label = lhs + " = " + strings.TrimSpace(RHS(src))
		default:
			f, err := ParseIn(RHS(src), "xy")
			if err != nil {
				problems[i] = err.Error()
				continue
			}
			sh.height = f
			n := 0
			for gi := range mesh + 1 {
				for gj := range mesh + 1 {
					x := spec.XMin + (spec.XMax-spec.XMin)*float64(gi)/mesh
					y := spec.YMin + (spec.YMax-spec.YMin)*float64(gj)/mesh
					if z := f(Vars{X: x, Y: y}); !isBad(z) {
						zs, n = append(zs, z), n+1
					}
				}
			}
			if n == 0 {
				problems[i] = "nothing to draw over these x and y"
				continue
			}
		}
		shapes = append(shapes, sh)
	}
	if len(shapes) == 0 {
		for _, p := range problems {
			if p != "" {
				return nil, problems, errors.New(p)
			}
		}
		return nil, problems, errors.New("type a surface like sin(x)cos(y), or a curve like (cos t, sin t, t)")
	}
	zlo, zhi := spec.ZMin, spec.ZMax
	if spec.AutoZ {
		if len(zs) == 0 {
			zs = []float64{-1, 1}
		}
		zlo, zhi = autoRange(zs)
		zstep := niceStep(zhi-zlo, 4)
		zlo, zhi = math.Floor(zlo/zstep)*zstep, math.Ceil(zhi/zstep)*zstep
	}

	// Into the box (-1…1, z ±zHalf), and into view.
	norm := func(x, y, z float64) vec {
		return vec{2*(x-spec.XMin)/(spec.XMax-spec.XMin) - 1, 2*(y-spec.YMin)/(spec.YMax-spec.YMin) - 1,
			zHalf * (2*(z-zlo)/(zhi-zlo) - 1)}
	}
	el := math.Max(-89, math.Min(89, spec.El))
	cam := newCamera(spec.Az, el)
	light := vec{-0.35, 0.8, -0.5}.unit() // from up, left and in front, wherever the graph is turned
	shade := func(c color.NRGBA, b float64) color.NRGBA {
		dark, light := mixRGB(c, color.NRGBA{0, 0, 0, 0xff}, 0.5), mixRGB(c, color.NRGBA{0xff, 0xff, 0xff, 0xff}, 0.3)
		return mixRGB(dark, light, float32(b))
	}

	// The tiles and curve pieces.
	var facets []facet
	clampZ := func(z float64) float64 { return math.Max(zlo, math.Min(zhi, z)) }
	for si, sh := range shapes {
		col := st.Curves[si%len(st.Curves)]
		if sh.isCurv {
			var prev vec
			have := false
			for k := range curveSteps + 1 {
				t := t0 + (t1-t0)*float64(k)/curveSteps
				x, y, z := sh.curve[0](Vars{T: t}), sh.curve[1](Vars{T: t}), sh.curve[2](Vars{T: t})
				if isBad(x) || isBad(y) || isBad(z) || x < spec.XMin || x > spec.XMax || y < spec.YMin || y > spec.YMax || z < zlo || z > zhi {
					have = false
					continue
				}
				p := cam.view(norm(x, y, z))
				if have {
					facets = append(facets, facet{depth: (prev.z + p.z) / 2, pts: []vec{prev, p}, line: col, width: 1.6, curve: si, step: k})
				}
				prev, have = p, true
			}
			continue
		}
		// A surface: z = f(x, y), or an upright plane. corner is one grid
		// point: where it is, whether it's inside the box's height, and
		// whether it exists at all (sqrt of a negative doesn't).
		corner := func(i, j float64) (p vec, in, ok bool) {
			u, v := i/mesh, j/mesh
			x := spec.XMin + (spec.XMax-spec.XMin)*u
			y := spec.YMin + (spec.YMax-spec.YMin)*v
			switch sh.upAxis {
			case 'x':
				return norm(sh.at, y, zlo+(zhi-zlo)*u), true, true
			case 'y':
				return norm(x, sh.at, zlo+(zhi-zlo)*v), true, true
			}
			z := sh.height(Vars{X: x, Y: y})
			if isBad(z) {
				return vec{}, false, false
			}
			slack := (zhi - zlo) * 1e-9
			return norm(x, y, clampZ(z)), z >= zlo-slack && z <= zhi+slack, true
		}
		for i := range mesh {
			for j := range mesh {
				var c [4]vec
				var exists [4]bool
				grid := [4][2]float64{{float64(i), float64(j)}, {float64(i + 1), float64(j)}, {float64(i + 1), float64(j + 1)}, {float64(i), float64(j + 1)}}
				inside, missing := 0, 0
				for k, ij := range grid {
					p, in, ok := corner(ij[0], ij[1])
					c[k], exists[k] = p, ok
					if in {
						inside++
					}
					if !ok {
						missing++
					}
				}
				if missing == 4 || inside == 0 { // a hole, or wholly above or below the box
					continue
				}
				// At the rim of a surface that stops (√(9 − x² − y²) at its
				// edge), the tile is cut to the part that exists: round its
				// sides, adding where the surface ends on each, so the rim
				// is smooth, not a staircase.
				var outline []vec
				for k := range 4 {
					nb := (k + 1) % 4
					if exists[k] {
						outline = append(outline, c[k])
					}
					if exists[k] != exists[nb] {
						good, bad := grid[k], grid[nb]
						if !exists[k] {
							good, bad = bad, good
						}
						for range 12 {
							mid := [2]float64{(good[0] + bad[0]) / 2, (good[1] + bad[1]) / 2}
							if _, _, ok := corner(mid[0], mid[1]); ok {
								good = mid
							} else {
								bad = mid
							}
						}
						p, _, _ := corner(good[0], good[1])
						outline = append(outline, p)
					}
				}
				if len(outline) < 3 {
					continue
				}
				if missing > 0 { // shade the cut tile like the whole one would be
					for k := range 4 {
						if !exists[k] {
							c[k] = outline[0]
						}
					}
				}
				n := c[2].sub(c[0]).cross(c[3].sub(c[1])).unit()
				b := math.Abs(cam.view(n).dot(light))
				var pts []vec
				depth := 0.0
				for _, p := range outline {
					v := cam.view(p)
					pts, depth = append(pts, v), depth+v.z/float64(len(outline))
				}
				fill := shade(col, b)
				facets = append(facets, facet{depth: depth, pts: pts, fill: fill, line: mixRGB(fill, color.NRGBA{0, 0, 0, 0xff}, 0.25), width: 0.25, curve: -1})
			}
		}
	}
	sort.SliceStable(facets, func(i, j int) bool { return facets[i].depth > facets[j].depth }) // far first

	// The frame: the floor and the two back walls, with their grids.
	back := func(axis int) float64 { // the side of the box that's farther away
		var a, b vec
		if axis == 0 {
			a, b = vec{1, 0, 0}, vec{-1, 0, 0}
		} else {
			a, b = vec{0, 1, 0}, vec{0, -1, 0}
		}
		if cam.view(a).z > cam.view(b).z {
			return 1
		}
		return -1
	}
	bx, by := back(0), back(1)
	floor := -zHalf
	if el < 0 {
		floor = zHalf // seen from below: the lid instead
	}
	xstep, ystep := niceStep(spec.XMax-spec.XMin, 4), niceStep(spec.YMax-spec.YMin, 4)
	zstep := niceStep(zhi-zlo, 4)
	xt, yt, zt := ticks(spec.XMin, spec.XMax, xstep), ticks(spec.YMin, spec.YMax, ystep), ticks(zlo, zhi, zstep)
	nx := func(x float64) float64 { return norm(x, spec.YMin, zlo).x }
	ny := func(y float64) float64 { return norm(spec.XMin, y, zlo).y }
	nz := func(z float64) float64 { return norm(spec.XMin, spec.YMin, z).z }

	type seg3 struct {
		a, b  vec
		col   color.NRGBA
		width float32
	}
	var panes [][]vec
	var gridLines []seg3
	panes = append(panes, []vec{{-1, -1, floor}, {1, -1, floor}, {1, 1, floor}, {-1, 1, floor}},
		[]vec{{bx, -1, -zHalf}, {bx, 1, -zHalf}, {bx, 1, zHalf}, {bx, -1, zHalf}},
		[]vec{{-1, by, -zHalf}, {1, by, -zHalf}, {1, by, zHalf}, {-1, by, zHalf}})
	for _, x := range xt {
		gridLines = append(gridLines, seg3{vec{nx(x), -1, floor}, vec{nx(x), 1, floor}, st.Grid, 0.35},
			seg3{vec{nx(x), by, -zHalf}, vec{nx(x), by, zHalf}, st.Grid, 0.35})
	}
	for _, y := range yt {
		gridLines = append(gridLines, seg3{vec{-1, ny(y), floor}, vec{1, ny(y), floor}, st.Grid, 0.35},
			seg3{vec{bx, ny(y), -zHalf}, vec{bx, ny(y), zHalf}, st.Grid, 0.35})
	}
	for _, z := range zt {
		gridLines = append(gridLines, seg3{vec{bx, -1, nz(z)}, vec{bx, 1, nz(z)}, st.Grid, 0.35},
			seg3{vec{-1, by, nz(z)}, vec{1, by, nz(z)}, st.Grid, 0.35})
	}
	// The three numbered edges: x and y along the floor's near sides, z up
	// the back wall's near corner.
	edges := []seg3{
		{vec{-1, -by, floor}, vec{1, -by, floor}, st.Ink, 0.8},
		{vec{-bx, -1, floor}, vec{-bx, 1, floor}, st.Ink, 0.8},
		{vec{bx, -by, -zHalf}, vec{bx, -by, zHalf}, st.Ink, 0.8},
	}
	type tag struct {
		at   vec
		text string
		size float32
	}
	var tags []tag
	const out = 0.2
	for _, x := range xt {
		tags = append(tags, tag{vec{nx(x), -by * (1 + out), floor}, label(x, xstep), 7})
	}
	for _, y := range yt {
		tags = append(tags, tag{vec{-bx * (1 + out), ny(y), floor}, label(y, ystep), 7})
	}
	for _, z := range zt {
		tags = append(tags, tag{vec{bx * (1 + out), -by * (1 + out*0.5), nz(z)}, label(z, zstep), 7})
	}
	tags = append(tags, tag{vec{0, -by * (1 + 2.6*out), floor}, "x", 9}, tag{vec{-bx * (1 + 2.6*out), 0, floor}, "y", 9},
		tag{vec{bx * (1 + out), -by * (1 + out*0.5), zHalf + 0.42}, "z", 9})

	// Fit it all into the w × h box, leaving room for the legend at the top.
	minX, maxX, minY, maxY := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	grow := func(v vec) {
		minX, maxX, minY, maxY = math.Min(minX, v.x), math.Max(maxX, v.x), math.Min(minY, v.y), math.Max(maxY, v.y)
	}
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			for _, sz := range []float64{-zHalf, zHalf} {
				grow(cam.view(vec{sx, sy, sz}))
			}
		}
	}
	for _, t := range tags {
		grow(cam.view(t.at))
	}
	const pad, legendRoom = 10, 14
	k := math.Min((float64(w)-2*pad)/(maxX-minX), (float64(h)-2*pad-legendRoom)/(maxY-minY))
	ox := (float64(w) - (maxX-minX)*k) / 2
	oy := pad + legendRoom + (float64(h)-2*pad-legendRoom-(maxY-minY)*k)/2
	screen := func(v vec) f32.Point { return f32.Pt(float32(ox+(v.x-minX)*k), float32(oy+(maxY-v.y)*k)) }
	poly := func(vs []vec, closed bool) []f32.Point {
		pts := make([]f32.Point, 0, len(vs)+1)
		for _, v := range vs {
			pts = append(pts, screen(v))
		}
		if closed {
			pts = append(pts, pts[0])
		}
		return pts
	}

	// Paper (which keeps the spec), panes, grid, edges, the sorted
	// tiles and curves, then the numbers and legend on top.
	paperRect := &document.Stroke{Tool: document.ToolPen, Color: st.Grid, Width: 0.5, Fill: st.Paper,
		Points: []f32.Point{{}, {X: w}, {X: w, Y: h}, {Y: h}, {}}}
	paperRect.Extra = []xml.Attr{{Name: xml.Name{Local: SpecAttr}, Value: spec.Encode()}}
	items = append(items, paperRect)
	paneFill := mixRGB(st.Paper, st.Grid, 0.35)
	for _, p := range panes {
		vs := make([]vec, len(p))
		for i, q := range p {
			vs[i] = cam.view(q)
		}
		items = append(items, &document.Stroke{Tool: document.ToolPen, Color: st.Grid, Width: 0.4, Fill: paneFill, Points: poly(vs, true)})
	}
	for _, l := range append(gridLines, edges...) {
		items = append(items, &document.Stroke{Tool: document.ToolPen, Color: l.col, Width: l.width,
			Points: []f32.Point{screen(cam.view(l.a)), screen(cam.view(l.b))}})
	}
	for i := 0; i < len(facets); i++ {
		f := facets[i]
		if f.curve < 0 {
			items = append(items, &document.Stroke{Tool: document.ToolPen, Color: f.line, Width: f.width, Fill: f.fill, Points: poly(f.pts, true)})
			continue
		}
		// Pieces of one curve that follow each other in depth order and
		// along the curve are drawn as one line.
		pts := poly(f.pts, false)
		for i+1 < len(facets) && facets[i+1].curve == f.curve && facets[i+1].step == f.step+1 {
			i++
			f = facets[i]
			pts = append(pts, screen(f.pts[1]))
		}
		items = append(items, &document.Stroke{Tool: document.ToolPen, Color: f.line, Width: f.width, Points: pts})
	}
	width := func(s string, size float32) float32 { return float32(len(s)) * size * 0.56 }
	for _, t := range tags {
		p := screen(cam.view(t.at))
		items = append(items, document.NewText(f32.Pt(p.X-width(t.text, t.size)/2, p.Y-t.size*0.65), t.size, st.Ink, t.text))
	}
	var labels []string
	for _, sh := range shapes {
		labels = append(labels, sh.label)
	}
	items = append(items, legendItems(labels, st)...)
	return items, problems, nil
}

// Label3D is a 3D formula as the legend shows it: "z = …" for a surface.
func Label3D(src string) string {
	s := Label(src)
	if strings.HasPrefix(s, "y = ") && LHS(src) == "" {
		s = "z = " + s[4:]
	}
	return s
}

// mixRGB moves a towards b by k, keeping it solid.
func mixRGB(a, b color.NRGBA, k float32) color.NRGBA {
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*k) }
	return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 0xff}
}
