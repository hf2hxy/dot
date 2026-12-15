package ui

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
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
)

// exportState is the Export as PDF dialog: which pages, a few options,
// and the file size. The PDF is built in the background as the choices
// change (that's how the size is known) and reused when you export.
type exportState struct {
	on            bool
	modes         [3]widget.Clickable // all, current, range
	mode          int
	from, to      widget.Editor
	ruling, blank widget.Bool // keep lines & grid; skip blank pages
	qualities     [3]widget.Clickable
	quality       export.Quality // kept between exports
	print         widget.Bool    // print-friendly: no big fills or dark paper
	numbers, date widget.Bool    // a small page number; today's date
	header        widget.Editor  // text along the top of each page
	cancel, save  widget.Clickable
	formats       [2]widget.Clickable // PDF, PNG

	key  string // the choices data (or the build in flight) is for
	busy bool
	data []byte
	err  error
}

const (
	exportAll = iota
	exportCurrent
	exportRange
)

func (a *App) exportPDF() {
	s := &a.exportUI
	n := len(a.doc.Pages)
	if !s.on {
		s.mode = exportAll
		for _, e := range []*widget.Editor{&s.from, &s.to} {
			e.SingleLine, e.Submit, e.Filter = true, true, "0123456789"
		}
		s.ruling.Value, s.blank.Value = true, false
		s.header.SingleLine = true
	}
	s.from.SetText("1")
	s.to.SetText(strconv.Itoa(n))
	s.on, s.key, s.data = true, "", nil
	a.showMenu, a.showHelp, a.showStyle = false, false, false
}

// exportPages is the 0-based pages the dialog has chosen, or why none.
func (a *App) exportPages() ([]int, string) {
	s := &a.exportUI
	n := len(a.doc.Pages)
	lo, hi := 1, n
	switch s.mode {
	case exportCurrent:
		lo = a.cv.Current() + 1
		hi = lo
	case exportRange:
		f, err1 := strconv.Atoi(strings.TrimSpace(s.from.Text()))
		t, err2 := strconv.Atoi(strings.TrimSpace(s.to.Text()))
		if err1 != nil || err2 != nil {
			return nil, "Enter the first and last page"
		}
		if f > t {
			f, t = t, f
		}
		if f < 1 || t > n {
			return nil, fmt.Sprintf("Pages go from 1 to %d", n)
		}
		lo, hi = f, t
	}
	var out []int
	for i := lo - 1; i < hi; i++ {
		if s.blank.Value && blankPage(a.doc.Pages[i]) {
			continue
		}
		out = append(out, i)
	}
	if len(out) == 0 {
		return nil, "Every chosen page is blank"
	}
	return out, ""
}

func blankPage(p *document.Page) bool {
	if p.Background.Type == "pdf" || p.Background.Type == "pixmap" {
		return false
	}
	for _, l := range p.Layers {
		if !l.Hidden && len(l.Items) > 0 {
			return false
		}
	}
	return true
}

// exportDoc is a copy of the chosen pages, safe to write in the background.
func (a *App) exportDoc(pages []int) *document.Document {
	snap := a.doc.Snapshot()
	d := &document.Document{}
	for _, i := range pages {
		p := snap.Pages[i].Cropped(36) // unlimited canvases export as what's drawn
		if !a.exportUI.ruling.Value && p.Background.Type == "solid" {
			p.Background.Style = document.StylePlain
		}
		if a.exportUI.print.Value {
			p = export.PrintFriendly(p)
		}
		d.Pages = append(d.Pages, p)
	}
	s := &a.exportUI
	header, date := strings.TrimSpace(s.header.Text()), ""
	if s.date.Value {
		date = time.Now().Format("2 Jan 2006")
	}
	for i, p := range d.Pages {
		num := ""
		if s.numbers.Value {
			num = strconv.Itoa(i + 1)
		}
		decorate(p, header, date, num)
	}
	return d
}

// decorate adds a header (top left), date (top right) and page number
// (bottom centre) to an export copy of a page, small and grey, on a layer
// of their own.
func decorate(p *document.Page, header, date, num string) {
	if header == "" && date == "" && num == "" {
		return
	}
	col := color.NRGBA{0x80, 0x84, 0x8c, 0xff}
	if document.IsDark(p.Background.Color) {
		col = color.NRGBA{0xa0, 0xa4, 0xac, 0xff}
	}
	const size, edge = 9, 22
	var items []document.Item
	add := func(x, y float32, s string) {
		items = append(items, document.NewText(f32.Pt(x, y), size, col, s))
	}
	if header != "" {
		add(36, edge-size, header)
	}
	if date != "" {
		add(p.Width-36-canvas.MeasureLine("Sans", size, date), edge-size, date)
	}
	if num != "" {
		add((p.Width-canvas.MeasureLine("Sans", size, num))/2, p.Height-edge, num)
	}
	p.Layers = append(p.Layers, &document.Layer{Items: items})
}

// updateExport starts a background build when the choices changed and
// none is running (typing a range never queues up builds).
func (a *App) updateExport(pages []int) {
	s := &a.exportUI
	key := a.exportKey(pages)
	if pages == nil || s.busy || key == s.key {
		return
	}
	s.key, s.busy, s.data, s.err = key, true, nil, nil
	d := a.exportDoc(pages)
	a.async(func() func() {
		var buf bytes.Buffer
		err := export.FinalPDFQuality(&buf, d, s.quality)
		return func() {
			s.busy = false
			if s.key == key {
				s.data, s.err = buf.Bytes(), err
			}
		}
	})
}

// exportKey identifies the choices a built PDF is for.
func (a *App) exportKey(pages []int) string {
	s := &a.exportUI
	return fmt.Sprint(pages, s.ruling.Value, s.print.Value, s.quality, s.numbers.Value, s.date.Value, s.header.Text(), a.doc.Edits)
}

func (a *App) saveExport() {
	s := &a.exportUI
	pages, msg := a.exportPages()
	if pages == nil {
		a.notify(msg)
		return
	}
	data := s.data
	if s.busy || s.key != a.exportKey(pages) || data == nil {
		var buf bytes.Buffer
		if err := export.FinalPDFQuality(&buf, a.exportDoc(pages), s.quality); err != nil {
			a.notify("Export failed: " + err.Error())
			return
		}
		data = buf.Bytes()
	} else if s.err != nil {
		a.notify("Export failed: " + s.err.Error())
		return
	}
	name := a.baseName() + " (annotated).pdf"
	if len(pages) < len(a.doc.Pages) {
		if len(pages) == 1 {
			name = fmt.Sprintf("%s page %d.pdf", a.baseName(), pages[0]+1)
		} else {
			name = fmt.Sprintf("%s pages %d-%d.pdf", a.baseName(), pages[0]+1, pages[len(pages)-1]+1)
		}
	}
	s.on, s.data = false, nil
	a.exportBytes(name, data, fmt.Sprintf("Exported %d %s · %s", len(pages), plural(len(pages), "page"), humanSize(len(data))))
}

func (a *App) exportClicks(gtx C) {
	s := &a.exportUI
	for i := range s.modes {
		if s.modes[i].Clicked(gtx) {
			s.mode = i
			if i == exportRange {
				gtx.Execute(key.FocusCmd{Tag: &s.from})
			}
		}
	}
	for i := range s.qualities {
		if s.qualities[i].Clicked(gtx) {
			s.quality = export.Quality(i)
		}
	}
	for _, e := range []*widget.Editor{&s.from, &s.to} {
		for {
			ev, ok := e.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				a.saveExport() // Return in a page field exports
			}
		}
	}
	if s.cancel.Clicked(gtx) {
		s.on, s.data = false, nil
	}
	if s.save.Clicked(gtx) {
		a.saveExport()
	}
	if s.formats[1].Clicked(gtx) { // PNG: the current page as an image
		s.on, s.data = false, nil
		a.openPNGExport()
	}
}

func (a *App) exportDialog(gtx C) {
	s := &a.exportUI
	a.exportClicks(gtx)
	if !s.on {
		return
	}
	n := len(a.doc.Pages)
	pages, problem := a.exportPages()
	a.updateExport(pages)

	paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x70}, clip.Rect{Max: gtx.Constraints.Max}.Op())
	block(gtx, image.Rectangle{Max: gtx.Constraints.Max}, 0)
	at(gtx, layout.Center, layout.Inset{}, func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(420))
		gtx.Constraints.Min = image.Point{}
		return card(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					l := material.H6(a.th, "Export as PDF")
					l.Color = cText
					return layout.Inset{Bottom: 4}.Layout(gtx, l.Layout)
				}),
				layout.Rigid(func(gtx C) D { return a.exportFormats(gtx, &s.formats, 0) }),
				layout.Rigid(func(gtx C) D { return a.title(gtx, "PAGES") }),
				layout.Rigid(func(gtx C) D {
					return flow(gtx,
						func(gtx C) D {
							return a.chip(gtx, &s.modes[exportAll], fmt.Sprintf("All (%d)", n), s.mode == exportAll)
						},
						func(gtx C) D {
							return a.chip(gtx, &s.modes[exportCurrent], fmt.Sprintf("Current (page %d)", a.cv.Current()+1), s.mode == exportCurrent)
						},
						func(gtx C) D { return a.chip(gtx, &s.modes[exportRange], "Range", s.mode == exportRange) },
					)
				}),
				layout.Rigid(func(gtx C) D {
					if s.mode != exportRange {
						return D{}
					}
					return layout.Inset{Top: 2, Bottom: 4}.Layout(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return a.text(gtx, "From page", cText, 13) }),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(func(gtx C) D { return a.field(gtx, &s.from, "1") }),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(func(gtx C) D { return a.text(gtx, "to", cText, 13) }),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(func(gtx C) D { return a.field(gtx, &s.to, strconv.Itoa(n)) }),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(func(gtx C) D { return a.text(gtx, fmt.Sprintf("of %d", n), cMuted, 13) }),
						)
					})
				}),
				layout.Rigid(func(gtx C) D { return a.title(gtx, "OPTIONS") }),
				layout.Rigid(func(gtx C) D { return a.toggle(gtx, &s.ruling, "Page lines, grid & dots") }),
				layout.Rigid(func(gtx C) D { return a.toggle(gtx, &s.print, "Print-friendly (no dark paper or big fills)") }),
				layout.Rigid(func(gtx C) D { return a.toggle(gtx, &s.blank, "Skip blank pages") }),
				layout.Rigid(func(gtx C) D { return a.toggle(gtx, &s.numbers, "Page numbers (small, at the bottom)") }),
				layout.Rigid(func(gtx C) D { return a.toggle(gtx, &s.date, "Today's date (top right)") }),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								gtx.Constraints.Min.X = gtx.Dp(64)
								return a.text(gtx, "Header", cText, 13)
							}),
							layout.Flexed(1, func(gtx C) D {
								m := op.Record(gtx.Ops)
								dims := layout.Inset{Top: 7, Bottom: 7, Left: 9, Right: 9}.Layout(gtx, func(gtx C) D {
									gtx.Constraints.Min.X = gtx.Constraints.Max.X
									ed := material.Editor(a.th, &s.header, "Optional: a title on every page")
									ed.Color, ed.HintColor, ed.TextSize = cText, cMuted, unit.Sp(13)
									return ed.Layout(gtx)
								})
								call := m.Stop()
								paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(7)).Op(gtx.Ops))
								call.Add(gtx.Ops)
								return dims
							}),
						)
					})
				}),
				layout.Rigid(func(gtx C) D { return a.title(gtx, "QUALITY") }),
				layout.Rigid(func(gtx C) D {
					names := [3]string{"Original", "Balanced", "Small"}
					var cs []layout.Widget
					for i := range s.qualities {
						cs = append(cs, func(gtx C) D {
							return a.chip(gtx, &s.qualities[i], names[i], s.quality == export.Quality(i))
						})
					}
					return flow(gtx, cs...)
				}),
				layout.Rigid(func(gtx C) D {
					hint := [3]string{
						"Pictures at full resolution, no quality loss. Largest file.",
						"Pictures at print quality (150 DPI). Much smaller; looks the same on screen and paper.",
						"Pictures at screen quality (100 DPI). Smallest, for email and chat; photos get a little soft.",
					}[s.quality]
					return layout.Inset{Top: 2}.Layout(gtx, func(gtx C) D {
						return a.text(gtx, hint+" Ink and text always stay sharp.", cMuted, 12)
					})
				}),
				layout.Rigid(func(gtx C) D { return a.title(gtx, "DETAILS") }),
				layout.Rigid(func(gtx C) D {
					if pages == nil {
						return a.text(gtx, problem, cDanger, 13)
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.detailRow(gtx, "Pages", a.pagesSummary(pages)) }),
						layout.Rigid(func(gtx C) D { return a.detailRow(gtx, "Paper", a.paperSummary(pages)) }),
						layout.Rigid(func(gtx C) D {
							size := "Calculating…"
							switch {
							case s.err != nil:
								size = "Can't export: " + s.err.Error()
							case s.data != nil:
								size = humanSize(len(s.data))
							}
							return a.detailRow(gtx, "File size", size)
						}),
					)
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 14}.Layout(gtx, func(gtx C) D {
						return layout.Flex{Spacing: layout.SpaceStart}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.cancel, "Cancel", false) }),
							layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.save, "Export…", pages != nil) }),
						)
					})
				}),
			)
		})
	})
}

func (a *App) detailRow(gtx C, label, value string) D {
	return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx C) D {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Dp(80)
				return a.text(gtx, label, cMuted, 13)
			}),
			layout.Flexed(1, func(gtx C) D { return a.text(gtx, value, cText, 13) }),
		)
	})
}

func (a *App) pagesSummary(pages []int) string {
	first, last := pages[0]+1, pages[len(pages)-1]+1
	s := fmt.Sprintf("%d %s", len(pages), plural(len(pages), "page"))
	switch {
	case first == last:
		s += fmt.Sprintf(" (page %d)", first)
	case len(pages) == last-first+1:
		s += fmt.Sprintf(" (%d–%d)", first, last)
	default:
		s += fmt.Sprintf(" (%d–%d, blank ones skipped)", first, last)
	}
	return s
}

// paperSummary names the page size ("A4 portrait"), or says they differ.
func (a *App) paperSummary(pages []int) string {
	for _, i := range pages {
		if a.doc.Pages[i].Infinite {
			return "Unlimited pages fitted to their drawing"
		}
	}
	p := a.doc.Pages[pages[0]]
	for _, i := range pages[1:] {
		if q := a.doc.Pages[i]; q.Width != p.Width || q.Height != p.Height {
			return "Mixed sizes"
		}
	}
	w, h := min(p.Width, p.Height), max(p.Width, p.Height)
	orient := "portrait"
	if p.Width > p.Height {
		orient = "landscape"
	}
	for _, ps := range document.PaperSizes {
		if math.Abs(float64(ps.W-w)) < 1 && math.Abs(float64(ps.H-h)) < 1 {
			return ps.Name + " " + orient
		}
	}
	const mm = 25.4 / 72
	return fmt.Sprintf("%.0f × %.0f mm", p.Width*mm, p.Height*mm)
}

func humanSize(n int) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d bytes", n)
	case n < 1000*1000:
		return fmt.Sprintf("%.0f KB", float64(n)/1000)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/1e6)
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// pngExportState is the Export as PNG dialog: this page or all of them
// (one PNG each, in a ZIP), and the scale (1x, 2x, 3x).
type pngExportState struct {
	on      bool
	all     bool                // every page, as a ZIP
	pages   [2]widget.Clickable // this page, all pages
	busy    bool                // a ZIP is being made
	scales  [3]widget.Clickable
	scale   int // 1, 2, or 3 (0 defaults to 3)
	cancel  widget.Clickable
	save    widget.Clickable
	formats [2]widget.Clickable // PDF, PNG
}

var pngScales = [3]int{1, 2, 3}

func (a *App) openPNGExport() {
	if a.pngUI.on || a.pngUI.busy || len(a.doc.Pages) == 0 {
		return
	}
	a.cv.FinishText()
	if a.pngUI.scale == 0 {
		a.pngUI.scale = 3
	}
	a.pngUI.on = true
	a.showMenu, a.showHelp, a.showStyle = false, false, false
}

func (a *App) cancelPNGExport() {
	a.pngUI.on = false
}

func (a *App) savePNGExport() {
	s := &a.pngUI
	s.on = false
	scale := s.scale
	if scale == 0 {
		scale = 3
	}
	if s.all && len(a.doc.Pages) > 1 {
		a.exportPNGZip(float32(scale))
		return
	}
	i := a.cv.Current()
	if i < 0 || i >= len(a.doc.Pages) {
		return
	}
	var buf bytes.Buffer
	if err := export.PNG(&buf, a.doc.Pages[i].Cropped(36), float32(scale)); err != nil {
		a.notify("Export failed: " + err.Error())
		return
	}
	a.exportBytes(fmt.Sprintf("%s page %d.png", a.baseName(), i+1), buf.Bytes(), "Exported page as PNG")
}

// exportPNGZip renders every page as a PNG, in the background, and saves
// them in one ZIP: "<notebook> page 01.png", "… page 02.png" and so on.
func (a *App) exportPNGZip(scale float32) {
	snap, name := a.doc.Snapshot(), a.baseName()
	a.pngUI.busy = true
	a.notify(fmt.Sprintf("Making %d PNGs…", len(snap.Pages)))
	a.async(func() func() {
		data, n, err := pngZip(snap.Pages, name, scale)
		return func() {
			a.pngUI.busy = false
			if err != nil {
				a.notify("Export failed: " + err.Error())
				return
			}
			a.exportBytes(name+" PNG.zip", data, fmt.Sprintf("Exported %d pages as PNG (ZIP)", n))
		}
	})
}

// pngZip is a ZIP of pages as PNGs, numbered so they sort in order, and
// how many went in (a page with nothing to show, an empty unlimited one,
// is left out). PNGs are compressed already, so they're stored as they are.
func pngZip(pages []*document.Page, name string, scale float32) ([]byte, int, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	digits, n := max(2, len(strconv.Itoa(len(pages)))), 0
	for i, p := range pages {
		p = p.Cropped(36)
		if sz, _ := export.PNGSize(p, scale); sz.X <= 0 || sz.Y <= 0 {
			continue
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%s page %0*d.png", name, digits, i+1), Method: zip.Store, Modified: time.Now()})
		if err == nil {
			err = export.PNG(w, p, scale)
		}
		if err != nil {
			return nil, 0, fmt.Errorf("page %d: %w", i+1, err)
		}
		n++
	}
	if err := zw.Close(); err != nil {
		return nil, 0, err
	}
	if n == 0 {
		return nil, 0, errors.New("every page is empty")
	}
	return buf.Bytes(), n, nil
}

func (a *App) pngExportClicks(gtx C) {
	s := &a.pngUI
	for i := range s.pages {
		if s.pages[i].Clicked(gtx) {
			s.all = i == 1
		}
	}
	for i := range s.scales {
		if s.scales[i].Clicked(gtx) {
			s.scale = pngScales[i]
		}
	}
	if s.cancel.Clicked(gtx) {
		a.cancelPNGExport()
	}
	if s.on && s.formats[0].Clicked(gtx) { // back to PDF
		a.cancelPNGExport()
		a.exportPDF()
	}
	if s.save.Clicked(gtx) {
		a.savePNGExport()
	}
}

func (a *App) pngExportDialog(gtx C) {
	s := &a.pngUI
	a.pngExportClicks(gtx)
	if !s.on {
		return
	}
	if s.scale == 0 {
		s.scale = 3
	}
	i := a.cv.Current()
	all := s.all && len(a.doc.Pages) > 1
	var res string
	if i >= 0 && i < len(a.doc.Pages) {
		sz, eff := export.PNGSize(a.doc.Pages[i].Cropped(36), float32(s.scale))
		res = fmt.Sprintf("%d × %d px", sz.X, sz.Y)
		if eff > 0 && eff < float32(s.scale)-0.05 {
			res += fmt.Sprintf(" (capped at %.1f×)", eff)
		}
	}

	paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x70}, clip.Rect{Max: gtx.Constraints.Max}.Op())
	block(gtx, image.Rectangle{Max: gtx.Constraints.Max}, 0)
	at(gtx, layout.Center, layout.Inset{}, func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(360))
		gtx.Constraints.Min = image.Point{}
		return card(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					l := material.H6(a.th, "Export as PNG")
					l.Color = cText
					return layout.Inset{Bottom: 4}.Layout(gtx, l.Layout)
				}),
				layout.Rigid(func(gtx C) D { return a.exportFormats(gtx, &s.formats, 1) }),
				layout.Rigid(func(gtx C) D {
					if len(a.doc.Pages) < 2 {
						return D{}
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.title(gtx, "PAGES") }),
						layout.Rigid(func(gtx C) D {
							return flow(gtx,
								func(gtx C) D {
									return a.chip(gtx, &s.pages[0], fmt.Sprintf("This page (%d)", i+1), !s.all)
								},
								func(gtx C) D {
									return a.chip(gtx, &s.pages[1], fmt.Sprintf("All %d pages · ZIP", len(a.doc.Pages)), s.all)
								},
							)
						}),
					)
				}),
				layout.Rigid(func(gtx C) D { return a.title(gtx, "SCALE") }),
				layout.Rigid(func(gtx C) D {
					var cs []layout.Widget
					for idx, v := range pngScales {
						cs = append(cs, func(gtx C) D {
							return a.chip(gtx, &s.scales[idx], fmt.Sprintf("%d×", v), s.scale == v)
						})
					}
					return flow(gtx, cs...)
				}),
				layout.Rigid(func(gtx C) D { return a.title(gtx, "DETAILS") }),
				layout.Rigid(func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							if all {
								return a.detailRow(gtx, "Pages", fmt.Sprintf("all %d, one PNG each, in a ZIP", len(a.doc.Pages)))
							}
							return a.detailRow(gtx, "Page", fmt.Sprintf("%d of %d", i+1, len(a.doc.Pages)))
						}),
						layout.Rigid(func(gtx C) D {
							if all {
								return a.detailRow(gtx, "This page", res)
							}
							return a.detailRow(gtx, "Resolution", res)
						}),
					)
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 14}.Layout(gtx, func(gtx C) D {
						return layout.Flex{Spacing: layout.SpaceStart}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.cancel, "Cancel", false) }),
							layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.save, "Export…", true) }),
						)
					})
				}),
			)
		})
	})
}

// exportFormats is the PDF / PNG switch at the top of both export dialogs
// (on is the one showing), so Cmd/Ctrl+E reaches either.
func (a *App) exportFormats(gtx C, cs *[2]widget.Clickable, on int) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return a.title(gtx, "FORMAT") }),
		layout.Rigid(func(gtx C) D {
			return flow(gtx,
				func(gtx C) D { return a.chip(gtx, &cs[0], "PDF", on == 0) },
				func(gtx C) D { return a.chip(gtx, &cs[1], "PNG images", on == 1) },
			)
		}),
	)
}
