package document

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
)

// Links: any stroke, shape, text or picture can link to a web address or
// to a page of the notebook. Page links name the page by its ID, so they
// keep working when pages are added, moved or deleted around it.

const pageLink = "page:"

// LinkOf is an item's link, or "".
func LinkOf(it Item) string {
	switch it := it.(type) {
	case *Stroke:
		return it.Link
	case *RawElement:
		return it.Attr("inkLink")
	}
	return ""
}

// WithLink returns a copy of it linking to link ("" removes the link).
func WithLink(it Item, link string) Item {
	switch it := it.(type) {
	case *Stroke:
		n := it.Clone()
		n.Link = link
		return n
	case *RawElement:
		n := it.Clone()
		if img := it.Image(); img != nil {
			n.imgOnce.Do(func() { n.img = img })
		}
		if link == "" {
			n.DelAttr("inkLink")
		} else {
			n.SetAttr("inkLink", link)
		}
		return n
	}
	return it
}

// LinkToPage is the link to page p, giving it an ID if it has none yet.
func LinkToPage(p *Page) string {
	if p.ID == "" {
		b := make([]byte, 6)
		rand.Read(b)
		p.ID = hex.EncodeToString(b)
	}
	return pageLink + p.ID
}

// LinkedPage is the index in pages of the page a link points to, or -1
// (also for web links).
func LinkedPage(pages []*Page, link string) int {
	id, ok := strings.CutPrefix(link, pageLink)
	if !ok || id == "" {
		return -1
	}
	for i, p := range pages {
		if p.ID == id {
			return i
		}
	}
	return -1
}

// IsPageLink reports whether link points into the notebook.
func IsPageLink(link string) bool { return strings.HasPrefix(link, pageLink) }
