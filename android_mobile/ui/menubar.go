package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/menubar"
)

// menuBar draws the menus along the top of the window, where the system has
// no menu bar of its own (Windows and Linux).
type menuBar struct {
	open   int // the open menu, from 1; 0 for none
	titles []widget.Clickable
	items  map[string]*widget.Clickable
	list   widget.List
	away   bool           // a tag: presses outside the open menu
	editor *widget.Editor // being typed in when a menu opened
	typed  *widget.Editor // being typed in last frame
}

const menuBarH = unit.Dp(28)

var gTick = iconGlyph(icons.NavigationCheck)

// layout draws the window: the bar, the rest of it below, and the open menu
// over both.
func (m *menuWindow) layout(gtx C, a *App, shown bool) {
	b := &m.bar
	if !shown {
		b.open, b.editor = 0, nil
		a.layoutWindow(gtx)
		return
	}
	st := *m.state.Load()
	all := menus(st, false)
	b.update(gtx, m, all)
	if b.open == 0 {
		b.editor, b.typed = nil, a.active().focusedEditor(gtx)
	}
	full := gtx.Constraints.Max
	h := min(gtx.Dp(menuBarH), full.Y)
	below := gtx
	below.Constraints = layout.Exact(image.Pt(full.X, full.Y-h))
	t := offset(gtx, 0, h)
	cl := clip.Rect{Max: below.Constraints.Max}.Push(gtx.Ops)
	a.layoutWindow(below)
	cl.Pop()
	t.Pop()

	if b.open > 0 { // a press anywhere else closes it
		area := clip.Rect{Max: full}.Push(gtx.Ops)
		event.Op(gtx.Ops, &b.away)
		pointer.CursorDefault.Add(gtx.Ops)
		area.Pop()
	}
	bar := image.Rect(0, 0, full.X, h)
	paint.FillShape(gtx.Ops, previewWell, clip.Rect(bar).Op())
	paint.FillShape(gtx.Ops, cardLine, clip.Rect{Min: image.Pt(0, h-max(1, gtx.Dp(1))), Max: bar.Max}.Op())
	block(gtx, bar, 0)
	x := gtx.Dp(6)
	openAt := x
	for i := range all {
		if b.open == i+1 {
			openAt = x
		}
		t := offset(gtx, x, 0)
		x += b.title(gtx, a, i, all[i].Title, h).Size.X
		t.Pop()
	}
	if b.open > 0 && b.open <= len(all) {
		b.menu(gtx, a, flatten(all[b.open-1].Items), image.Pt(openAt, h))
	}
}

// flatten puts submenus' items in with the rest, under a line.
func flatten(items []menubar.Item) (out []menubar.Item) {
	for _, it := range items {
		if it.Sub == nil {
			out = append(out, it)
			continue
		}
		for _, s := range it.Sub {
			if s.Label != "" {
				s.Label = "    " + s.Label
				out = append(out, s)
			}
		}
	}
	return out
}

func (b *menuBar) update(gtx C, m *menuWindow, all []menubar.Menu) {
	if len(b.titles) != len(all) {
		b.titles = make([]widget.Clickable, len(all))
	}
	if b.items == nil {
		b.items = map[string]*widget.Clickable{}
	}
	for i := range b.titles {
		c := &b.titles[i]
		was := b.open
		if c.Clicked(gtx) {
			if b.open == i+1 {
				b.open = 0
			} else {
				b.open = i + 1
			}
		} else if b.open > 0 && c.Hovered() {
			b.open = i + 1
		}
		if b.open != was {
			b.list.Position = layout.Position{}
			if was == 0 {
				b.editor = b.typed
			}
		}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &b.away, Kinds: pointer.Press})
		if !ok {
			break
		}
		if _, ok := ev.(pointer.Event); ok {
			b.open = 0
		}
	}
	if b.open == 0 {
		return
	}
	for { // before anything else gets it
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			b.open = 0
		}
	}
	for id, c := range b.items {
		if c.Clicked(gtx) {
			b.open = 0
			m.choose(id)
		}
	}
}

func (b *menuBar) title(gtx C, a *App, i int, name string, h int) D {
	c := &b.titles[i]
	return c.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = image.Point{}
		m := recordWidget(gtx, func(gtx C) D { return a.text(gtx, name, cText, 13) })
		size := image.Pt(m.dims.Size.X+2*gtx.Dp(9), h)
		if b.open == i+1 || c.Hovered() {
			r := image.Rectangle{Max: size}
			r.Min.Y, r.Max.Y = gtx.Dp(3), h-gtx.Dp(3)
			paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(r, gtx.Dp(5)).Op(gtx.Ops))
		}
		t := offset(gtx, gtx.Dp(9), (h-m.dims.Size.Y)/2)
		m.call.Add(gtx.Ops)
		t.Pop()
		return D{Size: size}
	})
}

// menu draws the open menu at at; it scrolls if the window is too short.
func (b *menuBar) menu(gtx C, a *App, items []menubar.Item, at image.Point) {
	full, pad := gtx.Constraints.Max, gtx.Dp(5)
	w := min(gtx.Dp(290), full.X-2*pad)
	at.X = max(0, min(at.X, full.X-w-pad))
	b.list.Axis = layout.Vertical
	in := gtx
	in.Constraints = layout.Constraints{Min: image.Pt(w-2*pad, 0), Max: image.Pt(w-2*pad, max(0, full.Y-at.Y-3*pad))}
	body := recordWidget(in, func(gtx C) D {
		return b.list.Layout(gtx, len(items), func(gtx C, i int) D { return b.item(gtx, a, items[i]) })
	})
	defer offset(gtx, at.X, at.Y).Pop()
	surface(gtx, image.Rectangle{Max: image.Pt(w, body.dims.Size.Y+2*pad)}, gtx.Dp(8))
	defer offset(gtx, pad, pad).Pop()
	body.call.Add(gtx.Ops)
}

func (b *menuBar) item(gtx C, a *App, it menubar.Item) D {
	w := gtx.Constraints.Max.X
	if it.Label == "" {
		g, line := gtx.Dp(4), max(1, gtx.Dp(1))
		paint.FillShape(gtx.Ops, cBorder, clip.Rect(image.Rect(gtx.Dp(6), g, w-gtx.Dp(6), g+line)).Op())
		return D{Size: image.Pt(w, 2*g+line)}
	}
	col := cText
	if it.Off {
		col = withAlpha(cMuted, 0x90)
	}
	row := func(gtx C) D {
		gtx.Constraints.Min.X = w
		return layout.Inset{Top: 4, Bottom: 4, Left: 8, Right: 8}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					sz := gtx.Dp(14)
					if it.On {
						gTick(gtx, sz, cAccent)
					}
					return D{Size: image.Pt(sz, sz)}
				}),
				layout.Flexed(1, func(gtx C) D {
					return layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx C) D {
						l := material.Body2(a.th, it.Label)
						l.Color, l.TextSize, l.MaxLines = col, unit.Sp(13), 1
						return l.Layout(gtx)
					})
				}),
				layout.Rigid(func(gtx C) D { return a.text(gtx, it.Keys, cMuted, 12) }),
			)
		})
	}
	if it.Off {
		return row(gtx)
	}
	c := b.items[it.ID]
	if c == nil {
		c = new(widget.Clickable)
		b.items[it.ID] = c
	}
	return c.Layout(gtx, func(gtx C) D {
		m := recordWidget(gtx, row)
		if c.Hovered() {
			paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(image.Rectangle{Max: m.dims.Size}, gtx.Dp(5)).Op(gtx.Ops))
		}
		m.call.Add(gtx.Ops)
		return m.dims
	})
}
