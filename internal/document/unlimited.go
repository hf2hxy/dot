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

// Cropped returns an unlimited page as an ordinary page fitted around its
// content with a margin (an empty one becomes A4), for export and
// thumbnails. Other pages are returned as they are. p is not changed.
func (p *Page) Cropped(margin float32) *Page {
	if !p.Infinite {
		return p
	}
	cp := *p
	cp.Infinite = false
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
