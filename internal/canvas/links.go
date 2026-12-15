package canvas

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/document"
)

// ---- following links ----
//
// Linked items show a small link badge at their top-right corner. Clicking
// the badge, ⌘/Ctrl-clicking the item, or clicking it with the Hand tool
// follows the link: OnOpenLink gets it (the app opens web pages; page
// links scroll here).

type badge struct {
	r    image.Rectangle
	link string
}

// linkAt is the link of the topmost linked item at screen point at.
func (c *Canvas) linkAt(at f32.Point) string {
	for _, b := range c.badges {
		if image.Pt(int(at.X), int(at.Y)).In(b.r.Inset(-3)) {
			return b.link
		}
	}
	return ""
}

func (c *Canvas) itemLinkAt(at f32.Point) string {
	page, pt, ok := c.pageAt(at)
	if !ok {
		return ""
	}
	for li := len(page.Layers) - 1; li >= 0; li-- {
		l := page.Layers[li]
		if l.Hidden {
			continue
		}
		for i := len(l.Items) - 1; i >= 0; i-- {
			if it := l.Items[i]; document.LinkOf(it) != "" && hitItem(it, pt, 4/c.scale) {
				return document.LinkOf(it)
			}
		}
	}
	return ""
}

// followLink handles a press that follows a link; it reports whether it did.
func (c *Canvas) followLink(e pointer.Event) bool {
	link := c.linkAt(e.Position)
	if link == "" && (e.Modifiers.Contain(key.ModShortcut) || c.Tool == Hand) {
		link = c.itemLinkAt(e.Position)
	}
	if link == "" {
		return false
	}
	if i := document.LinkedPage(c.Doc.Pages, link); i >= 0 {
		c.ScrollToPage(i)
	} else if !document.IsPageLink(link) && c.OnOpenLink != nil {
		c.OnOpenLink(link)
	}
	return true
}

// drawBadges puts a link badge on each linked item on the visible pages.
func (c *Canvas) drawBadges(gtx layout.Context, visible []*document.Page) {
	c.badges = c.badges[:0]
	sz := gtx.Dp(18)
	for _, p := range visible {
		for _, l := range p.Layers {
			if l.Hidden {
				continue
			}
			for _, it := range l.Items {
				link := document.LinkOf(it)
				if link == "" || c.skip[it] {
					continue
				}
				b, ok := document.ItemBounds(it)
				if !ok {
					continue
				}
				q := c.toScreen(p, f32.Pt(b.Max.X, b.Min.Y))
				r := image.Rect(int(q.X)-sz/2, int(q.Y)-sz/2, int(q.X)+sz/2, int(q.Y)+sz/2)
				c.badges = append(c.badges, badge{r, link})
				paint.FillShape(gtx.Ops, Accent, clip.Ellipse(r).Op(gtx.Ops))
				drawChain(gtx, r)
			}
		}
	}
}

// drawChain draws two linked rings, the usual "link" sign, in r.
func drawChain(gtx layout.Context, r image.Rectangle) {
	w := float32(r.Dx())
	c := f32.Pt(float32(r.Min.X)+w/2, float32(r.Min.Y)+w/2)
	white := color.NRGBA{255, 255, 255, 255}
	for _, d := range []float32{-1, 1} {
		ctr := c.Add(f32.Pt(d*w*0.13, -d*w*0.13))
		rr := clip.RRect{Rect: image.Rect(int(ctr.X-w*0.26), int(ctr.Y-w*0.12), int(ctr.X+w*0.26), int(ctr.Y+w*0.12)), NE: int(w * 0.12), NW: int(w * 0.12), SE: int(w * 0.12), SW: int(w * 0.12)}
		paint.FillShape(gtx.Ops, white, clip.Stroke{Path: rr.Path(gtx.Ops), Width: max(1.2, w*0.08)}.Op())
	}
}

// LinkTargetLabel describes a link for people: the web address, or
// "Page N" for a page in this notebook.
func (c *Canvas) LinkTargetLabel(link string) string {
	if i := document.LinkedPage(c.Doc.Pages, link); i >= 0 {
		return "Page " + strconv.Itoa(i+1)
	}
	if document.IsPageLink(link) {
		return "A deleted page"
	}
	return link
}

// SelectionLink is the selection's link when every item shares one ("" otherwise).
func (c *Canvas) SelectionLink() string {
	if c.sel == nil {
		return ""
	}
	l := document.LinkOf(c.sel.items[0].item)
	for _, si := range c.sel.items {
		if document.LinkOf(si.item) != l {
			return ""
		}
	}
	return l
}

// SetSelectionLink links every selected item to link ("" removes it).
func (c *Canvas) SetSelectionLink(link string) {
	c.Restyle(func(it document.Item) document.Item {
		if document.LinkOf(it) == link {
			return it
		}
		return document.WithLink(it, link)
	}, false)
}

// LinkToPage is a link to page i (1-based) of this notebook.
func (c *Canvas) LinkToPage(n int) (string, bool) {
	if n < 1 || n > len(c.Doc.Pages) {
		return "", false
	}
	return document.LinkToPage(c.Doc.Pages[n-1]), true
}
