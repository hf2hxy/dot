package ui

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/f32"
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

// Pinned notebooks come first on Home; tags show under a notebook's name,
// in a row above the notebooks, and are found by the search.

var (
	gTag = iconGlyph(icons.ActionLabel)
	gPin = glyph(pinGlyph)
)

// pinGlyph is a drawing pin (the icon set has none).
func pinGlyph(gtx C, sz int, col color.NRGBA) {
	k := float32(sz) / 24
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(k, k)).Rotate(f32.Pt(float32(sz)/2, float32(sz)/2), 0.6)).Push(gtx.Ops).Pop()
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(6.5, 2))
	for _, q := range []f32.Point{{X: 17.5, Y: 2}, {X: 17.5, Y: 4}, {X: 16, Y: 4}, {X: 16, Y: 9}, {X: 19, Y: 12}, {X: 19, Y: 14}, {X: 13, Y: 14}, {X: 13, Y: 21}, {X: 12, Y: 22.5}, {X: 11, Y: 21}, {X: 11, Y: 14}, {X: 5, Y: 14}, {X: 5, Y: 12}, {X: 8, Y: 9}, {X: 8, Y: 4}, {X: 6.5, Y: 4}} {
		p.LineTo(q)
	}
	p.Close()
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: p.End()}.Op())
}

// tagEdit is the dialog that sets a notebook's tags.
type tagEdit struct {
	path, name   string // the notebook's; "" while closed
	ed           widget.Editor
	focus        bool
	done, dimmer widget.Clickable
	remove       [marks.MaxTags]widget.Clickable
	add          map[string]*widget.Clickable // tags other notebooks have
}

type tagCount struct {
	tag string
	n   int
}

// libraryTags is every tag in the library, the most used first.
func (a *App) libraryTags() []tagCount {
	count := map[string]int{}
	for _, n := range a.homeUI.all {
		for _, t := range marks.Of(n.path).Tags {
			count[t]++
		}
	}
	var out []tagCount
	for t, n := range count {
		out = append(out, tagCount{t, n})
	}
	slices.SortFunc(out, func(x, y tagCount) int { return cmp.Or(cmp.Compare(y.n, x.n), cmp.Compare(x.tag, y.tag)) })
	return out
}

// notesToShow is the notebooks to show: what the query finds in every folder,
// or the open folder's, the pinned ones first (pinned says how many). The
// notebook folder itself shows those pinned in any folder.
func (a *App) notesToShow(query string) (shown []*noteInfo, pinned int) {
	h := &a.homeUI
	if query != "" {
		tags := a.libraryTags()
		known := func(tag string) bool {
			return slices.ContainsFunc(tags, func(t tagCount) bool { return t.tag == tag })
		}
		for _, n := range h.all {
			if marks.Match(n.name, marks.Of(n.path), query, known) {
				shown = append(shown, n)
			}
		}
	} else {
		from := h.notes
		if a.homeDir() == filepath.Clean(a.cfg.Dir()) && len(h.all) > 0 {
			from = h.all
		}
		for _, n := range from {
			if marks.Of(n.path).Pinned {
				shown = append(shown, n)
			}
		}
		pinned = len(shown)
		for _, n := range h.notes {
			if !marks.Of(n.path).Pinned {
				shown = append(shown, n)
			}
		}
	}
	if h.byName {
		byName := func(x, y *noteInfo) int { return cmp.Compare(strings.ToLower(x.name), strings.ToLower(y.name)) }
		slices.SortStableFunc(shown[:pinned], byName)
		slices.SortStableFunc(shown[pinned:], byName)
	}
	// Those from other folders have no preview yet.
	var todo []*noteInfo
	for _, n := range shown {
		if !n.loaded && !n.asked {
			n.asked = true
			todo = append(todo, n)
		}
	}
	a.loadThumbs(h.gen.Load(), todo)
	return shown, pinned
}

// searchTag shows the notebooks with tag, or all again if it's showing them.
func (a *App) searchTag(tag string) {
	h := &a.homeUI
	q := "#" + tag
	if strings.EqualFold(strings.TrimSpace(h.search.Text()), q) {
		q = ""
	}
	h.search.SetText(q)
	h.list.Position = layout.Position{}
}

// marked says so if a pin or tag couldn't be saved.
func (a *App) marked(err error) {
	if err != nil {
		a.notify("Couldn't save that: " + err.Error())
	}
}

func (a *App) tagClicks(gtx C) {
	h := &a.homeUI
	for tag, c := range h.tagBtns {
		if c.Clicked(gtx) {
			a.searchTag(tag)
		}
	}
	for _, n := range h.all {
		if n.pinBtn.Clicked(gtx) {
			on := !marks.Of(n.path).Pinned
			a.marked(marks.Pin(n.path, on))
		}
		if n.tagBtn.Clicked(gtx) {
			h.renaming = nil
			h.tagEdit = tagEdit{path: n.path, name: n.name, focus: true}
		}
		tags := marks.Of(n.path).Tags
		for i := range n.tagBtns {
			if n.tagBtns[i].Clicked(gtx) && i < len(tags) {
				a.searchTag(tags[i])
			}
		}
	}

	// The dialog.
	e := &h.tagEdit
	if e.path == "" {
		return
	}
	addTyped := func() {
		if s := e.ed.Text(); strings.TrimSpace(s) != "" {
			a.marked(marks.AddTags(e.path, s))
		}
		e.ed.SetText("")
	}
	tags := marks.Of(e.path).Tags
	for i := range e.remove {
		if e.remove[i].Clicked(gtx) && i < len(tags) {
			a.marked(marks.RemoveTag(e.path, tags[i]))
		}
	}
	for tag, c := range e.add {
		if c.Clicked(gtx) {
			a.marked(marks.AddTags(e.path, tag))
		}
	}
	e.ed.SingleLine, e.ed.Submit = true, true
	for {
		ev, ok := e.ed.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			if strings.TrimSpace(e.ed.Text()) == "" { // Return again: done
				h.tagEdit = tagEdit{}
				return
			}
			addTyped()
		}
	}
	if e.done.Clicked(gtx) || e.dimmer.Clicked(gtx) {
		addTyped()
		h.tagEdit = tagEdit{}
	}
}

// tagHue is a tag's own colour, always the same.
func tagHue(tag string) color.NRGBA {
	hues := []color.NRGBA{hueViolet, hueBlue, hueTeal, hueGreen, hueYellow, hueOrange, huePink}
	f := fnv.New32a()
	f.Write([]byte(tag))
	c := hues[f.Sum32()%uint32(len(hues))]
	if lightTheme { // readable on cream
		return blend(c, rgb(0x101010), 0.5)
	}
	return blend(c, cWhite, 0.25)
}

// tagChip is a tag: its name in its colour, filled while on.
func (a *App) tagChip(gtx C, c *widget.Clickable, tag, after string, size float32, on bool) D {
	return c.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = image.Point{}
		hue := tagHue(tag)
		hover, press, lit := a.motion(gtx, c, on)
		m := recordWidget(gtx, func(gtx C) D {
			x, y := unit.Dp(size*0.6), unit.Dp(size*0.16)
			return layout.Inset{Top: y, Bottom: y, Left: x, Right: x}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						l := material.Body2(a.th, i18n.T("#")+tag)
						l.Color, l.TextSize, l.MaxLines = hue, unit.Sp(size), 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D {
						if after == "" {
							return D{}
						}
						return layout.Inset{Left: 5}.Layout(gtx, func(gtx C) D { return a.text(gtx, after, cMuted, size) })
					}),
				)
			})
		})
		defer pressed(gtx, m.dims.Size, press).Pop()
		shape := clip.UniformRRect(image.Rectangle{Max: m.dims.Size}, m.dims.Size.Y/2)
		paint.FillShape(gtx.Ops, blend(homeBG, hue, 0.12+0.10*hover+0.14*lit), shape.Op(gtx.Ops))
		if lit > 0 {
			paint.FillShape(gtx.Ops, faded(hue, lit), clip.Stroke{Path: shape.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
		}
		m.call.Add(gtx.Ops)
		return m.dims
	})
}

// tagRow is the library's tags, to show only the notebooks with one.
func (a *App) tagRow(gtx C, tags []tagCount, query string) D {
	h := &a.homeUI
	if h.tagBtns == nil {
		h.tagBtns = map[string]*widget.Clickable{}
	}
	var ws []layout.Widget
	for _, t := range tags[:min(len(tags), 24)] {
		c := h.tagBtns[t.tag]
		if c == nil {
			c = new(widget.Clickable)
			h.tagBtns[t.tag] = c
		}
		ws = append(ws, func(gtx C) D { return a.tagChip(gtx, c, t.tag, fmt.Sprint(t.n), 12.5, query == "#"+t.tag) })
	}
	return layout.Inset{Top: 2, Bottom: 8}.Layout(gtx, func(gtx C) D { return flowGap(gtx, 6, ws...) })
}

// tagLineH is the height of the line of tags under a notebook.
func tagLineH(gtx C) int { return gtx.Dp(22) }

// cardTags is that line: as many as fit in w, then how many more.
func (a *App) cardTags(gtx C, n *noteInfo, tags []string, w int) {
	gtx.Constraints = layout.Constraints{Max: image.Pt(w, tagLineH(gtx))}
	gap, x := gtx.Dp(4), 0
	for i, tag := range tags[:min(len(tags), len(n.tagBtns))] {
		m := recordWidget(gtx, func(gtx C) D { return a.tagChip(gtx, &n.tagBtns[i], tag, "", 11, false) })
		room := w - x
		if i < len(tags)-1 {
			room -= gtx.Dp(26) // for "+2"
		}
		t := offset(gtx, x, 0)
		if i > 0 && m.dims.Size.X > room {
			a.text(gtx, fmt.Sprintf("+%d", len(tags)-i), cMuted, 11)
			t.Pop()
			return
		}
		m.call.Add(gtx.Ops)
		t.Pop()
		x += m.dims.Size.X + gap
	}
}

// pinBadge marks a pinned notebook, in the corner of its picture.
func pinBadge(gtx C) {
	sz, isz := gtx.Dp(24), gtx.Dp(14)
	defer offset(gtx, gtx.Dp(6), gtx.Dp(6)).Pop()
	paint.FillShape(gtx.Ops, cAccent, clip.Ellipse(image.Rectangle{Max: image.Pt(sz, sz)}).Op(gtx.Ops))
	defer offset(gtx, (sz-isz)/2, (sz-isz)/2).Pop()
	gPin(gtx, isz, cWhite)
}

// tagDialog adds and removes a notebook's tags.
func (a *App) tagDialog(gtx C) {
	e := &a.homeUI.tagEdit
	e.dimmer.Layout(gtx, func(gtx C) D {
		paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x90}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		return D{Size: gtx.Constraints.Max}
	})
	tags := marks.Of(e.path).Tags
	if e.add == nil {
		e.add = map[string]*widget.Clickable{}
	}
	var mine, others []layout.Widget
	for i, t := range tags[:min(len(tags), len(e.remove))] {
		mine = append(mine, func(gtx C) D { return a.tagChip(gtx, &e.remove[i], t, "×", 13, true) })
	}
	if len(tags) < marks.MaxTags {
		for _, t := range a.libraryTags() {
			if slices.Contains(tags, t.tag) || len(others) >= 12 {
				continue
			}
			c := e.add[t.tag]
			if c == nil {
				c = new(widget.Clickable)
				e.add[t.tag] = c
			}
			others = append(others, func(gtx C) D { return a.tagChip(gtx, c, t.tag, "+", 12.5, false) })
		}
	}
	at(gtx, layout.Center, layout.UniformInset(12), func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Dp(400), gtx.Constraints.Max.X)
		return card(gtx, func(gtx C) D {
			return layout.Inset{Top: 4, Bottom: 2, Left: 6, Right: 6}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				ch := []layout.FlexChild{
					layout.Rigid(func(gtx C) D {
						l := material.Body1(a.th, i18n.T("Tags for “")+e.name+"”")
						l.Font.Weight, l.Color, l.MaxLines = font.SemiBold, cText, 1
						return l.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
				}
				if len(mine) > 0 {
					ch = append(ch, layout.Rigid(func(gtx C) D { return flowGap(gtx, 6, mine...) }), layout.Rigid(layout.Spacer{Height: 6}.Layout))
				}
				ch = append(ch, layout.Rigid(func(gtx C) D { return a.tagField(gtx, len(tags) >= marks.MaxTags) }))
				if len(others) > 0 {
					ch = append(ch,
						layout.Rigid(func(gtx C) D {
							return layout.Inset{Top: 14, Bottom: 6}.Layout(gtx, func(gtx C) D { return a.text(gtx, "Your other tags", cMuted, 12) })
						}),
						layout.Rigid(func(gtx C) D { return flowGap(gtx, 6, others...) }))
				}
				ch = append(ch,
					layout.Rigid(layout.Spacer{Height: 14}.Layout),
					layout.Rigid(func(gtx C) D {
						return layout.E.Layout(gtx, func(gtx C) D { return a.flatButton(gtx, &e.done, gDone, "Done", true) })
					}))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
			})
		})
	})
}

func (a *App) tagField(gtx C, full bool) D {
	e := &a.homeUI.tagEdit
	if full {
		return a.text(gtx, fmt.Sprintf("That's all %d. Click one to take it off.", marks.MaxTags), cMuted, 13)
	}
	m := recordWidget(gtx, func(gtx C) D {
		return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			ed := material.Editor(a.th, &e.ed, i18n.T("Add a tag, then press Return"))
			ed.Color, ed.HintColor, ed.TextSize = cText, cMuted, unit.Sp(14)
			return ed.Layout(gtx)
		})
	})
	r := image.Rectangle{Max: m.dims.Size}
	paint.FillShape(gtx.Ops, previewWell, clip.UniformRRect(r, gtx.Dp(8)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, cAccent, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(8)).Path(gtx.Ops), Width: 1.5}.Op())
	m.call.Add(gtx.Ops)
	if e.focus {
		gtx.Execute(key.FocusCmd{Tag: &e.ed})
		e.focus = false
	}
	return m.dims
}
