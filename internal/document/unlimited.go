package document

import "gioui.org/f32"

// InfiniteSize is the side of a new unlimited page in pt (about 4.2 m):
// content starts in the middle, so there is room in every direction, and
// the page grows further as content nears an edge.
const InfiniteSize = 12000

// IsLocked reports whether an item is locked in place.
func IsLocked(it Item) bool {
	switch it := it.(type) {
	case *Stroke:
		return it.Locked
	case *RawElement:
		return it.Attr("inkLocked") == "1"
	}
	return false
}

// WithLock returns a copy of it, locked or unlocked.
func WithLock(it Item, on bool) Item {
	switch it := it.(type) {
	case *Stroke:
		n := it.Clone()
		n.Locked = on
		return n
	case *RawElement:
		n := it.Clone()
		if img := it.Image(); img != nil {
			n.imgOnce.Do(func() { n.img = img })
		}
		if on {
			n.SetAttr("inkLocked", "1")
		} else {
			n.DelAttr("inkLocked")
		}
		return n
	}
	return it
}

// ContentBounds is the box around everything on the page's visible layers.
func (p *Page) ContentBounds() (Rect, bool) {
	var r Rect
	found := false
	for _, l := range p.Layers {
		if l.Hidden {
			continue
		}
		for _, it := range l.Items {
			b, ok := ItemBounds(it)
			if !ok {
				continue
			}
			if !found {
				r, found = b, true
				continue
			}
			r.Min = f32.Pt(min(r.Min.X, b.Min.X), min(r.Min.Y, b.Min.Y))
			r.Max = f32.Pt(max(r.Max.X, b.Max.X), max(r.Max.Y, b.Max.Y))
		}
	}
	return r, found
}

// A4Height is one A4 page's height in pt: scroll pages use it as the
// divider line spacing and export slices them at this height.
var A4Height = PaperSizes[0].H

// ScrollDividerY returns the y of the k-th A4 divider of a scroll page
// (k >= 1), i.e. every A4Height down the page. It is just a visual
// reference: the scroll page is still one continuous sheet.
func ScrollDividerY(k int) float32 { return float32(k) * A4Height }

// SliceA4 cuts a scroll page into ordinary A4-sized pages, one per
// A4Height band of the scroll, so a continuous scroll exports as a
// standard multi-page A4 PDF. Items are shifted into each slice and
// only those whose bounds reach it are kept (PDF viewers clip anything
// past the page box); the ruling comes from the slice's own style and
// the A4 divider lines are the slice boundaries themselves.
//
// The scroll page is not changed. An empty scroll yields one blank A4
// page. A scroll shorter than A4 (a fresh one) yields exactly one page.
func (p *Page) SliceA4() []*Page {
	if !p.Scroll {
		return []*Page{p}
	}
	a4 := PaperSizes[0]
	// The sheet's extent: down to the last content (at least one A4).
	b, ok := p.ContentBounds()
	bottom := a4.H
	if ok && b.Max.Y > bottom {
		bottom = b.Max.Y
	}
	n := int((bottom + a4.H - 1) / a4.H) // ceil: at least one page
	if n < 1 {
		n = 1
	}
	out := make([]*Page, 0, n)
	for k := 0; k < n; k++ {
		y0 := float32(k) * a4.H
		cp := *p
		cp.Scroll = false
		cp.Infinite = false
		cp.Width, cp.Height = p.Width, a4.H
		cp.ID = ""
		cp.Layers = make([]*Layer, len(p.Layers))
		m := f32.AffineId().Offset(f32.Pt(0, -y0))
		for i, l := range p.Layers {
			cl := &Layer{Name: l.Name, Hidden: l.Hidden}
			for _, it := range l.Items {
				ib, ok := ItemBounds(it)
				if !ok {
					continue
				}
				if ib.Max.Y < y0 || ib.Min.Y > y0+a4.H {
					continue // wholly outside this slice
				}
				cl.Items = append(cl.Items, Transformed(it, m, 1))
			}
			cp.Layers[i] = cl
		}
		out = append(out, &cp)
	}
	return out
}

// Cropped returns an unlimited page as an ordinary page fitted around its
// content with a margin (an empty one becomes A4), for export and
// thumbnails. Other pages are returned as they are. p is not changed.
func (p *Page) Cropped(margin float32) *Page {
	if !p.Infinite {
		return p
	}
	cp := *p
	cp.Infinite = false
	cp.Scroll = false
	b, ok := p.ContentBounds()
	if !ok {
		cp.Width, cp.Height = PaperSizes[0].W, PaperSizes[0].H
		cp.Layers = []*Layer{{}}
		return &cp
	}
	cp.Width, cp.Height = b.Max.X-b.Min.X+2*margin, b.Max.Y-b.Min.Y+2*margin
	m := f32.AffineId().Offset(f32.Pt(margin, margin).Sub(b.Min))
	cp.Layers = make([]*Layer, len(p.Layers))
	for i, l := range p.Layers {
		cl := *l
		cl.Items = make([]Item, len(l.Items))
		for j, it := range l.Items {
			cl.Items[j] = Transformed(it, m, 1)
		}
		cp.Layers[i] = &cl
	}
	return &cp
}
