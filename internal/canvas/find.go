package canvas

import (
	"image/color"
	"sync"
	"unicode"

	"gioui.org/f32"
	"gioui.org/layout"

	"dot/internal/document"
	"dot/internal/pdf"
)

// Find in PDF text. Nothing is read until a search starts: page text is
// pulled from PDFium on a background goroutine the first time, kept while
// the find bar is open (so each keystroke searches memory, not the PDF),
// and dropped when it closes.

// findMax caps the matches kept; past it the count shows as "1000+".
const findMax = 1000

// FindHit is one match: the page it is on and the boxes (page pt) it
// covers, one per line it runs over. Finding the text is quick (it is in
// memory); where it sits on the page means asking PDFium to lay the page
// out again, so boxes are worked out only for pages on screen and the
// match being jumped to.
type FindHit struct {
	Page  *document.Page
	Boxes []document.Rect
	boxed bool   // Boxes worked out (empty if PDFium couldn't place it)
	key   pdfKey // the PDF page
	span  [2]int // first PDFium character, count
	w, h  float32
	pm    float32 // the page's PDF margin (Background.PDFMargin) when it was searched
}

// pageText is a page's text prepared for matching: lower case, runs of
// white space as one space. at maps each rune back to the PDFium
// character index.
type pageText struct {
	text []rune
	at   []int32
}

// findText keeps page text while the find bar is open. It is shared by all
// windows (the same PDF often sits in both halves of a split view).
var findText = struct {
	sync.Mutex
	m     map[pdfKey]*pageText
	users int
}{}

type finder struct {
	mu      sync.Mutex
	open    bool
	query   string
	gen     int // bumps on every new query; older searches stop
	hits    []FindHit
	byPage  map[*document.Page][]int
	done    bool
	more    bool // stopped at findMax
	noText  bool // the PDF pages searched have no text (scans)
	cur     int  // -1: not chosen yet
	jumped  int  // the hit last scrolled to
	fromTop int  // the page the search started from
	loading map[*document.Page]bool
}

// FindOpen starts a find session (the bar opened).
func (c *Canvas) FindOpen() {
	f := &c.find
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.open {
		return
	}
	f.open, f.cur, f.jumped = true, -1, -1
	findText.Lock()
	if findText.users == 0 {
		findText.m = map[pdfKey]*pageText{}
	}
	findText.users++
	findText.Unlock()
}

// FindClose ends the session: highlights go, and so does the page text
// once no window is searching.
func (c *Canvas) FindClose() {
	f := &c.find
	f.mu.Lock()
	if !f.open {
		f.mu.Unlock()
		return
	}
	f.open = false
	f.gen++
	f.query, f.hits, f.byPage, f.cur, f.done, f.more, f.noText = "", nil, nil, -1, false, false, false
	f.loading = nil
	f.mu.Unlock()
	findText.Lock()
	if findText.users--; findText.users == 0 {
		findText.m = nil
	}
	findText.Unlock()
	releaseMemory()
}

// HasPDFText reports whether any page has a PDF behind it (search has
// something to look in).
func (c *Canvas) HasPDFText() bool {
	for _, p := range c.Doc.Pages {
		if b := p.Background; b.Type == "pdf" && b.PDFPath != "" {
			return true
		}
	}
	return false
}

// Find searches for q (case and spacing ignored), from the current page on.
func (c *Canvas) Find(q string) {
	f := &c.find
	nq := normQuery(q)
	f.mu.Lock()
	if !f.open || string(nq) == f.query {
		f.mu.Unlock()
		return
	}
	f.gen++
	gen := f.gen
	f.query = string(nq)
	f.hits, f.byPage, f.cur, f.jumped, f.more, f.noText = nil, map[*document.Page][]int{}, -1, -1, false, false
	f.loading = map[*document.Page]bool{}
	f.done = len(nq) == 0
	f.fromTop = c.Current()
	f.mu.Unlock()
	if len(nq) == 0 {
		return
	}
	type job struct {
		p    *document.Page
		key  pdfKey
		w, h float32 // the page's size now: the search mustn't read p
		pm   float32 // its PDF margin: the PDF sits inset by it
	}
	var jobs []job
	for _, p := range c.Doc.Pages {
		if b := p.Background; b.Type == "pdf" && b.PDFPath != "" {
			jobs = append(jobs, job{p, pdfKey{b.PDFPath, b.PDFPage}, p.Width, p.Height, b.PDFMargin})
		}
	}
	wake := c.Wake
	go func() {
		stale := func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.gen != gen }
		anyText := false
		for _, j := range jobs {
			if stale() {
				return
			}
			pt := cachedText(j.key)
			if pt == nil {
				continue
			}
			anyText = anyText || len(pt.text) > 0
			var spans [][2]int
			for i := 0; i+len(nq) <= len(pt.text); {
				k := indexRunes(pt.text[i:], nq)
				if k < 0 {
					break
				}
				s, e := int(pt.at[i+k]), int(pt.at[i+k+len(nq)-1])
				spans = append(spans, [2]int{s, e - s + 1})
				i += k + len(nq)
			}
			if len(spans) == 0 {
				continue
			}
			f.mu.Lock()
			if f.gen != gen {
				f.mu.Unlock()
				return
			}
			for _, sp := range spans {
				if len(f.hits) >= findMax {
					f.more = true
					break
				}
				f.byPage[j.p] = append(f.byPage[j.p], len(f.hits))
				f.hits = append(f.hits, FindHit{Page: j.p, key: j.key, span: sp, w: j.w, h: j.h, pm: j.pm})
			}
			full := f.more
			f.mu.Unlock()
			if wake != nil {
				wake()
			}
			if full {
				break
			}
		}
		f.mu.Lock()
		if f.gen == gen {
			f.done, f.noText = true, !anyText
		}
		f.mu.Unlock()
		if wake != nil {
			wake()
		}
	}()
}

// wantBoxes works out, in the background, where page p's matches sit.
func (c *Canvas) wantBoxes(p *document.Page) {
	f := &c.find
	f.mu.Lock()
	idx := f.byPage[p]
	if len(idx) == 0 || f.loading[p] || f.hits[idx[0]].boxed {
		f.mu.Unlock()
		return
	}
	f.loading[p] = true
	gen, h0 := f.gen, f.hits[idx[0]]
	idx = append([]int(nil), idx...)
	spans := make([][2]int, len(idx))
	for i, k := range idx {
		spans[i] = f.hits[k].span
	}
	f.mu.Unlock()
	wake := c.Wake
	go func() {
		boxes, size, err := pdf.TextRects(h0.key.path, h0.key.page, spans)
		// The page may be shown at another size than the PDF's own, and
		// with a margin the PDF is pinned to the page's left edge (the
		// printed words never move; the note margin is on the right).
		kx, ky, left := float32(1), float32(1), float32(0)
		if size[0] > 0 && size[1] > 0 {
			pdfW := h0.w / (1 + h0.pm)
			kx, ky = pdfW/size[0], h0.h/size[1]
		}
		f.mu.Lock()
		if f.gen == gen {
			for i, k := range idx {
				h := &f.hits[k]
				h.boxed = true
				if err == nil {
					for _, b := range boxes[i] {
						h.Boxes = append(h.Boxes, document.Rect{Min: f32.Pt(b[0]*kx+left, b[1]*ky), Max: f32.Pt(b[2]*kx+left, b[3]*ky)})
					}
				}
			}
			delete(f.loading, p)
		}
		f.mu.Unlock()
		if wake != nil {
			wake()
		}
	}()
}

// cachedText returns key's prepared text, reading it from the PDF the
// first time. nil when the page can't be read.
func cachedText(key pdfKey) *pageText {
	findText.Lock()
	pt := findText.m[key]
	findText.Unlock()
	if pt != nil {
		return pt
	}
	raw, err := pdf.PageText(key.path, key.page)
	if err != nil {
		return nil
	}
	pt = prepText(raw)
	findText.Lock()
	if findText.m != nil { // nil: the bar closed meanwhile; don't keep it
		findText.m[key] = pt
	}
	findText.Unlock()
	return pt
}

// fold is how text is compared: lower case, any space or line break
// (or a PDF's 0 padding) as one space.
func fold(r rune) rune {
	if r == 0 || unicode.IsSpace(r) {
		return ' '
	}
	return unicode.ToLower(r)
}

func prepText(raw []rune) *pageText {
	pt := &pageText{text: make([]rune, 0, len(raw)), at: make([]int32, 0, len(raw))}
	for i, r := range raw {
		r = fold(r)
		if r == ' ' && (len(pt.text) == 0 || pt.text[len(pt.text)-1] == ' ') {
			continue
		}
		pt.text = append(pt.text, r)
		pt.at = append(pt.at, int32(i))
	}
	return pt
}

func normQuery(q string) []rune {
	var out []rune
	for _, r := range q {
		r = fold(r)
		if r == ' ' && (len(out) == 0 || out[len(out)-1] == ' ') {
			continue
		}
		out = append(out, r)
	}
	for len(out) > 0 && out[len(out)-1] == ' ' {
		out = out[:len(out)-1]
	}
	return out
}

func indexRunes(s, sub []rune) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i] != sub[0] {
			continue
		}
		j := 1
		for j < len(sub) && s[i+j] == sub[j] {
			j++
		}
		if j == len(sub) {
			return i
		}
	}
	return -1
}

// FindStatus is what the find bar shows: the match being shown (1-based,
// 0 for none yet), how many, whether more than findMax, whether still
// searching, and whether the PDF had no text at all.
func (c *Canvas) FindStatus() (cur, total int, more, searching, noText bool) {
	f := &c.find
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cur + 1, len(f.hits), f.more, !f.done, f.noText
}

// FindNext moves to the next match (dir 1) or the previous one (dir -1).
func (c *Canvas) FindNext(dir int) {
	f := &c.find
	f.mu.Lock()
	defer f.mu.Unlock()
	n := len(f.hits)
	if n == 0 {
		return
	}
	if f.cur < 0 {
		f.cur = 0
		if dir < 0 {
			f.cur = n - 1
		}
	} else {
		f.cur = ((f.cur+dir)%n + n) % n
	}
}

// syncFind runs each frame while searching: it picks the first match at
// or after the page the search started from, and scrolls to the chosen
// match when it changes. It reports whether it started a scroll.
func (c *Canvas) syncFind() bool {
	f := &c.find
	f.mu.Lock()
	if !f.open {
		f.mu.Unlock()
		return false
	}
	if f.cur < 0 && len(f.hits) > 0 {
		for i, h := range f.hits {
			if c.pageIndex(h.Page) >= f.fromTop {
				f.cur = i
				break
			}
		}
		if f.cur < 0 && f.done {
			f.cur = 0 // all matches are above where we started: wrap
		}
	}
	var h FindHit
	if f.cur < 0 || f.cur == f.jumped {
		f.mu.Unlock()
		return false
	}
	h = f.hits[f.cur]
	if h.boxed {
		f.jumped = f.cur
	}
	f.mu.Unlock()
	switch {
	case !h.boxed:
		c.wantBoxes(h.Page) // scroll once we know where it is
		return false
	case len(h.Boxes) == 0:
		c.ScrollToPage(c.pageIndex(h.Page))
	default:
		c.scrollToBox(h.Page, h.Boxes[0])
	}
	return true
}

// scrollToBox glides so box (on page p) sits a third of the way down the
// view, and pans sideways if it is off screen when zoomed in.
func (c *Canvas) scrollToBox(p *document.Page, box document.Rect) {
	i := c.pageIndex(p)
	if i < 0 || i >= len(c.tops) || c.Zoom <= 0 {
		return
	}
	pxPerDp := c.scale / c.Zoom
	margin := marginDp * pxPerDp
	o := c.pageOrigin(i)
	y := (o.Y + box.Min.Y) * c.scale
	c.panTarget, c.scrolling = c.clampPanY(margin*2+y-float32(c.view.Y)/3, margin, float32(c.view.Y)), true
	vw := float32(c.view.X)
	if sx := c.off.X + (o.X+(box.Min.X+box.Max.X)/2)*c.scale; sx < vw*0.1 || sx > vw*0.9 {
		c.pan.X = (vw-c.contentW*c.scale)/2 + (o.X+(box.Min.X+box.Max.X)/2)*c.scale - vw/2
	}
}

// CentreOnPoint glides the view so pt on page p sits at the very middle of
// the visible area. Used by plan 50: clicking a thumbnail jumps the page
// to that spot (like clicking a code editor's minimap).
func (c *Canvas) CentreOnPoint(p *document.Page, pt f32.Point) {
	i := c.pageIndex(p)
	if i < 0 || i >= len(c.tops) || c.Zoom <= 0 {
		return
	}
	pxPerDp := c.scale / c.Zoom
	margin := marginDp * pxPerDp
	o := c.pageOrigin(i)
	vh := float32(c.view.Y)
	// Screen y of pt at the current pan, then the pan that puts it mid-view.
	y := c.off.Y + (o.Y+pt.Y)*c.scale
	want := c.pan.Y + (y - vh/2)
	c.panTarget, c.scrolling = c.clampPanY(want, margin, vh), true
	// Sideways too, when zoomed in past the page width.
	vw := float32(c.view.X)
	if c.contentW*c.scale > vw {
		c.pan.X = (vw-c.contentW*c.scale)/2 + (o.X+pt.X)*c.scale - vw/2
	} else {
		c.pan.X = 0
	}
}

var (
	findColor    = color.NRGBA{0xff, 0xd5, 0x00, 0x66}
	findCurColor = color.NRGBA{0xff, 0x8a, 0x00, 0x99}
)

// drawFound marks the matches on page p (page pt, inside its transform).
func (c *Canvas) drawFound(gtx layout.Context, p *document.Page) {
	f := &c.find
	f.mu.Lock()
	idx := f.byPage[p]
	if len(idx) > 0 && !f.hits[idx[0]].boxed {
		f.mu.Unlock()
		c.wantBoxes(p) // drawn when they arrive
		return
	}
	pad := float32(1.5)
	for _, i := range idx {
		col := findColor
		if i == f.cur {
			col = findCurColor
		}
		for _, b := range f.hits[i].Boxes {
			fillBox(gtx.Ops, col, b.Min.X-pad, b.Min.Y-pad, b.Max.X+pad, b.Max.Y+pad)
		}
	}
	f.mu.Unlock()
}
