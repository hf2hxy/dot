package pdf

import (
	"math"
	"strings"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// Text search support. Nothing here runs until someone searches: the
// text of a page is read only when asked for, and the caller decides
// what to keep.

// Box is a rectangle on a page in points, top-left origin, as the page is
// displayed (page rotation applied), like the notebook: left, top, right,
// bottom.
type Box [4]float32

// withText loads page (0-based) and its text layer, runs f, and frees
// both. Callers must hold eng.
func withText(path string, page int, f func(inst pdfium.Pdfium, doc references.FPDF_DOCUMENT, pg references.FPDF_PAGE, tp references.FPDF_TEXTPAGE) error) error {
	inst, doc, err := open(path)
	if err != nil {
		return err
	}
	lp, err := inst.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: doc, Index: page})
	if err != nil {
		return err
	}
	defer inst.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: lp.Page})
	tp, err := inst.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: requests.Page{ByReference: &lp.Page}})
	if err != nil {
		return err
	}
	defer inst.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: tp.TextPage})
	return f(inst, doc, lp.Page, tp.TextPage)
}

// PageText returns the characters of a page, one rune per PDFium
// character, so a rune's index is the character index TextRects takes.
// Scanned pages (pictures only) have no text and return nothing.
func PageText(path string, page int) ([]rune, error) {
	eng.Lock()
	defer eng.Unlock()
	var out []rune
	err := withText(path, page, func(inst pdfium.Pdfium, _ references.FPDF_DOCUMENT, _ references.FPDF_PAGE, tp references.FPDF_TEXTPAGE) error {
		n, err := inst.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: tp})
		if err != nil || n.Count <= 0 {
			return err
		}
		// One call for the whole page; it only fails to line up with the
		// character indices for characters outside the BMP, which come
		// back as two UTF-16 halves. Then go one character at a time.
		if t, err := inst.FPDFText_GetText(&requests.FPDFText_GetText{TextPage: tp, StartIndex: 0, Count: n.Count}); err == nil {
			if r := []rune(strings.TrimRight(t.Text, "\x00")); len(r) == n.Count {
				out = r
				return nil
			}
		}
		out = make([]rune, n.Count)
		for i := range out {
			u, err := inst.FPDFText_GetUnicode(&requests.FPDFText_GetUnicode{TextPage: tp, Index: i})
			if err != nil {
				return err
			}
			out[i] = rune(u.Unicode)
		}
		return nil
	})
	return out, err
}

// TextRects returns, for each span (first character index, count), the
// boxes that text covers: one per line it runs over; and the page's size
// (as displayed), which the boxes are relative to.
func TextRects(path string, page int, spans [][2]int) ([][]Box, [2]float32, error) {
	eng.Lock()
	defer eng.Unlock()
	out := make([][]Box, len(spans))
	var size [2]float32
	err := withText(path, page, func(inst pdfium.Pdfium, doc references.FPDF_DOCUMENT, pg references.FPDF_PAGE, tp references.FPDF_TEXTPAGE) error {
		sz, err := inst.FPDF_GetPageSizeByIndexF(&requests.FPDF_GetPageSizeByIndexF{Document: doc, Index: page})
		if err != nil {
			return err
		}
		size = [2]float32{sz.Size.Width, sz.Size.Height}
		// PDFium maps page space to whole device pixels: use a fine grid
		// (1/16 pt) so the boxes land where the text is.
		const k = 16
		w, h := int(math.Round(float64(sz.Size.Width)*k)), int(math.Round(float64(sz.Size.Height)*k))
		dev := func(x, y float64) (float32, float32, error) {
			d, err := inst.FPDF_PageToDevice(&requests.FPDF_PageToDevice{
				Page: requests.Page{ByReference: &pg}, SizeX: w, SizeY: h, PageX: x, PageY: y,
			})
			if err != nil {
				return 0, 0, err
			}
			return float32(d.DeviceX) / k, float32(d.DeviceY) / k, nil
		}
		for i, s := range spans {
			n, err := inst.FPDFText_CountRects(&requests.FPDFText_CountRects{TextPage: tp, StartIndex: s[0], Count: s[1]})
			if err != nil {
				return err
			}
			for j := 0; j < n.Count; j++ {
				r, err := inst.FPDFText_GetRect(&requests.FPDFText_GetRect{TextPage: tp, Index: j})
				if err != nil {
					return err
				}
				x0, y0, err := dev(r.Left, r.Top)
				if err != nil {
					return err
				}
				x1, y1, err := dev(r.Right, r.Bottom)
				if err != nil {
					return err
				}
				out[i] = append(out[i], Box{min(x0, x1), min(y0, y1), max(x0, x1), max(y0, y1)})
			}
		}
		return nil
	})
	return out, size, err
}

// CharBoxes returns the box of every printed character on a page (not
// spaces or line breaks), in reading order, and the page's size as
// displayed, which the boxes are relative to. Boxes are "loose": as tall
// as the font's line, so the letters of one line share a top and bottom.
// Scanned pages have none.
func CharBoxes(path string, page int) ([]Box, [2]float32, error) {
	eng.Lock()
	defer eng.Unlock()
	var out []Box
	var size [2]float32
	err := withText(path, page, func(inst pdfium.Pdfium, doc references.FPDF_DOCUMENT, pg references.FPDF_PAGE, tp references.FPDF_TEXTPAGE) error {
		sz, err := inst.FPDF_GetPageSizeByIndexF(&requests.FPDF_GetPageSizeByIndexF{Document: doc, Index: page})
		if err != nil {
			return err
		}
		size = [2]float32{sz.Size.Width, sz.Size.Height}
		n, err := inst.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: tp})
		if err != nil || n.Count <= 0 {
			return err
		}
		const k = 16 // see TextRects
		w, h := int(math.Round(float64(sz.Size.Width)*k)), int(math.Round(float64(sz.Size.Height)*k))
		dev := func(x, y float32) (float32, float32, error) {
			d, err := inst.FPDF_PageToDevice(&requests.FPDF_PageToDevice{
				Page: requests.Page{ByReference: &pg}, SizeX: w, SizeY: h, PageX: float64(x), PageY: float64(y),
			})
			if err != nil {
				return 0, 0, err
			}
			return float32(d.DeviceX) / k, float32(d.DeviceY) / k, nil
		}
		for i := 0; i < n.Count; i++ {
			u, err := inst.FPDFText_GetUnicode(&requests.FPDFText_GetUnicode{TextPage: tp, Index: i})
			if err != nil {
				return err
			}
			if r := rune(u.Unicode); r <= ' ' || r == 0xa0 || r == 0xfffe || r == 0xffff {
				continue
			}
			b, err := inst.FPDFText_GetLooseCharBox(&requests.FPDFText_GetLooseCharBox{TextPage: tp, Index: i})
			if err != nil {
				continue
			}
			x0, y0, err := dev(b.Rect.Left, b.Rect.Top)
			if err != nil {
				return err
			}
			x1, y1, err := dev(b.Rect.Right, b.Rect.Bottom)
			if err != nil {
				return err
			}
			if x0 != x1 && y0 != y1 {
				out = append(out, Box{min(x0, x1), min(y0, y1), max(x0, x1), max(y0, y1)})
			}
		}
		return nil
	})
	return out, size, err
}
