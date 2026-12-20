package ui

import (
	"image"
	"image/color"
	"strconv"
	"sync/atomic"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/ink"
	"dot/internal/stats"
)

// Templates start a new notebook from Home. Their lines, boxes and
// headings are ordinary items, locked, so they stay put while you write
// (and can be unlocked to change).

type template struct {
	name  string
	kind  string // its heading on the Templates page
	build func() *document.Document
	page  *document.Page // the first page, built once, for the preview
	thumb *tplThumb
	btn   widget.Clickable
}

var (
	tplLine = color.NRGBA{0xc4, 0xc8, 0xd0, 0xff}
	tplText = color.NRGBA{0x6b, 0x70, 0x7c, 0xff}
	tplHead = color.NRGBA{0x2b, 0x2e, 0x36, 0xff}
)

const a4W, a4H = 595.28, 841.89

// colourDoc is a notebook with a different paper colour each time it is
// called, for screenshot tests that need a mix of colourful notebooks.
func colourDoc(i int) *document.Document {
	cols := []color.NRGBA{
		{0xff, 0xf8, 0xc4, 0xff}, // cream
		{0xdd, 0xeb, 0xdc, 0xff}, // mint
		{0xf3, 0xe6, 0xda, 0xff}, // sand
		{0xfc, 0xfb, 0xf8, 0xff}, // ivory
		{0x4a, 0x6f, 0xb5, 0xff}, // blue
		{0x14, 0x21, 0x3d, 0xff}, // navy
		{0x2a, 0x1e, 0x18, 0xff}, // espresso
	}
	p := document.NewPage(a4W, a4H, document.StylePlain, cols[i%len(cols)])
	return doc(tplPage{p})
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
		// Plan 55: the paper went back to white — text on it follows the
		// same rule as the pen.
		for _, p := range a.scopePages() {
			if extra := canvas.RecolorPageText(p); len(extra) > 0 {
				a.hist.Do(a.doc, extra)
			}
		}
	}
}

// tplPage collects locked items on one page.
type tplPage struct{ *document.Page }

func newTpl(w, h float32, style document.Style) tplPage {
	return tplPage{document.NewPage(w, h, style, document.White)}
}

func (p tplPage) add(it document.Item) {
	p.TopLayer().Items = append(p.TopLayer().Items, document.WithLock(it, true))
}

func (p tplPage) line(x0, y0, x1, y1 float32) {
	p.add(&document.Stroke{Tool: document.ToolPen, Color: tplLine, Width: 0.9, Points: []f32.Point{{X: x0, Y: y0}, {X: x1, Y: y1}}})
}

func (p tplPage) box(x0, y0, x1, y1, corner float32) {
	p.add(&document.Stroke{Tool: document.ToolPen, Color: tplLine, Width: 1, Shape: "Rectangle", Corner: corner,
		Points: ink.RoundedBox(f32.Pt(x0, y0), f32.Pt(x1, y1), corner)})
}

func (p tplPage) text(x, y, size float32, col color.NRGBA, s string) {
	p.add(document.NewText(f32.Pt(x, y), size, col, s))
}

func (p tplPage) check(x, y float32) { p.box(x, y, x+11, y+11, 2) }

func doc(pages ...tplPage) *document.Document {
	d := &document.Document{}
	for _, p := range pages {
		d.Pages = append(d.Pages, p.Page)
	}
	return d
}

func cornell() *document.Document {
	p := newTpl(a4W, a4H, document.StylePlain)
	p.text(40, 34, 18, tplHead, "Topic")
	p.line(95, 52, 400, 52)
	p.text(420, 38, 11, tplText, "Date")
	p.line(452, 52, 555, 52)
	p.line(40, 78, 555, 78)
	p.text(44, 86, 10, tplText, "CUES")
	p.text(190, 86, 10, tplText, "NOTES")
	for y := float32(122); y < 680; y += 26 {
		p.line(180, y, 555, y)
	}
	p.line(170, 78, 170, 690)
	p.line(40, 690, 555, 690)
	p.text(44, 698, 10, tplText, "SUMMARY")
	for y := float32(736); y < 810; y += 26 {
		p.line(40, y, 555, y)
	}
	return doc(p)
}

func dailyPlanner() *document.Document {
	p := newTpl(a4W, a4H, document.StylePlain)
	p.text(40, 34, 22, tplHead, "Today")
	p.text(330, 44, 11, tplText, "Date")
	p.line(362, 58, 555, 58)
	p.text(40, 92, 10, tplText, "SCHEDULE")
	for i, y := 0, float32(118); i <= 15; i, y = i+1, y+40 {
		p.text(40, y-4, 10, tplText, strconv.Itoa(7+i)+":00")
		p.line(80, y+8, 300, y+8)
	}
	p.text(330, 92, 10, tplText, "TOP 3")
	for i := range 3 {
		y := float32(118 + i*30)
		p.check(330, y)
		p.line(350, y+11, 555, y+11)
	}
	p.text(330, 222, 10, tplText, "TO DO")
	for i := range 10 {
		y := float32(248 + i*28)
		p.check(330, y)
		p.line(350, y+11, 555, y+11)
	}
	p.text(330, 540, 10, tplText, "NOTES")
	p.box(330, 560, 555, 790, 10)
	return doc(p)
}

func weeklyPlanner() *document.Document {
	p := newTpl(a4H, a4W, document.StylePlain) // landscape
	p.text(40, 30, 20, tplHead, "Week of")
	p.line(130, 50, 360, 50)
	days := []string{"MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY", "SUNDAY", "NOTES"}
	const x0, y0, gap = 40, 72, 12
	w := float32(a4H-2*x0-3*gap) / 4
	h := float32(a4W-y0-36-gap) / 2
	for i, d := range days {
		x := x0 + float32(i%4)*(w+gap)
		y := y0 + float32(i/4)*(h+gap)
		p.box(x, y, x+w, y+h, 10)
		p.text(x+12, y+10, 10, tplText, d)
		for ly := y + 52; ly < y+h-10; ly += 24 {
			p.line(x+12, ly, x+w-12, ly)
		}
	}
	return doc(p)
}

func todoList() *document.Document {
	p := newTpl(a4W, a4H, document.StylePlain)
	p.text(40, 34, 22, tplHead, "To-do")
	p.line(40, 76, 555, 76)
	for i := range 24 {
		y := float32(100 + i*29)
		p.check(44, y)
		p.line(66, y+11, 555, y+11)
	}
	return doc(p)
}

func meetingNotes() *document.Document {
	p := newTpl(a4W, a4H, document.StylePlain)
	p.text(40, 34, 22, tplHead, "Meeting notes")
	for i, f := range []string{"Meeting", "Date", "Attendees"} {
		y := float32(90 + i*30)
		p.text(40, y, 11, tplText, f)
		p.line(110, y+14, 555, y+14)
	}
	p.text(40, 196, 10, tplText, "AGENDA")
	p.box(40, 214, 555, 314, 10)
	p.text(40, 332, 10, tplText, "NOTES")
	for y := float32(372); y < 640; y += 26 {
		p.line(40, y, 555, y)
	}
	p.text(40, 652, 10, tplText, "ACTION ITEMS")
	for i := range 5 {
		y := float32(676 + i*28)
		p.check(44, y)
		p.line(66, y+11, 420, y+11)
		p.line(436, y+11, 555, y+11)
	}
	p.text(436, 652, 10, tplText, "WHO")
	return doc(p)
}

func plainDoc(style document.Style) func() *document.Document {
	return func() *document.Document { return doc(newTpl(a4W, a4H, style)) }
}

func whiteboard() *document.Document {
	p := newTpl(document.InfiniteSize, document.InfiniteSize, document.StyleDotted)
	p.Infinite = true
	return doc(p)
}

func newTemplates() []*template {
	return []*template{
		{name: "Blank", kind: kindBasic, build: plainDoc(document.StylePlain)},
		{name: "Lined", kind: kindBasic, build: plainDoc(document.StyleLined)},
		{name: "Grid", kind: kindBasic, build: plainDoc(document.StyleGraph)},
		{name: "Dots", kind: kindBasic, build: plainDoc(document.StyleDotted)},
		{name: "Cornell notes", kind: kindPlanner, build: cornell},
		{name: "Daily planner", kind: kindPlanner, build: dailyPlanner},
		{name: "Weekly planner", kind: kindPlanner, build: weeklyPlanner},
		{name: "To-do list", kind: kindPlanner, build: todoList},
		{name: "Meeting notes", kind: kindPlanner, build: meetingNotes},
		{name: "Whiteboard ∞", kind: kindBasic, build: whiteboard},
	}
}

const (
	kindBasic   = "Plain pages"
	kindPlanner = "Planners and notes"
)

var templateKinds = []string{kindBasic, kindPlanner}

// homeGallery is Home's Templates page: every one, kind by kind.
func (a *App) homeGallery(gtx C) D {
	if a.templates == nil {
		a.templates = newTemplates()
	}
	cw := gtx.Dp(116)
	var rows []layout.FlexChild
	for _, kind := range templateKinds {
		var cards []layout.Widget
		for _, t := range a.templates {
			if t.kind == kind {
				cards = append(cards, func(gtx C) D {
					return layout.Inset{Right: 18, Bottom: 16}.Layout(gtx, func(gtx C) D { return a.templateCard(gtx, t, cw, false) })
				})
			}
		}
		rows = append(rows,
			layout.Rigid(func(gtx C) D { return a.groupTitle(gtx, kind) }),
			layout.Rigid(func(gtx C) D { return flow(gtx, cards...) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// tplThumb is a template's preview as a picture, drawn once for its size:
// the papers are hundreds of lines, too many to draw again each frame. It
// lives with its template, so leaving Home or Page setup frees it.
type tplThumb struct {
	w, h   int
	img    paint.ImageOp
	failed bool
	done   atomic.Bool // img and failed are set
}

// templateThumb is t's preview w × h px, made in the background.
func (a *App) templateThumb(t *template, w, h int) *tplThumb {
	if t.thumb != nil && t.thumb.w == w && t.thumb.h == h {
		return t.thumb
	}
	th, page := &tplThumb{w: w, h: h}, t.page
	t.thumb = th
	go func() {
		img, err := export.Thumbnail(page, w, h)
		if err == nil {
			th.img = paint.NewImageOp(img)
		}
		th.failed = err != nil
		th.done.Store(true)
		a.redraw()
	}()
	return th
}

// templateCard is a small preview of the template's first page and its name.
func (a *App) templateCard(gtx C, t *template, w int, active bool) D {
	if t.page == nil {
		t.page = t.build().Pages[0]
		if t.page.Infinite { // preview the endless dot grid as a sheet of it
			t.page = document.NewPage(a4H, a4W, document.StyleDotted, document.White)
		}
	}
	return t.btn.Layout(gtx, func(gtx C) D {
		p := t.page
		const edge = 2 // px, for the ring
		full := w
		w := w - 2*edge
		ph := w * 4 / 3
		defer op.Offset(image.Pt(edge, edge)).Push(gtx.Ops).Pop()
		k := min(float32(w)/p.Width, float32(ph)/p.Height)
		pw, phh := int(p.Width*k+0.5), int(p.Height*k+0.5)
		box := image.Rect((w-pw)/2, ph-phh, (w-pw)/2+pw, ph)
		hover, press, on := a.motion(gtx, &t.btn, active)
		defer pressed(gtx, image.Pt(w, ph), press).Pop()
		ring := blend(cardLine, cAccent, max(hover, on))
		paint.FillShape(gtx.Ops, cShadow, clip.UniformRRect(box.Add(image.Pt(0, gtx.Dp(3))).Inset(-1), gtx.Dp(6)).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, ring, clip.UniformRRect(box.Inset(-2), gtx.Dp(6)).Op(gtx.Ops))
		cl := clip.UniformRRect(box, gtx.Dp(4)).Push(gtx.Ops)
		switch th := a.templateThumb(t, w, ph); {
		case !th.done.Load():
			paint.Fill(gtx.Ops, p.Background.Color)
		case th.failed: // no offscreen drawing here: draw it as it is
			tr := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(k, k)).Offset(f32.Pt(float32(box.Min.X), float32(box.Min.Y)))).Push(gtx.Ops)
			canvas.DrawPage(gtx.Ops, p, nil)
			tr.Pop()
		default:
			tr := op.Offset(box.Min).Push(gtx.Ops)
			th.img.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			tr.Pop()
		}
		cl.Pop()
		tt := op.Offset(image.Pt(0, ph+gtx.Dp(6))).Push(gtx.Ops)
		col := blend(cMuted, cText, max(hover, on))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, w
		d := a.text(gtx, t.name, col, 11.5)
		tt.Pop()
		return D{Size: image.Pt(full, 2*edge+ph+gtx.Dp(6)+d.Size.Y)}
	})
}

// templateClicks starts a notebook from the clicked template.
func (a *App) templateClicks(gtx C) {
	for _, t := range a.templates {
		if t.btn.Clicked(gtx) {
			if a.doc.Dirty && !isEmpty(a.doc) {
				a.saveNow(a.savePath())
			}
			a.setDocument(t.build(), "")
			stats.Count("notebook.new")
			a.home = false
			a.notify("New " + t.name + " notebook")
		}
	}
}
