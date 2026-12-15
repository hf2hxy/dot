package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sort"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/i18n"
	"dot/internal/settings"
)

// The sticker library: anything you've drawn, saved once and dropped into
// any page later. Each sticker is a small one-page notebook file in the
// settings folder, so it keeps everything (ink, shapes, text, pictures).

type sticker struct {
	path   string
	items  []document.Item
	bounds document.Rect
	use    widget.Clickable
	del    widget.Clickable
}

type stickerState struct {
	on     bool
	loaded bool
	list   []*sticker
	scroll widget.List
	close  widget.Clickable
}

func (a *App) loadStickers() {
	s := &a.stickerUI
	s.loaded, s.list = true, nil
	dir, err := settings.StickerDir()
	if err != nil {
		return
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.xopp"))
	sort.Sort(sort.Reverse(sort.StringSlice(files))) // names are times: newest first
	for _, f := range files {
		d, err := document.OpenFile(f)
		if err != nil || len(d.Pages) == 0 {
			continue
		}
		p := d.Pages[0]
		b, ok := p.ContentBounds()
		if !ok {
			continue
		}
		var items []document.Item
		for _, l := range p.Layers {
			items = append(items, l.Items...)
		}
		s.list = append(s.list, &sticker{path: f, items: items, bounds: b})
	}
}

// saveSticker adds the selection to the library.
func (a *App) saveSticker() {
	items := a.cv.SelectedItems()
	if len(items) == 0 {
		a.notify("Select something to save as a sticker")
		return
	}
	dir, err := settings.StickerDir()
	if err == nil {
		err = os.MkdirAll(dir, 0o755)
	}
	if err != nil {
		a.notify("Couldn't save the sticker: " + err.Error())
		return
	}
	b, _ := (&document.Page{Layers: []*document.Layer{{Items: items}}}).ContentBounds()
	p := document.NewPage(b.Max.X+4, b.Max.Y+4, document.StylePlain, document.White)
	p.TopLayer().Items = items
	path := filepath.Join(dir, fmt.Sprintf("%d.xopp", time.Now().UnixNano()))
	f, err := os.Create(path)
	if err == nil {
		err = document.Save(f, &document.Document{Pages: []*document.Page{p}})
		f.Close()
	}
	if err != nil {
		a.notify("Couldn't save the sticker: " + err.Error())
		return
	}
	a.stickerUI.loaded = false // reload with the new one
	a.notify("Saved to stickers")
}

func (a *App) stickerClicks(gtx C) {
	s := &a.stickerUI
	if s.close.Clicked(gtx) {
		s.on = false
	}
	for _, st := range s.list {
		if st.use.Clicked(gtx) {
			a.cv.InsertItems(st.items)
		}
		if st.del.Clicked(gtx) {
			os.Remove(st.path)
			s.loaded = false
		}
	}
}

func (a *App) stickerPanel(gtx C) D {
	s := &a.stickerUI
	if !s.loaded {
		a.loadStickers()
	}
	s.scroll.Axis = layout.Vertical
	gtx = floating(gtx, 300)
	head := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				l := material.H6(a.th, i18n.T("Stickers"))
				l.Color = cText
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &s.close, gClose, false, "Close") }),
		)
	}
	hint := "Click one to drop it in the middle of the page. To add your own, select anything and press ☆ on the selection bar."
	const cols = 3
	rows := (len(s.list) + cols - 1) / cols
	return layout.Inset{Top: 8, Left: 16, Right: 12, Bottom: 12}.Layout(gtx, func(gtx C) D {
		return material.List(a.th, &s.scroll).Layout(gtx, rows+2, func(gtx C, i int) D {
			switch {
			case i == 0:
				return head(gtx)
			case i == 1:
				return layout.Inset{Top: 4, Bottom: 10}.Layout(gtx, func(gtx C) D { return a.text(gtx, hint, cMuted, 12) })
			}
			r := i - 2
			gap := gtx.Dp(8)
			tw := (gtx.Constraints.Max.X - (cols-1)*gap) / cols
			var ch []layout.FlexChild
			for c := 0; c < cols && r*cols+c < len(s.list); c++ {
				st := s.list[r*cols+c]
				if c > 0 {
					ch = append(ch, layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gap, 0)} }))
				}
				ch = append(ch, layout.Rigid(func(gtx C) D { return a.stickerTile(gtx, st, tw) }))
			}
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx C) D { return layout.Flex{}.Layout(gtx, ch...) })
		})
	})
}

// stickerTile draws a sticker scaled into a square tile, on the paper
// colour of the current page so it looks as it will when dropped.
func (a *App) stickerTile(gtx C, st *sticker, w int) D {
	d := st.use.Layout(gtx, func(gtx C) D {
		r := image.Rectangle{Max: image.Pt(w, w)}
		bg := a.doc.Pages[a.cv.Current()].Background.Color
		ring := cBorder
		if st.use.Hovered() {
			ring = cAccent
		}
		paint.FillShape(gtx.Ops, ring, clip.UniformRRect(r, gtx.Dp(10)).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, bg, clip.UniformRRect(r.Inset(gtx.Dp(1.5)), gtx.Dp(9)).Op(gtx.Ops))
		pad := float32(gtx.Dp(8))
		bw, bh := st.bounds.Max.X-st.bounds.Min.X, st.bounds.Max.Y-st.bounds.Min.Y
		k := min((float32(w)-2*pad)/max(bw, 1), (float32(w)-2*pad)/max(bh, 1))
		off := f32.Pt((float32(w)-bw*k)/2, (float32(w)-bh*k)/2)
		cl := clip.UniformRRect(r, gtx.Dp(9)).Push(gtx.Ops)
		t := op.Affine(f32.AffineId().Offset(st.bounds.Min.Mul(-1)).Scale(f32.Point{}, f32.Pt(k, k)).Offset(off)).Push(gtx.Ops)
		for _, it := range st.items {
			canvas.DrawItem(gtx.Ops, it)
		}
		t.Pop()
		cl.Pop()
		return D{Size: r.Max}
	})
	if st.use.Hovered() || st.del.Hovered() {
		x := gtx.Dp(18)
		t := op.Offset(image.Pt(w-x-gtx.Dp(4), gtx.Dp(4))).Push(gtx.Ops)
		st.del.Layout(gtx, func(gtx C) D {
			r := image.Rectangle{Max: image.Pt(x, x)}
			paint.FillShape(gtx.Ops, cDanger, clip.Ellipse(r).Op(gtx.Ops))
			t := op.Offset(image.Pt(gtx.Dp(3), gtx.Dp(3))).Push(gtx.Ops)
			gDelete(gtx, x-gtx.Dp(6), cWhite)
			t.Pop()
			if st.del.Hovered() {
				a.tooltip(gtx, "Delete sticker", image.Pt(x/2, x+gtx.Dp(4)))
			}
			return D{Size: r.Max}
		})
		t.Pop()
	}
	return d
}
