package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/marks"
)

// Right-clicking a notebook on Home opens a menu of what can be done with it.

type noteMenu struct {
	path string    // the notebook's; "" while closed
	at   f32.Point // where in the window
	away bool      // a tag: presses outside the menu

	open, window, pin, tags, rename, dup, move, reveal, trash widget.Clickable
}

// noteAt is the notebook at path, if Home knows it.
func (a *App) noteAt(path string) *noteInfo {
	for _, n := range a.homeUI.all {
		if n.path == path {
			return n
		}
	}
	return nil
}

func (a *App) openNoteMenu(n *noteInfo) {
	h := &a.homeUI
	h.renaming, h.avatarMenu = nil, false
	h.noteMenu = noteMenu{path: n.path, at: h.pressAt}
}

// noteHold is a finger held on a notebook card: after holdFor without
// moving, its menu opens (a tablet's right-click).
type noteHold struct {
	n     *noteInfo // the card held; nil when none
	at    f32.Point
	since time.Time
	fired *noteInfo // its menu opened: the click when the finger lifts is ignored
}

const holdFor = 450 * time.Millisecond

func (h *noteHold) track(gtx C, n *noteInfo, e pointer.Event) {
	switch e.Kind {
	case pointer.Press:
		h.n, h.at, h.since, h.fired = n, e.Position, gtx.Now, nil
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(holdFor)})
	case pointer.Drag:
		if d := e.Position.Sub(h.at); d.X*d.X+d.Y*d.Y > float32(gtx.Dp(10)*gtx.Dp(10)) {
			h.n = nil // a scroll, not a hold
		}
	default:
		h.n = nil
	}
}

func (a *App) noteMenuClicks(gtx C) {
	h := &a.homeUI
	for { // where in the window the pointer was last pressed
		ev, ok := gtx.Event(pointer.Filter{Target: &h.pressAt, Kinds: pointer.Press | pointer.Move})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			h.sel.moved = true
			if e.Kind == pointer.Press {
				h.pressAt = e.Position
			}
		}
	}
	a.followPointer()
	// A press outside the menu closes it first: a right click elsewhere then
	// opens a new one.
	m := &h.noteMenu
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &m.away, Kinds: pointer.Press})
		if !ok {
			break
		}
		if _, ok := ev.(pointer.Event); ok {
			m.path = ""
		}
	}
	kinds := pointer.Press
	if touchUI {
		kinds |= pointer.Drag | pointer.Release | pointer.Cancel
	}
	for _, n := range h.all {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &n.area, Kinds: kinds})
			if !ok {
				break
			}
			e, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			if e.Kind == pointer.Press && e.Source == pointer.Mouse && e.Buttons.Contain(pointer.ButtonSecondary) {
				a.openNoteMenu(n)
			}
			if touchUI && e.Source == pointer.Touch {
				h.hold.track(gtx, n, e)
			}
		}
	}
	if touchUI && h.hold.n != nil && gtx.Now.Sub(h.hold.since) >= holdFor {
		a.openNoteMenu(h.hold.n)
		h.hold.fired, h.hold.n = h.hold.n, nil
	}
	if m.path == "" {
		return
	}
	n := a.noteAt(m.path)
	if n == nil { // deleted or renamed meanwhile
		m.path = ""
		return
	}
	for _, it := range []struct {
		c   *widget.Clickable
		act action
	}{
		{&m.open, actNoteOpen}, {&m.window, actNoteWindow}, {&m.pin, actNotePin}, {&m.tags, actNoteTags},
		{&m.rename, actNoteRename}, {&m.dup, actNoteCopy}, {&m.move, actNoteMove}, {&m.reveal, actNoteReveal}, {&m.trash, actNoteTrash},
	} {
		if it.c.Clicked(gtx) {
			m.path = ""
			a.noteAction(it.act, n)
			return
		}
	}
}

// noteMenuView draws the menu where the pointer was, kept in the window.
func (a *App) noteMenuView(gtx C) {
	m := &a.homeUI.noteMenu
	n := a.noteAt(m.path)
	if n == nil {
		return
	}
	full := gtx.Constraints.Max
	area := clip.Rect{Max: full}.Push(gtx.Ops)
	event.Op(gtx.Ops, &m.away)
	pointer.CursorDefault.Add(gtx.Ops)
	area.Pop()

	pin := "Pin to the top"
	if marks.Of(n.path).Pinned {
		pin = "Unpin"
	}
	type item struct {
		c     *widget.Clickable // nil: a line
		g     glyph
		label string
		act   action
	}
	items := []item{{&m.open, iconGlyph(iconsFolder), "Open", actNoteOpen}}
	if n.path != a.path && a.opts.NewWindow != nil { // not twice: each would save over the other
		items = append(items, item{&m.window, gWindow, "Open in a new window", actNoteWindow})
	}
	items = append(items, item{}, item{&m.pin, gPin, pin, actNotePin}, item{&m.tags, gTag, "Tags…", actNoteTags},
		item{}, item{&m.rename, gRename, "Rename", actNoteRename}, item{&m.dup, gCopy, "Duplicate", actNoteCopy})
	items = append(items, item{&m.move, gFolder, "Move to folder…", actNoteMove})
	if !touchUI { // a tablet has no file manager to show it in
		items = append(items, item{&m.reveal, gSearch, "Show in " + a.fileManagerName(), actNoteReveal})
	}
	items = append(items, item{}, item{&m.trash, gDelete, "Move to Trash", actNoteTrash})

	edge, pad := gtx.Dp(8), gtx.Dp(6)
	w := min(gtx.Dp(224), full.X-2*edge)
	gtx.Constraints = layout.Exact(image.Pt(w-2*pad, 0))
	gtx.Constraints.Max.Y = full.Y
	y := pad
	body := recordWidget(gtx, func(gtx C) D {
		for _, it := range items {
			t := offset(gtx, pad, y)
			if it.c == nil {
				g := gtx.Dp(5)
				line := max(1, gtx.Dp(1))
				paint.FillShape(gtx.Ops, cBorder, clip.Rect(image.Rect(gtx.Dp(6), g, w-2*pad-gtx.Dp(6), g+line)).Op())
				y += 2*g + line
			} else {
				col := cText
				if it.c == &m.trash {
					col = danger
				}
				y += a.noteMenuRow(gtx, it.c, it.g, it.label, keyLabel(it.act), col).Size.Y
			}
			t.Pop()
		}
		return D{}
	})
	size := image.Pt(w, y+pad)
	at := m.at.Round()
	at.X = max(edge, min(at.X, full.X-edge-size.X))
	at.Y = max(edge, min(at.Y, full.Y-edge-size.Y))
	defer offset(gtx, at.X, at.Y).Pop()
	surface(gtx, image.Rectangle{Max: size}, gtx.Dp(10))
	body.call.Add(gtx.Ops)
}

func (a *App) noteMenuRow(gtx C, c *widget.Clickable, g glyph, label, keys string, col color.NRGBA) D {
	return c.Layout(gtx, func(gtx C) D {
		m := recordWidget(gtx, func(gtx C) D {
			return layout.Inset{Top: 6, Bottom: 6, Left: 8, Right: 8}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						sz := gtx.Dp(16)
						ic := cMuted
						if col != cText {
							ic = col
						}
						g(gtx, sz, ic)
						return D{Size: image.Pt(sz, sz)}
					}),
					layout.Flexed(1, func(gtx C) D {
						return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D {
							l := material.Body2(a.th, label)
							l.Color, l.TextSize, l.MaxLines = col, unit.Sp(13), 1
							return l.Layout(gtx)
						})
					}),
					layout.Rigid(func(gtx C) D { return a.text(gtx, keys, cMuted, 12) }),
				)
			})
		})
		if c.Hovered() {
			paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: m.dims.Size}, gtx.Dp(6)).Op(gtx.Ops))
		}
		m.call.Add(gtx.Ops)
		return m.dims
	})
}

// duplicateNote copies a notebook's file beside it, with its tags.
func (a *App) duplicateNote(n *noteInfo) {
	src := n.path
	a.async(func() func() {
		dst, err := copyBeside(src)
		return func() {
			if err != nil {
				a.notify("Couldn't duplicate: " + err.Error())
				return
			}
			if tags := marks.Of(src).Tags; len(tags) > 0 {
				a.marked(marks.AddTags(dst, strings.Join(tags, " ")))
			}
			a.notify("Duplicated as " + strings.TrimSuffix(filepath.Base(dst), filepath.Ext(dst)))
			a.scanNotes()
		}
	})
}

// copyBeside copies the file at src to "name copy" ("name copy 2"…) in the
// same folder, never over another file.
func copyBeside(src string) (string, error) {
	ext := filepath.Ext(src)
	base := strings.TrimSuffix(src, ext) + " copy"
	for i := 1; i < 1000; i++ {
		dst := base + ext
		if i > 1 {
			dst = fmt.Sprintf("%s %d%s", base, i, ext)
		}
		err := copyNew(src, dst)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		// Xournal++ keeps an attached PDF beside the file: <name>.xopp.bg.pdf
		if err := copyNew(src+".bg.pdf", dst+".bg.pdf"); err != nil && !errors.Is(err, fs.ErrNotExist) {
			os.Remove(dst)
			return "", err
		}
		return dst, nil
	}
	return "", errors.New("there are too many copies")
}

// copyNew copies a file to dst, which must not exist.
func copyNew(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Close()); err != nil {
		os.Remove(dst)
	}
	return err
}

// revealFile shows a file in Finder / Explorer.
func revealFile(path string) {
	switch runtime.GOOS {
	case "darwin":
		exec.Command("open", "-R", path).Start()
	case "windows":
		exec.Command("explorer", "/select,", path).Start()
	default:
		openExternal(filepath.Dir(path))
	}
}
