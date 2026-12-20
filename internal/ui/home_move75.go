package ui

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/i18n"
	"dot/internal/marks"
)

// Plan 75: move a notebook to another folder from its right-click menu
// (route B). The dialog lists the folder now open plus one step up, but
// never above the notebook folder root — "放出来" is picking the parent.

type moveState struct {
	path     string // the notebook being moved; "" while closed
	name     string
	dimmer   widget.Clickable
	done     widget.Clickable
	targets  []moveTarget
	fromHere bool // the current folder is already the notebook's own
}

type moveTarget struct {
	dir  string
	here bool
	click widget.Clickable
}

// openMoveDialog opens the target picker for notebook n.
func (a *App) openMoveDialog(n *noteInfo) {
	e := &a.homeUI.moveEdit
	e.path, e.name = n.path, n.name
	e.targets = nil
	e.fromHere = false
	a.homeUI.noteMenu.path = ""
}

// moveTargets lists where the notebook at path can go: the folder now open
// (when it is not already its folder) and one step up, but never above the
// root a.cfg.Dir().
func (a *App) moveTargets(path string) []moveTarget {
	cur := filepath.Dir(path)
	root := filepath.Clean(a.cfg.Dir())
	open := filepath.Clean(a.homeDir())
	parent := filepath.Dir(open)
	var out []moveTarget
	if filepath.Clean(open) != cur {
		out = append(out, moveTarget{dir: open, click: widget.Clickable{}})
	}
	if parent != open && strings.HasPrefix(parent, root) && parent != cur {
		out = append(out, moveTarget{dir: parent})
	}
	return out
}

// moveDialog draws the target picker.
func (a *App) moveDialog(gtx C) {
	e := &a.homeUI.moveEdit
	e.dimmer.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x90}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return D{Size: gtx.Constraints.Max}
	})
	a.buildMoveTargets(e)
	at(gtx, layout.Center, layout.UniformInset(12), func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Dp(400), gtx.Constraints.Max.X)
		return card(gtx, func(gtx C) D {
			return layout.Inset{Top: 4, Bottom: 2, Left: 6, Right: 6}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				ch := []layout.FlexChild{
					layout.Rigid(func(gtx C) D {
						l := material.Body1(a.th, i18n.T("Move “")+e.name+"”")
						l.Font.Weight, l.Color, l.MaxLines = font.SemiBold, cText, 1
						return l.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
				}
				for i := range e.targets {
					t := &e.targets[i]
					ch = append(ch, layout.Rigid(func(gtx C) D {
						return a.moveRow(gtx, t)
					}))
				}
				if len(e.targets) == 0 {
					ch = append(ch, layout.Rigid(func(gtx C) D {
						return a.text(gtx, "No other folder here. Make one with + above.", cMuted, 13)
					}))
				}
				ch = append(ch, layout.Rigid(layout.Spacer{Height: 14}.Layout),
					layout.Rigid(func(gtx C) D {
						return layout.E.Layout(gtx, func(gtx C) D { return a.flatButton(gtx, &e.done, gClose, "Cancel", false) })
					}))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
			})
		})
	})
}

// buildMoveTargets fills e.targets with the directories a can move to.
func (a *App) buildMoveTargets(e *moveState) {
	if len(e.targets) > 0 {
		return
	}
	e.targets = a.moveTargets(e.path)
}

func (a *App) moveRow(gtx C, t *moveTarget) D {
	label := filepath.Base(t.dir)
	if filepath.Clean(t.dir) == filepath.Clean(a.cfg.Dir()) {
		label = i18n.T("Notebook folder") + " (" + label + ")"
	}
	if t.here {
		return a.text(gtx, label, cMuted, 14)
	}
	return t.click.Layout(gtx, func(gtx C) D {
		return layout.UniformInset(8).Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { gFolder(gtx, gtx.Dp(16), cMuted); return D{Size: image.Pt(gtx.Dp(18), gtx.Dp(16))} }),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D { return a.text(gtx, label, cText, 14) })
				}),
			)
		})
	})
}

// moveClicks reads the move dialog's clicks: a target moves the notebook,
// Cancel closes it.
func (a *App) moveClicks(gtx C) {
	e := &a.homeUI.moveEdit
	if e.path == "" {
		return
	}
	if e.done.Clicked(gtx) || e.dimmer.Clicked(gtx) {
		e.path = ""
		return
	}
	for i := range e.targets {
		if e.targets[i].click.Clicked(gtx) {
			n := a.noteAt(e.path)
			e.path = ""
			if n != nil {
				a.moveNote(n, e.targets[i].dir)
			}
			return
		}
	}
}

// moveNote moves notebook n into dstDir (plan 75): os.Rename plus the
// sidecar .bg.pdf, marks and the recent list, then a rescan.
func (a *App) moveNote(n *noteInfo, dstDir string) {
	if filepath.Clean(dstDir) == filepath.Clean(filepath.Dir(n.path)) {
		return
	}
	dst := filepath.Join(dstDir, filepath.Base(n.path))
	if _, err := os.Lstat(dst); err == nil {
		a.notify("“" + filepath.Base(n.path) + "” already exists there")
		return
	}
	if err := os.Rename(n.path, dst); err != nil {
		a.notify("Couldn't move: " + err.Error())
		return
	}
	if _, err := os.Stat(n.path + ".bg.pdf"); err == nil {
		os.Rename(n.path+".bg.pdf", dst+".bg.pdf")
	}
	old := n.path
	a.marked(marks.Rename(old, dst))
	if a.homeUI.cache != nil {
		delete(a.homeUI.cache, old)
	} else {
		a.homeUI.cache = map[string]*noteInfo{}
	}
	n.path = dst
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
	a.scanNotes()
	a.notify("Moved to " + filepath.Base(dstDir))
}
