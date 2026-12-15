package canvas

import (
	"gioui.org/f32"

	"dot/internal/document"
)

// SelectionAttr is the value of attribute name on a selected stroke or
// picture (as a graph keeps its formulas), or "".
func (c *Canvas) SelectionAttr(name string) string {
	if c.sel == nil {
		return ""
	}
	for _, si := range c.sel.items {
		switch it := si.item.(type) {
		case *document.Stroke:
			for _, a := range it.Extra {
				if a.Name.Local == name {
					return a.Value
				}
			}
		case *document.RawElement:
			if v := it.Attr(name); v != "" {
				return v
			}
		}
	}
	return ""
}

// ReplaceSelection puts items (drawn at any size) where the selection is,
// scaled to fill the same box, as one group, in one undo step, and
// selects them: how an edited graph takes the old one's place.
func (c *Canvas) ReplaceSelection(items []document.Item) {
	if c.sel == nil || len(items) == 0 {
		return
	}
	c.bake()
	page := c.sel.page
	old, _ := (&document.Page{Layers: []*document.Layer{{Items: c.selectedItems()}}}).ContentBounds()
	nb, _ := (&document.Page{Layers: []*document.Layer{{Items: items}}}).ContentBounds()
	k := float32(1)
	if w, h := nb.Max.X-nb.Min.X, nb.Max.Y-nb.Min.Y; w > 0 && h > 0 {
		k = min((old.Max.X-old.Min.X)/w, (old.Max.Y-old.Min.Y)/h)
	}
	mid := func(r document.Rect) f32.Point { return r.Min.Add(r.Max).Mul(0.5) }
	m := f32.AffineId().Offset(mid(nb).Mul(-1)).Scale(f32.Point{}, f32.Pt(k, k)).Offset(mid(old))
	var batch document.Batch
	for _, si := range c.sel.items {
		batch = append(batch, &document.RemoveItem{Page: page, Layer: si.layer, Item: si.item})
	}
	layer := page.TopLayer()
	g := newGroupID()
	var sel []selItem
	for _, it := range items {
		n := document.Grouped(document.Transformed(it, m, k), g)
		batch = append(batch, &document.AddItem{Page: page, Layer: layer, Item: n})
		sel = append(sel, selItem{layer, n})
	}
	c.History.Do(c.Doc, batch)
	c.sel = newSelection(page, sel)
}

func (c *Canvas) selectedItems() []document.Item {
	out := make([]document.Item, 0, len(c.sel.items))
	for _, si := range c.sel.items {
		out = append(out, si.item)
	}
	return out
}
