package ui

import (
	"gioui.org/io/system"
	"image"
	"path/filepath"

	"gioui.org/io/key"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// Home from the keyboard. Its shortcuts are for the notebook the pointer is
// on, or the one picked with the arrow keys (which gets a ring).

// homeSel is where Home's shortcuts go.
type homeSel struct {
	path   string
	keys   bool       // picked with the arrow keys
	moved  bool       // the pointer has moved since
	grid   [][]string // the notebooks on show, in rows
	top    int        // the picked one's row, in the list's tallest part, px
	bottom int
	show   bool // scroll to it
}

func (n *noteInfo) hovered() bool {
	return n.click.Hovered() || n.renameBtn.Hovered() || n.deleteBtn.Hovered() || n.pinBtn.Hovered() || n.tagBtn.Hovered()
}

// followPointer makes the notebook under the pointer the one shortcuts are
// for, unless the arrow keys were used since it moved.
func (a *App) followPointer() {
	s := &a.homeUI.sel
	if !s.moved {
		return
	}
	s.path, s.keys = "", false
	for _, n := range a.homeUI.all {
		if n.hovered() {
			s.path = n.path
		}
	}
}

// homeBusy: something over the notebooks has the keyboard.
func (a *App) homeBusy() bool {
	h := &a.homeUI
	return a.homePage() != "notebooks" || a.showHelp || h.noteMenu.path != "" || h.tagEdit.path != "" ||
		h.confirmDelete != nil || h.renaming != nil || h.folderNaming || h.avatarMenu || a.showAccountIntro() ||
		a.homePage() == "notebooks" && a.showSearchIntro()
}

// homeApp does what a shortcut (or the menus) is for on Home; false if it
// isn't for anything there.
func (a *App) homeApp(act action) bool {
	switch act {
	case actFind:
		a.leavePages()
		a.homeUI.searchFocus = true
	case actNewWindow:
		a.newWindow("")
	case actCloseWindow:
		perform(a.w, system.ActionClose) // it saves as it closes
	case actNextWindow:
		a.nextWindow()
	case actCloseSide:
		a.closeThisSide()
	case actNew:
		a.homeUI.newBtn.Click()
	case actOpen:
		a.doOpen()
	case actHelp:
		a.openShortcuts()
	case actSettings:
		a.openSettings()
	case actPalette:
		a.openPalette()
	default:
		return a.homeAction(act)
	}
	return true
}

// homeAction does what a shortcut is for on Home; false if it isn't.
func (a *App) homeAction(act action) bool {
	h := &a.homeUI
	switch act {
	case actAnnotate:
		a.choosePDF()
	case actTheme:
		a.toggleTheme()
	case actGoNotebooks:
		h.navNotes.Click()
	case actGoTemplates:
		h.navTemplates.Click()
	case actGoAnalytics:
		h.statsBtn.Click()
	case actGoBoard:
		h.boardBtn.Click()
	case actSort:
		a.sortNotes(!h.byName)
	case actFolderUp:
		if a.homePage() == "notebooks" && a.homeDir() != filepath.Clean(a.cfg.Dir()) {
			a.openFolder(filepath.Dir(a.homeDir()))
		}
	case actNoteOpen, actNoteWindow, actNotePin, actNoteTags, actNoteRename, actNoteCopy, actNoteMove, actNoteReveal, actNoteTrash:
		if a.homeBusy() {
			return true
		}
		n := a.noteAt(h.sel.path)
		if n == nil {
			a.notify("Point at a notebook first, or pick one with the arrow keys")
			return true
		}
		a.noteAction(act, n)
	default:
		return false
	}
	return true
}

// noteAction does what a shortcut is for to notebook n. The card's own
// buttons do most of it.
func (a *App) noteAction(act action, n *noteInfo) {
	switch act {
	case actNoteOpen:
		n.click.Click()
	case actNoteWindow:
		if n.path == a.path { // not twice: each would save over the other
			a.notify(n.name + " is open in this window")
			return
		}
		a.newWindow(n.path)
	case actNotePin:
		n.pinBtn.Click()
	case actNoteTags:
		n.tagBtn.Click()
	case actNoteRename:
		n.renameBtn.Click()
	case actNoteCopy:
		a.duplicateNote(n)
	case actNoteMove:
		a.openMoveDialog(n)
	case actNoteReveal:
		revealFile(n.path)
	case actNoteTrash:
		n.deleteBtn.Click()
	}
}

// homeKey takes Home's fixed keys: the arrows pick a notebook, Return opens
// it (or agrees to the Trash).
func (a *App) homeKey(e key.Event) bool {
	h := &a.homeUI
	if e.Modifiers&keyMods != 0 {
		return false
	}
	switch e.Name {
	case key.NameReturn, key.NameEnter:
		if h.confirmDelete != nil {
			h.confirmYes.Click()
			return true
		}
		if n := a.noteAt(h.sel.path); n != nil && h.sel.keys && !a.homeBusy() {
			n.click.Click()
			return true
		}
	case key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow:
		if !a.homeBusy() {
			a.moveSel(e.Name)
		}
		return true
	}
	return false
}

// moveSel picks the next notebook in a direction.
func (a *App) moveSel(dir key.Name) {
	s := &a.homeUI.sel
	if len(s.grid) == 0 {
		return
	}
	row, col := -1, 0
	for r, paths := range s.grid {
		for c, p := range paths {
			if p == s.path && row < 0 {
				row, col = r, c
			}
		}
	}
	switch {
	case row < 0: // the first
		row, col = 0, 0
	case dir == key.NameLeftArrow && col > 0:
		col--
	case dir == key.NameLeftArrow && row > 0:
		row--
		col = len(s.grid[row]) - 1
	case dir == key.NameRightArrow && col < len(s.grid[row])-1:
		col++
	case dir == key.NameRightArrow && row < len(s.grid)-1:
		row, col = row+1, 0
	case dir == key.NameUpArrow && row > 0:
		row--
	case dir == key.NameDownArrow && row < len(s.grid)-1:
		row++
	}
	col = min(col, len(s.grid[row])-1)
	s.path, s.keys, s.moved, s.show = s.grid[row][col], true, false, true
}

// showSel scrolls Home's list to the picked notebook. part is the list's
// part with the notebooks in, view how much of the list shows.
func (a *App) showSel(gtx C, part, view int) {
	h := &a.homeUI
	s := &h.sel
	if !s.show {
		return
	}
	s.show = false
	pos := &h.list.Position
	switch {
	case s.top < gtx.Dp(60): // the first row: from the very top
		pos.First, pos.Offset = 0, 0
	case pos.First != part: // what's above the notebooks is in view
		if s.bottom > view-gtx.Dp(120) {
			pos.First, pos.Offset = part, max(0, s.bottom-view)
		}
	case s.top < pos.Offset:
		pos.Offset = s.top
	case s.bottom > pos.Offset+view:
		pos.Offset = s.bottom - view
	}
	pos.BeforeEnd = true
}

// selRing goes round the notebook picked with the arrow keys.
func selRing(gtx C, w, h int) {
	r := image.Rect(0, 0, w, h).Inset(-gtx.Dp(2))
	paint.FillShape(gtx.Ops, cAccent, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(10)).Path(gtx.Ops), Width: float32(gtx.Dp(3))}.Op())
}
