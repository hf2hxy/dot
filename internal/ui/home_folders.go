package ui

import (
	"fmt"
	"gioui.org/f32"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/i18n"
	"dot/internal/marks"
)

// Home's notebooks and PDFs, as cards, and the folders they're in (in the
// sidebar, or above the cards in a narrow window). Clicking a folder opens
// it; Back, or a step of the path, goes up again.

var gFolder = iconGlyph(icons.FileFolder)

// crumb is one step of the path from the notebook folder to the open one.
type crumb struct{ name, path string }

func (a *App) homeCrumbs() []crumb {
	root := filepath.Clean(a.cfg.Dir())
	cur := a.homeDir()
	out := []crumb{{filepath.Base(root), root}}
	if rel, err := filepath.Rel(root, cur); err == nil && rel != "." {
		p := root
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			p = filepath.Join(p, part)
			out = append(out, crumb{part, p})
		}
	}
	return out
}

// folderClicks opens folders, goes back, and follows the path.
func (a *App) folderClicks(gtx C) {
	h := &a.homeUI
	for _, f := range h.folders {
		if f.click.Clicked(gtx) {
			a.openFolder(f.path)
			return
		}
	}
	if h.upBtn.Clicked(gtx) {
		a.openFolder(filepath.Dir(a.homeDir()))
		return
	}
	// Plan 80: the sidebar's own "up one level" row (same destination as upBtn).
	if h.sideUpBtn.Clicked(gtx) {
		a.openFolder(filepath.Dir(a.homeDir()))
		return
	}
	crumbs := a.homeCrumbs()
	for i := range h.crumbs {
		if h.crumbs[i].Clicked(gtx) && i < len(crumbs)-1 {
			a.openFolder(crumbs[i].path)
			return
		}
	}
}

// homeBrowse lays out the files, below the folders if there's no sidebar
// wide enough for them.
func (a *App) homeBrowse(gtx C, shown []*noteInfo, query string, rail bool) D {
	if !rail || len(a.homeUI.folders) == 0 {
		return a.homeFiles(gtx, shown, query, 0)
	}
	above := 0
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			d := layout.Inset{Bottom: 16}.Layout(gtx, func(gtx C) D { return a.homeFolders(gtx) })
			above = d.Size.Y
			return d
		}),
		layout.Rigid(func(gtx C) D { return a.homeFiles(gtx, shown, query, above) }),
	)
}

// homeFiles is the notebooks and PDFs as tiles: under Today,
// Previous 7 days and Earlier (after the pinned ones), or in one run when sorted by name.
func (a *App) homeFiles(gtx C, shown []*noteInfo, query string, above int) D {
	if len(shown) == 0 {
		a.homeUI.sel.grid = nil
		return a.homeEmpty(gtx, query)
	}
	small, big := unit.Dp(140), unit.Dp(180)
	switch a.cfg.CardSize {
	case -1:
		small, big = 128, 142
	case 1:
		small, big = 200, 250
	}
	minW, gap := gtx.Dp(small), gtx.Dp(18)
	avail := gtx.Constraints.Max.X
	cols := max(1, (avail+gap)/(minW+gap))
	w := min((avail-(cols-1)*gap)/cols, gtx.Dp(big))
	now := time.Now()
	a.homeUI.frame++
	sel := &a.homeUI.sel
	sel.grid = sel.grid[:0]
	at := above // how far down the next row is
	title := func(s string) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			d := a.groupTitle(gtx, s)
			at += d.Size.Y
			return d
		})
	}
	var rows []layout.FlexChild
	for i := 0; i < len(shown); {
		end := len(shown)
		if pinned := a.homeUI.pinned; i < pinned {
			end = min(pinned, len(shown))
			rows = append(rows, title("Pinned"))
		} else if a.homeUI.byName {
			if pinned > 0 {
				rows = append(rows, title("Notebooks"))
			}
		} else {
			when := noteGroup(shown[i].mod, now)
			for end = i + 1; end < len(shown) && noteGroup(shown[end].mod, now) == when; {
				end++
			}
			rows = append(rows, title(when))
		}
		for ; i < end; i += cols {
			row := shown[i:min(i+cols, end)]
			var paths []string
			for _, n := range row {
				paths = append(paths, n.path)
			}
			sel.grid = append(sel.grid, paths)
			tagged := slices.ContainsFunc(row, func(n *noteInfo) bool { return len(marks.Of(n.path).Tags) > 0 })
			rows = append(rows, layout.Rigid(func(gtx C) D {
				for k, n := range row {
					x := k * (w + gap)
					d := a.cardShift(gtx, n, f32.Pt(float32(x), float32(at)))
					t := offset(gtx, x+d.X, d.Y)
					in := a.cardIn(gtx, n, w)
					a.noteCard(gtx, n, w)
					in()
					t.Pop()
				}
				y := thumbHeight(w) + gtx.Dp(50) + gtx.Dp(14)
				if tagged {
					y += tagLineH(gtx)
				}
				if slices.Contains(paths, sel.path) {
					sel.top, sel.bottom = at-gtx.Dp(34), at+y
				}
				at += y
				return D{Size: image.Pt(avail, y)}
			}))
		}
		i = end
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// noteGroup is the heading a notebook last changed at t goes under.
func noteGroup(t, now time.Time) string {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case !t.Before(today):
		return "Today"
	case !t.Before(today.AddDate(0, 0, -7)):
		return "Previous 7 days"
	}
	return "Earlier"
}

// homePath: Back (inside a folder), then the path, each step clickable.
func (a *App) homePath(gtx C) D {
	h := &a.homeUI
	crumbs := a.homeCrumbs()
	if len(h.crumbs) < len(crumbs) {
		h.crumbs = make([]widget.Clickable, len(crumbs)+4)
	}
	ch := []layout.FlexChild{}
	if len(crumbs) > 1 {
		ch = append(ch, layout.Rigid(func(gtx C) D {
			return layout.Inset{Right: 12}.Layout(gtx, func(gtx C) D { return a.flatButton(gtx, &h.upBtn, gLeft, "Back", false) })
		}))
	}
	for i, c := range crumbs {
		last := i == len(crumbs)-1
		if i > 0 {
			ch = append(ch, layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 6, Right: 6}.Layout(gtx, func(gtx C) D { return a.text(gtx, "›", cMuted, 18) })
			}))
		}
		ch = append(ch, layout.Rigid(func(gtx C) D {
			label := func(gtx C) D {
				l := material.Body2(a.th, c.name)
				l.TextSize, l.Font.Weight, l.MaxLines = unit.Sp(20), font.SemiBold, 1
				l.Color = cText
				if !last {
					l.Color, l.Font.Weight = cMuted, font.Normal
					if h.crumbs[i].Hovered() {
						l.Color = cAccent
					}
				}
				return l.Layout(gtx)
			}
			if last {
				return label(gtx)
			}
			return h.crumbs[i].Layout(gtx, label)
		}))
	}
	ch = append(ch, layout.Rigid(func(gtx C) D {
		n := len(h.notes)
		return layout.Inset{Left: 12}.Layout(gtx, func(gtx C) D {
			return a.text(gtx, fmt.Sprintf("%d %s", n, plural2(n, "file", "files")), cMuted, 12.5)
		})
	}))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
}

// homeFolders: the folders in the open one, as a list of rows.
func (a *App) homeFolders(gtx C) D {
	h := &a.homeUI
	rows := []layout.FlexChild{layout.Rigid(func(gtx C) D {
		return layout.Inset{Bottom: 16}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.sectionTitle(gtx, "Folders", hueOrange, hueYellow) }),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D {
						return a.text(gtx, fmt.Sprint(len(h.folders)), cMuted, 12.5)
					})
				}),
				// Plan 75: make a folder from Home instead of the file manager.
				layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &h.addFolderBtn, gAdd, false, "New folder") }),
			)
		})
	})}
	if h.folderNaming {
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx C) D { return a.folderNameField(gtx, gtx.Constraints.Max.X) })
		}))
	}
	if len(h.folders) == 0 && !h.folderNaming {
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return panel(gtx, gtx.Constraints.Max.X, func(gtx C) D {
				return a.text(gtx, "No folders here. Make folders with + above, or in "+a.fileManagerName()+", to group notebooks; they show up here.", cMuted, 12)
			})
		}))
	}
	for _, f := range h.folders {
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx C) D { return a.folderRow(gtx, f) })
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (a *App) folderRow(gtx C, f *folderInfo) D {
	return f.click.Layout(gtx, func(gtx C) D {
		w := gtx.Constraints.Max.X
		m := recordWidget(gtx, func(gtx C) D {
			return layout.UniformInset(9).Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = w - gtx.Dp(18)
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						sz := gtx.Dp(32)
						r := image.Rectangle{Max: image.Pt(sz, sz)}
						gradient(gtx, r, withAlpha(hueOrange, 0xd0), withAlpha(hueYellow, 0xd0), clip.UniformRRect(r, gtx.Dp(9)).Op(gtx.Ops))
						isz := gtx.Dp(17)
						t := offset(gtx, (sz-isz)/2, (sz-isz)/2)
						gFolder(gtx, isz, cWhite)
						t.Pop()
						return D{Size: r.Max}
					}),
					layout.Flexed(1, func(gtx C) D {
						return layout.Inset{Left: 12}.Layout(gtx, func(gtx C) D {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									l := material.Body2(a.th, f.name)
									l.Font.Weight, l.Color, l.TextSize, l.MaxLines = font.SemiBold, cText, unit.Sp(14), 1
									return l.Layout(gtx)
								}),
								layout.Rigid(func(gtx C) D { return a.text(gtx, folderMeta(f), cMuted, 12) }),
							)
						})
					}),
					layout.Rigid(func(gtx C) D {
						sz := gtx.Dp(18)
						gRight(gtx, sz, cMuted)
						return D{Size: image.Pt(sz, sz)}
					}),
				)
			})
		})
		r := image.Rectangle{Max: image.Pt(w, m.dims.Size.Y)}
		rad := gtx.Dp(12)
		bg, line := cardBG, cardLine
		if f.click.Hovered() {
			bg, line = cardHover, withAlpha(hueOrange, 0xa0)
		}
		paint.FillShape(gtx.Ops, bg, clip.UniformRRect(r, rad).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, line, clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: 1}.Op())
		m.call.Add(gtx.Ops)
		return D{Size: r.Max}
	})
}

// folderMeta is "3 notebooks · 1 folder", or "Empty".
func folderMeta(f *folderInfo) string {
	var parts []string
	if f.notes > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", f.notes, plural2(f.notes, "file", "files")))
	}
	if f.subs > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", f.subs, plural2(f.subs, "folder", "folders")))
	}
	if len(parts) == 0 {
		return "Empty"
	}
	return strings.Join(parts, " · ")
}

// folderNameField edits a new folder's name under the Folders title (plan
// 75). Enter makes it (handled in homeClicks), Esc or an empty blur drops it.
func (a *App) folderNameField(gtx C, w int) D {
	h := &a.homeUI
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = w
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 7, Bottom: 7, Left: 8, Right: 8}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		ed := material.Editor(a.th, &h.folderName, i18n.T("Folder name"))
		ed.Color, ed.HintColor, ed.TextSize = cText, cMuted, unit.Sp(14)
		ed.SelectionColor = color.NRGBA{cAccent.R, cAccent.G, cAccent.B, 0x70}
		return ed.Layout(gtx)
	})
	call := m.Stop()
	r := image.Rectangle{Max: dims.Size}
	paint.FillShape(gtx.Ops, previewWell, clip.UniformRRect(r, gtx.Dp(6)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cAccent, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(6)).Path(gtx.Ops), Width: 1.5}.Op())
	call.Add(gtx.Ops)
	if h.folderFocus {
		gtx.Execute(key.FocusCmd{Tag: &h.folderName})
		h.folderFocus = false
	}
	return D{Size: dims.Size}
}

// newFolder makes a folder in the open one (plan 75): the same name checks
// as renameNote, then os.Mkdir and a rescan so it shows up at once.
func (a *App) newFolder(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		a.notify(`A name can't contain / \ : * ? " < > |`)
		return
	}
	if name == "." || name == ".." || strings.HasPrefix(name, ".") {
		a.notify(`A folder name can't start with .`)
		return
	}
	dst := filepath.Join(a.homeDir(), name)
	if _, err := os.Lstat(dst); err == nil {
		a.notify("A folder called “" + name + "” already exists")
		return
	}
	if err := os.Mkdir(dst, 0o755); err != nil {
		a.notify("Couldn't create the folder: " + err.Error())
		return
	}
	a.homeUI.folderNaming = false
	a.scanNotes()
	a.notify("Folder created · " + name)
}

// fileManagerName is what the system's file manager is called.
func (a *App) fileManagerName() string {
	switch runtime.GOOS {
	case "darwin":
		return "Finder"
	case "windows":
		return "File Explorer"
	}
	return "your file manager"
}
