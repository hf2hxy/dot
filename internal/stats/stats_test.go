package stats

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// setup points the OS data folder at a temporary home and starts from
// nothing; it returns the main file and the notebook folder.
func setup(t *testing.T) (mainFile, notes string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)                                   // macOS
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".cfg")) // Linux
	t.Setenv("AppData", filepath.Join(home, "AppData"))      // Windows
	closeForTest()
	t.Cleanup(closeForTest)
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	notes = filepath.Join(home, "Documents", "dot")
	return filepath.Join(dir, "dot", mainName), notes
}

// closeForTest is the app quitting: everything in memory is gone.
func closeForTest() {
	rec.Lock()
	if rec.stopSave != nil {
		close(rec.stopSave)
	}
	rec.d, rec.opened, rec.main, rec.backup, rec.last, rec.carry, rec.dirty, rec.earned, rec.stopSave =
		Data{}, false, "", "", time.Time{}, 0, false, nil, nil
	rec.levelUps = nil
	rec.Unlock()
}

// use records n seconds of steady writing ending at end.
func use(end time.Time, n int) {
	for i := n; i >= 0; i-- {
		Active(end.Add(-time.Duration(i) * time.Second))
	}
}

func TestSurvivesReinstall(t *testing.T) {
	mainFile, notes := setup(t)
	Open(notes)
	t0 := time.Now()
	now := time.Date(t0.Year(), t0.Month(), t0.Day(), 12, 0, 0, 0, time.Local) // midday: all ten minutes on one day
	use(now, 600)                                                              // ten minutes
	Count("stroke")
	Flush()
	for _, p := range []string{mainFile, filepath.Join(notes, backupName)} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("not saved to %s: %v", p, err)
		}
	}
	since := Snapshot().Since

	// A new version: the app restarts and reads what was kept.
	closeForTest()
	Open(notes)
	if d := Snapshot(); d.Days[day(now)] != 600 || d.Counts["stroke"] != 1 || d.Since != since {
		t.Fatalf("after restart: %d s, %d strokes, since %s", d.Days[day(now)], d.Counts["stroke"], d.Since)
	}

	// The data folder wiped (cleaner app, new system): the backup brings
	// everything back, and both copies are written again.
	closeForTest()
	os.Remove(mainFile)
	Open(notes)
	if d := Snapshot(); d.Days[day(now)] != 600 || d.Since != since {
		t.Fatalf("from backup: %d s, since %s", d.Days[day(now)], d.Since)
	}
	Flush()
	if _, err := os.Stat(mainFile); err != nil {
		t.Fatal("main copy not restored from the backup")
	}

	// The backup lost instead: the main copy is enough.
	closeForTest()
	os.Remove(filepath.Join(notes, backupName))
	Open(notes)
	if d := Snapshot(); d.Days[day(now)] != 600 {
		t.Fatalf("from main copy: %d s", d.Days[day(now)])
	}
}

func TestMergeKeepsTheMost(t *testing.T) {
	a := Data{Since: "2026-05-01", Days: map[string]int64{"2026-05-01": 100, "2026-05-02": 50},
		Counts: map[string]int64{"stroke": 10}, Peaks: map[string]int64{}, Badges: map[string]string{"x": "2026-05-03"}}
	b := Data{Since: "2026-04-01", Days: map[string]int64{"2026-05-01": 40, "2026-05-03": 70},
		Counts: map[string]int64{"stroke": 25, "shape": 2}, Peaks: map[string]int64{"library.pages": 9}, Badges: map[string]string{"x": "2026-05-02", "y": "2026-05-04"}}
	merge(&a, b)
	if a.Since != "2026-04-01" || a.Days["2026-05-01"] != 100 || a.Days["2026-05-02"] != 50 || a.Days["2026-05-03"] != 70 {
		t.Errorf("days: %+v since %s", a.Days, a.Since)
	}
	if a.Counts["stroke"] != 25 || a.Counts["shape"] != 2 || a.Peaks["library.pages"] != 9 {
		t.Errorf("counts %+v peaks %+v", a.Counts, a.Peaks)
	}
	if a.Badges["x"] != "2026-05-02" || a.Badges["y"] != "2026-05-04" {
		t.Errorf("badges %+v", a.Badges)
	}
}

func TestReset(t *testing.T) {
	mainFile, notes := setup(t)
	Open(notes)
	use(time.Now(), 120)
	Count("stroke")
	Flush()
	Reset()
	for _, p := range []string{mainFile, filepath.Join(notes, backupName)} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s still there after reset", p)
		}
	}
	if d := Snapshot(); len(d.Days) != 0 || len(d.Counts) != 0 || d.Since != day(time.Now()) {
		t.Errorf("not empty after reset: %+v", d)
	}
	// And it stays reset after a restart.
	Flush()
	closeForTest()
	Open(notes)
	if d := Snapshot(); len(d.Days) != 0 {
		t.Errorf("came back after restart: %+v", d.Days)
	}
}

func TestIdleTimeIsNotUse(t *testing.T) {
	_, notes := setup(t)
	Open(notes)
	t0 := time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local)
	Active(t0)
	Active(t0.Add(90 * time.Second)) // read a page for a minute and a half: counts
	Active(t0.Add(30 * time.Minute)) // came back after a break: doesn't
	Active(t0.Add(30*time.Minute + 500*time.Millisecond))
	Active(t0.Add(30*time.Minute + 1000*time.Millisecond))
	if got := Snapshot().Days["2026-12-02"]; got != 91 {
		t.Errorf("%d s of use, want 91", got)
	}
	if got := Snapshot().Hours[10]; got != 91 {
		t.Errorf("%d s at 10 am, want 91", got)
	}
}

func TestStreaks(t *testing.T) {
	now := time.Date(2026, 12, 10, 15, 0, 0, 0, time.Local)
	d := fresh(now)
	for _, k := range []string{"2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04", // 4 in a row
		"2026-12-07", "2026-12-08", "2026-12-09"} { // 3 in a row up to yesterday
		d.Days[k] = 600
	}
	d.Days["2026-12-06"] = 10 // too little to count
	s := Summarise(d, now)
	if s.Longest != 4 || s.Streak != 3 || s.ActiveDays != 7 {
		t.Errorf("longest %d current %d active %d, want 4 3 7", s.Longest, s.Streak, s.ActiveDays)
	}
	d.Days["2026-12-10"] = 120 // today too
	if s := Summarise(d, now); s.Streak != 4 || s.Today != 120 {
		t.Errorf("with today: streak %d today %d", s.Streak, s.Today)
	}
}

func TestBadgesEarned(t *testing.T) {
	_, notes := setup(t)
	Open(notes)
	for range 499 {
		Count("pen.Rainbow")
	}
	if len(TakeEarned()) != 0 {
		t.Fatal("earned too early")
	}
	Count("pen.Rainbow")
	e := TakeEarned()
	if len(e) != 1 || e[0].ID != "rainbow" {
		t.Fatalf("earned %+v, want rainbow", e)
	}
	if Snapshot().Badges["rainbow"] != day(time.Now()) {
		t.Error("badge date not kept")
	}
	Count("pen.Rainbow")
	if len(TakeEarned()) != 0 {
		t.Error("earned twice")
	}
	// Notebooks from before stats existed count towards library badges.
	Peak("library.pages", 120)
	got := map[string]bool{}
	for _, b := range TakeEarned() {
		got[b.ID] = true
	}
	if !got["pages-10"] || !got["pages-100"] || got["pages-1000"] {
		t.Errorf("library badges: %v", got)
	}
}

func TestCommas(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 7: "7", 999: "999", 1000: "1,000", 1234567: "1,234,567", -4200: "-4,200"} {
		if got := Commas(n); got != want {
			t.Errorf("Commas(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestLevels(t *testing.T) {
	for xp, want := range map[int64]int{0: 1, 99: 1, 100: 2, 299: 2, 300: 3, 1000: 5, 4500: 10} {
		if l, _, _ := LevelOf(xp); l != want {
			t.Errorf("LevelOf(%d) = %d, want %d", xp, l, want)
		}
	}
	if l, into, span := LevelOf(450); l != 3 || into != 150 || span != 300 {
		t.Errorf("LevelOf(450) = %d %d %d, want 3 150 300", l, into, span)
	}
	d := fresh(time.Now())
	d.Days["2026-01-05"] = 3600
	d.Counts["stroke"] = 200
	d.Badges["time-1h"] = "2026-01-05"
	b := XP(d, Summarise(d, time.Now()))
	if b.Writing != 60 || b.Strokes != 10 || b.Days != 10 || b.Badges != 50 || b.Streak != 5 {
		t.Errorf("XP %+v", b)
	}
}

func TestLevelUpsAnnounced(t *testing.T) {
	_, notes := setup(t)
	Open(notes)
	Count("stroke") // sets the starting level quietly
	if len(TakeLevelUps()) != 0 {
		t.Fatal("announced the starting level")
	}
	Add("page.add", 60) // 300 XP + the Ten pages badge (50): level 3
	if got := TakeLevelUps(); len(got) == 0 || got[len(got)-1] < 3 {
		t.Errorf("level ups %v, want up to 3 or more", got)
	}
}

func TestRecaps(t *testing.T) {
	_, notes := setup(t)
	Open(notes)
	nov := time.Date(2026, 11, 10, 10, 0, 0, 0, time.Local)
	for d := range 3 { // 10–12 Nov, an hour a day
		for m := range 61 {
			Active(nov.AddDate(0, 0, d).Add(time.Duration(m) * time.Minute))
		}
	}
	rec.Lock()
	rec.d.Counts["m.2026-11.pen.Rainbow"] = 40
	rec.d.Counts["m.2026-11.pen.Fountain"] = 25
	rec.d.Counts["m.2026-11.stroke"] = 65
	rec.d.Badges["streak-3"] = "2026-11-12"
	d := rec.d
	rec.Unlock()

	r := MonthRecap(d, 2026, time.November, time.Local)
	if r.Title != "November 2026" || r.Total != 3*3600 || r.ActiveDays != 3 || r.Streak != 3 || r.Days != 30 {
		t.Errorf("recap %+v", r)
	}
	ids := map[string]bool{}
	for _, b := range r.Badges {
		ids[b.ID] = true
	}
	// Three hours in November also earned "First hour" there.
	if r.Pen != "Rainbow" || r.Strokes != 65 || len(r.Badges) != 2 || !ids["streak-3"] || !ids["time-1h"] {
		t.Errorf("pen %q strokes %d badges %v", r.Pen, r.Strokes, r.Badges)
	}
	y := YearRecap(d, 2026, time.Local)
	if y.Months[10] != 3*3600 || y.Total != 3*3600 || !y.Year {
		t.Errorf("year %+v", y.Months)
	}
	// On 3 January: December had no writing, so only the year is due.
	due := DueRecaps(d, time.Date(2027, 1, 3, 9, 0, 0, 0, time.Local))
	if len(due) != 1 || due[0] != "2026" {
		t.Errorf("due %v, want [2026]", due)
	}
	// On 2 December, November's is due; on 4 December it's too late.
	if due := DueRecaps(d, time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local)); len(due) != 1 || due[0] != "2026-11" {
		t.Errorf("2 Dec: %v, want [2026-11]", due)
	}
	if due := DueRecaps(d, time.Date(2026, 12, 4, 9, 0, 0, 0, time.Local)); len(due) != 0 {
		t.Errorf("4 Dec: %v, want none", due)
	}
	// The year in review: 1–10 January only.
	if due := DueRecaps(d, time.Date(2027, 1, 9, 9, 0, 0, 0, time.Local)); len(due) != 1 || due[0] != "2026" {
		t.Errorf("9 Jan: %v, want [2026]", due)
	}
	if due := DueRecaps(d, time.Date(2027, 1, 11, 9, 0, 0, 0, time.Local)); len(due) != 0 {
		t.Errorf("11 Jan: %v, want none", due)
	}
	RecapMade("2026-11")
	if due := DueRecaps(Snapshot(), time.Date(2026, 12, 2, 9, 0, 0, 0, time.Local)); len(due) != 0 {
		t.Errorf("after making November: %v", due)
	}
}

func TestNews(t *testing.T) {
	_, notes := setup(t)
	Open(notes)
	Add("pen.Rainbow", 500) // a badge
	RecapMade("2026-11")
	if n := Unseen(Snapshot(), time.Now()); n.Badges < 1 || n.Recaps != 1 || !n.Any() {
		t.Fatalf("news %+v", n)
	}
	MarkSeen(time.Now())
	if n := Unseen(Snapshot(), time.Now()); n.Any() {
		t.Errorf("still new after seeing: %+v", n)
	}
}

func TestMadeRecapsNewestFirst(t *testing.T) {
	d := fresh(time.Now())
	for _, k := range []string{"2026-11", "2026", "2027-01", "2026-12"} {
		d.Counts["recap."+k] = 1
	}
	got := MadeRecaps(d)
	want := []string{"2027-01", "2026", "2026-12", "2026-11"}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%v, want %v", got, want)
		}
	}
}
