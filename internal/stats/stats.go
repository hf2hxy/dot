// Package stats keeps the numbers behind the Analytics page: minutes of
// active use per day, how often each pen and tool is used, and badges.
//
// Everything stays on this computer. It is kept in two copies so that it
// outlives the app: an update or a reinstall replaces only the program,
// and the stats carry on from the same date.
//
//   - the main copy, next to the settings, in the OS's per-user data
//     folder: ~/Library/Application Support/dot (macOS), %AppData%\dot
//     (Windows), ~/.config/dot (Linux);
//   - a backup in the notebook folder (~/Documents/dot by default), which
//     people keep, copy to a new computer, or sync (iCloud, OneDrive), so
//     the stats survive even if the data folder is wiped by a cleaner app
//     or a fresh system.
//
// On start the two are merged (each number keeps its larger value, each
// badge its earliest date), so whichever survived, nothing goes back.
// Reset deletes both.
//
// NOTE for packaging: an installer's uninstaller (MSI, NSIS, deb, Flatpak
// --delete-data, …) must leave the data folder alone, or a reinstall
// falls back on the backup copy only.
package stats

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"dot/internal/profile"
)

// Data is what is kept, as JSON.
type Data struct {
	Version int `json:"version"`
	// Since is the first day counted (YYYY-MM-DD, local time).
	Since string `json:"since"`
	// Days is active seconds per day.
	Days map[string]int64 `json:"days"`
	// Hours is active seconds by hour of the day (0–23), all days together.
	Hours [24]int64 `json:"hours"`
	// Counts are events: "stroke", "pen.Fountain", "highlight", "shape",
	// "text", "erase", "lasso", "fill", "laser", "page.add",
	// "notebook.new", "pdf.open", "export".
	Counts map[string]int64 `json:"counts"`
	// Peaks are the largest values seen of things that can also go down,
	// like how many notebooks and pages are in the library.
	Peaks map[string]int64 `json:"peaks"`
	// Badges earned: badge id → day earned.
	Badges map[string]string `json:"badges"`
}

const version = 1

// idleGap: time between two actions counts as use when it is at most
// this long (reading a page, thinking); a longer pause is a break.
const idleGap = 2 * time.Minute

// saveEvery is how often changes are written.
const saveEvery = 30 * time.Second

const (
	mainName   = "stats.json"
	backupName = ".dot-stats.json" // hidden: the notebook folder is the user's
)

var rec = struct {
	sync.Mutex
	d        Data
	opened   bool
	main     string // file paths; "" if there's nowhere to keep it
	backup   string
	dir      string    // the notebook folder, where the backup goes
	account  string    // the signed-in account's id; "" for no one (the guest)
	last     time.Time // the last action
	carry    float64   // part-second of use not yet added
	dirty    bool
	earned   []Badge // newly earned, for the app to announce
	levelUps []int   // levels newly reached, for the app to announce
	stopSave chan struct{}
}{}

// files serialises writing and deleting the files, so a save that is
// under way can't put back stats that Reset just deleted.
var files sync.Mutex

func fresh(now time.Time) Data {
	return Data{Version: version, Since: day(now), Days: map[string]int64{},
		Counts: map[string]int64{}, Peaks: map[string]int64{}, Badges: map[string]string{}}
}

func day(t time.Time) string { return t.Format("2006-01-02") }

// Open loads the stats (once per run) and starts saving them in the
// background. backupDir is the notebook folder.
func Open(backupDir string) { OpenAs(backupDir, "") }

// OpenAs is Open for an account: each signed-in account has stats of
// its own ("" is the guest's, used when no one is signed in).
func OpenAs(backupDir, account string) {
	rec.Lock()
	defer rec.Unlock()
	if rec.opened {
		rec.dir = backupDir
		rec.backup = backupPath(backupDir, rec.account)
		return
	}
	rec.opened = true
	rec.dir, rec.account = backupDir, account
	rec.stopSave = make(chan struct{})
	load()
	go saver(rec.stopSave)
}

// load reads the current account's copies, merged. Callers hold rec.
func load() {
	rec.main = mainPath(rec.account)
	rec.backup = backupPath(rec.dir, rec.account)
	rec.d = fresh(time.Now())
	rec.last, rec.carry, rec.earned, rec.levelUps = time.Time{}, 0, nil, nil
	found := false
	for _, p := range []string{rec.main, rec.backup} {
		if d, ok := read(p); ok {
			if !found {
				rec.d, found = d, true
			} else {
				merge(&rec.d, d)
			}
		}
	}
	rec.dirty = found // write both copies back, so each has everything
}

// mainPath is where an account's main copy lives: stats.json for the
// guest, stats-<account>.json for a signed-in account.
func mainPath(account string) string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "dot", fileName(mainName, account))
}

func backupPath(dir, account string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, fileName(backupName, account))
}

// fileName puts the account in a stats file's name: "stats-<id>.json".
func fileName(name, account string) string {
	if account == "" {
		account = profile.Suffix() // each profile has a guest of its own
		if account == "" {
			return name
		}
		ext := filepath.Ext(name)
		return name[:len(name)-len(ext)] + account + ext
	}
	ext := filepath.Ext(name)
	return name[:len(name)-len(ext)] + "-" + safeID(account) + ext
}

// safeID keeps an account id to letters, digits and dashes.
func safeID(id string) string {
	b := []byte(id)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
			b[i] = '_'
		}
	}
	return string(b)
}

// SetBackupDir moves the backup copy to a new notebook folder.
func SetBackupDir(dir string) {
	rec.Lock()
	defer rec.Unlock()
	rec.dir = dir
	if p := backupPath(dir, rec.account); p != rec.backup {
		rec.backup, rec.dirty = p, true
	}
}

func read(path string) (Data, bool) {
	if path == "" {
		return Data{}, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Data{}, false
	}
	var d Data
	if json.Unmarshal(b, &d) != nil || d.Since == "" {
		return Data{}, false
	}
	d.init()
	return d, true
}

// init makes d's maps, so it can be added to.
func (d *Data) init() {
	if d.Days == nil {
		d.Days = map[string]int64{}
	}
	if d.Counts == nil {
		d.Counts = map[string]int64{}
	}
	if d.Peaks == nil {
		d.Peaks = map[string]int64{}
	}
	if d.Badges == nil {
		d.Badges = map[string]string{}
	}
}

// merge folds b into a: the copies share a history, so for each number
// the larger is the more complete, and the earliest date is the truth.
func merge(a *Data, b Data) {
	a.Version = max(a.Version, b.Version)
	if b.Since != "" && b.Since < a.Since {
		a.Since = b.Since
	}
	for k, v := range b.Days {
		a.Days[k] = max(a.Days[k], v)
	}
	for i, v := range b.Hours {
		a.Hours[i] = max(a.Hours[i], v)
	}
	for k, v := range b.Counts {
		a.Counts[k] = max(a.Counts[k], v)
	}
	for k, v := range b.Peaks {
		a.Peaks[k] = max(a.Peaks[k], v)
	}
	for k, v := range b.Badges {
		if old, ok := a.Badges[k]; !ok || v < old {
			a.Badges[k] = v
		}
	}
}

func saver(stop chan struct{}) {
	t := time.NewTicker(saveEvery)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			Flush()
		case <-stop:
			return
		}
	}
}

// Flush writes the stats now if they changed (the app calls it on quit).
func Flush() {
	files.Lock()
	defer files.Unlock()
	flush()
}

// flush is Flush for callers holding files.
func flush() {
	rec.Lock()
	if !rec.opened || !rec.dirty {
		rec.Unlock()
		return
	}
	b, err := json.MarshalIndent(rec.d, "", "\t")
	paths := []string{rec.main, rec.backup}
	rec.dirty = false
	rec.Unlock()
	if err != nil {
		return
	}
	for _, p := range paths {
		if p != "" {
			writeAtomic(p, b)
		}
	}
}

// writeAtomic replaces path with data, never leaving it half written.
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".stats-*.tmp")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// Active records that the user did something at t (wrote, scrolled,
// typed). The time since the previous action counts as use if the gap
// is short. Cheap: it runs on every pen movement.
func Active(t time.Time) {
	rec.Lock()
	defer rec.Unlock()
	if !rec.opened {
		return
	}
	gap := t.Sub(rec.last)
	rec.last = t
	if gap <= 0 || gap > idleGap {
		return
	}
	rec.carry += gap.Seconds()
	if rec.carry < 1 {
		return
	}
	s := int64(rec.carry)
	rec.carry -= float64(s)
	rec.d.Days[day(t)] += s
	rec.d.Hours[t.Hour()] += s
	rec.dirty = true
	if rec.d.Days[day(t)]%60 < s { // a new minute: badges may be due
		checkBadges(t)
	}
}

// Count adds one to an event counter.
func Count(key string) { Add(key, 1) }

// Add adds n to an event counter.
func Add(key string, n int64) {
	rec.Lock()
	defer rec.Unlock()
	if !rec.opened {
		return
	}
	now := time.Now()
	rec.d.Counts[key] += n
	rec.d.Counts[monthKey(now, key)] += n // for the monthly recap
	rec.dirty = true
	checkBadges(now)
}

// monthKey is a counter's key for one month: "m.2026-11.pen.Fountain".
func monthKey(t time.Time, key string) string { return "m." + t.Format("2006-01") + "." + key }

// Peak records a value (like how many pages the library holds); only a
// new highest value is kept.
func Peak(key string, v int64) {
	rec.Lock()
	defer rec.Unlock()
	if !rec.opened || v <= rec.d.Peaks[key] {
		return
	}
	rec.d.Peaks[key] = v
	rec.dirty = true
	checkBadges(time.Now())
}

// Snapshot returns a copy of the stats for showing.
func Snapshot() Data {
	rec.Lock()
	defer rec.Unlock()
	d := rec.d
	d.Days, d.Counts, d.Peaks, d.Badges = clone(d.Days), clone(d.Counts), clone(d.Peaks), clone(d.Badges)
	return d
}

func clone[V any](m map[string]V) map[string]V {
	out := make(map[string]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// TakeEarned returns the badges earned since the last call.
func TakeEarned() []Badge {
	rec.Lock()
	defer rec.Unlock()
	e := rec.earned
	rec.earned = nil
	return e
}

// Reset deletes all stats and badges, both copies, and starts again today.
func Reset() {
	files.Lock()
	defer files.Unlock()
	rec.Lock()
	paths := []string{rec.main, rec.backup}
	rec.d = fresh(time.Now())
	rec.last, rec.carry, rec.earned, rec.levelUps, rec.dirty = time.Time{}, 0, nil, nil, false
	rec.Unlock()
	for _, p := range paths {
		if p != "" {
			os.Remove(p)
		}
	}
}

// Paths returns where the main copy and the backup are kept.
func Paths() (main, backup string) {
	rec.Lock()
	defer rec.Unlock()
	return rec.main, rec.backup
}
