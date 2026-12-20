package ui

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/update"
)

// The search palette (⌘P, Ctrl+P elsewhere): one box that finds anything in
// the app by name: a notebook, a page of Home, a setting, or something a
// shortcut does. It searches names only, never what's inside notebooks, so
// it holds no more than a list of short strings while it's open.

type paletteKind int

const (
	palSection paletteKind = iota
	palNotebook
	palAction
	palSetting
)

// paletteItem is one thing the palette can find.
type paletteItem struct {
	kind  paletteKind
	label string // what it's called
	where string // shown after it, quieter: its group, or a notebook's folder
	words string // other words that find it ("dark mode" finds Theme)
	key   string // its shortcut, shown on the right
	icon  glyph
	run   func(a *App, gtx C)
	mod   time.Time // a notebook's: the most recent come first
}

// paletteNote is a notebook or PDF under the notebook folder.
type paletteNote struct {
	path, name string
	mod        time.Time
}

type paletteState struct {
	on     bool
	focus  bool // focus the box on the next frame
	field  widget.Editor
	list   widget.List
	dimmer widget.Clickable
	rows   []widget.Clickable
	found  []paletteItem // what matches what's typed, best first
	sel    int
	notes  []paletteNote // read when it opens, let go when it closes
	gen    int
	view   []paletteLine // what the list shows: headings and results
	opened time.Time     // when it opened, for the way it comes in
}

// paletteLine is a line of the list: a heading, or found[item].
type paletteLine struct {
	head string
	item int
}

// paletteHeads are the headings over each kind, before anything is typed.
var paletteHeads = [...]string{palSection: "Pages", palNotebook: "Recent notebooks", palAction: "Actions", palSetting: "Settings"}

// openPalette shows the search box, empty.
func (a *App) openPalette() {
	p := &a.paletteUI
	if a.home && a.showSearchIntro() { // found it: the card has done its job
		a.doneSearchIntro()
	}
	if !a.home {
		a.cv.FinishText()
	}
	a.showMenu, a.showStyle = false, false
	a.closeShortcuts()
	p.on, p.focus, p.sel, p.opened = true, true, 0, time.Time{}
	p.field.SingleLine, p.field.Submit = true, true
	p.field.SetText("")
	p.notes = nil
	p.gen++
	gen, root := p.gen, filepath.Clean(a.cfg.Dir())
	a.async(func() func() {
		notes := listNotebooks(root)
		return func() {
			if p.on && p.gen == gen {
				p.notes = notes
				a.refilterPalette()
			}
		}
	})
	a.refilterPalette()
}

func (a *App) closePalette(gtx C) {
	p := &a.paletteUI
	if p.on && gtx.Source.Focused(&p.field) {
		gtx.Execute(key.FocusCmd{})
	}
	p.on, p.notes, p.found, p.rows = false, nil, nil, nil
	p.gen++
}

// listNotebooks finds the notebooks and PDFs Home would show, by name only
// (nothing is opened), the most recent first.
func listNotebooks(root string) []paletteNote {
	var out []paletteNote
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
		if isHomeFile(p) {
			if info, err := d.Info(); err == nil {
				out = append(out, paletteNote{p, strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), info.ModTime()})
			}
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].mod.After(out[j].mod) })
	return out
}

// paletteSetting is a row of the Settings page. name is the row's name
// there, so the palette can scroll to it; words are other ways to say it.
type paletteSetting struct {
	group, name, label, words string
}

var paletteSettings = []paletteSetting{
	{"Appearance", "Theme", "", "dark mode light mode brightness colour scheme color night"},
	{"Appearance", "Accent colour", "", "accent color highlight tint"},
	{"Appearance", "Interface size", "", "zoom scale bigger smaller text size font size ui"},
	{"Appearance", "Animations", "", "motion reduce movement"},
	{"Appearance", "Background drawing", "", "art pen home artwork"},
	{"Home", "Start with", "", "startup launch open last notebook"},
	{"Home", "Notebook size", "", "cards previews thumbnails small large"},
	{"Home", "Sort by", "", "order alphabetical a-z recent"},
	{"Home", "File type labels", "", "pdf xournal badge"},
	{"Notebooks", "Notebook folder", "", "location directory path where saved"},
	{"Notebooks", "New notebooks are", "", "format dott xopp xournal file type"},
	{"Notebooks", "First page", "", "default page paper size template"},
	{"Notebooks", "Save every", "", "autosave auto save interval"},
	{"Notebooks", "Ask before the Trash", "", "delete confirm"},
	{"Account", "Account", "", "sign in log in sign out login"},
	{"Account", "Profile picture", "", "avatar photo"},
	{"Writing", "Pressure sensitivity", "", "stylus pen pressure tablet"},
	{"Writing", "Stabiliser", "", "stabilizer smoothing shaky steady"},
	{"Writing", "Tapered ends", "", "taper thin"},
	{"Writing", "Draw and hold for shapes", "", "snap shape recognition"},
	{"Writing", "Straight highlights", "", "highlighter snap"},
	{"Writing", "Hand-drawn shapes", "", "sketch rough"},
	{"Writing", "Eraser removes", "", "eraser whole strokes partial"},
	{"Writing", "Pen pointer", "", "cursor dot crosshair system mouse"},
	{"Writing", "Keep buttons in view", "", "hide corners always show"},
	{"Writing", "Liquid tool bar", "", "toolbar tool bar dock morphing morph melt circle compact normal classic hide"},
	{"Writing", "Customise tool bar", "", "customize toolbar reorder order hide tools rearrange arrange"},
	{"Notifications", "Badges and levels", "", "achievements pop-ups popups"},
	{"Notifications", "Focus mode reminder", "", "hint"},
	{"Your data", "Back up notebooks", "", "backup zip export all"},
	{"Your data", "Recent list", "", "history clear recent files"},
	{"About", "xynote " + update.Version, "Check for updates now", "version update new"},
	{"About", "Check for updates daily", "", "update automatic"},
	{"About", "Tour of Home", "", "help guide onboarding"},
	{"About", "xynote on GitHub", "", "source code repo github"},
	{"About", "Reset settings", "", "defaults restore"},
}

// paletteSkip are actions the palette doesn't list: they need a notebook
// picked on Home first, are a page it lists as a section, or repeat another.
// tabletPaletteSkip are actions a tablet doesn't offer: focus mode is left
// with a key, and there are no windows or keyboard.
var tabletPaletteSkip = map[action]bool{actFocus: true, actHelp: true, actNewWindow: true, actNoteWindow: true, actNoteReveal: true,
	actCloseWindow: true, actNextWindow: true}

var paletteSkip = map[action]bool{
	actPalette: true, actRedoAlt: true, actHome: true, actSettings: true, actHelp: true,
	actGoNotebooks: true, actGoTemplates: true, actGoAnalytics: true, actGoBoard: true,
	actNoteOpen: true, actNoteWindow: true, actNotePin: true, actNoteTags: true,
	actNoteRename: true, actNoteCopy: true, actNoteMove: true, actNoteReveal: true, actNoteTrash: true,
}

// paletteWords are other words that find an action.
var paletteWords = map[action]string{
	actTheme:       "dark mode light mode brightness night",
	actFocus:       "distraction free",
	actSplit:       "side by side two notebooks",
	actCloseWindow: "close tab quit window",
	actNextWindow:  "switch windows next other window cycle",
	actCloseSide:   "close split side pane half",
	actExport:      "pdf",
	actZoomWin:     "magnify",
	actFitWidth:    "fit fill page full width zoom",
	actEyedropper:  "colour picker color pick",
	actLaser:       "pointer presentation",
	actHand:        "move scroll hand",
	actStyle:       "color colour thickness width",
	actSelect:      "lasso",
	actFind:        "search",
	actPages:       "thumbnails overview",
	actSetup:       "paper background size template",
	actGraph:       "plot function equation maths math chart curve sin cos parabola axes formula",
	actTable:       "grid rows columns cells spreadsheet",
	actRuler:       "straight line measure length cm mm straightedge geometry",
	actSetSquare:   "triangle 45 degrees right angle geometry straight line",
	actProtractor:  "angle degrees measure geometry arc circle",
	actAnnotate:    "pdf",
}

// paletteAll is everything the palette can find, where you are now.
func (a *App) paletteAll() []paletteItem {
	home := func(then func(a *App)) func(a *App, gtx C) {
		return func(a *App, gtx C) {
			if !a.home {
				a.goHome()
			}
			then(a)
		}
	}
	homeKey := func(id action) string { // a Home key shows only on Home
		if a.home {
			return keyLabel(id)
		}
		return ""
	}
	notesKey := keyLabel(actHome)
	if a.home {
		notesKey = keyLabel(actGoNotebooks)
	}
	items := []paletteItem{
		{kind: palSection, label: "Notebooks", where: "Home", words: "home library all", icon: gSetup, key: notesKey,
			run: func(a *App, gtx C) {
				if a.home {
					a.openFolder(a.cfg.Dir())
				} else {
					a.goHome()
				}
			}},
		{kind: palSection, label: "Templates", where: "Home", words: "new planner cornell paper", icon: iconGlyph(icons.ActionDashboard), key: homeKey(actGoTemplates),
			run: home(func(a *App) {
				a.leavePages()
				a.homeUI.gallery, a.homeUI.list.Position = true, layout.Position{}
				a.homeUI.search.SetText("")
			})},
		{kind: palSection, label: "Analytics", where: "Home", words: "stats statistics streak badges recaps levels", icon: gAnalytics, key: homeKey(actGoAnalytics),
			run: home(func(a *App) { a.openStats() })},
		{kind: palSection, label: "Leaderboard", where: "Home", words: "ranking scores", icon: gTrophy, key: homeKey(actGoBoard),
			run: home(func(a *App) { a.openBoard() })},
		{kind: palSection, label: "Settings", words: "preferences options", icon: gSettings, key: keyLabel(actSettings),
			run: func(a *App, gtx C) { a.openSettings() }},
		{kind: palSection, label: "Keyboard shortcuts", words: "keys hotkeys keybindings", icon: gKeyboard, key: keyLabel(actHelp),
			run: func(a *App, gtx C) { a.openShortcuts() }},
	}
	for _, n := range a.paletteUI.notes {
		where, g := "", gSetup
		if rel, err := filepath.Rel(filepath.Clean(a.cfg.Dir()), filepath.Dir(n.path)); err == nil && rel != "." {
			where = rel
		}
		if strings.EqualFold(filepath.Ext(n.path), ".pdf") {
			g = gPDF
		}
		path := n.path
		items = append(items, paletteItem{kind: palNotebook, label: n.name, where: where, icon: g, mod: n.mod,
			run: func(a *App, gtx C) {
				switch {
				case path == a.path && a.home:
					a.leaveHome()
				case path == a.path:
					a.notify(filepath.Base(path) + " is already open")
				default:
					a.openAsync(path, nil)
				}
			}})
	}
	where := inNotebook
	if a.home {
		where = inHome
	}
	for _, d := range actionDefs {
		if paletteSkip[d.id] || touchUI && tabletPaletteSkip[d.id] || !scopeOf(d.id).overlaps(where) {
			continue
		}
		id := d.id
		items = append(items, paletteItem{kind: palAction, label: d.label, where: d.group, words: paletteWords[id],
			key: keyLabel(id), icon: gRight, run: func(a *App, gtx C) {
				if a.home {
					a.homeApp(id)
				} else {
					a.runAction(gtx, id)
				}
			}})
	}
	for _, s := range paletteSettings {
		label, row := s.label, s.name
		if label == "" {
			label = s.name
		}
		items = append(items, paletteItem{kind: palSetting, label: label, where: "Settings · " + s.group, words: s.words + " setting",
			icon: gSettings, run: func(a *App, gtx C) { a.showSetting(gtx, row) }})
	}
	return items
}

// showSetting opens Settings at one row, and lights it up for a moment.
func (a *App) showSetting(gtx C, row string) {
	a.openSettings()
	s := &a.settingsUI
	s.find, s.findAt, s.jump = row, gtx.Now, true
}

// paletteScore is how well q matches it; below 0, not at all. Every word
// typed must match somewhere.
func paletteScore(q string, it *paletteItem) int {
	label := strings.ToLower(it.label)
	other := strings.ToLower(it.where + " " + it.words)
	total := 0
	for _, w := range strings.Fields(strings.ToLower(q)) {
		switch {
		case strings.HasPrefix(label, w):
			total += 100
		case wordStarts(label, w):
			total += 80
		case strings.Contains(label, w):
			total += 60
		case wordStarts(other, w):
			total += 40
		case len(w) >= 3 && strings.Contains(other, w):
			total += 30
		case len(w) >= 2 && subsequence(label, w):
			total += 10
		default:
			return -1
		}
	}
	return total
}

// wordStarts: a word of s starts with w.
func wordStarts(s, w string) bool {
	for i := 0; i < len(s); {
		j := strings.Index(s[i:], w)
		if j < 0 {
			return false
		}
		at := i + j
		if at == 0 || !isLetter(s[at-1]) {
			return true
		}
		i = at + 1
	}
	return false
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c >= 0x80 }

// subsequence: w's letters are in s, in order, from the start of a word
// ("prsens" finds "pressure sensitivity").
func subsequence(s, w string) bool {
	for at := 0; at < len(s); at++ {
		if s[at] != w[0] || at > 0 && isLetter(s[at-1]) {
			continue
		}
		i := 0
		for j := at; j < len(s) && i < len(w); j++ {
			if s[j] == w[i] {
				i++
			}
		}
		if i == len(w) {
			return true
		}
	}
	return false
}

// paletteEmptyNotes is how many recent notebooks show before anything is typed.
const paletteEmptyNotes = 6

const paletteMax = 60

// refilterPalette finds what matches the box.
func (a *App) refilterPalette() {
	p := &a.paletteUI
	q := strings.TrimSpace(p.field.Text())
	all := a.paletteAll()
	var found []paletteItem
	if q == "" { // the pages, the latest notebooks, then the rest
		notes := 0
		for _, it := range all {
			if it.kind == palNotebook {
				if notes == paletteEmptyNotes {
					continue
				}
				notes++
			}
			found = append(found, it)
		}
	} else {
		type scored struct {
			it    paletteItem
			score int
		}
		var ss []scored
		for _, it := range all {
			if s := paletteScore(q, &it); s >= 0 {
				ss = append(ss, scored{it, s})
			}
		}
		sort.SliceStable(ss, func(i, j int) bool { return ss[i].score > ss[j].score })
		for _, s := range ss {
			found = append(found, s.it)
		}
	}
	if len(found) > paletteMax {
		found = found[:paletteMax]
	}
	p.found, p.sel = found, 0
	p.list.Position = layout.Position{}
	// Headings only before anything is typed: after, best first.
	p.view = p.view[:0]
	for i, it := range found {
		if q == "" && (i == 0 || found[i-1].kind != it.kind) {
			p.view = append(p.view, paletteLine{head: paletteHeads[it.kind], item: -1})
		}
		p.view = append(p.view, paletteLine{item: i})
	}
	if len(p.rows) < len(found) {
		p.rows = make([]widget.Clickable, len(found))
	}
}

// paletteKey takes every key while the palette is open: it's modal.
func (a *App) paletteKey(gtx C, e key.Event, act action) {
	p := &a.paletteUI
	switch {
	case e.Name == key.NameEscape, act == actPalette:
		a.closePalette(gtx)
	case e.Name == key.NameDownArrow:
		a.movePalette(1)
	case e.Name == key.NameUpArrow:
		a.movePalette(-1)
	case e.Name == key.NameReturn || e.Name == key.NameEnter:
		a.runPalette(gtx, p.sel)
	}
}

func (a *App) movePalette(by int) {
	p := &a.paletteUI
	if len(p.found) == 0 {
		return
	}
	p.sel = (p.sel + by + len(p.found)) % len(p.found)
	// Keep it in view (with its heading, at the top).
	line := 0
	for i, l := range p.view {
		if l.item == p.sel {
			line = i
		}
	}
	if line > 0 && p.view[line-1].head != "" {
		line--
	}
	pos := &p.list.Position
	switch {
	case line < pos.First || p.sel == 0:
		pos.First, pos.Offset = line, 0
	case pos.Count > 0 && line >= pos.First+pos.Count-1:
		pos.First, pos.Offset = max(0, line-pos.Count+2), 0
	}
}

func (a *App) runPalette(gtx C, i int) {
	p := &a.paletteUI
	if i < 0 || i >= len(p.found) {
		return
	}
	it := p.found[i]
	a.closePalette(gtx)
	it.run(a, gtx)
	gtx.Execute(op.InvalidateCmd{})
}

func (a *App) paletteClicks(gtx C) {
	p := &a.paletteUI
	if !p.on {
		return
	}
	if p.dimmer.Clicked(gtx) {
		a.closePalette(gtx)
		return
	}
	for {
		ev, ok := p.field.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			a.refilterPalette()
		case widget.SubmitEvent:
			a.runPalette(gtx, p.sel)
			return
		}
	}
	for i := range p.found {
		if p.rows[i].Clicked(gtx) {
			a.runPalette(gtx, i)
			return
		}
	}
}
