package ui

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/menubar"
	"dot/internal/settings"
	"dot/internal/stats"
	"dot/internal/update"
)

// Update checks: a few seconds after start, then once a day, dot! asks
// GitHub for its latest release. If it's newer, Home shows an Update
// button, the menu says so, and a card slides in once. Nothing is
// downloaded by itself. On a Mac, the button downloads the new version
// and then becomes "Restart to update"; it's put in place when dot! quits
// (see update.Download). Elsewhere it opens the release page. Checks can
// be turned off in the menu.

// updates is shared by every window.
var updates = struct {
	sync.Mutex
	started  time.Time // when the app started
	checked  time.Time // last check
	checking bool
	latest   update.Release
	newer    bool
	told     string // the version a card was shown for

	getting  bool   // downloading the new version
	got      string // the version downloaded, ready for a restart
	gotAt    time.Time
	progress float32 // how far the download is, 0 to 1
	shown    float32 // how far the button's bar shows: it eases after progress
}{started: time.Now()}

// canInstall: whether Update installs in place here (found once; finding
// out writes a test file beside the app).
var canInstall = sync.OnceValue(update.CanInstall)

const (
	updateFirst = 5 * time.Second
	updateEvery = 24 * time.Hour
)

// maybeCheckUpdate starts a check when one is due (in the background).
func (a *App) maybeCheckUpdate(gtx C) {
	if update.Disabled || a.cfg.NoUpdateCheck {
		return
	}
	updates.Lock()
	due := !updates.checking && gtx.Now.Sub(updates.started) > updateFirst &&
		(updates.checked.IsZero() || gtx.Now.Sub(updates.checked) > updateEvery)
	if due {
		updates.checking = true
	}
	updates.Unlock()
	if due {
		a.checkUpdate(false)
	} else if updates.checked.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: updates.started.Add(updateFirst + time.Second)}) // wake for the first check
	}
	// Announce a newer version once.
	updates.Lock()
	tell := updates.newer && updates.told != updates.latest.Version
	if tell {
		updates.told = updates.latest.Version
	}
	v := updates.latest.Version
	updates.Unlock()
	if tell {
		if len(a.pops) == 0 {
			a.popAt = gtx.Now
		}
		a.pops = append(a.pops, stats.Badge{ID: "update", Kind: "update",
			Name: "xynote " + v + " is out", Desc: "Get it from the Update button on Home"})
	}
}

// checkUpdate asks GitHub; manual checks say what they found.
func (a *App) checkUpdate(manual bool) {
	if update.Disabled {
		if manual {
			a.notify("Updates are disabled in this build")
		}
		return
	}
	a.async(func() func() {
		rel, err := update.Latest(context.Background())
		updates.Lock()
		updates.checking, updates.checked = false, time.Now()
		if err == nil {
			updates.latest, updates.newer = rel, update.Newer(rel.Version, update.Version)
			// Android: an update downloaded before but not installed yet.
			if v, ok := update.Staged(); !update.NeedsRestart && ok && v == rel.Version {
				updates.got = v
			}
		}
		newer, v := updates.newer, updates.latest.Version
		updates.Unlock()
		return func() {
			if !manual {
				return
			}
			switch {
			case err != nil:
				a.notify("Couldn't check for updates (offline?)")
			case newer:
				a.notify("xynote " + v + " is out · use Update on Home to get it")
			default:
				a.notify("xynote " + update.Version + " is the latest version")
			}
		}
	})
}

// newerRelease is the release to update to, if there is one.
func newerRelease() (update.Release, bool) {
	if update.Disabled {
		return update.Release{}, false
	}
	updates.Lock()
	defer updates.Unlock()
	return updates.latest, updates.newer
}

// toggleUpdateChecks turns automatic checks on or off, and keeps it.
func (a *App) toggleUpdateChecks() {
	if update.Disabled {
		a.notify("Updates are disabled in this build")
		return
	}
	a.cfg.NoUpdateCheck = !a.cfg.NoUpdateCheck
	settings.Save(a.collectSettings())
	if a.cfg.NoUpdateCheck {
		a.notify("Automatic update checks off")
	} else {
		a.notify("Automatic update checks on")
	}
}

// getUpdate is the Update button: download rel (on a Mac that can), or,
// once it's downloaded, restart into it. Otherwise it opens the release page.
func (a *App) getUpdate(rel update.Release) {
	updates.Lock()
	getting, got := updates.getting, updates.got
	updates.Unlock()
	switch {
	case getting:
		return
	case got == rel.Version && !update.NeedsRestart: // Android: its install screen again
		if err := update.Install(); err != nil {
			a.notify("Couldn't open the installer: " + err.Error())
		}
		return
	case got == rel.Version:
		if err := update.RestartWhenQuit(); err != nil {
			a.notify("Couldn't restart: " + err.Error() + " · quit and open xynote to update")
			return
		}
		quitAll()
		return
	case !canInstall():
		openExternal(rel.URL)
		return
	}
	updates.Lock()
	updates.getting, updates.progress, updates.shown = true, 0, 0
	updates.Unlock()
	a.notify("Downloading xynote " + rel.Version + "…")
	a.async(func() func() {
		var last time.Time
		err := update.Download(context.Background(), rel, func(done, total int64) {
			if total <= 0 || time.Since(last) < 100*time.Millisecond {
				return
			}
			last = time.Now()
			updates.Lock()
			updates.progress = float32(done) / float32(total)
			updates.Unlock()
			a.redraw()
		})
		updates.Lock()
		updates.getting = false
		if err == nil {
			updates.got, updates.gotAt = rel.Version, time.Now()
		}
		updates.Unlock()
		cleaned := 0
		if err == nil { // the installer the browser downloaded isn't needed now
			cleaned, _ = update.CleanInstallers(context.Background())
		}
		return func() {
			if err != nil {
				a.notify("Couldn't download the update (" + err.Error() + ") · opening its page instead")
				openExternal(rel.URL)
				return
			}
			msg := "xynote " + rel.Version + " is ready · restart to use it"
			if !update.NeedsRestart {
				msg = "xynote " + rel.Version + " is downloaded · confirm the install to update"
			}
			if cleaned > 0 {
				msg += " · the old installer from Downloads is in the Trash"
			}
			a.notify(msg)
		}
	})
}

// liveWindows are the open windows, so all of them can be closed.
var liveWindows windowSet

// windowSet is the open windows, in the order they opened.
type windowSet struct {
	sync.Mutex
	ws []*app.Window
}

func (l *windowSet) add(w *app.Window) {
	l.Lock()
	l.ws = append(l.ws, w)
	l.Unlock()
}

func (l *windowSet) remove(w *app.Window) {
	l.Lock()
	l.ws = slices.DeleteFunc(l.ws, func(x *app.Window) bool { return x == w })
	l.Unlock()
}

// after is the window after w (round to the first), or nil if w is the
// only one.
func (l *windowSet) after(w *app.Window) *app.Window {
	l.Lock()
	defer l.Unlock()
	if len(l.ws) < 2 {
		return nil
	}
	i := slices.Index(l.ws, w)
	return l.ws[(i+1)%len(l.ws)]
}

// quitAll quits dot!: on a Mac as Quit in the menu does; elsewhere by
// closing every window, each saving as it closes, and the app ends when
// the last has gone.
func quitAll() {
	if menubar.Native {
		menubar.QuitApp()
		return
	}
	liveWindows.Lock()
	ws := slices.Clone(liveWindows.ws)
	liveWindows.Unlock()
	for _, w := range ws {
		perform(w, system.ActionClose)
	}
}

// updateLabel is what the Update button says: idle as given, then the
// download's progress, then "Restart to update".
func updateLabel(rel update.Release, idle string) string {
	updates.Lock()
	defer updates.Unlock()
	switch {
	case updates.getting:
		return fmt.Sprintf("Downloading… %d%%", int(updates.progress*100))
	case updates.got == rel.Version:
		if !update.NeedsRestart {
			return "Install update"
		}
		return "Restart to update"
	}
	return idle
}

// updateSize is " (15.2 MB)", the download's size, for the button before
// it's clicked; empty where the button only opens the release page.
func updateSize(rel update.Release) string {
	n := update.DownloadSize(rel)
	if n <= 0 || !canInstall() {
		return ""
	}
	return fmt.Sprintf(" (%.1f MB)", float64(n)/1e6)
}

// updateProgress is how far the Update button's bar is filled, and whether
// it is a bar at all (only while downloading). The bar eases towards the
// download's progress, so it slides rather than jumps.
func updateProgress(gtx C) (float32, bool) {
	updates.Lock()
	defer updates.Unlock()
	if !updates.getting {
		return 0, false
	}
	if d := updates.progress - updates.shown; d < 0.002 {
		updates.shown = updates.progress
	} else {
		updates.shown += d * 0.2
		gtx.Execute(op.InvalidateCmd{}) // the next frame moves it on
	}
	return updates.shown, true
}

// updateGlyph is the Update button's icon: a download arrow, then a round
// arrow once it's "Restart to update".
func updateGlyph(rel update.Release) glyph {
	updates.Lock()
	ready := !updates.getting && updates.got == rel.Version
	since := time.Since(updates.gotAt)
	updates.Unlock()
	if ready && since < tickFor+time.Second && !motionOff { // a tick draws itself: it's here
		tick := tickGlyph(float32(since) / float32(tickFor))
		return func(gtx C, sz int, col color.NRGBA) {
			gtx.Execute(op.InvalidateCmd{})
			tick(gtx, sz, col)
		}
	}
	if ready {
		return iconGlyph(icons.NavigationRefresh)
	}
	return gExport
}

// updateTip explains the Update button.
func updateTip(rel update.Release) string {
	updates.Lock()
	defer updates.Unlock()
	switch {
	case updates.getting:
		return "Downloading xynote " + rel.Version
	case updates.got == rel.Version:
		return "xynote " + rel.Version + " is downloaded · restart now, or it opens the next time you start xynote"
	case canInstall():
		return "Download xynote " + rel.Version + " and install it"
	}
	return "Open the xynote " + rel.Version + " download page"
}
