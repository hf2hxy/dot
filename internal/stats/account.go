package stats

import (
	"os"
	"time"
)

// Accounts: each signed-in account has its own stats files, so its
// dashboard (time, badges, level, recaps) is its own. The guest's (no
// one signed in) are the original stats.json and its backup.

// Account is the account whose stats are in use ("" for the guest).
func Account() string {
	rec.Lock()
	defer rec.Unlock()
	return rec.account
}

// UseAccount saves the stats in use and switches to account's ("" for
// the guest), starting fresh if it has none on this computer yet.
func UseAccount(account string) {
	files.Lock()
	defer files.Unlock()
	flush()
	rec.Lock()
	defer rec.Unlock()
	if !rec.opened || rec.account == account {
		rec.account = account
		return
	}
	rec.account = account
	load()
}

// MergeIn folds d (the same account's stats from elsewhere: the server,
// another computer) into the stats in use. Nothing goes back: each
// number keeps its larger value and each badge its earliest date. A
// level reached elsewhere is not announced again here.
func MergeIn(d Data) {
	rec.Lock()
	defer rec.Unlock()
	if !rec.opened {
		return
	}
	d.init()
	merge(&rec.d, d)
	if l, _, _, _ := Level(rec.d, time.Now()); int64(l) > rec.d.Peaks["level"] {
		rec.d.Peaks["level"] = int64(l)
	}
	rec.dirty = true
}

// ClearGuest deletes the guest's stats, once they have been merged into
// an account: whoever uses dot signed out next starts fresh.
func ClearGuest() {
	files.Lock()
	defer files.Unlock()
	rec.Lock()
	dir := rec.dir
	guest := rec.account == ""
	if guest {
		rec.d = fresh(time.Now())
		rec.last, rec.carry, rec.earned, rec.levelUps, rec.dirty = time.Time{}, 0, nil, nil, false
	}
	rec.Unlock()
	for _, p := range []string{mainPath(""), backupPath(dir, "")} {
		if p != "" {
			os.Remove(p)
		}
	}
}
