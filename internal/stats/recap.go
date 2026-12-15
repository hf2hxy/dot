package stats

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Recaps: a summary of one month, or a whole year, made into a picture
// once the month (or year) is over.

// Recap is what a month or a year looked like.
type Recap struct {
	Key        string // "2026-11" for a month, "2026" for a year
	Year       bool
	Title      string // "November 2026", "2026"
	From, To   time.Time
	Total      int64 // seconds of writing
	BestDay    time.Time
	Best       int64 // seconds, on BestDay
	ActiveDays int
	Days       int // days in the period
	Streak     int // the longest run of days inside it
	Strokes    int64
	Pages      int64
	PDFs       int64
	Pen        string // the pen used most ("" if none)
	PenStrokes int64
	Badges     []Badge // earned in the period
	Months     [12]int64
	Daily      map[string]int64 // seconds per day ("2026-11-05")
	Level      int              // as of the end of the period (or now)
}

// MonthRecap sums up one month.
func MonthRecap(d Data, year int, month time.Month, loc *time.Location) Recap {
	from := time.Date(year, month, 1, 0, 0, 0, 0, loc)
	to := from.AddDate(0, 1, -1)
	r := recap(d, from, to, []string{from.Format("2006-01")})
	r.Key, r.Title = from.Format("2006-01"), from.Format("January 2006")
	return r
}

// YearRecap sums up one year.
func YearRecap(d Data, year int, loc *time.Location) Recap {
	from := time.Date(year, 1, 1, 0, 0, 0, 0, loc)
	to := time.Date(year, 12, 31, 0, 0, 0, 0, loc)
	var months []string
	for m := 1; m <= 12; m++ {
		months = append(months, fmt.Sprintf("%04d-%02d", year, m))
	}
	r := recap(d, from, to, months)
	r.Key, r.Title, r.Year = fmt.Sprint(year), fmt.Sprint(year), true
	return r
}

func recap(d Data, from, to time.Time, months []string) Recap {
	r := Recap{From: from, To: to, Days: int(to.Sub(from).Hours()/24+0.5) + 1, Daily: map[string]int64{}}
	f, t := from.Format("2006-01-02"), to.Format("2006-01-02")
	var active []string
	for k, v := range d.Days {
		if k < f || k > t {
			continue
		}
		r.Total += v
		r.Daily[k] = v
		if v > r.Best {
			r.Best = v
			r.BestDay, _ = time.ParseInLocation("2006-01-02", k, from.Location())
		}
		if v >= ActiveDay {
			active = append(active, k)
		}
		if m, err := time.Parse("2006-01-02", k); err == nil && from.Year() == to.Year() {
			r.Months[m.Month()-1] += v
		}
	}
	r.ActiveDays = len(active)
	sort.Strings(active)
	run := 0
	var prev string
	for _, k := range active {
		if t, err := time.Parse("2006-01-02", prev); err == nil && t.AddDate(0, 0, 1).Format("2006-01-02") == k {
			run++
		} else {
			run = 1
		}
		prev = k
		r.Streak = max(r.Streak, run)
	}
	pens := map[string]int64{}
	for _, m := range months {
		r.Strokes += d.Counts["m."+m+".stroke"]
		r.Pages += d.Counts["m."+m+".page.add"]
		r.PDFs += d.Counts["m."+m+".pdf.open"]
		for _, p := range PenNames {
			pens[p] += d.Counts["m."+m+".pen."+p]
		}
		pens["Highlighter"] += d.Counts["m."+m+".highlight"]
	}
	for _, p := range append(append([]string{}, PenNames...), "Highlighter") {
		if pens[p] > r.PenStrokes {
			r.Pen, r.PenStrokes = p, pens[p]
		}
	}
	for _, b := range Badges {
		if when, ok := d.Badges[b.ID]; ok && when >= f && when <= t {
			r.Badges = append(r.Badges, b)
		}
	}
	r.Level, _, _, _ = Level(d, to.AddDate(0, 0, 1))
	return r
}

// When recaps are made: a month's in the first days of the next month,
// the year in review in the first days of January. Outside these days
// none is made, so a recap always arrives as the new month (or year)
// begins, not weeks later.
const (
	monthRecapDays = 3  // 1st–3rd of the next month
	yearRecapDays  = 10 // 1–10 January
)

// DueRecaps lists the recaps to make now, oldest first: last month's
// on the 1st–3rd (if it had writing and isn't made yet), and on 1–10
// January also last year's.
func DueRecaps(d Data, now time.Time) []string {
	var due []string
	if now.Day() <= monthRecapDays {
		last := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -1, 0)
		if key := last.Format("2006-01"); d.Counts["recap."+key] == 0 && hasWriting(d, key) {
			due = append(due, key)
		}
	}
	if now.Month() == time.January && now.Day() <= yearRecapDays {
		if y := fmt.Sprint(now.Year() - 1); d.Counts["recap."+y] == 0 && hasWriting(d, y) {
			due = append(due, y)
		}
	}
	return due
}

func hasWriting(d Data, prefix string) bool {
	for k, v := range d.Days {
		if strings.HasPrefix(k, prefix) && v >= ActiveDay {
			return true
		}
	}
	return false
}

// RecapMade records that the recap for key was made, so it isn't again.
func RecapMade(key string) {
	rec.Lock()
	defer rec.Unlock()
	if rec.opened {
		rec.d.Counts["recap."+key] = 1
		rec.dirty = true
	}
}

// RecapFor builds the recap for a key ("2026-11" or "2026").
func RecapFor(d Data, key string, loc *time.Location) Recap {
	var y, m int
	if n, _ := fmt.Sscanf(key, "%d-%d", &y, &m); n == 2 {
		return MonthRecap(d, y, time.Month(m), loc)
	}
	fmt.Sscanf(key, "%d", &y)
	return YearRecap(d, y, loc)
}

// MadeRecaps lists the recaps made so far, newest first ("2026-12",
// "2026", "2026-11", …: a year comes before the January after it).
func MadeRecaps(d Data) []string {
	var keys []string
	for k, v := range d.Counts {
		if v > 0 && strings.HasPrefix(k, "recap.") {
			k = strings.TrimPrefix(k, "recap.")
			if len(k) == 4 {
				k += "-99" // a year sorts after its December
			}
			keys = append(keys, k)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))
	for i, k := range keys {
		keys[i] = strings.TrimSuffix(k, "-99")
	}
	return keys
}
