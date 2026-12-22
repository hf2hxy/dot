package ui

import (
	"fmt"
	"hash/fnv"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"dot/internal/account"
	"dot/internal/document"
	"dot/internal/marks"
	"dot/internal/stats"
	"dot/internal/trash"
)

// noteInfo is one notebook card on the Home page.
type noteInfo struct {
	path, name string
	mod        time.Time
	pages      int
	pdf        bool
	thumb      paint.ImageOp
	thumbSize  image.Point
	loaded     bool
	failed     bool
	click      widget.Clickable

	renameBtn, deleteBtn widget.Clickable
	pinBtn, tagBtn       widget.Clickable
	area                 bool                            // a tag: presses anywhere on its card
	tagBtns              [marks.MaxTags]widget.Clickable // its tags
	asked                bool                            // its preview is being made

	// Moved to the Trash: it breaks apart on Home from dying on, then goes
	// (home_trashfx.go). pos is where its card is drawn while the others
	// slide into the gap.
	dying  time.Time
	pos    f32.Point
	posAt  time.Time
	placed bool
	// drawn is the frame its card was last drawn on; bornAt when it came
	// into view among the others, thumbAt when its picture arrived (each
	// fades in).
	drawn           int
	bornAt, thumbAt time.Time
}

type homeState struct {
	notes []*noteInfo // the open folder's notebooks and PDFs
	all   []*noteInfo // every one under the notebook folder (for search)
	// fading are trashed notebooks still breaking apart; reflowAt is when
	// the last one went, so the cards after it slide into its place.
	fading   []*noteInfo
	reflowAt time.Time
	// order is the cards shown last frame, where: when it changes (a pin,
	// a sort, a search, a rename) they glide to their new places.
	order, orderAt string
	frame          int
	known          map[string]bool // notebooks seen on Home this run
	// dir is the folder being looked at ("" for the notebook folder
	// itself); folders are the folders in it.
	dir     string
	folders []*folderInfo
	upBtn   widget.Clickable
	crumbs  []widget.Clickable
	// Plan 80: the sidebar's own "up one level" row — a separate clickable
	// from upBtn (the right pane's Back) so both can show without stealing
	// each other's click.
	sideUpBtn widget.Clickable
	// Plan 75: making a folder here (the + in Folders). folderNaming shows an
	// inline name box, folderFocus asks the next frame to focus it.
	addFolderBtn widget.Clickable
	folderName   widget.Editor
	folderNaming bool
	folderFocus  bool
	// Plan 75: "Move to folder…" — moveEdit picks the target of note
	// movePath ("" while closed); moveTargets are its rows.
	moveEdit    moveState
	// sig fingerprints the folder Home was built from (see watchFolder).
	sig    uint64
	cache  map[string]*noteInfo // by path; keeps thumbnails across visits
	gen    atomic.Int64         // bumps per scan, stops stale loaders
	search widget.Editor
	// searchFocus asks the next frame to focus the search box (Cmd/Ctrl+F).
	searchFocus bool
	list        widget.List

	newBtn, pdfBtn, openBtn, folderBtn, backBtn widget.Clickable
	githubBtn                                   widget.Clickable
	fmtInk, fmtXopp                             widget.Clickable
	renaming                                    *noteInfo
	renameEd                                    widget.Editor
	renameFocus                                 bool
	confirmDelete                               *noteInfo
	confirmYes, confirmNo, dimmer               widget.Clickable
	sortRecent, sortName                        widget.Clickable
	keysBtn                                     widget.Clickable // Keyboard shortcuts
	statsBtn                                    widget.Clickable // Analytics
	themeBtn                                    widget.Clickable // light / dark
	updateBtn                                   widget.Clickable // "Update to 0.7.0"
	chipToday, chipStreak, chipBadges           widget.Clickable // the greeting's chips: open Analytics
	avatarBtn, avatarAway                       widget.Clickable // the profile picture, and outside its menu
	avatarMenu                                  bool
	avChange, avRemove                          widget.Clickable
	avSignIn, avSignOut, avCancel               widget.Clickable // the account (beside GitHub)
	boardBtn                                    widget.Clickable // Leaderboard
	profiles                                    profileBtns      // windows for other accounts
	introOK, introSignIn, introDim              widget.Clickable // the account intro card
	searchOK, searchTry, searchDim              widget.Clickable // the search intro card
	whatsNew                                    whatsNewUI       // the What's new card
	sum                                         stats.Summary    // for the greeting, read every few seconds
	news                                        stats.News       // new in Analytics since it was last opened
	chipNews                                    widget.Clickable
	badges                                      int
	sumAt                                       time.Time
	geo                                         map[string]image.Rectangle // where things are, for the tour
	navNotes, navTemplates, navSettings         widget.Clickable           // the sidebar's pages
	page                                        string                     // what homeShow last drew, and since when
	pageAt                                      time.Time
	gallery                                     bool // the Templates page is showing
	sideList                                    widget.List
	byName                                      bool
	tagBtns                                     map[string]*widget.Clickable // the tags above the notebooks
	tagEdit                                     tagEdit
	sel                                         homeSel
	noteMenu                                    noteMenu  // a notebook's right-click menu
	pressAt                                     f32.Point // where the window was last pressed (and its tag)
	hold                                        noteHold  // a finger held on a notebook (tablets)
	pinned                                      int       // how many of the notebooks showing come first
}

// goHome shows the Home page (saving the open note first).
func (a *App) goHome() {
	a.recordView() // plan 71: remember where the notebook was being read
	a.flushViews()
	a.graphUI.on = false
	a.resetExport()
	if a.doc.Dirty && !isEmpty(a.doc) {
		a.saveNow(a.savePath())
	}
	a.home = true
	a.leavePages()
	a.dropFind()
	a.showMenu, a.showStyle, a.showSetup = false, false, false
	a.scanNotes()
}

// leaveHome returns to the open note (if there is one worth returning to).
func (a *App) leaveHome() { a.home = false }

func isEmpty(d *document.Document) bool {
	for _, p := range d.Pages {
		for _, l := range p.Layers {
			if len(l.Items) > 0 {
				return false
			}
		}
	}
	return len(d.Pages) <= 1
}

// scanNotes lists the notebooks in the save folder (and one level of
// sub-folders), newest first, then fills in page counts and thumbnails
// in the background.
func (a *App) scanNotes() {
	h := &a.homeUI
	if h.cache == nil {
		h.cache = map[string]*noteInfo{}
	}
	gen := h.gen.Add(1)
	root := filepath.Clean(a.cfg.Dir())
	open := a.homeDir()
	a.async(func() func() {
		type found struct {
			path string
			mod  time.Time
		}
		marks.Load() // another window may have pinned or tagged something
		var files []found
		// Every notebook and PDF under the notebook folder (a few levels
		// down), for search and for counting what each folder holds.
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if p != root && (skipFolder(d.Name()) || strings.Count(strings.TrimPrefix(p, root), string(filepath.Separator)) > 5) {
					return filepath.SkipDir
				}
				return nil
			}
			if isHomeFile(p) && !hiddenPDF(p) {
				if info, err := d.Info(); err == nil {
					files = append(files, found{p, info.ModTime()})
				}
			}
			return nil
		})
		sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
		// The folders in the open one, with what's inside each.
		var folders []*folderInfo
		if entries, err := os.ReadDir(open); err == nil {
			for _, e := range entries {
				if !e.IsDir() || skipFolder(e.Name()) {
					continue
				}
				f := &folderInfo{path: filepath.Join(open, e.Name()), name: e.Name()}
				if sub, err := os.ReadDir(f.path); err == nil {
					for _, s := range sub {
						switch {
						case s.IsDir() && !skipFolder(s.Name()):
							f.subs++
						case !s.IsDir() && isHomeFile(s.Name()) && !hiddenPDF(filepath.Join(f.path, s.Name())):
							f.notes++
						}
					}
				}
				if info, err := e.Info(); err == nil {
					f.mod = info.ModTime()
				}
				folders = append(folders, f)
			}
		}
		sort.Slice(folders, func(i, j int) bool { return strings.ToLower(folders[i].name) < strings.ToLower(folders[j].name) })
		sig := folderSig(root, open)
		return func() {
			if gen != h.gen.Load() {
				return
			}
			h.sig = sig
			var all, notes, todo []*noteInfo
			for _, f := range files {
				n := h.cache[f.path]
				if n == nil || !n.mod.Equal(f.mod) {
					n = &noteInfo{path: f.path, mod: f.mod,
						name: strings.TrimSuffix(filepath.Base(f.path), filepath.Ext(f.path))}
					h.cache[f.path] = n
				}
				n.asked = false // whoever was making it has stopped
				all = append(all, n)
				if filepath.Dir(f.path) == open {
					notes = append(notes, n)
					if !n.loaded {
						n.asked = true
						todo = append(todo, n)
					}
				}
			}
			h.all, h.notes, h.folders = all, notes, folders
			a.loadThumbs(gen, todo)
		}
	})
}

// loadThumbs fills in each card's preview and page count, one at a time,
// updating the cards as they become ready. Previews are shared with other
// windows and kept on disk (see noteThumb), so this is usually quick.
func (a *App) loadThumbs(gen int64, todo []*noteInfo) {
	if len(todo) == 0 {
		return
	}
	go func() {
		heavy := false
		for _, n := range todo {
			if gen != a.homeUI.gen.Load() {
				break
			}
			t, h := noteThumb(n.path)
			heavy = heavy || h
			a.results <- func() {
				n.loaded, n.pages, n.pdf = true, t.pages, t.pdf
				if t.img != nil {
					n.thumb, n.thumbSize = paint.NewImageOp(t.img), t.img.Bounds().Size()
					n.thumbAt = time.Now()
				} else {
					n.failed = true
				}
			}
			a.redraw()
		}
		a.results <- a.recordLibrary // the library's size, for the badges
		if heavy {
			// Reading whole notebooks left a lot of garbage: give it back
			// to the system now rather than keeping it around.
			debug.FreeOSMemory()
		}
	}()
}

func (a *App) homeClicks(gtx C) {
	a.reapTrashed(gtx)
	h := &a.homeUI
	a.templateClicks(gtx)
	// Clicks are read before Home is drawn: drawing a button uses up its
	// clicks.
	if h.keysBtn.Clicked(gtx) {
		a.openShortcuts()
	}
	if h.navNotes.Clicked(gtx) {
		a.openFolder(a.cfg.Dir())
	}
	if h.navTemplates.Clicked(gtx) {
		a.leavePages()
		h.gallery, h.list.Position = true, layout.Position{}
		h.search.SetText("")
	}
	if h.navSettings.Clicked(gtx) {
		a.openSettings()
	}
	a.folderClicks(gtx)
	a.noteMenuClicks(gtx)
	a.moveClicks(gtx) // plan 75
	a.tagClicks(gtx)
	if h.statsBtn.Clicked(gtx) || h.chipNews.Clicked(gtx) || h.chipToday.Clicked(gtx) || h.chipStreak.Clicked(gtx) || h.chipBadges.Clicked(gtx) {
		a.openStats()
	}
	if h.themeBtn.Clicked(gtx) {
		a.toggleTheme()
	}
	if h.updateBtn.Clicked(gtx) {
		if rel, ok := newerRelease(); ok {
			a.getUpdate(rel)
		}
	}
	if h.avatarBtn.Clicked(gtx) {
		h.avatarMenu = !h.avatarMenu
	}
	if h.avatarAway.Clicked(gtx) {
		h.avatarMenu = false
	}
	if h.avChange.Clicked(gtx) {
		h.avatarMenu = false
		a.chooseAvatar()
	}
	if h.avRemove.Clicked(gtx) {
		h.avatarMenu = false
		if _, in := account.Current(); in {
			a.useGooglePicture()
		} else {
			removeAvatar()
		}
	}
	a.accountClicks(gtx)
	a.profileClicks(gtx)
	a.accountIntroClicks(gtx)
	a.searchIntroClicks(gtx)
	a.whatsNewClicks(gtx)
	if h.newBtn.Clicked(gtx) {
		a.setDocument(newFromDefaults(a.cfg), "")
		stats.Count("notebook.new")
		a.home = false
		a.notify("New notebook")
	}
	if h.pdfBtn.Clicked(gtx) {
		a.choosePDF()
	}
	if h.openBtn.Clicked(gtx) {
		a.doOpen()
	}
	if h.folderBtn.Clicked(gtx) {
		a.chooseSaveFolder()
	}
	if h.backBtn.Clicked(gtx) {
		a.leaveHome()
	}
	if h.githubBtn.Clicked(gtx) {
		openExternal(RepoURL)
	}
	if h.fmtInk.Clicked(gtx) {
		a.cfg.NewFormat = "dott"
		a.saveSettings()
	}
	if h.fmtXopp.Clicked(gtx) {
		a.cfg.NewFormat = "xopp"
		a.saveSettings()
	}
	if h.sortRecent.Clicked(gtx) {
		a.sortNotes(false)
	}
	if h.sortName.Clicked(gtx) {
		a.sortNotes(true)
	}
	if h.confirmNo.Clicked(gtx) || h.dimmer.Clicked(gtx) {
		h.confirmDelete = nil
	}
	if h.confirmYes.Clicked(gtx) && h.confirmDelete != nil {
		a.trashNote(h.confirmDelete)
		h.confirmDelete = nil
	}
	if h.renaming != nil {
		for {
			ev, ok := h.renameEd.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				a.renameNote(h.renaming, h.renameEd.Text())
				h.renaming = nil
				break
			}
		}
	}
	// Plan 75: the folder name field — Enter confirms the name (and gives
	// up the keyboard: the field is not left focused for the next keystrokes),
	// Esc or an empty blur drops it.
	if h.folderNaming {
		for {
			ev, ok := h.folderName.Update(gtx)
			if !ok {
				break
			}
			switch ev.(type) {
			case widget.SubmitEvent:
				a.newFolder(h.folderName.Text())
				h.folderNaming, h.folderFocus = false, false
				gtx.Execute(key.FocusCmd{}) // Enter confirms: leave the field, as if blurred
			}
		}
		if !h.folderFocus && !gtx.Focused(&h.folderName) && h.folderName.Text() == "" {
			h.folderNaming = false
		}
	}
	if h.addFolderBtn.Clicked(gtx) {
		h.folderNaming, h.folderFocus = true, true
		h.folderName.SetText("")
	}
	for _, n := range h.all { // the search shows every folder's
		if n.renameBtn.Clicked(gtx) {
			h.renaming, h.renameFocus = n, true
			h.renameEd.SetText(n.name)
			h.renameEd.SetCaret(0, len([]rune(n.name))) // select all: just type
		}
		if n.deleteBtn.Clicked(gtx) {
			if a.cfg.NoTrashAsk {
				a.trashNote(n)
				continue
			}
			h.confirmDelete = n
		}
	}
	for _, n := range h.all {
		if c, ok := n.click.Update(gtx); ok {
			if h.hold.fired == n { // the long press opened its menu: lifting the finger doesn't open it
				h.hold.fired = nil
				continue
			}
			if runtime.GOOS == "darwin" && c.Modifiers.Contain(key.ModCtrl) { // a right click there
				a.openNoteMenu(n)
				continue
			}
			if h.renaming != nil {
				h.renaming = nil // clicking elsewhere cancels a rename
				continue
			}
			if n.path == a.path {
				a.leaveHome()
				continue
			}
			a.openAsync(n.path, nil)
		}
	}
}

// ago formats a time like "5 min ago", "Yesterday", "24 Nov".
func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 24*time.Hour && t.Day() == time.Now().Day():
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	case d < 48*time.Hour && t.Day() == time.Now().AddDate(0, 0, -1).Day():
		return "yesterday"
	case t.Year() == time.Now().Year():
		return t.Format("2 Jan")
	}
	return t.Format("2 Jan 2006")
}

// renameNote renames the notebook file on disk (keeping its extension).
func (a *App) renameNote(n *noteInfo, name string) {
	name = strings.TrimSpace(name)
	if name == "" || name == n.name {
		return
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		a.notify(`A name can't contain / \ : * ? " < > |`)
		return
	}
	ext := filepath.Ext(n.path)
	dst := filepath.Join(filepath.Dir(n.path), name+ext)
	if target, err := os.Lstat(dst); err == nil {
		source, sourceErr := os.Lstat(n.path)
		if sourceErr != nil || !strings.EqualFold(dst, n.path) || !os.SameFile(source, target) {
			a.notify("A notebook called “" + name + "” already exists")
			return
		}
		// A case-insensitive lookup can reach the same entry. Distinct
		// directory entries may also share an inode (hard links).
		entries, err := os.ReadDir(filepath.Dir(n.path))
		if err != nil {
			a.notify("Couldn't check the new notebook name")
			return
		}
		matches := 0
		for _, entry := range entries {
			if strings.EqualFold(entry.Name(), filepath.Base(dst)) {
				matches++
			}
		}
		if matches != 1 {
			a.notify("A notebook called “" + name + "” already exists")
			return
		}
	} else if !os.IsNotExist(err) {
		a.notify("Couldn't check the new notebook name")
		return
	}
	if err := os.Rename(n.path, dst); err != nil {
		a.notify("Couldn't rename: " + err.Error())
		return
	}
	// Xournal++ keeps an attached PDF beside the file: <name>.xopp.bg.pdf
	if _, err := os.Stat(n.path + ".bg.pdf"); err == nil {
		os.Rename(n.path+".bg.pdf", dst+".bg.pdf")
	}
	old := n.path
	a.marked(marks.Rename(old, dst))
	delete(a.homeUI.cache, old)
	n.path, n.name = dst, name
	a.homeUI.cache[dst] = n
	if a.path == old {
		a.path = dst
	}
	for i, r := range a.cfg.Recent {
		if r == old {
			a.cfg.Recent[i] = dst
		}
	}
	a.saveSettings()
	a.notify("Renamed to " + name)
}

// trashNote moves a notebook to the system Trash.
func (a *App) trashNote(n *noteInfo) {
	if err := trash.Move(n.path); err != nil {
		a.notify("Couldn't move to Trash: " + err.Error())
		return
	}
	if _, err := os.Stat(n.path + ".bg.pdf"); err == nil {
		trash.Move(n.path + ".bg.pdf")
	}
	h := &a.homeUI
	delete(h.cache, n.path)
	if motionOff {
		a.dropNote(n)
	} else { // it breaks apart first, then goes (home_trashfx.go)
		n.dying = time.Now()
		h.fading = append(h.fading, n)
	}
	if a.path == n.path { // it was open: don't let autosave bring it back
		a.setDocument(newFromDefaults(a.cfg), "")
	}
	var recent []string
	for _, r := range a.cfg.Recent {
		if r != n.path {
			recent = append(recent, r)
		}
	}
	a.cfg.Recent = recent
	a.saveSettings()
	a.notify("Moved “" + n.name + "” to the Trash")
}

// dropNote takes a trashed notebook off Home.
func (a *App) dropNote(n *noteInfo) {
	h := &a.homeUI
	h.notes = slices.DeleteFunc(slices.Clone(h.notes), func(m *noteInfo) bool { return m == n })
	h.all = slices.DeleteFunc(slices.Clone(h.all), func(m *noteInfo) bool { return m == n })
}

// folderInfo is a folder on Home, with what's inside it.
type folderInfo struct {
	path, name  string
	notes, subs int
	mod         time.Time
	click       widget.Clickable
}

// isHomeFile reports whether Home lists the file: notebooks and PDFs.
func isHomeFile(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".dott", ".ink", ".xopp", ".xoj", ".pdf":
		return true
	}
	return false
}

// skipFolder: hidden folders, and the app's own (recap pictures).
func skipFolder(name string) bool { return strings.HasPrefix(name, ".") || name == "Recaps" }

// homeDir is the folder Home is showing.
func (a *App) homeDir() string {
	root := filepath.Clean(a.cfg.Dir())
	d := a.homeUI.dir
	if d == "" || !strings.HasPrefix(filepath.Clean(d), root) {
		return root
	}
	return filepath.Clean(d)
}

// openFolder shows the folder at path on Home ("" for the notebook folder).
func (a *App) openFolder(path string) {
	h := &a.homeUI
	if filepath.Clean(path) == filepath.Clean(a.cfg.Dir()) {
		path = ""
	}
	h.dir = path
	h.search.SetText("")
	h.list.Position = layout.Position{}
	a.leavePages()
	a.scanNotes()
}

// How often Home looks for changes made outside dot! (a notebook added,
// renamed, moved or deleted in Finder / Explorer, or a new folder).
const folderWatch = 3 * time.Second

// watchFolder tells the watcher which folder Home shows. The looking is
// done by a goroutine on a timer (startWatcher), which wakes the window
// only when something changed: an unchanged folder costs no redraws.
func (a *App) watchFolder(gtx C) {
	a.startWatcher()
	h := &a.homeUI
	a.watch.Store(&watchState{root: filepath.Clean(a.cfg.Dir()), open: a.homeDir(), seen: h.sig})
}

type watchState struct {
	root, open string
	seen       uint64 // the fingerprint Home was last built from
}

// startWatcher runs the folder watch for this window, once. While Home
// isn't showing it only sleeps.
func (a *App) startWatcher() {
	a.watchOnce.Do(func() {
		go func() {
			t := time.NewTicker(folderWatch)
			defer t.Stop()
			for range t.C {
				w := a.watch.Load()
				if w == nil || w.seen == 0 || !a.onHome.Load() {
					continue
				}
				if folderSig(w.root, w.open) != w.seen {
					a.watch.Store(nil) // until Home has rescanned
					a.results <- func() {
						if a.home {
							a.scanNotes()
						}
					}
					a.redraw()
				}
			}
		}()
	})
}

// folderSig fingerprints what Home shows: every notebook and PDF under
// root (path, size, time) and the folders, as the scan sees them.
func folderSig(root, open string) uint64 {
	f := fnv.New64a()
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && (skipFolder(d.Name()) || strings.Count(strings.TrimPrefix(p, root), string(filepath.Separator)) > 5) {
				return filepath.SkipDir
			}
			fmt.Fprintf(f, "d%s\x00", p)
			return nil
		}
		if isHomeFile(p) {
			if info, err := d.Info(); err == nil {
				fmt.Fprintf(f, "f%s\x00%d\x00%d\x00", p, info.Size(), info.ModTime().UnixNano())
			}
		}
		return nil
	})
	fmt.Fprintf(f, "o%s", open)
	return f.Sum64() | 1 // never 0: 0 means "not scanned yet"
}

// dropHome lets go of what Home holds once you've left it: the notebook
// previews (and their GPU copies) and the lists. Coming back reads them
// again, quickly: .dott files carry their preview, others are kept on disk.
func (a *App) dropHome() {
	h := &a.homeUI
	h.gen.Add(1) // previews still loading are dropped too
	h.notes, h.all, h.folders, h.cache, h.sig = nil, nil, nil, nil, 0
	h.renaming, h.confirmDelete, h.avatarMenu = nil, nil, false
	h.tagBtns, h.tagEdit, h.noteMenu = nil, tagEdit{}, noteMenu{}
	thumbs.Lock()
	thumbs.m = map[string]*thumbSlot{}
	thumbs.Unlock()
	a.templates = nil // their page previews are made again when needed
	freeSoon()
}

// freeSoon gives freed memory back to the system after a moment.
func freeSoon() {
	go func() {
		time.Sleep(2 * time.Second)
		debug.FreeOSMemory()
	}()
}
