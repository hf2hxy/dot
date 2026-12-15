package ui

import (
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/ink"
)

// Presets are dot!'s colourful papers. Each is drawn to fit whatever size
// of page it's put on, only with lines, filled shapes and the handwriting
// fonts (no pictures, no system fonts), so it looks the same everywhere:
// on screen, in a PDF, in Xournal++. Colour stays in the header, margins
// and corners; where you write there's soft paper and faint lines.
type preset struct {
	name  string
	land  bool // landscape, when it starts a notebook
	style document.Style
	paper color.NRGBA
	draw  func(p tplPage)
}

var presets = []preset{
	{"Legal pad", false, document.StylePlain, rgb(0xfff8c4), drawLegalPad},
	{"Scallop frame", false, document.StylePlain, rgb(0xfffbf5), drawScallop},
	{"Terracotta", false, document.StylePlain, rgb(0xf3e6da), drawTerracotta},
	{"Pinboard", true, document.StylePlain, rgb(0x4a6fb5), drawPinboard},
	{"Mint fold", false, document.StylePlain, rgb(0xddebdc), drawMintFold},
	{"Lavender", false, document.StylePlain, rgb(0xfcfbf8), drawLavender},
	{"Study sheet", false, document.StylePlain, document.White, drawStudySheet},
	{"Lettering guides", false, document.StylePlain, rgb(0xfbf6e9), drawLettering},
	{"Botanical", false, document.StylePlain, rgb(0xfaf6ee), drawBotanical},
	{"Midnight", false, document.StyleDotted, rgb(0x14213d), drawMidnight},
	{"Chalkboard", true, document.StylePlain, rgb(0x24372e), drawChalkboard},
	{"Starry night", false, document.StylePlain, rgb(0x12122b), drawStarryNight},
	{"Blueprint", true, document.StylePlain, rgb(0x153a66), drawBlueprint},
	{"Neon", false, document.StylePlain, rgb(0x15151b), drawNeon},
	{"Dark forest", false, document.StylePlain, rgb(0x16261e), drawDarkForest},
	{"Espresso", false, document.StylePlain, rgb(0x2a1e18), drawEspresso},
	{"Plum lace", false, document.StylePlain, rgb(0x2b1a37), drawPlumLace},
	{"Deep sea", false, document.StylePlain, rgb(0x0c2830), drawDeepSea},
	{"Dark study", false, document.StylePlain, rgb(0x1c1f27), drawDarkStudy},
}

// page is a w × h page of the preset, with a clean layer to write on.
func (ps preset) page(w, h float32) tplPage {
	p := tplPage{document.NewPage(w, h, ps.style, ps.paper)}
	p.Layers = []*document.Layer{document.PaperLayer(ps.name)}
	ps.draw(p)
	p.Layers = append(p.Layers, &document.Layer{})
	return p
}

// newPresets is the presets as templates.
func newPresets() []*template {
	var out []*template
	for _, ps := range presets {
		w, h := float32(document.PaperSizes[0].W), float32(document.PaperSizes[0].H)
		if ps.land {
			w, h = h, w
		}
		kind := kindColour
		if ps.page(w, h).DarkGround() {
			kind = kindDark
		}
		out = append(out, &template{name: ps.name, kind: kind, build: func() *document.Document { return doc(ps.page(w, h)) }})
	}
	return out
}

// copyPreset gives the new page p the preset of page from, if it has one.
func copyPreset(p, from *document.Page) {
	for _, ps := range presets {
		if ps.name == from.Preset() && !p.Infinite {
			p.Layers = ps.page(p.Width, p.Height).Layers
		}
	}
}

// ---- in Page setup ----

func (a *App) presetTiles(gtx C) D {
	if a.presets == nil {
		a.presets = newPresets()
	}
	cur := a.doc.Pages[a.cv.Current()].Preset()
	var tiles []layout.Widget
	for _, t := range a.presets {
		tiles = append(tiles, func(gtx C) D {
			return layout.Inset{Left: 2, Right: 10, Bottom: 10}.Layout(gtx, func(gtx C) D {
				return a.templateCard(gtx, t, gtx.Dp(72), t.name == cur)
			})
		})
	}
	return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return flow(gtx, tiles...) })
}

func (a *App) presetClicks(gtx C) {
	for i, t := range a.presets {
		if t.btn.Clicked(gtx) {
			a.applyPreset(presets[i])
		}
	}
}

// applyPreset puts the pages in scope on preset paper, at their own size,
// under what's written on them. PDF pages and unlimited canvases stay.
func (a *App) applyPreset(ps preset) {
	var b document.Batch
	for _, p := range a.scopePages() {
		if p.Infinite || p.Background.Type == "pdf" {
			continue
		}
		np := ps.page(p.Width, p.Height)
		f := p.Format()
		f.Background = np.Background
		b = append(b, &document.SetFormat{Pages: []*document.Page{p}, Old: []document.PageFormat{p.Format()}, New: []document.PageFormat{f}},
			&document.SetLayers{Page: p, Old: p.Layers, New: p.LayersOn(np.Layers[0])})
	}
	if len(b) == 0 {
		a.notify("PDF and unlimited pages keep their paper")
		return
	}
	a.cv.ClearSelection()
	a.hist.Do(a.doc, b)
	a.matchInk(a.doc.Pages[a.cv.Current()])
}

// setPaperStyle puts the pages in scope on plain paper ruled in style s,
// taking away any picture or preset.
func (a *App) setPaperStyle(s document.Style) {
	var b document.Batch
	for _, p := range a.scopePages() {
		old := p.Format()
		f := old
		if f.Background.Type == "pixmap" { // a ruling replaces the picture
			f.Background.Type = "solid"
		}
		if f.Background.Type == "solid" {
			f.Background.Style = s
		}
		if p.Preset() != "" { // and the preset, with its colour
			f.Background.Color = document.White
			b = append(b, &document.SetLayers{Page: p, Old: p.Layers, New: p.LayersOn(nil)})
		}
		b = append(b, &document.SetFormat{Pages: []*document.Page{p}, Old: []document.PageFormat{old}, New: []document.PageFormat{f}})
	}
	a.cv.ClearSelection()
	hadPreset := a.doc.Pages[a.cv.Current()].Preset() != ""
	a.hist.Do(a.doc, b)
	if hadPreset {
		a.matchInk(a.doc.Pages[a.cv.Current()])
	}
}

// ---- drawing helpers ----

func (p tplPage) stroke(col color.NRGBA, w float32, pts ...f32.Point) {
	p.add(&document.Stroke{Tool: document.ToolPen, Color: col, Width: w, Points: pts})
}

// seg is a straight line.
func (p tplPage) seg(x0, y0, x1, y1, w float32, col color.NRGBA) {
	p.stroke(col, w, f32.Pt(x0, y0), f32.Pt(x1, y1))
}

// poly is a filled shape. Its outline is the fill's colour: the only fill
// Xournal++ knows.
func (p tplPage) poly(col color.NRGBA, pts ...f32.Point) {
	p.add(&document.Stroke{Tool: document.ToolPen, Color: col, Fill: col, Width: 0.3, Points: append(pts, pts[0])})
}

// fillBox is a filled rounded rectangle.
func (p tplPage) fillBox(x0, y0, x1, y1, corner float32, col color.NRGBA) {
	p.add(&document.Stroke{Tool: document.ToolPen, Color: col, Fill: col, Width: 0.3, Shape: "Rectangle", Corner: corner,
		Points: ink.RoundedBox(f32.Pt(x0, y0), f32.Pt(x1, y1), corner)})
}

func (p tplPage) disc(c f32.Point, r float32, col color.NRGBA) {
	const n = 20
	var pts []f32.Point
	for i := range n {
		pts = append(pts, polar(c, r, 2*math.Pi*float64(i)/n))
	}
	p.poly(col, pts...)
}

// rules are writing lines from y0 down to y1.
func (p tplPage) rules(x0, y0, x1, y1, gap float32, col color.NRGBA) {
	for y := y0; y <= y1; y += gap {
		p.seg(x0, y, x1, y, 0.8, col)
	}
}

// wave is a scalloped border: round bumps outward along each side.
func (p tplPage) wave(x0, y0, x1, y1, amp, period, w float32, col color.NRGBA) {
	var pts []f32.Point
	side := func(a, b f32.Point) {
		d := b.Sub(a)
		l := float32(math.Hypot(float64(d.X), float64(d.Y)))
		if l == 0 {
			return
		}
		out := f32.Pt(d.Y/l, -d.X/l) // going clockwise, outward is to the left
		n := max(1, int(l/period+0.5))
		for i := range n * 10 {
			t := float32(i) / float32(n*10)
			bump := amp * float32(math.Abs(math.Sin(math.Pi*float64(i)/10)))
			pts = append(pts, a.Add(d.Mul(t)).Add(out.Mul(bump)))
		}
	}
	c := []f32.Point{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
	for i := range c {
		side(c[i], c[(i+1)%4])
	}
	p.stroke(col, w, append(pts, pts[0])...)
}

// leaf is a filled leaf from base, l long and 2·l·fat across.
func (p tplPage) leaf(base f32.Point, ang float64, l, fat float32, col color.NRGBA) {
	m := f32.AffineId().Rotate(f32.Point{}, float32(ang)).Offset(base)
	const n = 12
	var pts []f32.Point
	for i := range 2 * n {
		t := float64(i) / n
		side := float32(1)
		if i >= n { // back along the other edge
			t, side = 2-t, -1
		}
		pts = append(pts, m.Transform(f32.Pt(l*float32(t), side*l*fat*float32(math.Sin(math.Pi*t)))))
	}
	p.poly(col, pts...)
}

// sprig is a branch along the curve a-b-c, leaves on both sides.
func (p tplPage) sprig(a, b, c f32.Point, stem, left, right color.NRGBA) {
	at := func(t float32) f32.Point {
		u := 1 - t
		return a.Mul(u * u).Add(b.Mul(2 * u * t)).Add(c.Mul(t * t))
	}
	var pts []f32.Point
	for i := range 25 {
		pts = append(pts, at(float32(i)/24))
	}
	p.stroke(stem, 1.3, pts...)
	for i := range 7 {
		t := 0.12 + 0.125*float32(i)
		d := at(t + 0.01).Sub(at(t))
		ang := math.Atan2(float64(d.Y), float64(d.X))
		l := 25 - 2*float32(i)
		p.leaf(at(t), ang+0.85, l, 0.2, left)
		p.leaf(at(t+0.05), ang-0.85, l, 0.2, right)
	}
	d := c.Sub(b)
	p.leaf(c, math.Atan2(float64(d.Y), float64(d.X)), 17, 0.2, left)
}

// bow is a ribbon bow about c: two loops, two tails and a knot.
func (p tplPage) bow(c f32.Point, loop, knot color.NRGBA) {
	for _, side := range []float64{-1, 1} {
		mid := math.Pi/2 - side*math.Pi/2 // pointing left, right
		p.leaf(c, mid+side*1.05, 27, 0.14, knot)
		p.leaf(c, mid-side*0.3, 34, 0.3, loop)
	}
	p.disc(c, 5, knot)
}

// star is a four-pointed sparkle.
func (p tplPage) star(c f32.Point, r float32, col color.NRGBA) {
	var pts []f32.Point
	for i := range 8 {
		k := r
		if i%2 == 1 {
			k = r * 0.28
		}
		pts = append(pts, polar(c, k, math.Pi/4*float64(i)))
	}
	p.poly(col, pts...)
}

// tape is a see-through strip of washi tape, w × h about c, turned.
func (p tplPage) tape(c f32.Point, w, h float32, ang float64, col color.NRGBA) {
	col.A = 0xb0
	p.poly(col, turned(c, w, h, ang)...)
}

// turned is the corners of a w × h box about c, turned by ang.
func turned(c f32.Point, w, h float32, ang float64) []f32.Point {
	m := f32.AffineId().Rotate(f32.Point{}, float32(ang)).Offset(c)
	x, y := w/2, h/2
	return []f32.Point{m.Transform(f32.Pt(-x, -y)), m.Transform(f32.Pt(x, -y)), m.Transform(f32.Pt(x, y)), m.Transform(f32.Pt(-x, y))}
}

func polar(c f32.Point, r float32, ang float64) f32.Point {
	return c.Add(f32.Pt(r*float32(math.Cos(ang)), r*float32(math.Sin(ang))))
}

// hand writes s in one of the bundled handwriting fonts.
func (p tplPage) hand(x, y, size float32, font string, col color.NRGBA, s string) {
	t := document.NewText(f32.Pt(x, y), size, col, s)
	t.SetAttr("font", font)
	p.add(t)
}

// handCentred is hand, centred across the page.
func (p tplPage) handCentred(y, size float32, font string, col color.NRGBA, s string) {
	p.hand((p.Width-canvas.MeasureLine(font, size, s))/2, y, size, font, col, s)
}

// ---- the presets ----

func drawLegalPad(p tplPage) {
	w, h := p.Width, p.Height
	p.fillBox(0, 0, w, 30, 0, rgb(0xe8cf74))
	p.seg(0, 31, w, 31, 1.6, rgb(0xc8a548))
	p.rules(0, 84, w, h-12, 24, rgb(0xb3c9e4))
	for _, x := range []float32{76, 80} {
		p.seg(x, 32, x, h, 0.9, rgb(0xe88d8d))
	}
}

func drawScallop(p tplPage) {
	w, h := p.Width, p.Height
	rose, pink := rgb(0xe39aa6), rgb(0xf4bcc5)
	p.wave(32, 38, w-32, h-32, 9, 24, 1.6, rose)
	p.bow(f32.Pt(w/2, 34), pink, rose)
	p.handCentred(58, 28, "Kalam", rgb(0xb8697a), "Notes")
	p.rules(60, 134, w-60, h-64, 26, rgb(0xdcd8d4))
}

func drawTerracotta(p tplPage) {
	w, h := p.Width, p.Height
	clay, sand, brown := rgb(0xc46a4a), rgb(0xb8935e), rgb(0x8a4b32)
	p.fillBox(40, 66, w-40, 124, 12, rgb(0xe2c7aa))
	p.hand(60, 76, 30, "Patrick Hand", brown, "NOTES")
	p.hand(w-212, 88, 15, "Patrick Hand", brown, "DATE:")
	p.seg(w-168, 106, w-60, 106, 0.9, rgb(0xb07d5c))
	p.rules(40, 170, w-40, h-96, 26, rgb(0xddc6b2))
	// Dots and crosses, top right and bottom left.
	for i, m := range []struct{ x, y, r float32 }{
		{18, 46, 3}, {34, 22, 4.5}, {56, 44, 4}, {74, 20, 2.5}, {92, 40, 4.5}, {114, 24, 3}, {136, 46, 2.5}, {154, 22, 4},
	} {
		col := []color.NRGBA{clay, sand, sand, clay}[i%4]
		for _, c := range []f32.Point{{X: w - 22 - m.x, Y: m.y}, {X: 22 + m.x, Y: h - 8 - m.y}} {
			if i%2 == 0 {
				p.disc(c, m.r, col)
				continue
			}
			p.seg(c.X-m.r, c.Y-m.r, c.X+m.r, c.Y+m.r, 1.8, col)
			p.seg(c.X-m.r, c.Y+m.r, c.X+m.r, c.Y-m.r, 1.8, col)
		}
	}
}

func drawPinboard(p tplPage) {
	w, h := p.Width, p.Height
	// Five cards (middle and size as shares of the page), three above two,
	// or in pairs on a tall page.
	type card struct{ x, y, w, h float32 }
	cards := []card{{.18, .27, .28, .42}, {.5, .265, .28, .42}, {.82, .275, .28, .42}, {.27, .745, .42, .42}, {.73, .74, .42, .42}}
	if h > w {
		cards = []card{{.265, .18, .42, .27}, {.735, .185, .42, .27}, {.265, .5, .42, .27}, {.735, .505, .42, .27}, {.5, .815, .86, .27}}
	}
	cream, yellow, white := rgb(0xfdf6e3), rgb(0xfff4bd), rgb(0xfefefe)
	papers := []color.NRGBA{cream, white, yellow, yellow, cream}
	pink, teal, gold := rgb(0xf28bab), rgb(0x46b5ab), rgb(0xf0c53f)
	tapes := []color.NRGBA{pink, teal, pink, teal, gold}
	tilt := []float64{-0.035, 0.022, 0.04, 0.02, -0.025}
	for i, c := range cards {
		mid, cw, ch := f32.Pt(c.x*w, c.y*h), c.w*w, c.h*h
		p.poly(papers[i], turned(mid, cw, ch, tilt[i])...)
		m := f32.AffineId().Rotate(f32.Point{}, float32(tilt[i])).Offset(mid)
		for y := -ch/2 + 44; y < ch/2-12; y += 24 {
			p.stroke(rgb(0xdcd6c4), 0.8, m.Transform(f32.Pt(-cw/2+16, y)), m.Transform(f32.Pt(cw/2-16, y)))
		}
		p.tape(m.Transform(f32.Pt(0, -ch/2)), min(84, cw/2), 20, tilt[i]*-1.6, tapes[i])
	}
}

func drawMintFold(p tplPage) {
	w, h := p.Width, p.Height
	const in, fold, cut = 28, 60, 112
	// The border, its bottom-right corner cut across to clear the fold.
	b := ink.RoundedBox(f32.Pt(in, in), f32.Pt(w-in, h-in), 18)
	if len(b) == 37 { // four arcs of nine points: top right, bottom right, ...
		b = append(append(b[:9:9], f32.Pt(w-in, h-cut), f32.Pt(w-cut, h-in)), b[18:]...)
	}
	p.stroke(rgb(0x8fb899), 1.4, b...)
	p.rules(56, 92, w-56, h-cut-16, 26, rgb(0xb9d3bb))
	p.poly(rgb(0xf3f8f2), f32.Pt(w-fold, h), f32.Pt(w, h-fold), f32.Pt(w, h)) // what's behind
	p.poly(rgb(0xa9c9ad), f32.Pt(w-fold, h), f32.Pt(w, h-fold), f32.Pt(w-fold, h-fold))
}

func drawLavender(p tplPage) {
	w, h := p.Width, p.Height
	p.hand(94, 30, 52, "Patrick Hand", rgb(0xc5b0ec), "NOTES")
	p.rules(40, 128, w-40, h-40, 26, rgb(0xdcd1f3))
	p.seg(80, 24, 80, h-24, 1, rgb(0xb394e6))
}

func drawStudySheet(p tplPage) {
	p.sections(rgb(0xd9dde3), [4][2]color.NRGBA{
		{rgb(0xfad0dc), rgb(0x96385a)}, {rgb(0xfce8a4), rgb(0x765a08)},
		{rgb(0xc9dff8), rgb(0x2b5a94)}, {rgb(0xcdebd0), rgb(0x2c6b3a)}})
}

// sections are a study sheet's headed parts; cols are each bar's colour
// and its words'.
func (p tplPage) sections(rule color.NRGBA, cols [4][2]color.NRGBA) {
	w, h := p.Width, p.Height
	for i, s := range []struct {
		name     string
		from, to float32 // shares of the page's height
	}{
		{"Topic", 0.04, 0.13}, {"Key terms", 0.14, 0.35}, {"Notes", 0.36, 0.79}, {"Summary", 0.80, 0.97},
	} {
		y := s.from * h
		p.fillBox(40, y, w-40, y+24, 8, cols[i][0])
		p.hand(52, y+2, 16, "Patrick Hand", cols[i][1], s.name)
		p.rules(40, y+52, w-40, s.to*h, 24, rule)
	}
}

func drawLettering(p tplPage) {
	w, h := p.Width, p.Height
	grey, pink, slant := rgb(0xc3bdb0), rgb(0xe392a3), rgb(0xecd0d3)
	p.hand(40, 30, 34, "Caveat", rgb(0xa5707c), "Lettering practice")
	const band = 20 // between guide lines
	lean := float32(3 * band / math.Tan(55*math.Pi/180))
	for y := float32(100); y+3*band < h-30; y += 3*band + 26 {
		for x := float32(40); x+lean <= w-40; x += 34 {
			p.seg(x, y+3*band, x+lean, y, 0.7, slant)
		}
		for i, col := range []color.NRGBA{grey, grey, pink, grey} { // ascender, x-height, baseline, descender
			p.seg(40, y+float32(i)*band, w-40, y+float32(i)*band, 0.8, col)
		}
	}
}

func drawBotanical(p tplPage) {
	w, h := p.Width, p.Height
	stem, sage, moss := rgb(0x8a9a78), rgb(0xa9bb98), rgb(0x8fa67e)
	p.sprig(f32.Pt(22, 128), f32.Pt(26, 40), f32.Pt(126, 28), stem, sage, moss)
	p.sprig(f32.Pt(w-22, h-128), f32.Pt(w-26, h-40), f32.Pt(w-126, h-28), stem, sage, moss)
	p.handCentred(58, 27, "Kalam", rgb(0x6f8062), "MY NOTES")
	p.rules(56, 158, w-56, h-150, 26, rgb(0xddd5c7))
}

func drawMidnight(p tplPage) {
	gold := rgb(0xd4a94a)
	w := p.Width
	p.fillBox(48, 72, w-48, 74, 1, gold)
	p.poly(gold, f32.Pt(w/2-7, 73), f32.Pt(w/2, 66), f32.Pt(w/2+7, 73), f32.Pt(w/2, 80))
}

func drawChalkboard(p tplPage) {
	w, h := p.Width, p.Height
	const f = 20
	// The frame: round the outside, then back round the inside (one shape
	// with a hole).
	p.poly(rgb(0x9a6b42), f32.Pt(0, 0), f32.Pt(w, 0), f32.Pt(w, h), f32.Pt(0, h), f32.Pt(0, 0),
		f32.Pt(f, f), f32.Pt(f, h-f), f32.Pt(w-f, h-f), f32.Pt(w-f, f), f32.Pt(f, f))
	for _, in := range []float32{f, f / 2} {
		p.stroke(rgb(0x7a5230), 1.2, ink.RoundedBox(f32.Pt(in, in), f32.Pt(w-in, h-in), 0)...)
	}
	for _, c := range [][2]float32{{0, 0}, {w, 0}, {w, h}, {0, h}} { // mitred corners
		p.seg(c[0], c[1], min(max(c[0], f), w-f), min(max(c[1], f), h-f), 1.2, rgb(0x7a5230))
	}
	p.hand(56, 36, 40, "Caveat", rgb(0xeeece0), "Class notes")
	p.rules(56, 122, w-56, h-46, 30, rgb(0x4b6156))
}

func drawStarryNight(p tplPage) {
	w, h := p.Width, p.Height
	moon, star, dim, thread := rgb(0xf3e3ac), rgb(0xe9e6ff), rgb(0x8f8cc4), rgb(0x4a4880)
	// A crescent: a disc with a bite of night sky.
	p.disc(f32.Pt(w-84, 72), 28, moon)
	p.disc(f32.Pt(w-95, 64), 25, p.Background.Color)
	// Two constellations, top left and bottom right.
	dipper := []f32.Point{{X: 36, Y: 52}, {X: 68, Y: 40}, {X: 96, Y: 54}, {X: 126, Y: 66}, {X: 134, Y: 98}, {X: 178, Y: 96}, {X: 184, Y: 62}, {X: 126, Y: 66}}
	p.stroke(thread, 0.9, dipper...)
	for _, c := range dipper[:7] {
		p.disc(c, 2.2, star)
	}
	var zig []f32.Point
	for _, c := range []f32.Point{{X: 180, Y: 44}, {X: 146, Y: 72}, {X: 112, Y: 46}, {X: 78, Y: 70}, {X: 40, Y: 34}} {
		zig = append(zig, f32.Pt(w-c.X, h-c.Y))
	}
	p.stroke(thread, 0.9, zig...)
	for _, c := range zig {
		p.disc(c, 2.2, star)
	}
	for i, c := range []f32.Point{{X: w * .42, Y: 38}, {X: w * .52, Y: 84}, {X: w * .64, Y: 46}, {X: w * .7, Y: 100}, {X: w - 30, Y: 120}, {X: 40, Y: h - 40}, {X: 92, Y: h - 70}, {X: 150, Y: h - 34}, {X: 226, Y: h - 62}, {X: w - 24, Y: h - 76}} {
		if i%3 == 0 {
			p.star(c, 7, moon)
		} else {
			p.disc(c, 1.3, dim)
		}
	}
	p.rules(48, 160, w-48, h-104, 26, rgb(0x35345c))
}

func drawBlueprint(p tplPage) {
	w, h := p.Width, p.Height
	const in, gap = 24, 18
	faint, bold, chalk := rgb(0x23497a), rgb(0x2f5a8f), rgb(0xbcd6f2)
	for i, x := 1, float32(in+gap); x < w-in; i, x = i+1, x+gap {
		col := faint
		if i%5 == 0 {
			col = bold
		}
		p.seg(x, in, x, h-in, 0.6, col)
	}
	for i, y := 1, float32(in+gap); y < h-in; i, y = i+1, y+gap {
		col := faint
		if i%5 == 0 {
			col = bold
		}
		p.seg(in, y, w-in, y, 0.6, col)
	}
	// The title block, bottom right.
	x, y := w-in-204, h-in-66
	p.fillBox(x, y, w-in, h-in, 0, p.Background.Color)
	p.stroke(chalk, 1.4, ink.RoundedBox(f32.Pt(in, in), f32.Pt(w-in, h-in), 0)...)
	p.stroke(chalk, 1.1, f32.Pt(w-in, y), f32.Pt(x, y), f32.Pt(x, h-in))
	p.seg(x, y+36, w-in, y+36, 0.8, chalk)
	p.seg(x+110, y+36, x+110, h-in, 0.8, chalk)
	p.hand(x+8, y+6, 13, "Patrick Hand", chalk, "PROJECT:")
	p.hand(x+8, y+42, 13, "Patrick Hand", chalk, "DATE:")
	p.hand(x+118, y+42, 13, "Patrick Hand", chalk, "SHEET:")
}

func drawNeon(p tplPage) {
	w, h := p.Width, p.Height
	pink, cyan := rgb(0xff4fa3), rgb(0x35e0e6)
	// Tubes of light bent round two corners: a soft wide glow, then the tube.
	const in, arm, r = 26, 130, 22
	tube := func(col, glow color.NRGBA, c f32.Point, sx, sy float32) {
		pts := []f32.Point{c.Add(f32.Pt(0, sy*arm))}
		for i := range 9 {
			a := math.Pi / 2 * float64(i) / 8
			pts = append(pts, c.Add(f32.Pt(sx*r*(1-float32(math.Cos(a))), sy*r*(1-float32(math.Sin(a))))))
		}
		pts = append(pts, c.Add(f32.Pt(sx*arm, 0)))
		p.stroke(glow, 7, pts...)
		p.stroke(col, 2.2, pts...)
	}
	tube(pink, rgb(0x3f1c30), f32.Pt(in, in), 1, 1)
	tube(cyan, rgb(0x173a3e), f32.Pt(w-in, in), -1, 1)
	tube(cyan, rgb(0x173a3e), f32.Pt(in, h-in), 1, -1)
	tube(pink, rgb(0x3f1c30), f32.Pt(w-in, h-in), -1, -1)
	p.handCentred(40, 40, "Caveat", pink, "Notes")
	x := w / 2
	p.seg(x-44, 94, x+44, 94, 5, rgb(0x173a3e))
	p.seg(x-44, 94, x+44, 94, 1.6, cyan)
	p.rules(56, 146, w-56, h-60, 26, rgb(0x34343f))
}

func drawDarkForest(p tplPage) {
	w, h := p.Width, p.Height
	stem, fern, moss := rgb(0x5d7d5f), rgb(0x547a58), rgb(0x3f6247)
	p.sprig(f32.Pt(w-22, 128), f32.Pt(w-26, 40), f32.Pt(w-126, 28), stem, fern, moss)
	p.sprig(f32.Pt(22, h-128), f32.Pt(26, h-40), f32.Pt(126, h-28), stem, fern, moss)
	// Fireflies.
	for _, c := range []f32.Point{{X: w - 150, Y: 62}, {X: w - 96, Y: 92}, {X: w - 62, Y: 140}, {X: 150, Y: h - 64}, {X: 98, Y: h - 92}, {X: 60, Y: h - 142}} {
		p.disc(c, 4.5, rgb(0x3a4527))
		p.disc(c, 1.8, rgb(0xf0dc7a))
	}
	p.hand(56, 46, 30, "Kalam", rgb(0xb9cfae), "Field notes")
	p.rules(56, 160, w-56, h-156, 26, rgb(0x31463a))
}

func drawEspresso(p tplPage) {
	w, h := p.Width, p.Height
	cream, caramel := rgb(0xeedcc3), rgb(0xc08a57)
	p.fillBox(40, 40, w-40, 92, 12, rgb(0x463225)) // a lighter roast
	p.hand(60, 49, 26, "Patrick Hand", cream, "NOTES")
	p.hand(w-212, 58, 15, "Patrick Hand", caramel, "DATE:")
	p.seg(w-168, 76, w-60, 76, 0.9, caramel)
	p.rules(40, 138, w-40, h-124, 26, rgb(0x49382f))
	// The ring a cup left, and a few beans.
	ring := func(r, wd float32, from, to float64) {
		var pts []f32.Point
		for i := range 49 {
			pts = append(pts, polar(f32.Pt(w-84, h-66), r, from+(to-from)*float64(i)/48))
		}
		p.stroke(rgb(0x6b4a33), wd, pts...)
	}
	ring(40, 3.2, 0.4, 5.9)
	ring(36, 1, 1.2, 4.6)
	for _, b := range []struct {
		x, y float32
		ang  float64
	}{{60, 62, 0.6}, {96, 44, -0.5}, {130, 70, 0.1}} {
		c := f32.Pt(b.x, h-b.y)
		m := f32.AffineId().Rotate(f32.Point{}, float32(b.ang)).Offset(c)
		var bean, crease []f32.Point
		for i := range 24 {
			t := 2 * math.Pi * float64(i) / 24
			bean = append(bean, m.Transform(f32.Pt(13*float32(math.Cos(t)), 9*float32(math.Sin(t)))))
		}
		for i := range 13 { // a lazy S along the middle
			x := float32(i-6) / 6
			crease = append(crease, m.Transform(f32.Pt(12*x, 2.4*float32(math.Sin(math.Pi*float64(x))))))
		}
		p.poly(rgb(0x8a5f3d), bean...)
		p.stroke(rgb(0x2a1e18), 1.5, crease...)
	}
}

func drawPlumLace(p tplPage) {
	w, h := p.Width, p.Height
	lilac, orchid := rgb(0xb48ad0), rgb(0xd7b5ec)
	p.wave(32, 38, w-32, h-32, 9, 24, 1.5, lilac)
	p.stroke(rgb(0x5d4272), 0.9, ink.RoundedBox(f32.Pt(42, 48), f32.Pt(w-42, h-42), 6)...)
	p.bow(f32.Pt(w/2, 34), orchid, lilac)
	p.handCentred(62, 28, "Kalam", orchid, "Notes")
	p.rules(64, 138, w-64, h-68, 26, rgb(0x493557))
}

func drawDeepSea(p tplPage) {
	w, h := p.Width, p.Height
	foam := rgb(0x8fd3d1)
	p.hand(48, 38, 38, "Caveat", foam, "Deep thoughts")
	p.rules(48, 124, w-48, h-132, 26, rgb(0x224349))
	// Swells along the bottom, the nearest lightest.
	for i, col := range []color.NRGBA{rgb(0x123842), rgb(0x174a54), rgb(0x1f5f68)} {
		pts := []f32.Point{{X: w, Y: h}, {X: 0, Y: h}}
		for j := range 61 {
			x := w * float32(j) / 60
			pts = append(pts, f32.Pt(x, h-84+26*float32(i)+9*float32(math.Sin(float64(x)/46+1.9*float64(i)))))
		}
		p.poly(col, pts...)
	}
	// Bubbles rising, top right.
	for _, b := range []struct{ x, y, r float32 }{{44, 34, 8}, {70, 58, 5}, {50, 78, 3.5}, {92, 38, 3}, {104, 66, 6.5}, {78, 90, 2.5}} {
		var pts []f32.Point
		for i := range 25 {
			pts = append(pts, polar(f32.Pt(w-b.x, b.y), b.r, 2*math.Pi*float64(i)/24))
		}
		p.stroke(rgb(0x4f9a9c), 1, pts...)
	}
}

func drawDarkStudy(p tplPage) {
	p.sections(rgb(0x363b47), [4][2]color.NRGBA{
		{rgb(0x5c2f42), rgb(0xffc4d6)}, {rgb(0x574a1f), rgb(0xfce8a4)},
		{rgb(0x284766), rgb(0xc3defb)}, {rgb(0x27503a), rgb(0xc4ecce)}})
}
