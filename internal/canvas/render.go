package canvas

import (
	"image"
	"image/color"
	"math"
	"sync"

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

// All drawing here is in page-local pt. Callers apply a zoom transform, so
// recorded ops stay valid at every zoom level (vector paths rescale on the GPU).

// DrawPage records paper, ruling, images, text and ink for p. Items in
// skip (a selection being dragged) are left out; the canvas draws them live.
func DrawPage(ops *op.Ops, p *document.Page, skip map[document.Item]bool) {
	DrawPageWith(ops, p, skip, Shaper())
}

// DrawPageWith draws with a given text shaper. A text.Shaper is not safe
// for concurrent use, so background renderers (thumbnails) pass their own.
func DrawPageWith(ops *op.Ops, p *document.Page, skip map[document.Item]bool, sh *text.Shaper) {
	DrawPageLOD(ops, p, skip, sh, 0)
}

// DrawPageLOD draws with a level of detail: stroke points closer than
// minSeg pt are merged. Pages shown small (zoomed out, thumbnails) don't
// need detail finer than a pixel, and skipping it saves memory and GPU.
func DrawPageLOD(ops *op.Ops, p *document.Page, skip map[document.Item]bool, sh *text.Shaper, minSeg float32) {
	under, over := p.SplitHighlights(func(it document.Item) bool { return skip[it] })
	draw := func(items []document.Item) {
		for _, it := range items {
			drawItem(ops, it, sh, minSeg, nil) // export/thumbnails: no eye-comfort veil
		}
	}
	DrawBackgroundUnder(ops, p, func(ops *op.Ops) { draw(under) })
	defer pushBox(ops, 0, 0, p.Width, p.Height).Pop()
	draw(over)
}

func DrawItem(ops *op.Ops, it document.Item) { drawItem(ops, it, Shaper(), 0, nil) }

// DrawBackground draws the paper: colour, ruling, PDF page or picture.
func DrawBackground(ops *op.Ops, p *document.Page) { DrawBackgroundUnder(ops, p, nil) }

// DrawBackgroundUnder draws the paper with under (highlighter ink) where
// it belongs: below a PDF page's printing, which is drawn as ink on clear
// (see inkOnClear) so the words show through the highlight; on top of
// paper, ruling and pictures.
func DrawBackgroundUnder(ops *op.Ops, p *document.Page, under func(*op.Ops)) {
	paper := p.Background.Color
	if p.Background.Type == "pdf" {
		paper = document.White // the PDF is drawn on clear: it shows as it was printed
	}
	fillBox(ops, paper, 0, 0, p.Width, p.Height)
	defer pushBox(ops, 0, 0, p.Width, p.Height).Pop()
	switch p.Background.Type {
	case "solid":
		if !p.Infinite { // unlimited pages are ruled where they're seen (drawPageVisible)
			drawRuling(ops, p.Ruling())
		}
	case "pdf":
		if under != nil {
			under(ops)
			under = nil
		}
		drawPDFBackground(ops, p)
	case "pixmap":
		drawImageBackground(ops, p)
	}
	if under != nil {
		under(ops)
	}
}

func drawItem(ops *op.Ops, it document.Item, sh *text.Shaper, minSeg float32, veil *Canvas) {
	switch it := it.(type) {
	case *document.Stroke:
		drawStroke(ops, it, minSeg)
	case *document.RawElement:
		switch it.Name {
		case "image":
			drawImage(ops, it, veil)
		case "text":
			drawText(ops, it, sh)
		}
	}
}

var (
	shaperOnce sync.Once
	shaper     *text.Shaper
)

func Shaper() *text.Shaper {
	shaperOnce.Do(func() { shaper = text.NewShaper(text.WithCollection(collection())) })
	return shaper
}

// DrawText renders a Xournal++ <text> element. A layout context with
// 1 px per sp makes the font size come out in pt.
func DrawText(ops *op.Ops, e *document.RawElement) { drawText(ops, e, Shaper()) }

func drawText(ops *op.Ops, e *document.RawElement, sh *text.Shaper) {
	size := e.Float("size")
	if size <= 0 {
		size = 12
	}
	defer turn(ops, e).Pop()
	if document.IsRich(e) && e.Attr("inkBg") == "" && e.Float("inkWidth") == 0 {
		drawRich(ops, e, sh) // bold, italic, bullets, checkboxes, wrapping
		return
	}
	defer op.Affine(f32.AffineId().Offset(f32.Pt(e.Float("x"), e.Float("y")))).Push(ops).Pop()
	gtx := layout.Context{
		Ops:         ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(1<<20, 1<<20)},
	}
	m := op.Record(ops)
	paint.ColorOp{Color: e.Color()}.Add(ops)
	col := m.Stop()
	fam, bold, italic := ParseFont(e.Attr("font"))
	lbl := widget.Label{LineHeightScale: 1.15}
	if w := e.Float("inkWidth"); w > 0 { // a label wrapped and centred in a shape
		gtx.Constraints = layout.Exact(image.Pt(int(w), 1<<20))
		gtx.Constraints.Min.Y = 0
		lbl.Alignment = text.Middle
	}
	bg, hasBg := document.ParseColor(e.Attr("inkBg"))
	if !hasBg {
		lbl.Layout(gtx, sh, GioFont(fam, bold, italic), unit.Sp(size), e.Text(), col)
		return
	}
	// An arrow label sits on paper-coloured ground that hides the line.
	m = op.Record(ops)
	d := lbl.Layout(gtx, sh, GioFont(fam, bold, italic), unit.Sp(size), e.Text(), col)
	txt := m.Stop()
	paint.FillShape(ops, bg, clip.Outline{Path: rectPath(ops, -3, -1, float32(d.Size.X)+3, float32(d.Size.Y)+1)}.Op())
	txt.Add(ops)
}

// turn rotates a text or picture about the middle of its box.
func turn(ops *op.Ops, e *document.RawElement) op.TransformStack {
	r := document.RawBox(e)
	return op.Affine(f32.AffineId().Rotate(r.Min.Add(r.Max).Mul(0.5), document.Rotation(e))).Push(ops)
}

// Pages are clipped and filled with true rectangles (pushBox, fillBox),
// not rectPath shapes. The GPU fills a general shape through a scratch
// "stencil" texture as big as the shape on screen, every frame, so a page
// shape needed a screen-sized one (several, with its paper and ruling); a
// rectangle that is only scaled needs none (see the dot patch in Gio's
// gpu.go). clip.Rect takes whole numbers, so boxes are in 1/boxUnits pt.
const boxUnits = 64

func boxRect(x0, y0, x1, y1 float32) clip.Rect {
	r := func(v float32) int { return int(math.Round(float64(v * boxUnits))) }
	return clip.Rect{Min: image.Pt(r(x0), r(y0)), Max: image.Pt(r(x1), r(y1))}
}

func boxScale(ops *op.Ops) op.TransformStack {
	return op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(1.0/boxUnits, 1.0/boxUnits))).Push(ops)
}

// pushBox clips to the box x0,y0–x1,y1 (pt) until popped.
func pushBox(ops *op.Ops, x0, y0, x1, y1 float32) clip.Stack {
	t := boxScale(ops)
	defer t.Pop() // the clip keeps the scale it was pushed with
	return boxRect(x0, y0, x1, y1).Push(ops)
}

// fillBox paints the box x0,y0–x1,y1 (pt) in c.
func fillBox(ops *op.Ops, c color.NRGBA, x0, y0, x1, y1 float32) {
	defer boxScale(ops).Pop()
	paint.FillShape(ops, c, boxRect(x0, y0, x1, y1).Op())
}

func rectPath(ops *op.Ops, x0, y0, x1, y1 float32) clip.PathSpec {
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(f32.Pt(x0, y0))
	p.LineTo(f32.Pt(x1, y0))
	p.LineTo(f32.Pt(x1, y1))
	p.LineTo(f32.Pt(x0, y1))
	p.Close()
	return p.End()
}

// Scroll divider constants: a bold line every A4 height on a scroll page.
const (
	scrollDividerWidth = 2.5 // pt, clearly bolder than the 0.5pt ruling
)

// drawScrollDividers draws a bold line at every A4 boundary that falls
// inside view (page pt), only where the page is on screen. It is a pure
// visual reference: nothing is written to the document.
func drawScrollDividers(ops *op.Ops, p *document.Page, view document.Rect) {
	x0, x1 := max(0, view.Min.X), min(p.Width, view.Max.X)
	y0, y1 := max(0, view.Min.Y), min(p.Height, view.Max.Y)
	if y1 <= y0 || x1 <= x0 {
		return
	}
	col := color.NRGBA{0x60, 0x78, 0x98, 0xc0}
	if document.IsDark(p.Background.Color) {
		col = color.NRGBA{0x9a, 0xa0, 0xb0, 0xc0}
	}
	for k := 1; ; k++ {
		y := document.ScrollDividerY(k)
		if y > y1 {
			break
		}
		if y < y0 {
			continue
		}
		var path clip.Path
		path.Begin(ops)
		path.MoveTo(f32.Pt(x0, y))
		path.LineTo(f32.Pt(x1, y))
		paint.FillShape(ops, col, clip.Stroke{Path: path.End(), Width: scrollDividerWidth}.Op())
	}
}

// drawRuling draws each line, and each row of dots, as its own shape: one
// shape for all of them spans the page and needs a page-sized stencil
// texture every frame (see boxUnits); a line or a row needs a thin strip.
func drawRuling(ops *op.Ops, r document.Ruling) {
	lines := func(segs [][2]f32.Point, col color.NRGBA) {
		for _, s := range segs {
			var path clip.Path
			path.Begin(ops)
			path.MoveTo(s[0])
			path.LineTo(s[1])
			paint.FillShape(ops, col, clip.Stroke{Path: path.End(), Width: document.RuleWidth}.Op())
		}
	}
	lines(r.Lines, r.LineColor)
	lines(r.Margin, document.MarginColor)
	for i := 0; i < len(r.Dots); {
		var path clip.Path
		path.Begin(ops)
		j := i
		for ; j < len(r.Dots) && r.Dots[j].Y == r.Dots[i].Y; j++ {
			circle(&path, r.Dots[j], 0.75)
		}
		paint.FillShape(ops, r.DotColor, clip.Outline{Path: path.End()}.Op())
		i = j
	}
}

// DrawStroke fills a variable-width stroke as a few closed outlines
// ("chunks"): left edge forward, right edge back. A chunk ends whenever the
// stroke has turned ~90° (or after chunkPoints points), and a round joint covers
// each seam; the stroke ends get round caps.
//
// Why chunks: Gio accumulates path coverage in limited precision, and a
// single outline that crosses itself many times (loops in handwriting)
// leaves faint vertical streaks below the stroke. Chunks that barely
// turn don't self-intersect, so coverage cancels exactly. They are also
// far cheaper than a disc per point. All pieces share one winding
// direction, so with the non-zero rule they merge seamlessly and
// translucent highlighters stay even.
func DrawStroke(ops *op.Ops, s *document.Stroke) { drawStroke(ops, s, 0) }

func drawStroke(ops *op.Ops, s *document.Stroke, minSeg float32) {
	if s.Rainbow || s.Glitter {
		drawBatched(ops, []*document.Stroke{s}, minSeg)
		return
	}
	if s.Fill.A > 0 && len(s.Points) > 2 {
		fillPoly(ops, s.Points, s.Fill)
	}
	// Every piece (dashes, dots, sketch lines) in one fill, not one each.
	var path clip.Path
	path.Begin(ops)
	tracePieces(&path, s, minSeg)
	paint.FillShape(ops, s.Color, clip.Outline{Path: path.End()}.Op())
}

// tracePieces adds s's pieces to path: dots as discs, the rest as outlines.
func tracePieces(path Pather, s *document.Stroke, minSeg float32) {
	for _, pc := range s.Pieces() {
		if pc.Dot {
			circle(path, pc.Points[0], pc.Widths[0]/2)
			continue
		}
		solidOutline(path, &document.Stroke{Points: pc.Points, Widths: pc.Widths, Width: s.Width}, minSeg)
	}
}

// drawItems draws items in order, with as few fills as it can: each fill
// costs a little every frame, and a full page has a thousand strokes.
func drawItems(ops *op.Ops, items []document.Item, minSeg float32, veil *Canvas) {
	for i := 0; i < len(items); {
		j := i + 1
		switch {
		case isBatched(items[i]): // rainbow and glitter
			for j < len(items) && isBatched(items[j]) {
				j++
			}
			run := make([]*document.Stroke, 0, j-i)
			for _, it := range items[i:j] {
				run = append(run, it.(*document.Stroke))
			}
			drawBatched(ops, run, minSeg)
		case joinable(items[i]):
			var run strokeRun
			run.add(items[i].(*document.Stroke))
			for j < len(items) && joinable(items[j]) && run.takes(items[j].(*document.Stroke)) {
				run.add(items[j].(*document.Stroke))
				j++
			}
			var path clip.Path
			path.Begin(ops)
			for _, s := range run.strokes {
				tracePieces(&path, s, minSeg)
			}
			paint.FillShape(ops, run.strokes[0].Color, clip.Outline{Path: path.End()}.Op())
		default:
			drawItem(ops, items[i], Shaper(), minSeg, veil)
		}
		i = j
	}
}

// joinable reports whether it is plain solid-colour ink, which looks the
// same filled together with its neighbours. (See-through ink doesn't: it
// is darker where two strokes cross.)
func joinable(it document.Item) bool {
	s, ok := it.(*document.Stroke)
	return ok && s.Color.A == 0xff && s.Fill.A == 0 && !s.Rainbow && !s.Glitter && len(s.Points) > 0
}

// strokeRun is a run of strokes of one colour, close together: they are
// filled as one shape, which takes GPU memory for the whole box around it.
type strokeRun struct {
	strokes []*document.Stroke
	box     document.Rect
	area    float32 // the strokes' own boxes, added up
	points  int
}

func boxArea(r document.Rect) float32 { return (r.Max.X - r.Min.X) * (r.Max.Y - r.Min.Y) }

func (r *strokeRun) add(s *document.Stroke) {
	b := s.Bounds()
	if len(r.strokes) == 0 {
		r.box = b
	} else {
		r.box = union(r.box, b)
	}
	r.strokes = append(r.strokes, s)
	r.area += boxArea(b)
	r.points += len(s.Points)
}

// takes reports whether s may join the run.
func (r *strokeRun) takes(s *document.Stroke) bool {
	const (
		maxPoints = 4000 // a path this long is slow to rebuild
		spare     = 400  // pt²: lets dots and dashes join the letter beside them
	)
	b := s.Bounds()
	return s.Color == r.strokes[0].Color && r.points+len(s.Points) <= maxPoints &&
		boxArea(union(r.box, b)) <= 2*(r.area+boxArea(b))+spare
}

// rainbowBands is how many hues rainbow ink shows on screen: fine enough
// that the steps don't show, and the most fills a run of rainbow strokes
// costs per frame.
const rainbowBands = 48

// isBatched reports whether it can join a run drawn by drawBatched.
func isBatched(it document.Item) bool {
	s, ok := it.(*document.Stroke)
	return ok && (s.Rainbow || s.Glitter) && s.Fill.A == 0
}

// fillBatch gathers shapes by colour and fills each colour once, in the
// order the colours first appear.
type fillBatch struct {
	order   []color.NRGBA
	strokes map[color.NRGBA][]*document.Stroke
	polys   map[color.NRGBA][][]f32.Point
}

func (b *fillBatch) seen(c color.NRGBA) {
	if b.strokes == nil {
		b.strokes, b.polys = map[color.NRGBA][]*document.Stroke{}, map[color.NRGBA][][]f32.Point{}
	}
	if _, ok := b.strokes[c]; ok {
		return
	}
	if _, ok := b.polys[c]; ok {
		return
	}
	b.order = append(b.order, c)
}

func (b *fillBatch) addStroke(c color.NRGBA, s *document.Stroke) {
	b.seen(c)
	b.strokes[c] = append(b.strokes[c], s)
}

func (b *fillBatch) addPoly(c color.NRGBA, poly []f32.Point) {
	b.seen(c)
	b.polys[c] = append(b.polys[c], poly)
}

func (b *fillBatch) fill(ops *op.Ops, minSeg float32) {
	for _, c := range b.order {
		var path clip.Path
		path.Begin(ops)
		for _, s := range b.strokes[c] {
			tracePieces(&path, s, minSeg)
		}
		for _, poly := range b.polys[c] {
			path.MoveTo(poly[0])
			for _, p := range poly[1:] {
				path.LineTo(p)
			}
			path.Close()
		}
		paint.FillShape(ops, c, clip.Outline{Path: path.End()}.Op())
	}
}

// sparkleColor rounds a glitter fleck's colour a little, so a run of
// glitter ink needs a few dozen fills instead of one per fleck.
func sparkleColor(c color.NRGBA) color.NRGBA {
	q := func(v uint8, step int) uint8 { return uint8(min(255, (int(v)+step/2)/step*step)) }
	return color.NRGBA{q(c.R, 32), q(c.G, 32), q(c.B, 32), q(c.A, 64)}
}

// drawBatched draws rainbow and glitter strokes: the ink (rainbow bands,
// glitter bases) one fill per colour, then the sparkles one fill per
// colour on top. Drawn piece by piece instead, every few points of this
// ink was its own fill, redrawn each frame, so writing slowed as it piled up.
func drawBatched(ops *op.Ops, strokes []*document.Stroke, minSeg float32) {
	var ink, sparkles fillBatch
	for _, s := range strokes {
		if s.Fill.A > 0 && len(s.Points) > 2 {
			fillPoly(ops, s.Points, s.Fill)
		}
		switch {
		case s.Rainbow:
			segs, _ := s.RainbowBands(rainbowBands)
			for _, seg := range segs {
				ink.addStroke(seg.Color, seg)
			}
		case s.Glitter:
			base := s.Clone()
			base.Glitter, base.Fill = false, color.NRGBA{}
			ink.addStroke(s.GlitterBase(), base)
			for _, sp := range s.Sparkles() {
				sparkles.addPoly(sparkleColor(sp.Color), sp.Poly)
			}
		}
	}
	ink.fill(ops, minSeg)
	sparkles.fill(ops, minSeg)
}

// fillPoly paints the inside of a (closed or implicitly closed) outline.
func fillPoly(ops *op.Ops, pts []f32.Point, c color.NRGBA) {
	var path clip.Path
	path.Begin(ops)
	path.MoveTo(pts[0])
	for _, p := range pts[1:] {
		path.LineTo(p)
	}
	path.Close()
	paint.FillShape(ops, c, clip.Outline{Path: path.End()}.Op())
}

// Pather receives an outline; *clip.Path is one.
type Pather interface {
	MoveTo(to f32.Point)
	LineTo(to f32.Point)
	CubeTo(ctrl0, ctrl1, to f32.Point)
	Close()
}

// StrokeOutline traces s as the closed outlines the screen fills: filled
// as one shape with the non-zero rule, every spot is painted once, so a
// translucent highlighter stays even where it crosses itself.
func StrokeOutline(p Pather, s *document.Stroke) {
	for _, pc := range s.Pieces() {
		if pc.Dot {
			circle(p, pc.Points[0], pc.Widths[0]/2)
			continue
		}
		solidOutline(p, &document.Stroke{Points: pc.Points, Widths: pc.Widths, Width: s.Width}, 0)
	}
}

// solidOutline traces one solid piece.
func solidOutline(path Pather, s *document.Stroke, minSeg float32) {
	pts, ws := renderPoints(s, minSeg)
	n := len(pts)
	if n == 0 {
		return
	}
	if n == 1 {
		circle(path, pts[0], ws[0]/2)
		return
	}
	start := 0
	var turned float64
	for i := 1; i < n; i++ {
		if i < n-1 {
			a, b := pts[i].Sub(pts[i-1]), pts[i+1].Sub(pts[i])
			turned += math.Abs(math.Atan2(float64(a.X*b.Y-a.Y*b.X), float64(a.X*b.X+a.Y*b.Y)))
		}
		if i == n-1 || turned > math.Pi/2 || i-start >= chunkPoints {
			chunk(path, pts[start:i+1], ws[start:i+1], start == 0, i == n-1)
			if i < n-1 {
				circle(path, pts[i], ws[i]/2) // round joint over the seam
			}
			start, turned = i, 0
		}
	}
}

// chunk appends one closed outline around pts; first/last get round caps,
// inner ends are cut square (the caller covers them with a joint disc).
func chunk(path Pather, pts []f32.Point, ws []float32, first, last bool) {
	n := len(pts)
	nrm := make([]f32.Point, n)
	for i := range pts {
		d := pts[min(i+1, n-1)].Sub(pts[max(i-1, 0)])
		l := float32(math.Hypot(float64(d.X), float64(d.Y)))
		if l > 0 {
			nrm[i] = f32.Pt(-d.Y/l, d.X/l)
		} else if i > 0 {
			nrm[i] = nrm[i-1]
		}
	}
	path.MoveTo(pts[0].Add(nrm[0].Mul(ws[0] / 2)))
	for i := 1; i < n; i++ {
		path.LineTo(pts[i].Add(nrm[i].Mul(ws[i] / 2)))
	}
	if last {
		halfCap(path, pts[n-1], nrm[n-1], ws[n-1]/2, true)
	} else {
		path.LineTo(pts[n-1].Sub(nrm[n-1].Mul(ws[n-1] / 2)))
	}
	for i := n - 2; i >= 0; i-- {
		path.LineTo(pts[i].Sub(nrm[i].Mul(ws[i] / 2)))
	}
	if first {
		halfCap(path, pts[0], nrm[0], ws[0]/2, false)
	}
	path.Close()
}

// halfCap draws a semicircle around c from the current point (c ± n·r)
// to the opposite side, bulging forward (end cap) or backward (start cap).
func halfCap(p Pather, c, n f32.Point, r float32, end bool) {
	const k = 0.5522847
	fwd := f32.Pt(n.Y, -n.X) // direction of travel
	if !end {
		fwd = fwd.Mul(-1)
		n = n.Mul(-1)
	}
	// From c+n·r round the front to c−n·r.
	tip := c.Add(fwd.Mul(r))
	p.CubeTo(c.Add(n.Mul(r)).Add(fwd.Mul(k*r)), tip.Add(n.Mul(k*r)), tip)
	p.CubeTo(tip.Sub(n.Mul(k*r)), c.Sub(n.Mul(r)).Add(fwd.Mul(k*r)), c.Sub(n.Mul(r)))
}

// renderPoints drops points closer than a fraction of the stroke width:
// invisible detail that only costs GPU time. Stored data is untouched.
func renderPoints(s *document.Stroke, minSeg float32) ([]f32.Point, []float32) {
	if len(s.Points) <= 2 {
		ws := make([]float32, len(s.Points))
		for i := range ws {
			ws[i] = s.WidthAt(i)
		}
		return s.Points, ws
	}
	pts := make([]f32.Point, 0, len(s.Points))
	ws := make([]float32, 0, len(s.Points))
	pts, ws = append(pts, s.Points[0]), append(ws, s.WidthAt(0))
	last := len(s.Points) - 1
	for i := 1; i < last; i++ {
		d := s.Points[i].Sub(pts[len(pts)-1])
		min := max(0.25, s.WidthAt(i)*0.3, minSeg)
		if d.X*d.X+d.Y*d.Y >= min*min {
			pts, ws = append(pts, s.Points[i]), append(ws, s.WidthAt(i))
		}
	}
	return append(pts, s.Points[last]), append(ws, s.WidthAt(last))
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// circle appends a circle traced in the same direction as the segment quads.
func circle(p Pather, c f32.Point, r float32) {
	const k = 0.5522847 // cubic Bézier circle constant
	kr := k * r
	p.MoveTo(c.Add(f32.Pt(r, 0)))
	p.CubeTo(c.Add(f32.Pt(r, -kr)), c.Add(f32.Pt(kr, -r)), c.Add(f32.Pt(0, -r)))
	p.CubeTo(c.Add(f32.Pt(-kr, -r)), c.Add(f32.Pt(-r, -kr)), c.Add(f32.Pt(-r, 0)))
	p.CubeTo(c.Add(f32.Pt(-r, kr)), c.Add(f32.Pt(-kr, r)), c.Add(f32.Pt(0, r)))
	p.CubeTo(c.Add(f32.Pt(kr, r)), c.Add(f32.Pt(r, kr)), c.Add(f32.Pt(r, 0)))
	p.Close()
}

// drawImage renders an <image> element kept from a Xournal++ file. veil
// (plan 76) is the canvas whose eye-comfort veil goes over the picture when
// its inkComfort attribute is on; nil on export/thumbnails (no veil).
func drawImage(ops *op.Ops, e *document.RawElement, veil *Canvas) {
	img := e.Image()
	if img == nil {
		return
	}
	left, top, right, bottom := e.Float("left"), e.Float("top"), e.Float("right"), e.Float("bottom")
	b := img.Bounds()
	if right <= left || bottom <= top || b.Dx() == 0 || b.Dy() == 0 {
		return
	}
	defer turn(ops, e).Pop()
	sx, sy := (right-left)/float32(b.Dx()), (bottom-top)/float32(b.Dy())
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(sx, sy)).Offset(f32.Pt(left, top))).Push(ops).Pop()
	if a := document.Opacity(e); a < 255 {
		defer paint.PushOpacity(ops, float32(a)/255).Pop()
	}
	imageMu.Lock()
	defer imageMu.Unlock()
	imgOp, ok := imageOps[e]
	if !ok {
		// Reuse the ImageOp so the GPU texture is uploaded once, not on
		// every page re-record.
		imgOp = paint.NewImageOp(img)
		imageOps[e] = imgOp
	}
	imgOp.Add(ops)
	paint.PaintOp{}.Add(ops)
	if veil != nil && imageComfortOn(e) {
		veil.imageVeil(ops, b.Dx(), b.Dy())
	}
}

var (
	imageMu  sync.Mutex // thumbnails render on another goroutine
	imageOps = map[*document.RawElement]paint.ImageOp{}
)

// NewShaper makes a separate text shaper with dot!'s fonts.
func NewShaper() *text.Shaper { return text.NewShaper(text.WithCollection(collection())) }

// ResetImageCache drops decoded image textures, e.g. when a document closes.
func ResetImageCache() {
	imageMu.Lock()
	clear(imageOps)
	imageMu.Unlock()
}

func sqrt(v float64) float64 { return math.Sqrt(v) }

// chunkPoints caps a stroke outline piece. Gio accumulates path coverage
// in limited precision; long outline edges leave faint vertical streaks
// below thin strokes (measured: visible at 12+ points, gone at ≤7).
const chunkPoints = 7
