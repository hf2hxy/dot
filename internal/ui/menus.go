package ui

import (
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/widget"

	"dot/internal/canvas"
	sysclip "dot/internal/clipboard"
	"dot/internal/i18n"
	"dot/internal/menubar"
	"dot/internal/update"
)

// The menus: what's in them, and doing what's chosen. A Mac shows them in
// its menu bar; elsewhere menuBar draws them along the top of the window.

// menuState is what the menus depend on.
type menuState struct {
	home, light, focus, split bool
	page                      string // of Home
	busy                      bool   // a dialog or the tour is up
	typing                    bool   // in a text field
	sel, undo, redo           bool
	tool                      canvas.Tool
	arrow                     bool
	instrument                canvas.InstrumentKind
	recent                    []string
	newer                     string // a version to update to
}

// menuWindow is a window, to the menus.
type menuWindow struct {
	state atomic.Pointer[menuState]
	cmds  chan string // chosen, and not yet done
	wake  func()
	bar   menuBar
}

// frontWindow is the window the Mac's menus are for.
var frontWindow atomic.Pointer[menuWindow]

func newMenuWindow(wake func()) *menuWindow {
	m := &menuWindow{cmds: make(chan string, 8), wake: wake}
	m.state.Store(&menuState{home: true, page: "notebooks"})
	frontWindow.CompareAndSwap(nil, m)
	menubar.Install(func() []menubar.Menu {
		st := menuState{busy: true} // no window: nothing to do it in
		if w := frontWindow.Load(); w != nil {
			st = *w.state.Load()
		}
		return menus(st, true)
	}, func(id string) {
		if w := frontWindow.Load(); w != nil {
			w.choose(id)
		}
	})
	return m
}

// choose has id done in the window's next frame.
func (m *menuWindow) choose(id string) {
	select {
	case m.cmds <- id:
		// Not from here: this may be the main thread, which the window can be
		// waiting for.
		go m.wake()
	default: // it isn't keeping up
	}
}

// focused notes whether the window is the one in front.
func (m *menuWindow) focused(on bool) {
	if on {
		frontWindow.Store(m)
	}
}

func (m *menuWindow) closed() { frontWindow.CompareAndSwap(m, nil) }

// active is the side of the window the menus are for.
func (a *App) active() *App {
	if a.pane != nil && a.paneActive {
		return a.pane
	}
	return a
}

// run does what was chosen, before the frame is drawn.
func (m *menuWindow) run(gtx C, a *App) {
	for {
		select {
		case id := <-m.cmds:
			switch id {
			case "act:" + string(actSplit): // the whole window's
				a.splitBtn.Click()
			case menubar.Close:
				perform(a.w, system.ActionClose)
			default:
				a.active().runMenu(gtx, id, m.bar.editor)
			}
		default:
			return
		}
	}
}

// note keeps how things are, for the next time a menu opens.
func (m *menuWindow) note(gtx C, a *App) {
	st := a.active().menuState(gtx)
	st.split = a.pane != nil
	m.state.Store(&st)
}

func (a *App) menuState(gtx C) menuState {
	st := menuState{home: a.home, light: lightTheme, focus: a.focus, page: a.homePage(), busy: a.menuBusy(),
		typing: a.focusedEditor(gtx) != nil, sel: a.cv.HasSelection(), undo: a.hist.CanUndo(), redo: a.hist.CanRedo(),
		tool: a.cv.Tool, arrow: a.arrowSel, instrument: a.cv.Instrument(), recent: slices.Clone(a.cfg.Recent)}
	if rel, ok := newerRelease(); ok {
		st.newer = rel.Version
	}
	return st
}

// menuBusy: something is up that must be dealt with first.
func (a *App) menuBusy() bool {
	h := &a.homeUI
	return a.loading != "" || a.tourUI.on || (a.exportUI.on || a.pngUI.on || a.graphUI.on) && !a.home || a.linkUI.on || a.keysUI.recording != "" ||
		a.home && (h.confirmDelete != nil || h.tagEdit.path != "")
}

// focusedEditor is the text field being typed in, if any.
func (a *App) focusedEditor(gtx C) *widget.Editor {
	h := &a.homeUI
	eds := []*widget.Editor{&h.search, &h.renameEd, &h.folderName, &h.tagEdit.ed, &a.findUI.field, &a.linkUI.field, &a.customW, &a.customH,
		&a.exportUI.from, &a.exportUI.to, &a.exportUI.header, &a.statsUI.confirmEd}
	for _, p := range []*colorPicker{a.penPicker, a.paperPicker, a.fillPicker} {
		if p != nil {
			eds = append(eds, &p.hex)
		}
	}
	for _, e := range eds {
		if gtx.Focused(e) {
			return e
		}
	}
	if a.cv.Editing() && !a.home {
		return a.cv.Editor()
	}
	return nil
}

// menus is what's in the menus. native is for a Mac's menu bar.
func menus(st menuState, native bool) []menubar.Menu {
	sep := menubar.Item{}
	item := func(id, label string, b binding, off bool) menubar.Item {
		it := menubar.Item{ID: id, Label: i18n.T(label), Off: off || st.busy}
		if b.Name != "" {
			it.Keys = b.label()
			it.Key, it.Mods = macKey(b)
		}
		return it
	}
	// act is a shortcut's action: off where it wouldn't do anything.
	act := func(label string, id action) menubar.Item {
		off := scopeOf(id) == inNotebook && st.home || scopeOf(id) == inHome && !st.home
		return item("act:"+string(id), label, keyOf(id), off)
	}
	fixed := func(id, label string, b binding, off bool) menubar.Item { return item(id, label, b, off) }
	tick := func(it menubar.Item, on bool) menubar.Item { it.On = on; return it }
	free := func(it menubar.Item, off bool) menubar.Item { it.Off = off || st.busy; return it } // wherever you are
	mac := func(id, label string, b binding) menubar.Item {
		it := item(id, label, b, false)
		it.Off = false
		return it
	}

	updates := "Check for Updates…"
	if st.newer != "" {
		updates = i18n.Tf("Get xynote %s…", st.newer)
	}
	check := fixed("updates", updates, binding{}, update.Disabled)
	settings := act("Settings…", actSettings)

	recent := []menubar.Item{}
	for _, p := range st.recent[:min(len(st.recent), 10)] {
		recent = append(recent, fixed("recent:"+p, filepath.Base(p), binding{}, false))
	}
	if len(recent) > 0 {
		recent = append(recent, sep, fixed("clearRecent", "Clear Menu", binding{}, false))
	}
	openRecent := menubar.Item{ID: "recent", Label: i18n.T("Open Recent"), Sub: recent, Off: len(recent) == 0 || st.busy}

	file := []menubar.Item{act("New Notebook", actNew), act("New Window", actNewWindow), sep,
		act("Open…", actOpen), openRecent, act("Annotate a PDF…", actAnnotate), sep,
		act("Save", actSave), act("Save As…", actSaveAs), sep,
		act("Export as PDF…", actExport), act("Export Page as PNG…", actExportPNG), sep,
		fixed("backup", "Back Up Notebooks…", binding{}, false), sep}
	file = append(file, act("Next Window", actNextWindow))
	if st.split {
		file = append(file, act("Close This Side", actCloseSide))
	}
	if native {
		file = append(file, act("Close Window", actCloseWindow))
	} else {
		file = append(file, settings, sep, act("Close Window", actCloseWindow))
	}

	write := st.home // nothing on a page to edit
	edit := []menubar.Item{free(act("Undo", actUndo), st.home || !st.undo), free(act("Redo", actRedo), st.home || !st.redo), sep,
		fixed("cut", "Cut", kb(kSC, "X"), !st.typing && (write || !st.sel)), fixed("copy", "Copy", kb(kSC, "C"), !st.typing && (write || !st.sel)),
		fixed("paste", "Paste", kb(kSC, "V"), !st.typing && write), fixed("selectAll", "Select All", kb(kSC, "A"), !st.typing && write), sep,
		free(act("Duplicate", actDuplicate), st.home || !st.sel), free(act("Group", actGroup), st.home || !st.sel),
		free(act("Ungroup", actUngroup), st.home || !st.sel), free(act("Bring to Front", actFront), st.home || !st.sel),
		free(act("Send to Back", actBack), st.home || !st.sel), free(act("Lock in Place", actLock), st.home || !st.sel), sep,
		act("Find…", actFind)}

	onHome := func(page string) bool { return st.home && st.page == page }
	theme := "Light Theme"
	if st.light {
		theme = "Dark Theme"
	}
	view := []menubar.Item{
		tick(free(act("Notebooks", actGoNotebooks), false), onHome("notebooks")),
		tick(free(act("Templates", actGoTemplates), false), onHome("templates")),
		tick(free(act("Analytics", actGoAnalytics), false), onHome("analytics")),
		tick(free(act("Leaderboard", actGoBoard), false), onHome("leaderboard")), sep,
		fixed("zoomIn", "Zoom In", kb(kSC, "="), st.home), fixed("zoomOut", "Zoom Out", kb(kSC, "-"), st.home),
		fixed("zoomFit", "Fit Width", kb(kSC, "0"), st.home), sep,
		act("Pages", actPages), act("Page Setup", actSetup), act("Zoom Writing Window", actZoomWin),
		tick(act("Split View", actSplit), st.split), tick(act("Focus Mode", actFocus), st.focus), sep, act(theme, actTheme)}
	if native {
		view = append(view, mac(menubar.FullScreen, "Full Screen", binding{}))
	}

	insert := []menubar.Item{act("Page", actAddPage), act("Duplicate of This Page", actCopyPage), sep, act("Image…", actInsImage),
		act("PDF Pages…", actInsPDF), act("Picture as a New Page…", actInsPicPage), act("Graph…", actGraph), act("Table", actTable), sep, act("Sticker", actStickers), act("Link…", actLink)}

	var tools []menubar.Item
	for _, t := range []struct {
		label string
		id    action
		tool  canvas.Tool
	}{{"Pen", actPen, canvas.Pen}, {"Highlighter", actHighlighter, canvas.Highlighter}, {"Eraser", actEraser, canvas.Eraser}, {"Shapes", actShapes, canvas.Shape},
		{"Fill", actFill, canvas.Fill}, {"Text", actText, canvas.Text}, {"Select (Lasso)", actSelect, canvas.Select}, {"Select Objects", actArrow, canvas.Select},
		{"Laser Pointer", actLaser, canvas.Laser}, {"Pan", actHand, canvas.Hand}} {
		on := !st.home && st.tool == t.tool && (t.tool != canvas.Select || st.arrow == (t.id == actArrow))
		tools = append(tools, tick(act(t.label, t.id), on))
	}
	tools = append(tools, sep,
		tick(act("Ruler", actRuler), !st.home && st.instrument == canvas.Ruler),
		tick(act("Set Square", actSetSquare), !st.home && st.instrument == canvas.SetSquare),
		tick(act("Protractor", actProtractor), !st.home && st.instrument == canvas.Protractor))
	tools = append(tools, sep, act("Colour and Thickness", actStyle), act("Next Pen Type", actNextPen), act("Eyedropper", actEyedropper),
		act("Thinner", actThinner), act("Thicker", actThicker), act("Save Pen as a Favourite", actSaveFav))

	help := []menubar.Item{act("Search Everything…", actPalette), act("Keyboard Shortcuts", actHelp), fixed("tour", "Take the Tour", binding{}, false), sep, fixed("github", "xynote on GitHub", binding{}, false)}
	if !native {
		help = append(help, sep, check)
	}
	out := []menubar.Menu{{Title: i18n.T("File"), Items: file}, {Title: i18n.T("Edit"), Items: edit}, {Title: i18n.T("View"), Items: view},
		{Title: i18n.T("Insert"), Items: insert}, {Title: i18n.T("Tools"), Items: tools}}
	if native {
		out = append([]menubar.Menu{{Title: i18n.T("xynote"), Items: []menubar.Item{mac(menubar.About, "About xynote", binding{}), check, sep, settings, sep,
			mac(menubar.Hide, "Hide xynote", binding{}), mac(menubar.HideOthers, "Hide Others", binding{}), mac(menubar.ShowAll, "Show All", binding{}), sep,
			mac(menubar.Quit, "Quit xynote", kb(kSC, "Q"))}}}, out...)
		out = append(out, menubar.Menu{Title: i18n.T("Window"), Items: []menubar.Item{mac(menubar.Minimise, "Minimise", kb(kSC, "M")), mac(menubar.Zoom, "Zoom", binding{}),
			sep, mac(menubar.Front, "Bring All to Front", binding{})}})
	}
	return append(out, menubar.Menu{Title: i18n.T("Help"), Items: help})
}

// macKey is a shortcut as a Mac's menus have it.
func macKey(b binding) (rune, menubar.Mods) {
	var m menubar.Mods
	for _, x := range []struct {
		k key.Modifiers
		m menubar.Mods
	}{{key.ModCommand, menubar.Cmd}, {key.ModShift, menubar.Shift}, {key.ModAlt, menubar.Alt}, {key.ModCtrl, menubar.Ctrl}} {
		if b.Mods.Contain(x.k) {
			m |= x.m
		}
	}
	switch b.Name {
	case key.NameUpArrow:
		return menubar.KeyUp, m
	case key.NameDownArrow:
		return menubar.KeyDown, m
	case key.NameLeftArrow:
		return menubar.KeyLeft, m
	case key.NameRightArrow:
		return menubar.KeyRight, m
	case key.NameDeleteBackward:
		return menubar.KeyBackspace, m
	case key.NameDeleteForward:
		return menubar.KeyDelete, m
	case key.NameHome:
		return menubar.KeyHome, m
	case key.NameEnd:
		return menubar.KeyEnd, m
	}
	if r := []rune(strings.ToLower(string(b.Name))); len(r) == 1 {
		return r[0], m
	}
	return 0, 0
}

// runMenu does what was chosen in the menus. was is the text field that was
// being typed in before a menu we draw took the focus.
func (a *App) runMenu(gtx C, id string, was *widget.Editor) {
	if a.menuBusy() {
		return
	}
	act, isAct := strings.CutPrefix(id, "act:")
	if a.paletteUI.on {
		a.closePalette(gtx)
	}
	if action(act) != actHelp { // don't leave these in the way
		a.closeShortcuts()
	}
	if action(act) != actSettings && action(act) != actTheme {
		a.settingsUI.over = false
	}
	a.showMenu, a.homeUI.noteMenu.path = false, ""
	if isAct {
		a.menuAction(gtx, action(act))
		return
	}
	if p, ok := strings.CutPrefix(id, "recent:"); ok {
		if a.doc.Dirty && !isEmpty(a.doc) {
			a.saveNow(a.savePath())
		}
		a.openAsync(p, nil)
		return
	}
	ed := a.focusedEditor(gtx)
	if ed == nil {
		ed = was
	}
	switch id {
	case "cut", "copy":
		if ed != nil {
			if s := ed.SelectedText(); s != "" {
				gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
				if id == "cut" {
					ed.Insert("")
				}
			}
			gtx.Execute(key.FocusCmd{Tag: ed})
			return
		}
		if a.home || !a.cv.HasSelection() {
			return
		}
		if id == "cut" {
			a.cv.Cut()
		} else {
			a.cv.Copy()
		}
		a.copyMark = sysclip.ChangeCount()
	case "paste":
		if ed != nil {
			gtx.Execute(clipboard.ReadCmd{Tag: ed})
			gtx.Execute(key.FocusCmd{Tag: ed})
		} else if !a.home {
			a.paste()
		}
	case "selectAll":
		if ed != nil {
			ed.SetCaret(ed.Len(), 0)
			gtx.Execute(key.FocusCmd{Tag: ed})
		} else if !a.home {
			a.cv.SelectAll()
		}
	case "zoomIn":
		a.cv.ZoomBy(1.2)
	case "zoomOut":
		a.cv.ZoomBy(1 / 1.2)
	case "zoomFit":
		a.cv.FitWidth()
	case "backup":
		a.backUp()
	case "clearRecent":
		a.settingsUI.clearRecent.Click()
		a.settingsClicks(gtx)
	case "updates":
		if rel, ok := newerRelease(); ok {
			a.getUpdate(rel)
			return
		}
		a.notify("Checking for updates…")
		a.checkUpdate(true)
	case "tour":
		if a.home {
			a.leavePages()
			a.tourUI = tourState{on: true, home: true, steps: homeTour}
		} else {
			a.replayTour()
		}
	case "github":
		openExternal(RepoURL)
	}
}

// menuAction does a shortcut's action from a menu: Home's pages from
// anywhere.
func (a *App) menuAction(gtx C, act action) {
	switch act {
	case actGoNotebooks, actGoTemplates, actGoAnalytics, actGoBoard:
		if !a.home {
			a.goHome()
		}
	}
	if !a.home {
		a.runAction(gtx, act)
	} else if scopeOf(act) != inNotebook {
		a.homeApp(act)
	}
}

// menuBarShown: the window draws the menus itself.
func menuBarShown(a *App) bool {
	s := a.active()
	return !menubar.Native && !touchUI && (s.home || !s.focus) // a tablet has the ☰ menu and search instead
}
