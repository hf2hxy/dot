package stats

import "time"

// XP and levels. XP is worked out from the stats every time, never kept
// on its own, so it can't drift and it survives everything the stats do
// (updates, reinstalls, the backup). Writing earns it, and so does
// finishing things:
//
//	1 XP   per minute of writing
//	1 XP   per 20 strokes
//	5 XP   per page added
//	10 XP  per new notebook, per day written on
//	15 XP  per PDF annotated
//	5 XP   per export, per day of the longest streak
//	+ each badge earned (50 to 1,000, by how hard it is)

// XPBreakdown is where a total comes from.
type XPBreakdown struct {
	Writing, Strokes, Pages, Notebooks, Days, PDFs, Exports, Streak, Badges int64
}

// Total is the sum of the parts.
func (b XPBreakdown) Total() int64 {
	return b.Writing + b.Strokes + b.Pages + b.Notebooks + b.Days + b.PDFs + b.Exports + b.Streak + b.Badges
}

// XP works out d's experience points.
func XP(d Data, s Summary) XPBreakdown {
	b := XPBreakdown{
		Writing:   s.Total / 60,
		Strokes:   d.Counts["stroke"] / 20,
		Pages:     5 * d.Counts["page.add"],
		Notebooks: 10 * d.Counts["notebook.new"],
		Days:      10 * int64(s.ActiveDays),
		PDFs:      15 * d.Counts["pdf.open"],
		Exports:   5 * d.Counts["export"],
		Streak:    5 * int64(s.Longest),
	}
	for _, bd := range Badges {
		if _, ok := d.Badges[bd.ID]; ok {
			b.Badges += bd.XP
		}
	}
	return b
}

// LevelStart is the XP that reaches level l: 0, 100, 300, 600, 1000, …
// (each level needs 100 more than the one before).
func LevelStart(l int) int64 { return 50 * int64(l) * int64(l-1) }

// LevelOf gives the level for xp, the XP into it, and the XP the whole
// level takes.
func LevelOf(xp int64) (level int, into, span int64) {
	level = 1
	for LevelStart(level+1) <= xp {
		level++
	}
	return level, xp - LevelStart(level), LevelStart(level+1) - LevelStart(level)
}

// LevelName is a level's title.
func LevelName(l int) string {
	switch {
	case l <= 2:
		return "Doodler"
	case l <= 4:
		return "Note-taker"
	case l <= 7:
		return "Scribe"
	case l <= 11:
		return "Scholar"
	case l <= 16:
		return "Calligrapher"
	case l <= 22:
		return "Ink master"
	case l <= 30:
		return "Sage"
	}
	return "Legend"
}

// Level is d's level as of now.
func Level(d Data, now time.Time) (level int, into, span, xp int64) {
	xp = XP(d, Summarise(d, now)).Total()
	level, into, span = LevelOf(xp)
	return level, into, span, xp
}

// checkLevel notes a new level, to announce it. The first time it runs
// (stats from before levels existed) it only records where things stand.
// Callers hold rec.
func checkLevel(now time.Time) {
	l, _, _, _ := Level(rec.d, now)
	seen := rec.d.Peaks["level"]
	if int64(l) <= seen {
		return
	}
	rec.d.Peaks["level"] = int64(l)
	rec.dirty = true
	if seen > 0 {
		for k := seen + 1; k <= int64(l); k++ {
			rec.levelUps = append(rec.levelUps, int(k))
		}
	}
}

// TakeLevelUps returns the levels reached since the last call.
func TakeLevelUps() []int {
	rec.Lock()
	defer rec.Unlock()
	l := rec.levelUps
	rec.levelUps = nil
	return l
}

// News is what's new since Analytics was last opened.
type News struct{ Badges, Levels, Recaps int }

// Any reports whether there's anything new.
func (n News) Any() bool { return n.Badges+n.Levels+n.Recaps > 0 }

// Unseen counts the badges, levels and recaps not yet looked at.
func Unseen(d Data, now time.Time) News {
	recaps := int64(0)
	for k := range d.Counts {
		if len(k) > 6 && k[:6] == "recap." {
			recaps++
		}
	}
	level, _, _, _ := Level(d, now)
	return News{
		Badges: max(0, len(d.Badges)-int(d.Counts["seen.badges"])),
		Levels: max(0, level-int(max(1, d.Counts["seen.level"]))),
		Recaps: max(0, int(recaps-d.Counts["seen.recaps"])),
	}
}

// MarkSeen records that Analytics was opened: what's there now is seen.
func MarkSeen(now time.Time) {
	rec.Lock()
	defer rec.Unlock()
	if !rec.opened {
		return
	}
	recaps := int64(0)
	for k := range rec.d.Counts {
		if len(k) > 6 && k[:6] == "recap." {
			recaps++
		}
	}
	level, _, _, _ := Level(rec.d, now)
	rec.d.Counts["seen.badges"] = int64(len(rec.d.Badges))
	rec.d.Counts["seen.level"] = int64(level)
	rec.d.Counts["seen.recaps"] = recaps
	rec.dirty = true
}
