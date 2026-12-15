package document

// Highlighter ink is drawn under everything else on its page, the way a
// real highlighter sits under the printed or written words: text and ink
// stay crisp instead of being washed over by the translucent colour.

// IsHighlight reports whether it is highlighter ink.
func IsHighlight(it Item) bool {
	s, ok := it.(*Stroke)
	return ok && s.Tool == ToolHighlighter
}

// SplitHighlights returns the page's visible items, the highlighter ink
// apart from the rest, each in document order. A preset's locked drawing is
// part of the paper: it goes below the highlighter too (or a filled card
// would hide it). Items for which skip
// reports true are left out.
func (p *Page) SplitHighlights(skip func(Item) bool) (under, over []Item) {
	for _, l := range p.Layers {
		if l.Hidden {
			continue
		}
		for _, it := range l.Items {
			switch {
			case skip != nil && skip(it):
			case IsHighlight(it), l.IsPaper() && IsLocked(it):
				under = append(under, it)
			default:
				over = append(over, it)
			}
		}
	}
	return under, over
}
