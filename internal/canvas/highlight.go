package canvas

import (
	"strings"
	"sync"

	"gioui.org/f32"

	"dot/internal/document"
	"dot/internal/pdf"
)

// Highlighter snapping. A highlight drawn roughly along a line comes out
// as a clean, straight band over the words under it: the letters of a
// PDF page, typed text, or handwriting. Nothing is read until the
// highlighter touches a PDF page: then that page's letter boxes are read
// on a background goroutine (ready long before the stroke ends) and a
// few recent pages are kept.

// hlKeep is how many PDF pages' letter boxes are kept.
const hlKeep = 6

type hlPage struct {
	boxes []document.Rect // page pt
	ready bool
}

var hlText = struct {
	sync.Mutex
	m     map[pdfKey]*hlPage
	order []pdfKey // oldest first
}{m: map[pdfKey]*hlPage{}}

// prefetchHighlight starts reading p's letter boxes if it is a PDF page.
func prefetchHighlight(p *document.Page) {
	b := p.Background
	if b.Type != "pdf" || b.PDFPath == "" {
		return
	}
	key := pdfKey{b.PDFPath, b.PDFPage}
	hlText.Lock()
	if hlText.m[key] != nil {
		hlText.Unlock()
		return
	}
	e := &hlPage{}
	hlText.m[key] = e
	hlText.order = append(hlText.order, key)
	if len(hlText.order) > hlKeep {
		delete(hlText.m, hlText.order[0])
		hlText.order = hlText.order[1:]
	}
	hlText.Unlock()
	w, h, pm := p.Width, p.Height, b.PDFMargin // the page's size now: the goroutine mustn't read p
	go func() {
		raw, size, err := pdf.CharBoxes(key.path, key.page)
		var boxes []document.Rect
		if err == nil && size[0] > 0 && size[1] > 0 {
			pdfW := w / (1 + pm)
			kx, ky := pdfW/size[0], h/size[1] // the page may be shown at another size
			// With a margin the PDF is pinned to the page's left edge
			// (words don't move; the note margin is on the right).
			boxes = make([]document.Rect, len(raw))
			for i, r := range raw {
				boxes[i] = document.Rect{Min: f32.Pt(r[0]*kx, r[1]*ky), Max: f32.Pt(r[2]*kx, r[3]*ky)}
			}
		}
		hlText.Lock()
		e.boxes, e.ready = boxes, true
		hlText.Unlock()
	}()
}

// pdfLetters returns p's PDF letter boxes, if they have been read.
func pdfLetters(p *document.Page) []document.Rect {
	b := p.Background
	if b.Type != "pdf" {
		return nil
	}
	hlText.Lock()
	defer hlText.Unlock()
	if e := hlText.m[pdfKey{b.PDFPath, b.PDFPage}]; e != nil && e.ready {
		return e.boxes
	}
	return nil
}

// wordBoxes returns boxes for the typed text and handwriting on p near
// the band from y0 to y1: each line of a text box, and each ink stroke
// small enough to be part of a word (not a drawing or a long underline).
func wordBoxes(p *document.Page, y0, y1, maxH float32) []document.Rect {
	var out []document.Rect
	for _, l := range p.Layers {
		if l.Hidden {
			continue
		}
		for _, it := range l.Items {
			r, ok := document.ItemBounds(it)
			if !ok || r.Max.Y < y0 || r.Min.Y > y1 {
				continue
			}
			switch it := it.(type) {
			case *document.Stroke:
				if it.Tool == document.ToolHighlighter || it.Fill.A > 0 || r.Max.Y-r.Min.Y > maxH {
					continue
				}
				out = append(out, r)
			case *document.RawElement:
				if it.Name != "text" || document.Rotation(it) != 0 {
					continue
				}
				n := strings.Count(strings.TrimRight(it.Text(), "\n"), "\n") + 1
				lh := (r.Max.Y - r.Min.Y) / float32(n)
				for i := range n {
					top := r.Min.Y + float32(i)*lh
					out = append(out, document.Rect{Min: f32.Pt(r.Min.X, top), Max: f32.Pt(r.Max.X, top+lh)})
				}
			}
		}
	}
	return out
}

// snapHighlight straightens a highlight drawn along a line and fits it to
// the words under it. It returns the new points and width, or ok false
// when the stroke wasn't drawn along a line (a circle, a scribble).
func snapHighlight(p *document.Page, pts []f32.Point, w float32) (out []f32.Point, width float32, ok bool) {
	if len(pts) < 2 {
		return nil, 0, false
	}
	lo, hi := pts[0], pts[0]
	var sumY float32
	for _, q := range pts {
		lo = f32.Pt(min(lo.X, q.X), min(lo.Y, q.Y))
		hi = f32.Pt(max(hi.X, q.X), max(hi.Y, q.Y))
		sumY += q.Y
	}
	long, tall := hi.X-lo.X, hi.Y-lo.Y
	if long < 2*w || tall > max(1.5*w, 0.25*long) {
		return nil, 0, false
	}
	y := sumY / float32(len(pts))
	x0, x1 := lo.X, hi.X
	top, bottom := y-w/2, y+w/2

	// Letters under the band: the PDF's, then typed text and handwriting.
	band0, band1 := y-w/2, y+w/2
	near := func(r document.Rect) bool {
		cx := (r.Min.X + r.Max.X) / 2
		return cx >= x0-w/2 && cx <= x1+w/2 && r.Min.Y <= band1 && r.Max.Y >= band0
	}
	var hits []document.Rect
	for _, r := range pdfLetters(p) {
		if near(r) {
			hits = append(hits, r)
		}
	}
	pdfHits := len(hits)
	for _, r := range wordBoxes(p, band0-4*w, band1+4*w, 4*max(w, 8)) {
		if near(r) {
			hits = append(hits, r)
		}
	}
	if len(hits) > 0 {
		// The line is the one whose middle is nearest the stroke; the
		// letters on it are those whose middles sit level with it.
		mid := func(r document.Rect) float32 { return (r.Min.Y + r.Max.Y) / 2 }
		best := hits[0]
		for _, r := range hits[1:] {
			if abs32(mid(r)-y) < abs32(mid(best)-y) {
				best = r
			}
		}
		tol := max((best.Max.Y-best.Min.Y)/2, 0.75*w)
		first := true
		for i, r := range hits {
			if abs32(mid(r)-mid(best)) > tol {
				continue
			}
			if i >= pdfHits && pdfHits > 0 {
				// Handwriting on a PDF page counts only if it is on the
				// printed line already found.
				if r.Max.Y < best.Min.Y || r.Min.Y > best.Max.Y {
					continue
				}
			}
			if first {
				x0, x1, top, bottom, first = r.Min.X, r.Max.X, r.Min.Y, r.Max.Y, false
				continue
			}
			x0, x1 = min(x0, r.Min.X), max(x1, r.Max.X)
			top, bottom = min(top, r.Min.Y), max(bottom, r.Max.Y)
		}
		if pdfHits > 0 {
			x0, x1 = wholeWords(pdfLetters(p), x0, x1, top, bottom)
		} else {
			// Handwriting: ascenders and descenders make the band too
			// tall; keep it within reason around the line's middle.
			if h, c := bottom-top, (top+bottom)/2; h > 3*w {
				top, bottom = c-1.5*w, c+1.5*w
			} else if h < 0.8*w {
				top, bottom = c-0.4*w, c+0.4*w
			}
		}
		pad := max(0.08*(bottom-top), 0.75)
		top, bottom = top-pad, bottom+pad
	}

	width = bottom - top
	y = (top + bottom) / 2
	// Round ends reach width/2 past the end points: pull them in a little
	// so the band ends close to the first and last letter.
	in := min(width*0.45, (x1-x0)/2)
	x0, x1 = x0+in, x1-in
	n := max(2, int((x1-x0)/4)+1) // a point every few pt, so the precise eraser can cut it
	out = make([]f32.Point, n)
	for i := range out {
		out[i] = f32.Pt(x0+(x1-x0)*float32(i)/float32(n-1), y)
	}
	return out, width, true
}

// wholeWords widens x0–x1 to the ends of the words it starts and stops
// in: a highlight that stops halfway through a word takes all of it. A
// letter belongs to the word when the gap to it is narrower than a space.
func wholeWords(letters []document.Rect, x0, x1, top, bottom float32) (float32, float32) {
	gap := 0.12 * (bottom - top) // a space is about a quarter of the font size
	var line []document.Rect
	for _, r := range letters {
		if m := (r.Min.Y + r.Max.Y) / 2; m >= top && m <= bottom {
			line = append(line, r)
		}
	}
	for grown := true; grown; {
		grown = false
		for _, r := range line {
			if r.Max.X > x1 && r.Min.X-x1 < gap {
				x1, grown = r.Max.X, true
			}
			if r.Min.X < x0 && x0-r.Max.X < gap {
				x0, grown = r.Min.X, true
			}
		}
	}
	return x0, x1
}
