package ui

import (
	"fmt"
	"image"
	"runtime"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/i18n"
	"dot/internal/settings"
)

// The keyboard shortcuts sheet (Home's Keyboard shortcuts button, the ?
// button, or ? in a notebook): every shortcut, and changing them. Click a
// key, press the new one. A key another action uses can be swapped or
// taken over; keys dot! keeps (copy, paste, zoom…) can't be used.

type keysState struct {
	list      widget.List
	rows      map[action]*keyRow
	recording action // the action waiting for its new key
	rec       int    // focus tag while recording
	blur      bool   // hand focus back once recording ends
	problem   string // why the last key pressed can't be used

	// A key another action has: what to do about it.
	conflictFor, conflictWith action
	pending, conflictOld      binding

	swap, take, cancel, resetAll, close widget.Clickable

	search      widget.Editor // narrows the sheet to what matches
	focusSearch bool          // focus it on the next frame
}

type keyRow struct{ edit, reset widget.Clickable }

func (a *App) openShortcuts() {
	if !a.showHelp { // a fresh sheet: empty search, ready to type in
		s := &a.keysUI
		s.search.SingleLine = true
		s.search.SetText("")
		s.focusSearch = true
	}
	a.showHelp, a.showMenu, a.showStyle = true, false, false
}

// searchingShortcuts: the sheet's search box has the keyboard.
func (a *App) searchingShortcuts(gtx C) bool {
	return a.showHelp && gtx.Source.Focused(&a.keysUI.search)
}

func (a *App) closeShortcuts() {
	a.showHelp = false
	a.stopRecording()
	a.keysUI.conflictFor = ""
}

func (a *App) stopRecording() {
	s := &a.keysUI
	if s.recording != "" {
		s.recording, s.blur = "", true
	}
	s.problem = ""
}

// setShortcut gives id the key b, saves, and says so.
func (a *App) setShortcut(id action, b binding) {
	setKey(id, b)
	settings.Save(a.collectSettings())
	if b.Name == "" {
		a.notify(actionLabel(id) + " has no shortcut now")
	} else {
		a.notify(actionLabel(id) + " · " + b.label())
	}
}

// tryShortcut gives id the key b unless another action has it; then it
// asks what to do.
func (a *App) tryShortcut(id action, b binding) {
	s := &a.keysUI
	if other, ok := keyOwner(b, id); ok {
		s.conflictFor, s.conflictWith, s.pending, s.conflictOld = id, other, b, keyOf(id)
		return
	}
	s.conflictFor = ""
	a.setShortcut(id, b)
}

// anotherOwner asks about the next action that has the key, if any: one on
// Home and one in a notebook can both have it.
func (a *App) anotherOwner() bool {
	s := &a.keysUI
	other, ok := keyOwner(s.pending, s.conflictFor)
	if ok {
		s.conflictWith = other
		settings.Save(a.collectSettings())
	}
	return ok
}

// recordKey takes the key pressed while recording.
func (a *App) recordKey(e key.Event) {
	s := &a.keysUI
	if e.State != key.Press || isModifierKey(e.Name) {
		return
	}
	m := e.Modifiers & keyMods
	id := s.recording
	switch {
	case m == 0 && e.Name == key.NameEscape:
		a.stopRecording()
		return
	case m == 0 && (e.Name == key.NameDeleteBackward || e.Name == key.NameDeleteForward):
		a.stopRecording()
		a.setShortcut(id, binding{})
		return
	}
	b := binding{m, e.Name}
	if r := reserved(b); r != "" {
		s.problem = fmt.Sprintf("%s is kept for %s. Try another key.", b.label(), r)
		return
	}
	a.stopRecording()
	a.tryShortcut(id, b)
}

func (a *App) shortcutClicks(gtx C) {
	s := &a.keysUI
	if s.blur {
		s.blur = false
		if gtx.Source.Focused(&s.rec) {
			gtx.Execute(key.FocusCmd{})
		}
	}
	if !a.showHelp {
		if gtx.Source.Focused(&s.search) { // closed: let go of the keyboard
			gtx.Execute(key.FocusCmd{})
		}
		if s.recording != "" || s.conflictFor != "" {
			a.closeShortcuts() // closed by clicking outside
		}
		return
	}
	if s.rows == nil {
		s.rows = map[action]*keyRow{}
		for _, d := range actionDefs {
			s.rows[d.id] = &keyRow{}
		}
	}
	for _, d := range actionDefs {
		r := s.rows[d.id]
		if r.edit.Clicked(gtx) {
			if s.recording == d.id {
				a.stopRecording()
			} else {
				s.recording, s.problem, s.conflictFor = d.id, "", ""
				gtx.Execute(key.FocusCmd{Tag: &s.rec})
			}
		}
		if r.reset.Clicked(gtx) {
			a.stopRecording()
			a.tryShortcut(d.id, d.def)
		}
	}
	if s.swap.Clicked(gtx) && s.conflictFor != "" {
		old := s.conflictOld
		setKey(s.conflictFor, binding{})
		if _, ok := keyOwner(old, s.conflictWith); ok { // used where that one works
			old = binding{}
		}
		setKey(s.conflictWith, old)
		if a.anotherOwner() {
			return
		}
		a.setShortcut(s.conflictFor, s.pending)
		a.notify(fmt.Sprintf("Swapped · %s %s · %s %s", actionLabel(s.conflictFor), s.pending.label(), actionLabel(s.conflictWith), old.label()))
		s.conflictFor = ""
	}
	if s.take.Clicked(gtx) && s.conflictFor != "" {
		setKey(s.conflictWith, binding{})
		if a.anotherOwner() {
			return
		}
		a.setShortcut(s.conflictFor, s.pending)
		a.notify(fmt.Sprintf("%s · %s  (%s has no shortcut now)", actionLabel(s.conflictFor), s.pending.label(), actionLabel(s.conflictWith)))
		s.conflictFor = ""
	}
	if s.cancel.Clicked(gtx) {
		s.conflictFor = ""
	}
	if s.resetAll.Clicked(gtx) {
		a.stopRecording()
		s.conflictFor = ""
		resetKeys()
		settings.Save(a.collectSettings())
		a.notify("All shortcuts are back to their defaults")
	}
	if s.close.Clicked(gtx) {
		a.closeShortcuts()
	}
	if s.focusSearch {
		s.focusSearch = false
		gtx.Execute(key.FocusCmd{Tag: &s.search})
	}
}

// sheetRow is one line of the sheet.
type sheetRow struct {
	head  string
	id    action
	fixed *fixedKey
	info  [2]string
}

var gestureRows = [][2]string{
	{"Shift + drag (Shapes)", "Perfect square, circle or 45° line"},
	{"Double-click a shape", "Type a label inside it (moves with the shape)"},
	{"Double-click an arrow", "Write a label on it (it moves with the arrow)"},
	{"Select a line/arrow", "Drag the middle dot to bend it, end dots to move ends"},
	{"Draw, then hold still", "Snap to line, rectangle, circle, triangle"},
	{"Shift while rotating", "Snap the turn to 15°"},
	{"Pinch · two-finger scroll", "Zoom · move around (trackpad)"},
	{"Two-finger double-tap", "Smart zoom: fit page ↔ 2×"},
	{"Right-drag", "Pan"},
}

func sheetRows() []sheetRow {
	var rows []sheetRow
	last := ""
	for _, d := range actionDefs {
		if d.group != last {
			rows, last = append(rows, sheetRow{head: d.group}), d.group
		}
		rows = append(rows, sheetRow{id: d.id})
	}
	rows = append(rows, sheetRow{head: "Fixed"})
	for i := range fixedKeys {
		rows = append(rows, sheetRow{fixed: &fixedKeys[i]})
	}
	mod := "⌘"
	snapKey := "⌥ Option" // plan 28: snap modifier, held to snap
	if runtime.GOOS != "darwin" {
		mod, snapKey = "Ctrl", "Alt"
	}
	rows = append(rows, sheetRow{head: "Mouse, pen & trackpad"},
		sheetRow{info: [2]string{mod + "-scroll", "Zoom at the cursor"}},
		sheetRow{info: [2]string{mod + "-click a link", "Open it (or click its link badge)"}},
		sheetRow{info: [2]string{"Hold " + snapKey, "Snap: align while moving, stick line ends to shapes"}})
	for _, g := range gestureRows {
		rows = append(rows, sheetRow{info: g})
	}
	return rows
}

// sheetText is what a row can be found by: its name, its key, its
// section, and other words for it.
func sheetText(r sheetRow, section string) string {
	var t string
	switch {
	case r.id != "":
		t = actionLabel(r.id) + " " + keyOf(r.id).label() + " " + paletteWords[r.id]
	case r.fixed != nil:
		t = r.fixed.label
		for _, b := range r.fixed.keys {
			t += " " + b.label()
		}
	default:
		t = r.info[0] + " " + r.info[1]
	}
	return strings.ToLower(t + " " + section)
}

// filterSheet keeps the rows that have every word of q, under their
// headings; headings with nothing left go.
func filterSheet(rows []sheetRow, q string) []sheetRow {
	words := strings.Fields(strings.ToLower(q))
	if len(words) == 0 {
		return rows
	}
	var out []sheetRow
	head := -1 // the heading of the rows being looked at, in rows
	shown := false
	for i, r := range rows {
		if r.head != "" {
			head, shown = i, false
			continue
		}
		section := ""
		if head >= 0 {
			section = rows[head].head
		}
		text := sheetText(r, section)
		match := true
		for _, w := range words {
			if !strings.Contains(text, w) {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		if !shown && head >= 0 {
			out, shown = append(out, rows[head]), true
		}
		out = append(out, r)
	}
	return out
}

// keyCap draws a key as a small rounded cap.
func (a *App) keyCap(gtx C, text string, active, dim bool) D {
	l := material.Body2(a.th, text)
	l.TextSize = unit.Sp(13)
	l.Color = cText
	bg := cSurface2
	switch {
	case active:
		bg, l.Color = cAccent, cWhite
	case dim:
		l.Color = cMuted
	}
	m := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := layout.Inset{Top: 4, Bottom: 4, Left: 9, Right: 9}.Layout(gtx, l.Layout)
	call := m.Stop()
	paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(6)).Op(gtx.Ops))
	call.Add(gtx.Ops)
	return dims
}

// shortcutsSheet draws the sheet when it is open (and tidies up after it
// closes).
func (a *App) shortcutsSheet(gtx C) {
	a.shortcutClicks(gtx)
	a.pop(gtx, &a.keysUI, popOpen(&a.showHelp), popDialog(gtx), a.shortcutsBody)
}

func (a *App) shortcutsBody(gtx C) {
	s := &a.keysUI
	s.list.Axis = layout.Vertical
	a.overlayBackdrop(gtx, true)
	full := gtx.Constraints.Max
	at(gtx, layout.Center, layout.Inset{}, func(gtx C) D {
		gtx.Constraints.Max.X = min(full.X-gtx.Dp(32), gtx.Dp(1240))
		gtx.Constraints.Max.Y = full.Y - gtx.Dp(48)
		gtx.Constraints.Min = image.Point{}
		return card(gtx, func(gtx C) D {
			// While recording, the sheet takes every key.
			defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
			event.Op(gtx.Ops, &s.rec)
			if s.recording != "" {
				for {
					ev, ok := gtx.Event(key.FocusFilter{Target: &s.rec},
						key.Filter{Focus: &s.rec, Name: "", Optional: keyMods})
					if !ok {
						break
					}
					if e, ok := ev.(key.Event); ok {
						a.recordKey(e)
					}
				}
			}
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(a.sheetHeader),
				layout.Flexed(1, func(gtx C) D {
					// The sections side by side, in as many columns as fit, so
					// the whole list shows at once (it scrolls only if the
					// window is too short even so).
					rows := filterSheet(sheetRows(), s.search.Text())
					if len(rows) == 0 {
						return layout.Inset{Top: 24}.Layout(gtx, func(gtx C) D {
							return a.text(gtx, "No shortcuts match “"+strings.TrimSpace(s.search.Text())+"”", cMuted, 14)
						})
					}
					cols := sheetColumns(rows, max(1, min(3, gtx.Constraints.Max.X/gtx.Dp(380))))
					gap := gtx.Dp(28)
					w := (gtx.Constraints.Max.X - (len(cols)-1)*gap - gtx.Dp(10)) / len(cols)
					return material.List(a.th, &s.list).Layout(gtx, 1, func(gtx C, _ int) D {
						var ch []layout.FlexChild
						for i, col := range cols {
							if i > 0 {
								ch = append(ch, layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gap, 0)} }))
							}
							ch = append(ch, layout.Rigid(func(gtx C) D {
								gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
								var rs []layout.FlexChild
								for _, r := range col {
									rs = append(rs, layout.Rigid(func(gtx C) D {
										gtx.Constraints.Min.X = gtx.Constraints.Max.X
										return a.sheetRow(gtx, r)
									}))
								}
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rs...)
							}))
						}
						return layout.Flex{}.Layout(gtx, ch...)
					})
				}),
			)
		})
	})
}

func (a *App) sheetHeader(gtx C) D {
	s := &a.keysUI
	return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D {
						l := material.H6(a.th, i18n.T("Keyboard shortcuts"))
						l.Color = cText
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Right: 10}.Layout(gtx, a.sheetSearch)
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.chip(gtx, &s.resetAll, "Reset all", false) })
					}),
					layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &s.close, gClose, false, "Close  Esc") }),
				)
			}),
			layout.Rigid(func(gtx C) D {
				return a.text(gtx, "Click a shortcut, then press the new keys. Esc cancels, ⌫ removes it.", cMuted, 12.5)
			}),
		)
	})
}

// sheetSearch is the search box in the sheet's header.
func (a *App) sheetSearch(gtx C) D {
	s := &a.keysUI
	w := min(gtx.Dp(300), gtx.Constraints.Max.X/3)
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
	m := recordWidget(gtx, func(gtx C) D {
		return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 12}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					sz := gtx.Dp(17)
					gSearch(gtx, sz, cMuted)
					return D{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Flexed(1, func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					ed := material.Editor(a.th, &s.search, i18n.T("Search shortcuts"))
					ed.Color, ed.HintColor, ed.TextSize = cText, cMuted, unit.Sp(13.5)
					return ed.Layout(gtx)
				}),
			)
		})
	})
	r := image.Rectangle{Max: image.Pt(w, m.dims.Size.Y)}
	paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(r, gtx.Dp(8)).Op(gtx.Ops))
	m.call.Add(gtx.Ops)
	return D{Size: r.Max}
}

func (a *App) sheetRow(gtx C, r sheetRow) D {
	s := &a.keysUI
	line := func(gtx C, label layout.Widget, right ...layout.FlexChild) D {
		return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				append([]layout.FlexChild{layout.Flexed(1, label)}, right...)...)
		})
	}
	switch {
	case r.head != "":
		return layout.Inset{Top: 10}.Layout(gtx, func(gtx C) D { return a.title(gtx, r.head) })
	case r.fixed != nil:
		return line(gtx, func(gtx C) D { return a.text(gtx, r.fixed.label, cMuted, 13.5) },
			layout.Rigid(func(gtx C) D {
				var ch []layout.FlexChild
				for i, b := range r.fixed.keys {
					label := b.label()
					if r.fixed.label == "Favourite pens 1 … 8" && i == 1 {
						ch = append(ch, layout.Rigid(func(gtx C) D {
							return layout.Inset{Left: 4, Right: 4, Top: 3}.Layout(gtx, func(gtx C) D { return a.text(gtx, "…", cMuted, 13) })
						}))
					}
					ch = append(ch, layout.Rigid(func(gtx C) D {
						return layout.Inset{Left: 4}.Layout(gtx, func(gtx C) D { return a.keyCap(gtx, label, false, true) })
					}))
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
			}))
	case r.id == "":
		return line(gtx, func(gtx C) D { return a.text(gtx, r.info[1], cMuted, 13.5) },
			layout.Rigid(func(gtx C) D { return a.text(gtx, r.info[0], cAccent, 13) }))
	}
	id := r.id
	row := a.keysUI.rows[id]
	if row == nil {
		return D{}
	}
	b := keyOf(id)
	recording := s.recording == id
	ch := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			return line(gtx, func(gtx C) D { return a.text(gtx, actionLabel(id), cText, 13.5) },
				layout.Rigid(func(gtx C) D {
					if b == defaultKey(id) || recording {
						return D{}
					}
					return layout.Inset{Right: 2, Top: 6}.Layout(gtx, func(gtx C) D {
						return a.chip(gtx, &row.reset, "Default "+defaultKey(id).label(), false)
					})
				}),
				layout.Rigid(func(gtx C) D {
					text := b.label()
					if recording {
						text = "Press keys…"
					}
					return row.edit.Layout(gtx, func(gtx C) D {
						return a.keyCap(gtx, text, recording, b.Name == "" && !recording)
					})
				}))
		}),
	}
	if recording {
		msg, col := "Press the new shortcut · Esc cancels · ⌫ removes it", cMuted
		if s.problem != "" {
			msg, col = s.problem, cDanger
		}
		ch = append(ch, layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx C) D { return a.text(gtx, msg, col, 12.5) })
		}))
	}
	if s.conflictFor == id {
		ch = append(ch, layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return a.text(gtx, fmt.Sprintf("%s is already used by “%s”.", s.pending.label(), actionLabel(s.conflictWith)), cDanger, 12.5)
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D {
							old := keyOf(id).label()
							return layout.Flex{}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									return a.chip(gtx, &s.swap, fmt.Sprintf("Swap (%s gets %s)", actionLabel(s.conflictWith), old), true)
								}),
								layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.take, "Use it here only", false) }),
								layout.Rigid(func(gtx C) D { return a.chip(gtx, &s.cancel, "Cancel", false) }),
							)
						})
					}),
				)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
}

// sheetColumns splits the rows into n columns, keeping each section (a
// heading and its shortcuts) together and the columns about as long.
func sheetColumns(rows []sheetRow, n int) [][]sheetRow {
	var sections [][]sheetRow
	for _, r := range rows {
		if r.head != "" || len(sections) == 0 {
			sections = append(sections, nil)
		}
		sections[len(sections)-1] = append(sections[len(sections)-1], r)
	}
	target := (len(rows) + n - 1) / n
	cols := make([][]sheetRow, 1, n)
	for i, sec := range sections {
		last := &cols[len(cols)-1]
		// Start a new column when this one is full enough, if columns are
		// left and there are sections left to fill them.
		if len(*last) > 0 && len(*last)+len(sec)/2 > target && len(cols) < n && i < len(sections) {
			cols = append(cols, nil)
			last = &cols[len(cols)-1]
		}
		*last = append(*last, sec...)
	}
	return cols
}
