package canvas

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/paint"
	xdraw "golang.org/x/image/draw"

	"dot/internal/document"
	"dot/internal/pdf"
)

// PDF page backgrounds are rasterised by PDFium off the UI goroutine.
// The resolution follows the zoom in steps, so text stays crisp when you
// zoom in, and only recently visible pages stay sharp in memory; older
// ones keep a small stand-in so they show at once when you come back.

type pdfKey struct {
	path string
	page int
}

type pdfEntry struct {
	img       paint.ImageOp
	pix       *image.RGBA // img's pixels, for shrinking it
	low       bool        // img is the small stand-in (pdfLowDPI)
	shrinking bool        // a stand-in is being made from img
	dpi       int         // resolution of img; 0 = none yet
	pending   int         // resolution being rendered; 0 = idle
	failed    bool
	gen       int // bumps on every finished render
	lastUsed  uint64
}

// pdfs is shared by all windows; each canvas compares generations to know
// which of its pages to refresh.
var pdfs = struct {
	sync.Mutex
	m map[pdfKey]*pdfEntry
	// shown is the pages each canvas last drew. A window draws only when
	// something in it changes, so its pages stay on screen long after they
	// were last used; writing in another window must not push them out.
	// (Weak, so a closed window's canvas can go.)
	shown map[weak.Pointer[Canvas]]map[pdfKey]bool
}{m: map[pdfKey]*pdfEntry{}, shown: map[weak.Pointer[Canvas]]map[pdfKey]bool{}}

var dpiSteps = []int{72, 108, 144, 216, 288}

// pdfBudget caps the memory held by rendered pages. A page at 288 dpi is
// about 30 MB, so a page count alone let a zoomed-in notebook hold
// hundreds of MB (plus a GPU copy of each). Pages on screen are always
// kept; the least recently seen ones go first.
var pdfBudget = 64 << 20 // a var so tests can shrink it

// Pages pushed out of pdfBudget keep a copy at pdfLowDPI (about 2 MB for
// an A4 page): soft, but there at once when you scroll back, while the
// sharp render catches up. These stand-ins have their own budget, about
// 15 pages: the ones you're likely to flip back to.
const pdfLowDPI = 72

var pdfLowBudget = 32 << 20 // a var so tests can shrink it

// pdfStale is how many frames after leaving the screen a page counts as
// scrolled past: its pending render is skipped, and it may be evicted.
const pdfStale = 30

// pdfRender runs one page render at a time, so the newest visible page
// isn't stuck behind renders of pages already scrolled past.
var pdfRender sync.Mutex

// wantPDF asks for page key at a resolution suiting px-per-pt scale.
func (c *Canvas) wantPDF(key pdfKey, scale float32) {
	want := dpiSteps[len(dpiSteps)-1]
	for _, d := range dpiSteps {
		if float32(d) >= scale*72*0.9 {
			want = d
			break
		}
	}
	pdfs.Lock()
	e := pdfs.m[key]
	if e == nil {
		e = &pdfEntry{}
		pdfs.m[key] = e
	}
	e.lastUsed = c.shared
	start := !e.failed && e.dpi < want && e.pending < want
	if start {
		e.pending = want
	}
	pdfs.Unlock()
	if start {
		go renderPDF(key, want, c.Wake, false)
	}
}

// renderPDF renders key at dpi. Unless force is set, it gives up if the
// page has left the screen while the render waited its turn.
func renderPDF(key pdfKey, dpi int, wake func(), force bool) {
	pdfRender.Lock()
	defer pdfRender.Unlock()
	if !force {
		pdfs.Lock()
		e := pdfs.m[key]
		stale := e == nil || framesSince(sharedFrame.Load(), e.lastUsed) > pdfStale
		if stale && e != nil && e.pending == dpi {
			e.pending = 0 // asked for again when it's back on screen
		}
		pdfs.Unlock()
		if stale {
			return
		}
	}
	img, err := pdf.Render(key.path, key.page, dpi)
	if err == nil {
		inkOnClear(img)
	}
	pdfs.Lock()
	if e := pdfs.m[key]; e != nil {
		if err != nil {
			e.failed = true
		} else if dpi >= e.dpi || e.low {
			e.img, e.pix, e.dpi = paint.NewImageOp(img), img, dpi
			e.low, e.shrinking = false, false
		}
		if e.pending == dpi {
			e.pending = 0
		}
		e.gen++
	}
	pdfs.Unlock()
	if wake != nil {
		wake()
	}
}

// RenderPDFNow renders synchronously (for PNG export).
func RenderPDFNow(path string, page, dpi int) {
	key := pdfKey{path, page}
	pdfs.Lock()
	e := pdfs.m[key]
	if e == nil {
		e = &pdfEntry{}
		pdfs.m[key] = e
	}
	have := e.dpi
	pdfs.Unlock()
	if have < dpi {
		renderPDF(key, dpi, nil, true)
	}
}

// syncPDFs runs each frame: it requests renders for visible PDF pages,
// refreshes pages whose render finished, and evicts old ones.
func (c *Canvas) syncPDFs(visible []*document.Page) {
	shown := map[pdfKey]bool{}
	for _, p := range visible {
		if b := p.Background; b.Type == "pdf" && b.PDFPath != "" {
			key := pdfKey{b.PDFPath, b.PDFPage}
			c.wantPDF(key, c.scale)
			shown[key] = true
		}
	}
	if c.pdfSeen == nil {
		c.pdfSeen = map[pdfKey]int{}
	}
	pdfs.Lock()
	if len(shown) > 0 {
		pdfs.shown[weak.Make(c)] = shown
	} else {
		delete(pdfs.shown, weak.Make(c))
	}
	finished := map[pdfKey]bool{}
	for k, e := range pdfs.m {
		if e.gen != c.pdfSeen[k] {
			c.pdfSeen[k] = e.gen
			finished[k] = true
		}
	}
	jobs, dropped := evictPDFs(c.shared)
	pdfs.Unlock()
	if len(jobs) > 0 {
		go shrinkPDFs(jobs, c.Wake)
	} else if dropped {
		releaseMemory()
	}
	if len(finished) == 0 {
		return
	}
	for _, p := range c.Doc.Pages {
		if b := p.Background; b.Type == "pdf" && finished[pdfKey{b.PDFPath, b.PDFPage}] {
			p.Touch() // re-record with the new image
		}
	}
}

// drawPDFBackground paints the page's PDF (white until it's rendered).
func drawPDFBackground(ops *op.Ops, p *document.Page) {
	b := p.Background
	pdfs.Lock()
	e := pdfs.m[pdfKey{b.PDFPath, b.PDFPage}]
	var img paint.ImageOp
	var failed bool
	if e != nil {
		img, failed = e.img, e.failed
	}
	pdfs.Unlock()
	if failed {
		drawPDFMissing(ops, b.PDFPath)
		return
	}
	sz := img.Size()
	if sz.X == 0 {
		return // still rendering
	}
	drawPDFImage(ops, p, img, sz)
}

// drawPDFMissing shows the "PDF not found" notice in place of a prefix.
func drawPDFMissing(ops *op.Ops, path string) {
	msg := &document.RawElement{Name: "text"}
	msg.SetAttr("size", "11")
	msg.SetAttr("x", "24")
	msg.SetAttr("y", "24")
	msg.SetAttr("color", document.ColorString(color.NRGBA{0xc0, 0x30, 0x30, 0xff}))
	msg.SetText("PDF not found: " + filepath.Base(path))
	DrawText(ops, msg)
}

// drawPDFImage paints a rendered PDF page image at the page's PDF geometry:
// its native width centred between the note margins.
func drawPDFImage(ops *op.Ops, p *document.Page, img paint.ImageOp, sz image.Point) {
	b := p.Background
	pdfW := b.PDFNativeWidth(p.Width)
	left := b.PDFLeftMargin(p.Width)
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(pdfW/float32(sz.X), p.Height/float32(sz.Y))).Offset(f32.Pt(left, 0))).Push(ops).Pop()
	img.Filter = paint.FilterLinear
	img.Add(ops)
	paint.PaintOp{}.Add(ops)
}

// pdfImageFor returns a rendered PDF page image for the floating snapshot:
// the shared cache's copy when it exists, else a synchronous render at dpi
// (PDFium is in-process; pip only renders on pin and on page-version
// changes). ok is false when the PDF cannot be rendered (missing file).
func pdfImageFor(b document.Background, dpi int) (img paint.ImageOp, sz image.Point, ok bool) {
	if b.PDFPath == "" || b.Type != "pdf" {
		return paint.ImageOp{}, image.Point{}, false
	}
	key := pdfKey{b.PDFPath, b.PDFPage}
	pdfs.Lock()
	e := pdfs.m[key]
	var failed bool
	var edpi int
	if e != nil {
		img, failed, edpi = e.img, e.failed, e.dpi
	}
	good := img.Size().X > 0 && !failed && (e == nil || e.dpi > 0)
	pdfs.Unlock()
	// Plan 90 diagnostic (XYNOTE_DIAG=1 only): which branch the pip PDF
	// image took, and what the cache held.
	if wheelDiag {
		fmt.Fprintf(os.Stderr, "xynote-pip-pdf path=%s cached=%v size=%v dpi=%d failed=%v askedDpi=%d\n",
			map[bool]string{true: "cache", false: "render"}[good], e != nil, img.Size(), edpi, failed, dpi)
	}
	if good {
		return img, img.Size(), true
	}
	if failed {
		return paint.ImageOp{}, image.Point{}, false
	}
	pix, err := pdf.Render(b.PDFPath, b.PDFPage, dpi)
	if err != nil {
		return paint.ImageOp{}, image.Point{}, false
	}
	inkOnClear(pix)
	if wheelDiag {
		fmt.Fprintf(os.Stderr, "xynote-pip-pdf rendered size=%v\n", pix.Bounds().Size())
	}
	return paint.NewImageOp(pix), pix.Bounds().Size(), true
}

// shrinkJob makes the stand-in for a page pushed out of pdfBudget.
type shrinkJob struct {
	key pdfKey
	src *image.RGBA
	dpi int
	gen int // the entry's gen when queued: a newer render wins
}

// evictPDFs keeps sharp pages within pdfBudget, least recently seen first,
// never touching ones on screen or being rendered. Each pushed-out page
// is queued to shrink to a stand-in, and stand-ins beyond pdfLowBudget are
// dropped. pdfs must be locked. dropped reports whether any memory went.
func evictPDFs(now uint64) (jobs []shrinkJob, dropped bool) {
	bytes := func(e *pdfEntry) int { sz := e.img.Size(); return sz.X * sz.Y * 4 }
	onScreen := map[pdfKey]bool{}
	for c, keys := range pdfs.shown {
		if c.Value() == nil {
			delete(pdfs.shown, c)
			continue
		}
		for k := range keys {
			onScreen[k] = true
		}
	}
	stale := func(k pdfKey, e *pdfEntry) bool {
		return !onScreen[k] && e.pending == 0 && !e.shrinking && framesSince(now, e.lastUsed) > pdfStale
	}
	// Sharp pages: shrink the oldest until they fit.
	total := 0
	for _, e := range pdfs.m {
		if !e.low && !e.shrinking {
			total += bytes(e)
		}
	}
	for total > pdfBudget {
		var old *pdfEntry
		var oldK pdfKey
		for k, e := range pdfs.m {
			if !e.low && e.img.Size().X > 0 && stale(k, e) && (old == nil || e.lastUsed < old.lastUsed) {
				oldK, old = k, e
			}
		}
		if old == nil {
			break
		}
		total -= bytes(old)
		if old.dpi <= pdfLowDPI || old.pix == nil {
			old.low = true // already small enough to be its own stand-in
			continue
		}
		old.shrinking = true
		jobs = append(jobs, shrinkJob{oldK, old.pix, old.dpi, old.gen})
	}
	// Stand-ins: drop the oldest beyond their budget.
	low := 0
	for _, e := range pdfs.m {
		if e.low {
			low += bytes(e)
		}
	}
	for low > pdfLowBudget {
		var old *pdfEntry
		var oldK pdfKey
		for k, e := range pdfs.m {
			if e.low && stale(k, e) && (old == nil || e.lastUsed < old.lastUsed) {
				oldK, old = k, e
			}
		}
		if old == nil {
			break
		}
		low -= bytes(old)
		delete(pdfs.m, oldK)
		dropped = true
	}
	// Entries that never rendered (failed, or skipped as stale) hold no
	// pixels; drop the old ones so the map doesn't grow with every page.
	for k, e := range pdfs.m {
		if e.img.Size().X == 0 && !e.failed && stale(k, e) {
			delete(pdfs.m, k)
		}
	}
	return jobs, dropped
}

// shrinkPDFs turns pushed-out pages into stand-ins, off the UI goroutine,
// then lets the sharp pictures go.
func shrinkPDFs(jobs []shrinkJob, wake func()) {
	for _, j := range jobs {
		b := j.src.Bounds()
		k := float64(pdfLowDPI) / float64(j.dpi)
		dst := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(b.Dx())*k+0.5)), max(1, int(float64(b.Dy())*k+0.5))))
		xdraw.BiLinear.Scale(dst, dst.Bounds(), j.src, b, xdraw.Src, nil) // widens to a tent filter when shrinking
		pdfs.Lock()
		if e := pdfs.m[j.key]; e != nil && e.shrinking && e.gen == j.gen {
			e.img, e.pix, e.dpi = paint.NewImageOp(dst), dst, pdfLowDPI
			e.low, e.shrinking = true, false
			e.gen++ // canvases re-record the page with the stand-in
		}
		pdfs.Unlock()
	}
	releaseMemory()
	if wake != nil {
		wake()
	}
}

// pdfEvicted reports whether p has a PDF background whose sharp picture
// is no longer cached (gone, or down to its stand-in).
func pdfEvicted(p *document.Page) bool {
	b := p.Background
	if b.Type != "pdf" || b.PDFPath == "" {
		return false
	}
	pdfs.Lock()
	defer pdfs.Unlock()
	e := pdfs.m[pdfKey{b.PDFPath, b.PDFPage}]
	return e == nil || e.img.Size().X == 0 || e.low
}

// releaseMemory hands freed page pictures back to the system once they
// stop coming (or every releaseMax, if they don't). Without it Go keeps the
// freed memory around, and macOS counts it against dot!. It is a full
// garbage collection, so not while scrolling through a PDF.
func releaseMemory() {
	lastFreed.Store(time.Now().UnixNano())
	if !releasing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		for start := time.Now(); time.Since(start) < releaseMax; {
			time.Sleep(time.Second)
			if time.Since(time.Unix(0, lastFreed.Load())) >= releaseAfter {
				break
			}
		}
		debug.FreeOSMemory()
		releasing.Store(false)
	}()
}

const (
	releaseAfter = 3 * time.Second
	releaseMax   = 15 * time.Second
)

var (
	releasing atomic.Bool
	lastFreed atomic.Int64 // when memory was last let go of, Unix ns
)

// inkOnClear turns a rendered PDF page (opaque, on white) into its ink on
// a clear background: each pixel keeps only how much darker than white it
// is. Over white paper it looks exactly as before; over a highlight the
// printing stays dark, like a highlighter on paper (a multiply blend),
// instead of being washed over. One pass when the page is rendered.
//
// The GPU mixes colours in linear light (the image is sRGB), so the
// split is worked out there: in linear terms the pixel is c = c' + (1-a),
// so a = 1 - min(c) and c' = c - min(c), and c' is stored sRGB-encoded.
// Done on the sRGB numbers instead, greys and the soft edges of letters
// come out paler.
func inkOnClear(img *image.RGBA) {
	lin, enc := srgbTables()
	px := img.Pix
	for i := 0; i+3 < len(px); i += 4 {
		r, g, b := lin[px[i]], lin[px[i+1]], lin[px[i+2]]
		m := min(r, g, b) // the white in this pixel
		// Alpha is kept in 8 bits: round it up (letting through no more
		// white than the pixel has), then the colour carries the rest, so
		// dark tones stay exact.
		a := ((linOne-m)*255 + linOne - 1) / linOne
		w := linOne - a*linOne/255
		px[i], px[i+1], px[i+2], px[i+3] = enc[sub0(r, w)], enc[sub0(g, w)], enc[sub0(b, w)], uint8(a)
	}
}

func sub0(a, b uint32) uint32 {
	if a < b {
		return 0
	}
	return a - b
}

// linOne is linear 1.0 in srgbTables' fixed point.
const linOne = 1 << 16

var srgbOnce sync.Once
var srgbLin [256]uint32       // sRGB byte -> linear, 0..linOne
var srgbEnc [linOne + 1]uint8 // linear -> sRGB byte

func srgbTables() (*[256]uint32, *[linOne + 1]uint8) {
	srgbOnce.Do(func() {
		for i := range srgbLin {
			c := float64(i) / 255
			if c <= 0.04045 {
				c /= 12.92
			} else {
				c = math.Pow((c+0.055)/1.055, 2.4)
			}
			srgbLin[i] = uint32(math.Round(c * linOne))
		}
		for i := range srgbEnc {
			c := float64(i) / linOne
			if c <= 0.0031308 {
				c *= 12.92
			} else {
				c = 1.055*math.Pow(c, 1/2.4) - 0.055
			}
			srgbEnc[i] = uint8(math.Round(c * 255))
		}
	})
	return &srgbLin, &srgbEnc
}
