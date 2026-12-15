package canvas

import (
	"image/color"
	"slices"

	"gioui.org/f32"
	"gioui.org/layout"

	"dot/internal/document"
)

// Live rooms: what's being done on the canvas before it's in the notebook
// (a stroke being drawn, a selection being moved, a line being bent, text
// being typed), so the others can see it as it happens; and the same,
// from the others, drawn here.

// previewMost is the most items a moving selection shows the others while
// it moves; a bigger one shows up when it lands.
const previewMost = 300

// PreviewMark changes whenever what Preview gives does (and is the zero
// value when nothing is being done). It's cheap, for every frame.
type PreviewMark struct {
	stroke             *document.Stroke
	n                  int
	last, ctrl         f32.Point
	sel                *selection
	move               f32.Point
	scale, rot, sx, sy float32
	edit               *textEdit
	text, font         string
	size               float32
	col                color.NRGBA
}

func (m *PreviewMark) strokeOf(s *document.Stroke) {
	m.stroke, m.n = s, len(s.Points)
	if m.n > 0 {
		m.last = s.Points[m.n-1]
	}
	for _, p := range s.Ctrl {
		m.ctrl = m.ctrl.Add(p)
	}
}

func (c *Canvas) PreviewMark() PreviewMark {
	var m PreviewMark
	switch {
	case c.live != nil && c.gPage != nil:
		m.strokeOf(c.live)
	case c.bend != nil && c.bend.cur != nil && c.gPage != nil:
		m.strokeOf(c.bend.cur)
	}
	if s := c.sel; s != nil && s.lifted {
		m.sel, m.move, m.scale, m.rot, m.sx, m.sy = s, s.move, s.scale, s.rot, s.sx, s.sy
	}
	if te := c.editing; te != nil {
		m.edit, m.text, m.size, m.col = te, c.editor.Text(), te.size, te.color
		m.font = FontAttr(te.family, te.bold, te.italic)
	}
	return m
}

// Preview is what's being done on a page right now that isn't in the
// notebook yet: the items to show, and the notebook's items they stand
// in for meanwhile (hidden). page is nil when nothing is.
func (c *Canvas) Preview() (page *document.Page, show, hide []document.Item) {
	if c.live != nil && c.gPage != nil {
		return c.gPage, []document.Item{c.live}, nil
	}
	if b := c.bend; b != nil && b.cur != nil && c.gPage != nil {
		show, hide = []document.Item{b.cur}, []document.Item{b.old}
		if b.label != nil {
			show = append(show, carried(b.label, b.old, b.cur))
			hide = append(hide, b.label)
		}
		return c.gPage, show, hide
	}
	if s := c.sel; s != nil && s.lifted && len(s.items)+len(s.followers) <= previewMost {
		m, sc := s.transform()
		in := map[document.Item]bool{}
		for _, si := range s.items {
			in[si.item] = true
		}
		for _, f := range s.followers {
			n := s.followed(f)
			show, hide = append(show, n), append(hide, f.old)
			if f.label != nil {
				show, hide = append(show, carried(f.label, f.old, n)), append(hide, f.label)
			}
		}
		for _, si := range s.items {
			n := document.Turned(si.item, m, sc, s.rot)
			if ns, ok := n.(*document.Stroke); ok {
				if a, ok := si.item.(*document.Stroke); ok && a.Bind != 0 {
					ns.Bind = s.keptBind(a, in)
				}
				rebox(ns)
			}
			show, hide = append(show, n), append(hide, si.item)
		}
		return s.page, show, hide
	}
	if te := c.editing; te != nil {
		if te.old != nil {
			hide = []document.Item{te.old}
		}
		if n := c.textNow(te); n != nil {
			show = []document.Item{n}
		}
		return te.page, show, hide
	}
	return nil, nil, nil
}

// Remote is what someone else is doing on a page right now: items to show
// over it, and the page's items they stand in for meanwhile.
type Remote struct {
	Show, Hide []document.Item
}

// takeRemote asks what the others are doing, once a frame; a page whose
// hidden items changed is drawn again.
func (c *Canvas) takeRemote() {
	var now map[*document.Page]Remote
	if c.Others != nil {
		now = c.Others()
	}
	if len(now) == 0 && len(c.remote) == 0 {
		return
	}
	hide := map[document.Item]bool{}
	for _, r := range now {
		for _, it := range r.Hide {
			hide[it] = true
		}
	}
	redraw := func(p *document.Page) {
		if pc := c.caches[p]; pc != nil {
			pc.valid = false
		}
	}
	for p, r := range now {
		if !slices.Equal(r.Hide, c.remote[p].Hide) {
			redraw(p)
		}
	}
	for p, r := range c.remote {
		if _, ok := now[p]; !ok && len(r.Hide) > 0 {
			redraw(p)
		}
	}
	c.remote, c.remoteHide = now, hide
}

// hidden: not drawn with the page (drawn moving, or being changed).
func (c *Canvas) hidden(it document.Item) bool { return c.skip[it] || c.remoteHide[it] }

// drawRemote draws what the others are doing on p.
func (c *Canvas) drawRemote(gtx layout.Context, p *document.Page) {
	for _, it := range c.remote[p].Show {
		DrawItem(gtx.Ops, it)
	}
}
