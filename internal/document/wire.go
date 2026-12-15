package document

import (
	"bufio"
	"encoding/xml"
	"fmt"
	"strings"
)

// One item or page at a time, in the same XML as the files, for sending
// edits between computers working on one notebook together (package
// live).

// EncodeItem is one item's XML.
func EncodeItem(it Item) string {
	var sb strings.Builder
	b := bufio.NewWriter(&sb)
	switch it := it.(type) {
	case *Stroke:
		writeStroke(b, it)
	case *RawElement:
		b.WriteString("<" + it.Name)
		for _, a := range it.Attrs {
			writeAttr(b, a.Name.Local, a.Value)
		}
		b.WriteString(">" + it.Inner + "</" + it.Name + ">\n")
	}
	b.Flush()
	return sb.String()
}

// DecodeItem reads one item from its XML.
func DecodeItem(s string) (Item, error) {
	var l xLayer
	if err := xml.Unmarshal([]byte("<layer>"+s+"</layer>"), &l); err != nil {
		return nil, err
	}
	if len(l.Items) != 1 {
		return nil, fmt.Errorf("expected one item, found %d", len(l.Items))
	}
	it := l.Items[0]
	if it.XMLName.Local == "stroke" {
		if s, err := parseStroke(it); err == nil {
			return s, nil
		}
	}
	return &RawElement{Name: it.XMLName.Local, Attrs: it.Attrs, Inner: it.Inner}, nil
}

// EncodePage is one page's XML, with everything on it.
func EncodePage(p *Page) string {
	var sb strings.Builder
	Encode(&sb, &Document{Pages: []*Page{p}})
	return sb.String()
}

// DecodePage reads a page written by EncodePage.
func DecodePage(s string) (*Page, error) {
	d, err := Load(strings.NewReader(s))
	if err != nil {
		return nil, err
	}
	if len(d.Pages) != 1 {
		return nil, fmt.Errorf("expected one page, found %d", len(d.Pages))
	}
	return d.Pages[0], nil
}

// MarkEdited records an edit made without the undo history (one that
// came from someone else working on the notebook).
func (d *Document) MarkEdited() { d.touch() }
