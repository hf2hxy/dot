package ui

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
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
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/account"
	"dot/internal/i18n"
	"dot/internal/stats"
)

// The Analytics page, opened from Home: minutes of writing per day as a
// contribution graph, totals and streaks, the tools used most, and badges.
// A badge opens large when clicked.

type statsState struct {
	on              bool
	list            widget.List
	resetBtn        widget.Clickable
	confirm         bool          // the reset dialog is open
	confirmEd       widget.Editor // type your email (or "reset") to allow it
	wrongConfirm    bool          // what was typed didn't match
	yes, no, dimmer widget.Clickable
	grid            struct{} // pointer tag for the graph
	hover           image.Point
	hovering        bool
	hoverTip        string
	data            stats.Data
	sum             stats.Summary
	at              time.Time // when data was read

	year     int // the year the graph shows; 0 for the last 12 months
	yearOpen bool
	yearBtn  widget.Clickable
	yearAway widget.Clickable // outside the open year list: closes it
	yearBtns []widget.Clickable

	recapBtns  []widget.Clickable
	recapOpen  string // the recap shown large ("" for none)
	recapSave  widget.Clickable
	recapShow  widget.Clickable // open the Recaps folder
	recapClose widget.Clickable

	badgeBtns []widget.Clickable
	open      int // the badge shown large; -1 for none
	openAt    time.Time
	closeAll  widget.Clickable // the dimmer around it
	closeBtn  widget.Clickable
	cardBlock widget.Clickable // the large card itself (keeps clicks off the dimmer)
}

var gAnalytics = iconGlyph(icons.EditorInsertChart)

// badgeGlyphs pick each kind of badge's icon.
var badgeGlyphs = map[string]glyph{
	"time": iconGlyph(icons.DeviceAccessTime), "streak": iconGlyph(icons.ImageFlashOn),
	"day": iconGlyph(icons.ImageTimer), "night": iconGlyph(icons.ImageBrightness3),
	"morning": iconGlyph(icons.ImageWBSunny), "ink": iconGlyph(icons.ContentGesture),
	"pen": gPen, "rainbow": iconGlyph(icons.ImagePalette), "calligraphy": gRename,
	"brush": iconGlyph(icons.ImageBrush), "highlight": gHighlight, "shape": gShape,
	"text": gText, "erase": gEraser, "lasso": gSelect, "laser": gLaser,
	"page": gSetup, "notebook": iconGlyph(icons.AVLibraryBooks), "pdf": gPDF,
	"export": gExport, "calendar": iconGlyph(icons.ActionEvent), "fill": gFill,
	"level": iconGlyph(icons.ActionStars), "recap": iconGlyph(icons.ImagePhotoLibrary), "update": gExport,
}

// openStats shows the Analytics page.
func (a *App) openStats() {
	a.recordLibrary()
	stats.MarkSeen(time.Now()) // what's new is now seen
	a.homeUI.sumAt = time.Time{}
	a.leavePages()
	s := &a.statsUI
	s.on, s.confirm, s.at, s.open = true, false, time.Time{}, -1
	s.year, s.yearOpen = 0, false
	s.list.Position = layout.Position{}
}

// recordLibrary notes how many notebooks and pages Home shows, so badges
// for a big library count notebooks made before stats existed.
func (a *App) recordLibrary() {
	var pages int64
	for _, n := range a.homeUI.all { // every folder, not just the open one
		pages += int64(max(n.pages, 1))
	}
	stats.Peak("library.notebooks", int64(len(a.homeUI.all)))
	stats.Peak("library.pages", pages)
}

// closeStatsLayer closes the topmost thing on the page (Esc): the large
// badge, the reset question, or the page itself.
func (a *App) closeStatsLayer() {
	s := &a.statsUI
	switch {
	case s.yearOpen:
		s.yearOpen = false
	case s.open >= 0 || s.recapOpen != "":
		s.open, s.recapOpen = -1, ""
	case s.confirm:
		s.confirm = false
	default:
		s.on = false
	}
}

func (a *App) statsClicks(gtx C) {
	s := &a.statsUI
	if s.resetBtn.Clicked(gtx) {
		s.confirm, s.wrongConfirm = true, false
		s.confirmEd.SingleLine, s.confirmEd.Submit = true, true
		s.confirmEd.SetText("")
		gtx.Execute(key.FocusCmd{Tag: &s.confirmEd})
	}
	if s.no.Clicked(gtx) || s.dimmer.Clicked(gtx) {
		s.confirm = false
	}
	submit := false
	for {
		ev, ok := s.confirmEd.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			submit = true // Return in the field is the same as the button
		case widget.ChangeEvent:
			s.wrongConfirm = false
		}
	}
	if (s.yes.Clicked(gtx) || submit) && s.confirm {
		if !strings.EqualFold(strings.TrimSpace(s.confirmEd.Text()), resetWord()) {
			s.wrongConfirm = true
		} else {
			stats.Reset()
			s.confirm, s.at = false, time.Time{}
			s.confirmEd.SetText("")
			a.notify("Analytics reset")
		}
	}
	if len(s.badgeBtns) != len(stats.Badges) {
		s.badgeBtns = make([]widget.Clickable, len(stats.Badges))
	}
	for i := range s.badgeBtns {
		if s.badgeBtns[i].Clicked(gtx) {
			s.open, s.openAt = i, gtx.Now
		}
	}
	if s.yearBtn.Clicked(gtx) {
		s.yearOpen = !s.yearOpen
	}
	if s.yearAway.Clicked(gtx) {
		s.yearOpen = false
	}
	years := append([]int{0}, graphYears(s.data, gtx.Now)...)
	for i := range s.yearBtns {
		if s.yearBtns[i].Clicked(gtx) && i < len(years) {
			s.year, s.yearOpen = years[i], false
		}
	}
	if s.closeAll.Clicked(gtx) || s.closeBtn.Clicked(gtx) || s.recapClose.Clicked(gtx) {
		s.open, s.recapOpen = -1, ""
	}
	keys := shownRecaps(s.data)
	for i := range s.recapBtns {
		if s.recapBtns[i].Clicked(gtx) && i < len(keys) {
			s.recapOpen, s.openAt = keys[i], gtx.Now
		}
	}
	if s.recapSave.Clicked(gtx) && s.recapOpen != "" {
		r := stats.RecapFor(s.data, s.recapOpen, gtx.Now.Location())
		if data, err := a.recapPNG(r); err == nil {
			a.exportBytes(recapFile(r), data, "Saved "+recapFile(r))
		}
	}
	if s.recapShow.Clicked(gtx) {
		os.MkdirAll(a.recapDir(), 0o755)
		openExternal(a.recapDir())
	}
	s.cardBlock.Clicked(gtx) // clicks on the large card do nothing
}

func (a *App) statsView(gtx C) D {
	s := &a.statsUI
	if gtx.Now.Sub(s.at) > time.Second { // fresh numbers, at most once a second
		s.data, s.at = stats.Snapshot(), gtx.Now
		s.sum = stats.Summarise(s.data, gtx.Now)
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second)})
	}
	if len(s.badgeBtns) != len(stats.Badges) {
		s.badgeBtns = make([]widget.Clickable, len(stats.Badges))
	}
	modal := s.open >= 0 && s.open < len(stats.Badges) || s.recapOpen != ""
	var rec op.MacroOp
	if modal {
		rec = op.Record(gtx.Ops) // the page, to be drawn blurred
	}
	paint.Fill(gtx.Ops, homeBG)
	s.list.Axis = layout.Vertical
	padDp := pagePad(gtx)
	width := gtx.Constraints.Max.X - 2*gtx.Dp(padDp)

	// Badges in rows of as many as fit.
	cols := max(1, (width+gtx.Dp(14))/(gtx.Dp(230)+gtx.Dp(14)))
	rows := (len(stats.Badges) + cols - 1) / cols
	head := []layout.Widget{a.statsHeader, a.statsTiles, a.statsGraph, a.statsTools, a.badgesTitle}
	total := len(head) + rows + 1
	d := a.scroll(&s.list).Layout(gtx, total, func(gtx C, i int) D {
		in := layout.Inset{Left: padDp, Right: padDp}
		switch {
		case i < len(head):
			return in.Layout(gtx, head[i])
		case i < len(head)+rows:
			r := i - len(head)
			return in.Layout(gtx, func(gtx C) D { return a.badgeRow(gtx, r*cols, cols) })
		}
		return in.Layout(gtx, a.statsFooter)
	})
	if modal {
		blurred(gtx, rec.Stop())
		if s.recapOpen != "" {
			a.recapModal(gtx, stats.RecapFor(s.data, s.recapOpen, gtx.Now.Location()))
		} else {
			a.badgeModal(gtx, stats.Badges[s.open])
		}
	}
	if s.confirm {
		a.resetDialog(gtx)
	}
	return d
}

// statsHeader: the page's name, since when, how many badges are earned,
// then your level and recaps.
func (a *App) statsHeader(gtx C) D {
	s := &a.statsUI
	since := s.data.Since
	for k := range s.data.Days {
		if k < since {
			since = k
		}
	}
	if t, err := time.Parse("2006-01-02", since); err == nil {
		since = t.Format("2 Jan 2006")
	}
	got := 0
	for _, b := range stats.Badges {
		if _, ok := s.data.Badges[b.ID]; ok {
			got++
		}
	}
	lv := a.currentLevel(gtx.Now)
	reset := func(gtx C) D { return a.filledButton(gtx, &s.resetBtn, gDelete, "Reset analytics", danger) }
	avatar := func(gtx C) D { return a.avatarRing(gtx, gtx.Dp(60), lv, false) }
	level := func(gtx C) D { return a.xpBar(gtx, lv) }
	gap := layout.Rigid(layout.Spacer{Width: 16}.Layout)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return a.pageTitle(gtx, "Analytics", fmt.Sprintf("Counting since %s  ·  %d of %d badges earned", since, got, len(stats.Badges)), reset)
		}),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx C) D {
				return panel(gtx, gtx.Constraints.Max.X, func(gtx C) D {
					if fitsInRow(gtx, gtx.Dp(16), avatar, level, a.recapBox) {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(avatar), gap, layout.Flexed(1, level), layout.Rigid(a.recapBox))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(avatar), gap, layout.Flexed(1, level))
						}),
						layout.Rigid(func(gtx C) D { return layout.Inset{Top: 12}.Layout(gtx, a.recapBox) }),
					)
				})
			})
		}),
	)
}

// fmtDur writes seconds as "47 min" or "3 h 05 min".
func fmtDur(sec int64) string {
	if sec > 0 && sec < 60 {
		return "< 1 min"
	}
	m := sec / 60
	if m < 60 {
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%d h %02d min", m/60, m%60)
}

func plural2(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// statsTiles: the headline numbers, each in its own colour.
func (a *App) statsTiles(gtx C) D {
	s := a.statsUI.sum
	type tile struct {
		label, value, sub string
		g                 glyph
		c1, c2            color.NRGBA
	}
	tiles := []tile{
		{"Today", fmtDur(s.Today), "of writing", iconGlyph(icons.DeviceAccessTime), hueViolet, hueBlue},
		{"This week", fmtDur(s.Week), "since Monday", iconGlyph(icons.ActionDateRange), hueBlue, hueTeal},
		{"All time", fmtDur(s.Total), fmt.Sprintf("on %d %s", s.ActiveDays, plural2(s.ActiveDays, "day", "days")), iconGlyph(icons.ActionTrendingUp), hueTeal, hueGreen},
		{"Streak", fmt.Sprintf("%d %s", s.Streak, plural2(s.Streak, "day", "days")), "in a row, now", iconGlyph(icons.ImageFlashOn), hueOrange, hueRed},
		{"Longest streak", fmt.Sprintf("%d %s", s.Longest, plural2(s.Longest, "day", "days")), "best run", iconGlyph(icons.ActionStars), hueYellow, hueOrange},
		{"Strokes", stats.Commas(s.Strokes), "pen and highlighter", iconGlyph(icons.ContentGesture), huePink, hueViolet},
	}
	gap := gtx.Dp(14)
	w := gtx.Constraints.Max.X
	cols := max(1, min(len(tiles), (w+gap)/(gtx.Dp(160)+gap)))
	if cols == 4 || cols == 5 { // even rows of the six
		cols = 3
	}
	tw := (w - (cols-1)*gap) / cols
	var rows []layout.FlexChild
	for r := 0; r*cols < len(tiles); r++ {
		var ch []layout.FlexChild
		for c := 0; c < cols && r*cols+c < len(tiles); c++ {
			t := tiles[r*cols+c]
			if c > 0 {
				ch = append(ch, layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gap, 0)} }))
			}
			ch = append(ch, layout.Rigid(func(gtx C) D {
				return panel(gtx, tw, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									sz := gtx.Dp(28)
									r := image.Rectangle{Max: image.Pt(sz, sz)}
									gradient(gtx, r, t.c1, t.c2, clip.UniformRRect(r, gtx.Dp(8)).Op(gtx.Ops))
									isz := gtx.Dp(16)
									o := op.Offset(image.Pt((sz-isz)/2, (sz-isz)/2)).Push(gtx.Ops)
									t.g(gtx, isz, cWhite)
									o.Pop()
									return D{Size: r.Max}
								}),
								layout.Rigid(func(gtx C) D {
									return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D { return a.text(gtx, t.label, cMuted, 13) })
								}),
							)
						}),
						layout.Rigid(func(gtx C) D {
							return layout.Inset{Top: 10, Bottom: 2}.Layout(gtx, func(gtx C) D {
								l := material.H6(a.th, t.value)
								l.Font.Weight, l.Color, l.MaxLines = font.Bold, cText, 1
								return l.Layout(gtx)
							})
						}),
						layout.Rigid(func(gtx C) D { return a.text(gtx, t.sub, cMuted, 12) }),
					)
				})
			}))
		}
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: unit.Dp(float32(gap) / gtx.Metric.PxPerDp)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{}.Layout(gtx, ch...)
			})
		}))
	}
	return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

// panel is a flat Home-style card of width w.
func panel(gtx C, w int, content layout.Widget) D {
	return colorPanel(gtx, w, color.NRGBA{}, content)
}

// colorPanel is a card with an edge tinted c1 (plain when it's zero).
func colorPanel(gtx C, w int, c1 color.NRGBA, content layout.Widget) D {
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
	m := op.Record(gtx.Ops)
	dims := layout.UniformInset(16).Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return content(gtx)
	})
	call := m.Stop()
	r := image.Rectangle{Max: dims.Size}
	rad := gtx.Dp(12)
	paint.FillShape(gtx.Ops, cardBG, clip.UniformRRect(r, rad).Op(gtx.Ops))
	line := cardLine
	if c1.A > 0 {
		line = tint(c1, 0.35)
	}
	paint.FillShape(gtx.Ops, line, clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: 1}.Op())
	call.Add(gtx.Ops)
	return dims
}

// The graph's colour is a smooth green scale by time, like GitHub's: a day
// with a little writing is a deep green (still clear of an empty day), and it
// gets brighter as the day's time goes up, reaching full green at heatFull.
// On the light theme it runs from a pale green to a deep one.
const heatFull = 12 * 60 * 60 // seconds: 12 hours or more is the brightest

var (
	heatDarkStops  = []color.NRGBA{rgb(0x4a1d6e), rgb(0x7e22ce), rgb(0xa855f7), rgb(0xe9d5ff)}
	heatLightStops = []color.NRGBA{rgb(0xe9d5ff), rgb(0xc084fc), rgb(0x9333ea), rgb(0x581c87)}
)

// heatShade interpolates along stops from the first (any writing) to the last (heatFull or more).
func heatShade(sec int64, stops []color.NRGBA) color.NRGBA {
	if len(stops) == 0 {
		return cardLine
	}
	if len(stops) == 1 || sec <= 0 {
		return stops[0]
	}
	t := float32(min(sec, heatFull)) / heatFull
	scaled := t * float32(len(stops)-1)
	i := min(int(scaled), len(stops)-2)
	f := scaled - float32(i)
	lo, hi := stops[i], stops[i+1]
	mix := func(a, b uint8) uint8 { return uint8(float32(a) + (float32(b)-float32(a))*f + 0.5) }
	return color.NRGBA{mix(lo.R, hi.R), mix(lo.G, hi.G), mix(lo.B, hi.B), 0xff}
}

// heat is the colour for a day with sec seconds of use.
func heat(sec int64) color.NRGBA {
	if sec <= 0 {
		return cardLine
	}
	if lightTheme {
		return heatShade(sec, heatLightStops)
	}
	return heatShade(sec, heatDarkStops)
}

// heatLevels are sample days along the scale (for the legend): none, a
// minute, then 3, 6, 9 and 12 hours.
var heatLevels = []int64{0, 60, 3 * 3600, 6 * 3600, 9 * 3600, heatFull}

// graphRange is the stretch of days the graph shows: the last year up to
// today ("Recent"), or one calendar year.
type graphRange struct {
	from, to time.Time // the first and last day shown (to is never after today)
	first    time.Time // the Monday of the first column
	weeks    int
	label    string // "in the last year", "in 2026"
}

func (a *App) graphRange(now time.Time, weeksFit int) graphRange {
	s := &a.statsUI
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()) }
	monday := func(t time.Time) time.Time { return t.AddDate(0, 0, -int(t.Weekday()+6)%7) }
	today := day(now)
	if s.year == 0 {
		weeks := max(4, min(53, weeksFit))
		first := monday(today).AddDate(0, 0, -7*(weeks-1))
		return graphRange{from: first, to: today, first: first, weeks: weeks, label: "in the last year"}
	}
	from := time.Date(s.year, 1, 1, 0, 0, 0, 0, now.Location())
	to := time.Date(s.year, 12, 31, 0, 0, 0, 0, now.Location())
	first := monday(from)
	weeks := int(to.Sub(first).Hours()/24)/7 + 1
	if to.After(today) {
		to = today
	}
	return graphRange{from: from, to: to, first: first, weeks: weeks, label: fmt.Sprintf("in %d", s.year)}
}

// graphYears are the years with any writing, newest first (this year
// always, so it can be picked before there's data).
func graphYears(d stats.Data, now time.Time) []int {
	seen := map[int]bool{now.Year(): true}
	for k := range d.Days {
		var y int
		if _, err := fmt.Sscanf(k, "%d-", &y); err == nil && y > 1900 {
			seen[y] = true
		}
	}
	var ys []int
	for y := range seen {
		ys = append(ys, y)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ys)))
	return ys
}

// rangeSum is the time written between from and to, and the busiest day.
func rangeSum(d stats.Data, from, to time.Time) (total, best int64) {
	f, t := from.Format("2006-01-02"), to.Format("2006-01-02")
	for k, v := range d.Days {
		if k >= f && k <= t {
			total += v
			best = max(best, v)
		}
	}
	return total, best
}

func (a *App) statsGraph(gtx C) D {
	s := &a.statsUI
	r := a.graphRange(gtx.Now, (gtx.Constraints.Max.X-gtx.Dp(30+32)+gtx.Dp(3))/(gtx.Dp(9)+gtx.Dp(3)))
	total, _ := rangeSum(s.data, r.from, r.to)
	return layout.Inset{Bottom: 24}.Layout(gtx, func(gtx C) D {
		return panel(gtx, gtx.Constraints.Max.X, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								l := material.Body1(a.th, i18n.T("Time writing"))
								l.Font.Weight, l.Color = font.SemiBold, cText
								return l.Layout(gtx)
							}),
							// The total takes the room left (wrapping if it must),
							// so the year picker is never squeezed.
							layout.Flexed(1, func(gtx C) D {
								return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx C) D {
									return a.text(gtx, fmtDur(total)+" "+r.label, cMuted, 12.5)
								})
							}),
							layout.Rigid(a.yearPicker),
						)
					})
				}),
				layout.Rigid(func(gtx C) D { return a.contributionGrid(gtx, r) }),
				layout.Rigid(func(gtx C) D { return layout.Inset{Top: 12}.Layout(gtx, func(gtx C) D { return a.heatLegend(gtx, r) }) }),
			)
		})
	})
}

// yearPicker is a small dropdown: Recent, then each year with writing.
func (a *App) yearPicker(gtx C) D {
	s := &a.statsUI
	years := graphYears(s.data, gtx.Now)
	if len(s.yearBtns) < len(years)+1 {
		s.yearBtns = make([]widget.Clickable, len(years)+1)
	}
	name := func(y int) string {
		if y == 0 {
			return "Recent"
		}
		return fmt.Sprint(y)
	}
	// The button shows the choice, with a ▾.
	d := s.yearBtn.Layout(gtx, func(gtx C) D {
		m := recordWidget(gtx, func(gtx C) D {
			return layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 8}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return a.text(gtx, name(s.year), cText, 13) }),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Left: 4}.Layout(gtx, func(gtx C) D {
							sz := gtx.Dp(18)
							gChevron(gtx, sz, cMuted)
							return D{Size: image.Pt(sz, sz)}
						})
					}),
				)
			})
		})
		r := image.Rectangle{Max: m.dims.Size}
		bg := cSurface2
		if s.yearBtn.Hovered() || s.yearOpen {
			bg = cBorder
		}
		paint.FillShape(gtx.Ops, bg, clip.UniformRRect(r, gtx.Dp(8)).Op(gtx.Ops))
		m.call.Add(gtx.Ops)
		return m.dims
	})
	if !s.yearOpen {
		return d
	}
	// The list, drawn over everything below it, right-aligned to the button.
	macro := op.Record(gtx.Ops)
	// A click anywhere else closes it.
	big := image.Rect(-gtx.Dp(4000), -gtx.Dp(4000), gtx.Dp(4000), gtx.Dp(4000))
	area := clip.Rect(big).Push(gtx.Ops)
	s.yearAway.Layout(gtx, func(gtx C) D { return D{Size: big.Max} })
	area.Pop()
	lg := gtx
	lg.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(180), gtx.Dp(400))}
	list := recordWidget(lg, func(gtx C) D {
		return layout.UniformInset(4).Layout(gtx, func(gtx C) D {
			var ch []layout.FlexChild
			for i, y := range append([]int{0}, years...) {
				ch = append(ch, layout.Rigid(func(gtx C) D {
					return s.yearBtns[i].Layout(gtx, func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Dp(120)
						m := recordWidget(gtx, func(gtx C) D {
							return layout.Inset{Top: 7, Bottom: 7, Left: 12, Right: 12}.Layout(gtx, func(gtx C) D {
								col := cText
								if y == s.year {
									col = cAccent
								}
								label := name(y)
								if y == 0 {
									label = "Recent · last 12 months"
								}
								return a.text(gtx, label, col, 13)
							})
						})
						if s.yearBtns[i].Hovered() || y == s.year {
							paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: m.dims.Size}, gtx.Dp(6)).Op(gtx.Ops))
						}
						m.call.Add(gtx.Ops)
						return m.dims
					})
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
		})
	})
	t := offset(gtx, d.Size.X-list.dims.Size.X, d.Size.Y+gtx.Dp(6))
	r := image.Rectangle{Max: list.dims.Size}
	paint.FillShape(gtx.Ops, cShadow, clip.UniformRRect(r.Add(image.Pt(0, gtx.Dp(3))), gtx.Dp(10)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cSurface, clip.UniformRRect(r, gtx.Dp(10)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cBorder, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(10)).Path(gtx.Ops), Width: 1}.Op())
	list.call.Add(gtx.Ops)
	t.Pop()
	op.Defer(gtx.Ops, macro.Stop())
	return d
}

// contributionGrid draws one square per day of r, a column per week
// (Monday at the top); hovering a day names it.
func (a *App) contributionGrid(gtx C, rg graphRange) D {
	s := &a.statsUI
	labelW, labelH := gtx.Dp(30), gtx.Dp(18)
	gap := gtx.Dp(3)
	avail := gtx.Constraints.Max.X - labelW
	weeks := rg.weeks
	cell := min(gtx.Dp(15), (avail-(weeks-1)*gap)/weeks)
	step := cell + gap
	// Centred when the card is wider than the weeks shown.
	x0 := max(0, (gtx.Constraints.Max.X-labelW-(weeks*step-gap))/2)
	first := rg.first
	from, to := rg.from.Format("2006-01-02"), rg.to.Format("2006-01-02")
	today := gtx.Now.Format("2006-01-02")

	// Month names over the week where each month starts.
	lastLabel := -10
	for w := range weeks {
		var month time.Time
		for d := range 7 {
			t := first.AddDate(0, 0, 7*w+d)
			if k := t.Format("2006-01-02"); k >= from && k <= to && (t.Day() == 1 || w == 0 && d == 0 || k == from) {
				month = t
				break
			}
		}
		if month.IsZero() || w-lastLabel < 3 || (w == 0 && month.Day() > 14) {
			continue
		}
		off := op.Offset(image.Pt(x0+labelW+w*step, 0)).Push(gtx.Ops)
		gl := gtx
		gl.Constraints.Min = image.Point{}
		a.text(gl, month.Format("Jan"), cMuted, 11)
		off.Pop()
		lastLabel = w
	}
	for row, name := range []string{"Mon", "", "Wed", "", "Fri", "", ""} {
		if name == "" {
			continue
		}
		off := op.Offset(image.Pt(x0, labelH+row*step+(cell-gtx.Dp(13))/2)).Push(gtx.Ops)
		gl := gtx
		gl.Constraints.Min = image.Point{}
		a.text(gl, name, cMuted, 10.5)
		off.Pop()
	}

	gridOff := image.Pt(x0+labelW, labelH)
	gridSize := image.Pt(weeks*step-gap, 7*step-gap)
	// Hover: find the day under the pointer.
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &s.grid, Kinds: pointer.Move | pointer.Enter | pointer.Leave | pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			s.hover, s.hovering = e.Position.Round(), e.Kind != pointer.Leave
		}
	}
	off := op.Offset(gridOff).Push(gtx.Ops)
	area := clip.Rect{Max: gridSize}.Push(gtx.Ops)
	event.Op(gtx.Ops, &s.grid)
	area.Pop()
	var tip string
	var tipAt image.Point
	hoverCol := cWhite
	if lightTheme {
		hoverCol = cText
	}
	for w := range weeks {
		for d := range 7 {
			t := first.AddDate(0, 0, 7*w+d)
			k := t.Format("2006-01-02")
			if k < from || k > to {
				continue // before the year, or not yet come
			}
			r := image.Rectangle{Min: image.Pt(w*step, d*step)}
			r.Max = r.Min.Add(image.Pt(cell, cell))
			paint.FillShape(gtx.Ops, heat(s.data.Days[k]), clip.UniformRRect(r, gtx.Dp(3)).Op(gtx.Ops))
			if k == today {
				paint.FillShape(gtx.Ops, cText, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(3)).Path(gtx.Ops), Width: 1}.Op())
			}
			if s.hovering && s.hover.In(r.Inset(-gap/2)) {
				paint.FillShape(gtx.Ops, hoverCol, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(3)).Path(gtx.Ops), Width: 1.5}.Op())
				sec := s.data.Days[k]
				tip = fmtDur(sec) + " · " + t.Format("Mon 2 Jan 2006")
				switch {
				case sec == 0:
					tip = "No writing · " + t.Format("Mon 2 Jan 2006")
				case sec < 60:
					tip = "Under a minute · " + t.Format("Mon 2 Jan 2006")
				}
				tipAt = image.Pt(r.Min.X+cell/2, r.Max.Y+gtx.Dp(4))
			}
		}
	}
	s.hoverTip = tip
	if tip != "" {
		a.tooltipClamped(gtx, tip, tipAt, -gridOff.X, gtx.Constraints.Max.X-gridOff.X)
	}
	off.Pop()
	return D{Size: image.Pt(gtx.Constraints.Max.X, labelH+gridSize.Y)}
}

func (a *App) heatLegend(gtx C, rg graphRange) D {
	_, best := rangeSum(a.statsUI.data, rg.from, rg.to)
	sq := func(sec int64) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			sz := gtx.Dp(11)
			r := image.Rectangle{Max: image.Pt(sz, sz)}
			return layout.Inset{Left: 3}.Layout(gtx, func(gtx C) D {
				paint.FillShape(gtx.Ops, heat(sec), clip.UniformRRect(r, gtx.Dp(2)).Op(gtx.Ops))
				return D{Size: r.Max}
			})
		})
	}
	ch := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			msg := a.statsUI.hoverTip
			if msg == "" {
				msg = "Busiest day: " + fmtDur(best)
				if best == 0 {
					msg = "Write something, and your days fill in here."
				}
			}
			return a.text(gtx, msg, cMuted, 12)
		}),
		layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Right: 4}.Layout(gtx, func(gtx C) D { return a.text(gtx, "Less", cMuted, 11.5) })
		}),
	}
	for _, v := range heatLevels {
		ch = append(ch, sq(v))
	}
	ch = append(ch, layout.Rigid(func(gtx C) D {
		return layout.Inset{Left: 7}.Layout(gtx, func(gtx C) D { return a.text(gtx, "More", cMuted, 11.5) })
	}))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
}

// statsTools: the pens and tools used most, as bars.
func (a *App) statsTools(gtx C) D {
	d := a.statsUI.data
	type use struct {
		name string
		n    int64
	}
	var uses []use
	for _, p := range stats.PenNames {
		uses = append(uses, use{p + " pen", d.Counts["pen."+p]})
	}
	for _, t := range []struct{ name, key string }{
		{"Highlighter", "highlight"}, {"Shapes", "shape"}, {"Text boxes", "text"}, {"Eraser", "erase"},
		{"Lasso", "lasso"}, {"Fill", "fill"}, {"Laser pointer", "laser"},
	} {
		uses = append(uses, use{t.name, d.Counts[t.key]})
	}
	sort.SliceStable(uses, func(i, j int) bool { return uses[i].n > uses[j].n })
	var top int64
	shown := uses[:0:0]
	for _, u := range uses {
		if u.n > 0 && len(shown) < 8 {
			shown = append(shown, u)
			top = max(top, u.n)
		}
	}
	return layout.Inset{Bottom: 28}.Layout(gtx, func(gtx C) D {
		return panel(gtx, gtx.Constraints.Max.X, func(gtx C) D {
			ch := []layout.FlexChild{layout.Rigid(func(gtx C) D {
				return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx C) D {
					l := material.Body1(a.th, i18n.T("What you use most"))
					l.Font.Weight, l.Color = font.SemiBold, cText
					return l.Layout(gtx)
				})
			})}
			if len(shown) == 0 {
				ch = append(ch, layout.Rigid(func(gtx C) D {
					return a.text(gtx, "Your favourite pens and tools will show here.", cMuted, 12.5)
				}))
			}
			for _, u := range shown {
				ch = append(ch, layout.Rigid(func(gtx C) D {
					return layout.Inset{Bottom: 9}.Layout(gtx, func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(130), gtx.Dp(130)
								return a.text(gtx, u.name, cText, 13)
							}),
							layout.Flexed(1, func(gtx C) D {
								w, bh := gtx.Constraints.Max.X, gtx.Dp(12)
								r := image.Rectangle{Max: image.Pt(w, bh)}
								paint.FillShape(gtx.Ops, cardLine, clip.UniformRRect(r, bh/2).Op(gtx.Ops))
								r.Max.X = max(bh, int(float64(w)*float64(u.n)/float64(top)))
								gradient(gtx, r, hueViolet, huePink, clip.UniformRRect(r, bh/2).Op(gtx.Ops))
								return D{Size: image.Pt(w, bh)}
							}),
							layout.Rigid(func(gtx C) D {
								gtx.Constraints.Min.X = gtx.Dp(70)
								return layout.E.Layout(gtx, func(gtx C) D { return a.text(gtx, stats.Commas(u.n), cMuted, 12.5) })
							}),
						)
					})
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
		})
	})
}

func (a *App) badgesTitle(gtx C) D {
	got := 0
	for _, b := range stats.Badges {
		if _, ok := a.statsUI.data.Badges[b.ID]; ok {
			got++
		}
	}
	return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				l := material.H6(a.th, i18n.T("Badges"))
				l.Font.Weight, l.Color = font.SemiBold, cText
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D {
					return a.text(gtx, fmt.Sprintf("%d of %d earned · click one to see it", got, len(stats.Badges)), cMuted, 13)
				})
			}),
		)
	})
}

// badgeRow lays out badges from..from+cols side by side.
func (a *App) badgeRow(gtx C, from, cols int) D {
	gap := gtx.Dp(14)
	w := (gtx.Constraints.Max.X - (cols-1)*gap) / cols
	var ch []layout.FlexChild
	for c := 0; c < cols && from+c < len(stats.Badges); c++ {
		i := from + c
		if c > 0 {
			ch = append(ch, layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gap, 0)} }))
		}
		ch = append(ch, layout.Rigid(func(gtx C) D { return a.badgeCard(gtx, i, w) }))
	}
	return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx C) D { return layout.Flex{}.Layout(gtx, ch...) })
}

func (a *App) badgeCard(gtx C, i int, w int) D {
	s := &a.statsUI
	b := stats.Badges[i]
	when, earned := s.data.Badges[b.ID]
	v := b.Value(s.data, s.sum)
	c1, c2 := hues(b.Kind)
	btn := &s.badgeBtns[i]
	return btn.Layout(gtx, func(gtx C) D {
		edge := color.NRGBA{}
		if earned {
			edge = c1
		}
		dims := colorPanel(gtx, w, edge, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return medal(gtx, b, gtx.Dp(46), earned) }),
				layout.Flexed(1, func(gtx C) D {
					return layout.Inset{Left: 14}.Layout(gtx, func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						name := cMuted
						if earned {
							name = cText
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								l := material.Body2(a.th, b.Name)
								l.Font.Weight, l.Color, l.TextSize, l.MaxLines = font.SemiBold, name, unit.Sp(14), 1
								return l.Layout(gtx)
							}),
							layout.Rigid(func(gtx C) D {
								return layout.Inset{Top: 2, Bottom: 7}.Layout(gtx, func(gtx C) D { return a.text(gtx, b.Desc, cMuted, 12) })
							}),
							layout.Rigid(func(gtx C) D {
								if earned {
									if t, err := time.Parse("2006-01-02", when); err == nil {
										when = t.Format("2 Jan 2006")
									}
									return a.text(gtx, "Earned "+when, onCard(c1), 12)
								}
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx C) D {
										w, h := gtx.Constraints.Max.X, gtx.Dp(6)
										r := image.Rectangle{Max: image.Pt(w, h)}
										paint.FillShape(gtx.Ops, cardLine, clip.UniformRRect(r, h/2).Op(gtx.Ops))
										if v > 0 {
											r.Max.X = max(h, int(float64(w)*float64(min(v, b.Goal))/float64(b.Goal)))
											gradient(gtx, r, withAlpha(c1, 0xb0), withAlpha(c2, 0xb0), clip.UniformRRect(r, h/2).Op(gtx.Ops))
										}
										return D{Size: image.Pt(w, h)}
									}),
									layout.Rigid(func(gtx C) D {
										return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D { return a.text(gtx, stats.Progress(b, v), cMuted, 11.5) })
									}),
								)
							}),
						)
					})
				}),
			)
		})
		if btn.Hovered() { // a highlight ring: it can be clicked
			r := image.Rectangle{Max: dims.Size}
			paint.FillShape(gtx.Ops, withAlpha(c1, 0xc0), clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(12)).Path(gtx.Ops), Width: 1.5}.Op())
		}
		return dims
	})
}

func (a *App) statsFooter(gtx C) D {
	main, backup := stats.Paths()
	msg := "Your stats stay on this computer."
	if main != "" {
		msg += " Kept in " + shortPath(filepath.Dir(main))
		if backup != "" {
			msg += ", with a backup in " + shortPath(filepath.Dir(backup))
		}
		msg += ", so updates and reinstalls carry on where you left off."
	}
	return layout.Inset{Top: 12, Bottom: 48}.Layout(gtx, func(gtx C) D { return a.text(gtx, msg, cMuted, 12) })
}

// resetWord is what has to be typed to reset analytics: the signed-in
// account's email, or "reset" when no one is signed in.
func resetWord() string {
	if s, ok := account.Current(); ok && s.User.Email != "" {
		return s.User.Email
	}
	return "reset"
}

// resetDialog asks before deleting all stats, and only goes ahead once the
// account's email is typed in.
func (a *App) resetDialog(gtx C) {
	s := &a.statsUI
	s.dimmer.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x90}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return D{Size: gtx.Constraints.Max}
	})
	at(gtx, layout.Center, layout.Inset{}, func(gtx C) D {
		gtx.Constraints.Max.X = gtx.Dp(420)
		return card(gtx, func(gtx C) D {
			return layout.Inset{Top: 4, Bottom: 2, Left: 6, Right: 6}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						l := material.Body1(a.th, i18n.T("Reset all analytics?"))
						l.Font.Weight, l.Color = font.SemiBold, cText
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Top: 6, Bottom: 18}.Layout(gtx, func(gtx C) D {
							return a.text(gtx, "Your minutes, streaks, counts and badges are deleted, here and in the backup copy, and counting starts again today. Your notebooks aren't touched. This can't be undone.", cMuted, 13)
						})
					}),
					layout.Rigid(func(gtx C) D {
						word, what := resetWord(), "your account's email"
						if word == "reset" {
							what = "the word"
						}
						return a.text(gtx, "To confirm, type "+what+": "+word, cText, 13)
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Top: 8}.Layout(gtx, func(gtx C) D {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							m := op.Record(gtx.Ops)
							dims := layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx C) D {
								ed := material.Editor(a.th, &s.confirmEd, resetWord())
								ed.Color, ed.HintColor, ed.TextSize = cText, withAlpha(cMuted, 0x70), unit.Sp(13.5)
								return ed.Layout(gtx)
							})
							call := m.Stop()
							r := image.Rectangle{Max: dims.Size}
							line := cardLineHi
							if s.wrongConfirm {
								line = danger
							}
							paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(r, gtx.Dp(7)).Op(gtx.Ops))
							paint.FillShape(gtx.Ops, line, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(7)).Path(gtx.Ops), Width: 1}.Op())
							call.Add(gtx.Ops)
							return dims
						})
					}),
					layout.Rigid(func(gtx C) D {
						msg := ""
						if s.wrongConfirm {
							msg = "That doesn't match, so nothing was reset."
						}
						return layout.Inset{Top: 6, Bottom: 14}.Layout(gtx, func(gtx C) D {
							if msg == "" {
								return D{Size: image.Pt(0, gtx.Dp(4))}
							}
							return a.text(gtx, msg, danger, 12)
						})
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Flex{}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
							layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &s.no, gClose, "Cancel", false) }),
							layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gtx.Dp(8), 0)} }),
							layout.Rigid(func(gtx C) D { return a.dangerButton(gtx, &s.yes, "Reset analytics") }),
						)
					}),
				)
			})
		})
	})
}

// xpBar: "Level 7 · Scholar", a bar towards the next level, and the XP.
func (a *App) xpBar(gtx C, lv levelState) D {
	name := func(gtx C) D {
		return a.text(gtx, fmt.Sprintf("Level %d · %s", lv.level, stats.LevelName(lv.level)), onCard(huePink), 13)
	}
	barAt := func(in layout.Inset) layout.Widget {
		return func(gtx C) D {
			return in.Layout(gtx, func(gtx C) D {
				w, h := min(gtx.Dp(220), gtx.Constraints.Max.X), gtx.Dp(8)
				r := image.Rectangle{Max: image.Pt(w, h)}
				paint.FillShape(gtx.Ops, cardLine, clip.UniformRRect(r, h/2).Op(gtx.Ops))
				if lv.span > 0 && lv.into > 0 {
					r.Max.X = max(h, int(float64(w)*float64(lv.into)/float64(lv.span)))
					gradient(gtx, r, hueViolet, huePink, clip.UniformRRect(r, h/2).Op(gtx.Ops))
				}
				return D{Size: image.Pt(w, h)}
			})
		}
	}
	bar := barAt(layout.Inset{Left: 12, Right: 12})
	xp := func(gtx C) D {
		return a.text(gtx, fmt.Sprintf("%s XP · %s to Level %d", stats.Commas(lv.total), stats.Commas(lv.span-lv.into), lv.level+1), cMuted, 12.5)
	}
	if fitsInRow(gtx, 0, name, bar, xp) {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(name), layout.Rigid(bar), layout.Rigid(xp))
	}
	if fitsInRow(gtx, 0, name, bar) { // the XP on its own line, under the bar
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(name), layout.Rigid(bar))
			}),
			layout.Rigid(func(gtx C) D { return layout.Inset{Top: 4}.Layout(gtx, xp) }),
		)
	}
	// Narrower still: the level, the bar (no wider than the room), the XP.
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(name),
		layout.Rigid(barAt(layout.Inset{Top: 6, Bottom: 6})),
		layout.Rigid(xp),
	)
}

// shownRecaps are the recaps in the header's box: the newest few made.
func shownRecaps(d stats.Data) []string {
	keys := stats.MadeRecaps(d)
	if len(keys) > 3 {
		keys = keys[:3]
	}
	return keys
}

// recapName is "November 2026 recap" or "2026 · Year in review".
func recapName(k string) string {
	if len(k) == 4 {
		return k + " · Year in review"
	}
	t, _ := time.Parse("2006-01", k)
	return t.Format("January 2006") + " recap"
}

// recapBox: a small box in the header with the recaps made so far (only
// once there's one); clicking opens it large.
func (a *App) recapBox(gtx C) D {
	s := &a.statsUI
	keys := shownRecaps(s.data)
	if len(keys) == 0 {
		return D{}
	}
	if len(s.recapBtns) < len(keys) {
		s.recapBtns = make([]widget.Clickable, len(keys)+3)
	}
	return layout.Inset{}.Layout(gtx, func(gtx C) D {
		m := recordWidget(gtx, func(gtx C) D {
			return layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 8}.Layout(gtx, func(gtx C) D {
				ch := []layout.FlexChild{layout.Rigid(func(gtx C) D {
					return layout.Inset{Right: 8}.Layout(gtx, func(gtx C) D { return a.text(gtx, "Recaps", cMuted, 12) })
				})}
				for i, k := range keys {
					hue := hueViolet
					if len(k) == 4 {
						hue = huePink
					}
					ch = append(ch, layout.Rigid(func(gtx C) D {
						return layout.Inset{Left: 4}.Layout(gtx, func(gtx C) D {
							return s.recapBtns[i].Layout(gtx, func(gtx C) D {
								c := recordWidget(gtx, func(gtx C) D {
									return layout.Inset{Top: 5, Bottom: 5, Left: 6, Right: 10}.Layout(gtx, func(gtx C) D {
										return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
											layout.Rigid(func(gtx C) D {
												sz := gtx.Dp(14)
												badgeGlyphs["recap"](gtx, sz, onCard(hue))
												return D{Size: image.Pt(sz, sz)}
											}),
											layout.Rigid(func(gtx C) D {
												return layout.Inset{Left: 6}.Layout(gtx, func(gtx C) D { return a.text(gtx, recapName(k), cText, 12.5) })
											}),
										)
									})
								})
								r := image.Rectangle{Max: c.dims.Size}
								bg := withAlpha(hue, 0x22)
								if s.recapBtns[i].Hovered() {
									bg = withAlpha(hue, 0x40)
								}
								paint.FillShape(gtx.Ops, bg, clip.UniformRRect(r, r.Dy()/2).Op(gtx.Ops))
								c.call.Add(gtx.Ops)
								return c.dims
							})
						})
					}))
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
			})
		})
		r := image.Rectangle{Max: m.dims.Size}
		paint.FillShape(gtx.Ops, withAlpha(cardBG, 0xd0), clip.UniformRRect(r, gtx.Dp(12)).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, cardLine, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(12)).Path(gtx.Ops), Width: 1}.Op())
		m.call.Add(gtx.Ops)
		return m.dims
	})
}

// recapModal shows a recap large, with Save and the Recaps folder.
func (a *App) recapModal(gtx C, r stats.Recap) {
	s := &a.statsUI
	k := ease(float64(gtx.Now.Sub(s.openAt)) / float64(220*time.Millisecond))
	if k < 1 {
		gtx.Execute(op.InvalidateCmd{})
	}
	s.closeAll.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, color.NRGBA{0x08, 0x08, 0x0c, uint8(0x90 * k)}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return D{Size: gtx.Constraints.Max}
	})
	// The card, scaled to fit with room for the buttons under it.
	bar := gtx.Dp(64)
	cw, ch := gtx.Dp(recapW), gtx.Dp(recapH)
	sc := min(1, float32(gtx.Constraints.Max.Y-bar-gtx.Dp(40))/float32(ch), float32(gtx.Constraints.Max.X-gtx.Dp(40))/float32(cw))
	w, h := int(float32(cw)*sc), int(float32(ch)*sc)
	x, y := (gtx.Constraints.Max.X-w)/2, max(gtx.Dp(20), (gtx.Constraints.Max.Y-h-bar)/2)
	o := paint.PushOpacity(gtx.Ops, float32(k))
	t := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(sc, sc)).Offset(f32.Pt(float32(x), float32(y)))).Push(gtx.Ops)
	s.cardBlock.Layout(gtx, func(gtx C) D { return D{Size: image.Pt(cw, ch)} })
	drawRecap(gtx, a.th, r)
	t.Pop()
	bg := gtx
	bg.Constraints = layout.Constraints{Max: gtx.Constraints.Max}
	buttons := recordWidget(bg, func(gtx C) D {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return a.gradientButton(gtx, &s.recapSave, gExport, "Save image…", hueViolet, huePink)
			}),
			layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gtx.Dp(10), 0)} }),
			layout.Rigid(func(gtx C) D {
				return a.flatButton(gtx, &s.recapShow, iconGlyph(iconsFolder), "Open Recaps folder", false)
			}),
			layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gtx.Dp(10), 0)} }),
			layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &s.recapClose, gClose, "Close", false) }),
		)
	})
	bt := offset(gtx, (gtx.Constraints.Max.X-buttons.dims.Size.X)/2, y+h+gtx.Dp(14)) // centred under the card
	buttons.call.Add(gtx.Ops)
	bt.Pop()
	o.Pop()
}

// dropStats lets go of the Analytics page's numbers and buttons once it's
// closed; opening it reads them again.
func (a *App) dropStats() {
	s := &a.statsUI
	s.data, s.sum, s.at = stats.Data{}, stats.Summary{}, time.Time{}
	s.badgeBtns, s.recapBtns, s.yearBtns = nil, nil, nil
	s.open, s.recapOpen, s.confirm, s.yearOpen = -1, "", false, false
	freeSoon()
}
