package stats

import (
	"sort"
	"strings"
	"time"
)

// ActiveDay is how much use makes a day count for a streak.
const ActiveDay = 60 // seconds

// Summary is what the Analytics page shows at the top, worked out from Data.
type Summary struct {
	Total, Today, Week int64 // seconds
	BestDay            int64 // seconds, the busiest day
	Streak, Longest    int   // days in a row with use
	ActiveDays         int
	Strokes            int64
	PensUsed           int // pen types used at least once
}

// PenNames are the pen types, as counted ("pen.<name>").
var PenNames = []string{"Fountain", "Ballpoint", "Brush", "Calligraphy", "Fineliner", "Marker", "Signature", "Rainbow", "Glitter"}

// Summarise works out d's totals and streaks as of now.
func Summarise(d Data, now time.Time) Summary {
	var s Summary
	today := day(now)
	weekStart := day(now.AddDate(0, 0, -int(now.Weekday()+6)%7)) // Monday
	var active []string
	for k, v := range d.Days {
		s.Total += v
		s.BestDay = max(s.BestDay, v)
		if k == today {
			s.Today = v
		}
		if k >= weekStart && k <= today {
			s.Week += v
		}
		if v >= ActiveDay {
			active = append(active, k)
		}
	}
	s.ActiveDays = len(active)
	sort.Strings(active)
	// Longest run of consecutive days.
	run := 0
	var prev time.Time
	for _, k := range active {
		t, err := time.ParseInLocation("2006-01-02", k, now.Location())
		if err != nil {
			continue
		}
		if run > 0 && day(prev.AddDate(0, 0, 1)) == k {
			run++
		} else {
			run = 1
		}
		prev = t
		s.Longest = max(s.Longest, run)
	}
	// The current run ends today, or yesterday if today has no use yet.
	t := now
	if d.Days[today] < ActiveDay {
		t = now.AddDate(0, 0, -1)
	}
	for d.Days[day(t)] >= ActiveDay {
		s.Streak++
		t = t.AddDate(0, 0, -1)
	}
	s.Strokes = d.Counts["stroke"]
	for _, p := range PenNames {
		if d.Counts["pen."+p] > 0 {
			s.PensUsed++
		}
	}
	return s
}

// Badge is something to earn.
type Badge struct {
	ID, Name, Desc string
	// Kind groups badges and picks their icon: time, streak, day, night,
	// morning, ink, pen, rainbow, calligraphy, brush, highlight, shape,
	// text, erase, lasso, laser, page, notebook, pdf, export.
	Kind string
	Goal int64
	// Unit names the goal's unit for the progress label ("min", "days").
	Unit string
	// XP is what earning it is worth (see XP).
	XP    int64
	value func(Data, Summary) int64
}

// Value is how far d has come towards the badge.
func (b Badge) Value(d Data, s Summary) int64 { return b.value(d, s) }

func count(key string) func(Data, Summary) int64 {
	return func(d Data, _ Summary) int64 { return d.Counts[key] }
}

func minutes(f func(Summary) int64) func(Data, Summary) int64 {
	return func(_ Data, s Summary) int64 { return f(s) / 60 }
}

func hoursBetween(from, to int) func(Data, Summary) int64 {
	return func(d Data, _ Summary) int64 {
		var sec int64
		for h := from; h < to; h++ {
			sec += d.Hours[h]
		}
		return sec / 60
	}
}

// pagesOrLibrary counts pages added, or the library's size if bigger (so
// someone who had notebooks before stats existed starts where they are).
func pagesOrLibrary(d Data, _ Summary) int64 {
	return max(d.Counts["page.add"], d.Peaks["library.pages"])
}

func notebooks(d Data, _ Summary) int64 {
	return max(d.Counts["notebook.new"], d.Peaks["library.notebooks"])
}

// activeDays counts days with real use.
func activeDays(_ Data, s Summary) int64 { return int64(s.ActiveDays) }

// weekendDays counts Saturdays and Sundays with real use.
func weekendDays(d Data, _ Summary) int64 {
	var n int64
	for k, v := range d.Days {
		if v < ActiveDay {
			continue
		}
		if t, err := time.Parse("2006-01-02", k); err == nil && (t.Weekday() == time.Saturday || t.Weekday() == time.Sunday) {
			n++
		}
	}
	return n
}

// fullWeeks counts Monday-to-Sunday weeks with use on every day.
func fullWeeks(d Data, _ Summary) int64 {
	weeks := map[string]int{}
	for k, v := range d.Days {
		if v < ActiveDay {
			continue
		}
		if t, err := time.Parse("2006-01-02", k); err == nil {
			mon := t.AddDate(0, 0, -int(t.Weekday()+6)%7)
			weeks[mon.Format("2006-01-02")]++
		}
	}
	var n int64
	for _, c := range weeks {
		if c == 7 {
			n++
		}
	}
	return n
}

func longest(_ Data, s Summary) int64 { return int64(s.Longest) }

func totalMin(_ Data, s Summary) int64 { return s.Total / 60 }

func bestDayMin(_ Data, s Summary) int64 { return s.BestDay / 60 }

// Badges, in the order shown. XP: 50 easy, 100 steady, 250 hard, 500 and
// 1000 for the long hauls.
var Badges = []Badge{
	// Time
	{ID: "time-1h", Name: "First hour", Desc: "Write for an hour in total", Kind: "time", Goal: 60, Unit: "min", XP: 50, value: totalMin},
	{ID: "time-10h", Name: "Ten hours", Desc: "Ten hours of writing", Kind: "time", Goal: 600, Unit: "min", XP: 100, value: totalMin},
	{ID: "time-100h", Name: "Centurion", Desc: "A hundred hours of writing", Kind: "time", Goal: 6000, Unit: "min", XP: 500, value: totalMin},
	{ID: "time-500h", Name: "Legend", Desc: "Five hundred hours of writing", Kind: "time", Goal: 30000, Unit: "min", XP: 1000, value: totalMin},
	// Streaks and habits
	{ID: "streak-3", Name: "On a roll", Desc: "Write 3 days in a row", Kind: "streak", Goal: 3, Unit: "days", XP: 50, value: longest},
	{ID: "streak-7", Name: "Week streak", Desc: "Write 7 days in a row", Kind: "streak", Goal: 7, Unit: "days", XP: 100, value: longest},
	{ID: "streak-30", Name: "Unstoppable", Desc: "Write 30 days in a row", Kind: "streak", Goal: 30, Unit: "days", XP: 500, value: longest},
	{ID: "streak-100", Name: "Hundred-day flame", Desc: "Write 100 days in a row", Kind: "streak", Goal: 100, Unit: "days", XP: 1000, value: longest},
	{ID: "days-30", Name: "Regular", Desc: "Write on 30 different days", Kind: "calendar", Goal: 30, Unit: "days", XP: 100, value: activeDays},
	{ID: "days-100", Name: "Devoted", Desc: "Write on 100 different days", Kind: "calendar", Goal: 100, Unit: "days", XP: 250, value: activeDays},
	{ID: "days-365", Name: "A year of ink", Desc: "Write on 365 different days", Kind: "calendar", Goal: 365, Unit: "days", XP: 1000, value: activeDays},
	{ID: "full-week", Name: "Seven for seven", Desc: "Write every day of a week, Monday to Sunday", Kind: "calendar", Goal: 1, Unit: "weeks", XP: 100, value: fullWeeks},
	{ID: "weekends-10", Name: "Weekend warrior", Desc: "Write on 10 weekend days", Kind: "calendar", Goal: 10, Unit: "days", XP: 100, value: weekendDays},
	{ID: "marathon", Name: "Marathon", Desc: "Three hours of writing in one day", Kind: "day", Goal: 180, Unit: "min", XP: 100, value: bestDayMin},
	{ID: "ultra", Name: "Ultra marathon", Desc: "Six hours of writing in one day", Kind: "day", Goal: 360, Unit: "min", XP: 250, value: bestDayMin},
	{ID: "night-owl", Name: "Night owl", Desc: "Half an hour of writing after midnight", Kind: "night", Goal: 30, Unit: "min", XP: 50, value: hoursBetween(0, 5)},
	{ID: "early-bird", Name: "Early bird", Desc: "Half an hour of writing before 8 am", Kind: "morning", Goal: 30, Unit: "min", XP: 50, value: hoursBetween(5, 8)},
	{ID: "dawn", Name: "Dawn chaser", Desc: "Five hours of writing before 8 am", Kind: "morning", Goal: 300, Unit: "min", XP: 250, value: hoursBetween(5, 8)},
	// Ink
	{ID: "strokes-1k", Name: "Ink flows", Desc: "Draw 1,000 strokes", Kind: "ink", Goal: 1000, XP: 50, value: count("stroke")},
	{ID: "strokes-10k", Name: "Ink master", Desc: "Draw 10,000 strokes", Kind: "ink", Goal: 10000, XP: 250, value: count("stroke")},
	{ID: "strokes-50k", Name: "Ocean of ink", Desc: "Draw 50,000 strokes", Kind: "ink", Goal: 50000, XP: 500, value: count("stroke")},
	// Pens
	{ID: "all-pens", Name: "Pen collector", Desc: "Write with every pen type", Kind: "pen", Goal: int64(len(PenNames)), Unit: "pens", XP: 100, value: func(_ Data, s Summary) int64 { return int64(s.PensUsed) }},
	{ID: "fountain", Name: "Fountain flow", Desc: "1,000 strokes with the fountain pen", Kind: "pen", Goal: 1000, XP: 100, value: count("pen.Fountain")},
	{ID: "fineliner", Name: "Fine print", Desc: "1,000 strokes with the fineliner", Kind: "pen", Goal: 1000, XP: 100, value: count("pen.Fineliner")},
	{ID: "ballpoint", Name: "Click click", Desc: "1,000 strokes with the ballpoint", Kind: "pen", Goal: 1000, XP: 100, value: count("pen.Ballpoint")},
	{ID: "marker", Name: "Bold statement", Desc: "300 strokes with the marker", Kind: "brush", Goal: 300, XP: 100, value: count("pen.Marker")},
	{ID: "signature", Name: "Autograph", Desc: "200 strokes with the signature pen", Kind: "calligraphy", Goal: 200, XP: 100, value: count("pen.Signature")},
	{ID: "rainbow", Name: "Rainbow artist", Desc: "500 strokes with the rainbow pen", Kind: "rainbow", Goal: 500, XP: 100, value: count("pen.Rainbow")},
	{ID: "glitter", Name: "Sparkle", Desc: "300 strokes with the glitter pen", Kind: "rainbow", Goal: 300, XP: 100, value: count("pen.Glitter")},
	{ID: "calligrapher", Name: "Calligrapher", Desc: "500 strokes with the calligraphy pen", Kind: "calligraphy", Goal: 500, XP: 100, value: count("pen.Calligraphy")},
	{ID: "brush", Name: "Brush painter", Desc: "500 strokes with the brush", Kind: "brush", Goal: 500, XP: 100, value: count("pen.Brush")},
	// Tools
	{ID: "highlighter", Name: "Highlighter pro", Desc: "Highlight 200 times", Kind: "highlight", Goal: 200, XP: 100, value: count("highlight")},
	{ID: "highlighter-1k", Name: "Neon scholar", Desc: "Highlight 1,000 times", Kind: "highlight", Goal: 1000, XP: 250, value: count("highlight")},
	{ID: "shapes", Name: "Shape maker", Desc: "Draw 50 shapes", Kind: "shape", Goal: 50, XP: 50, value: count("shape")},
	{ID: "architect", Name: "Architect", Desc: "Draw 500 shapes", Kind: "shape", Goal: 500, XP: 250, value: count("shape")},
	{ID: "typist", Name: "Typist", Desc: "Add 50 text boxes", Kind: "text", Goal: 50, XP: 50, value: count("text")},
	{ID: "wordsmith", Name: "Wordsmith", Desc: "Add 300 text boxes", Kind: "text", Goal: 300, XP: 250, value: count("text")},
	{ID: "eraser", Name: "Clean slate", Desc: "Erase 100 times", Kind: "erase", Goal: 100, XP: 50, value: count("erase")},
	{ID: "lasso", Name: "Lasso master", Desc: "Select with the lasso 50 times", Kind: "lasso", Goal: 50, XP: 50, value: count("lasso")},
	{ID: "organiser", Name: "Organiser", Desc: "Select with the lasso 300 times", Kind: "lasso", Goal: 300, XP: 250, value: count("lasso")},
	{ID: "painter", Name: "Paint bucket", Desc: "Fill 50 shapes with colour", Kind: "fill", Goal: 50, XP: 50, value: count("fill")},
	{ID: "presenter", Name: "Presenter", Desc: "Use the laser pointer 50 times", Kind: "laser", Goal: 50, XP: 50, value: count("laser")},
	{ID: "keynote", Name: "Keynote", Desc: "Use the laser pointer 300 times", Kind: "laser", Goal: 300, XP: 250, value: count("laser")},
	// Pages, notebooks, PDFs
	{ID: "pages-10", Name: "Ten pages", Desc: "Fill 10 pages", Kind: "page", Goal: 10, Unit: "pages", XP: 50, value: pagesOrLibrary},
	{ID: "pages-100", Name: "Hundred pages", Desc: "Fill 100 pages", Kind: "page", Goal: 100, Unit: "pages", XP: 250, value: pagesOrLibrary},
	{ID: "pages-1000", Name: "Thousand pages", Desc: "Fill 1,000 pages", Kind: "page", Goal: 1000, Unit: "pages", XP: 1000, value: pagesOrLibrary},
	{ID: "notebooks-10", Name: "Bookshelf", Desc: "Keep 10 notebooks", Kind: "notebook", Goal: 10, Unit: "notebooks", XP: 100, value: notebooks},
	{ID: "notebooks-25", Name: "Library", Desc: "Keep 25 notebooks", Kind: "notebook", Goal: 25, Unit: "notebooks", XP: 250, value: notebooks},
	{ID: "pdf-1", Name: "First PDF", Desc: "Annotate a PDF", Kind: "pdf", Goal: 1, Unit: "PDFs", XP: 50, value: count("pdf.open")},
	{ID: "pdf-10", Name: "Study pile", Desc: "Annotate 10 PDFs", Kind: "pdf", Goal: 10, Unit: "PDFs", XP: 100, value: count("pdf.open")},
	{ID: "pdf-50", Name: "Bookworm", Desc: "Annotate 50 PDFs", Kind: "pdf", Goal: 50, Unit: "PDFs", XP: 500, value: count("pdf.open")},
	{ID: "export-10", Name: "Publisher", Desc: "Export 10 times", Kind: "export", Goal: 10, XP: 50, value: count("export")},
	{ID: "export-50", Name: "Press room", Desc: "Export 50 times", Kind: "export", Goal: 50, XP: 250, value: count("export")},
}

// checkBadges records badges newly reached. Callers hold rec.
func checkBadges(now time.Time) {
	var s Summary
	summed := false
	for _, b := range Badges {
		if _, have := rec.d.Badges[b.ID]; have {
			continue
		}
		if !summed {
			s, summed = Summarise(rec.d, now), true
		}
		if b.value(rec.d, s) >= b.Goal {
			rec.d.Badges[b.ID] = day(now)
			rec.earned = append(rec.earned, b)
			rec.dirty = true
		}
	}
	checkLevel(now)
}

// Progress is "37 / 100 min" for a badge not yet earned.
func Progress(b Badge, v int64) string {
	u := b.Unit
	if u != "" {
		u = " " + u
	}
	return strings.TrimSpace(commas(min(v, b.Goal)) + " / " + commas(b.Goal) + u)
}

// commas writes n with thousands separators.
func commas(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	var digits []byte
	for {
		digits = append(digits, byte('0'+n%10))
		n /= 10
		if n == 0 {
			break
		}
	}
	var s []byte
	if neg {
		s = append(s, '-')
	}
	for i := len(digits) - 1; i >= 0; i-- {
		s = append(s, digits[i])
		if i > 0 && i%3 == 0 {
			s = append(s, ',')
		}
	}
	return string(s)
}

// Commas writes n with thousands separators (1,234).
func Commas(n int64) string { return commas(n) }
