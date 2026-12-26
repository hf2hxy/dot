package canvas

import (
	"image"
	"image/draw"
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"

	"dot/internal/document"
)

// When pages are small on screen (zoomed out over a long notebook), each
// is drawn from a cached picture instead of re-drawing every stroke every
// frame. Pictures are rendered on a background goroutine at a few fixed
// widths; a page being edited is drawn as vectors until its picture is
// refreshed (after the edits pause).

const (
	rasterBelow = 0.5                    // px per pt: smaller pages use pictures
	rasterPause = 300 * time.Millisecond // wait for edits to settle
)

var rasterWidths = []int{96, 192, 384}

type pageBitmap struct {
	img       paint.ImageOp
	size      image.Point
	ver       uint64 // page version the picture shows
	w         int
	pending   bool
	seenVer   uint64
	changedAt time.Time
	lastUsed  uint64
}

type rasterJob struct {
	key  *document.Page
	snap *document.Page
	ver  uint64
	w    int
}

var raster = struct {
	sync.Mutex
	m    map[*document.Page]*pageBitmap
	jobs chan rasterJob
	wake func()
}{m: map[*document.Page]*pageBitmap{}}

func rasterWorker() {
	var win *headless.Window
	var size image.Point
	sh := text.NewShaper(text.WithCollection(collection()))
	render := func(job rasterJob) (*image.RGBA, image.Point) {
		p := job.snap
		s := float32(job.w) / p.Width
		h := int(p.Height*s + 0.5)
		if win == nil || size != image.Pt(job.w, h) {
			if win != nil {
				win.Release()
				win = nil
			}
			w, err := headless.NewWindow(job.w, h)
			if err != nil {
				return nil, image.Point{}
			}
			win, size = w, image.Pt(job.w, h)
		}
		var ops op.Ops
		t := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(s, s))).Push(&ops)
		DrawPageLOD(&ops, p, nil, sh, 0.8/s)
		t.Pop()
		if win.Frame(&ops) != nil {
			return nil, image.Point{}
		}
		img := image.NewRGBA(image.Rectangle{Max: size})
		if win.Screenshot(img) != nil {
			return nil, image.Point{}
		}
		out := image.NewRGBA(img.Bounds())
		draw.Draw(out, out.Bounds(), img, image.Point{}, draw.Src)
		return out, size
	}
	for job := range raster.jobs {
		img, sz := render(job)
		raster.Lock()
		if e := raster.m[job.key]; e != nil {
			e.pending = false // also on failure, so it can be retried
			if img != nil {
				e.img, e.size, e.ver, e.w = paint.NewImageOp(img), sz, job.ver, job.w
			}
		}
		wake := raster.wake
		raster.Unlock()
		if wake != nil {
			wake()
		}
	}
}

// pageRaster returns a picture of p good for scale (px/pt), requesting
// one if needed. ok is false when the caller should draw vectors.
func (c *Canvas) pageRaster(p *document.Page, scale float32) (paint.ImageOp, image.Point, bool, time.Time) {
	need := int(p.Width * scale)
	w := rasterWidths[len(rasterWidths)-1]
	for _, rw := range rasterWidths {
		if rw >= need {
			w = rw
			break
		}
	}
	raster.Lock()
	defer raster.Unlock()
	if raster.jobs == nil {
		raster.jobs = make(chan rasterJob, 256)
		go rasterWorker()
	}
	raster.wake = c.Wake
	e := raster.m[p]
	if e == nil {
		e = &pageBitmap{seenVer: p.Version}
		raster.m[p] = e
	}
	e.lastUsed = c.shared
	if e.seenVer != p.Version {
		e.seenVer, e.changedAt = p.Version, c.now
	}
	fresh := e.ver == p.Version && e.size.X > 0 && e.w >= w
	if !fresh && !e.pending && c.now.Sub(e.changedAt) >= rasterPause {
		e.pending = true
		raster.jobs <- rasterJob{key: p, snap: p.Snapshot(), ver: p.Version, w: w}
	}
	return e.img, e.size, fresh, e.changedAt.Add(rasterPause)
}

// evictRasters drops pictures not shown for a while.
func (c *Canvas) evictRasters() {
	raster.Lock()
	for p, e := range raster.m {
		if framesSince(c.shared, e.lastUsed) > cacheKeep && !e.pending {
			delete(raster.m, p)
		}
	}
	raster.Unlock()
}

func resetRasters() {
	raster.Lock()
	for p, e := range raster.m {
		if !e.pending {
			delete(raster.m, p)
		}
	}
	raster.Unlock()
}

// ---- plan 78: floating snapshot of a page area ----

// pipShot is one floating window's picture: the page area r (item
// coordinates) rendered at pxPerPt px per pt. The worker re-renders it
// whenever the page's version moves (or the area changes on pinning).
type pipShot struct {
	key    *document.Page // the page the area belongs to; nil = no shot
	rect   document.Rect
	ver    uint64
	pxPer  float32
	img    paint.ImageOp
	size   image.Point // picture pixel size
	ready  bool
	queued bool // a job for this key is in flight
	gen    uint64
}

// pipJob is a request to render one area of a page.
type pipJob struct {
	key   *document.Page
	snap  *document.Page
	rect  document.Rect
	ver   uint64
	pxPer float32
	gen   uint64
}

var pips = struct {
	sync.Mutex
	shot pipShot
	job  chan pipJob
	wake func()
}{}

func pipWorker() {
	var win *headless.Window
	var size image.Point
	sh := text.NewShaper(text.WithCollection(collection()))
	for job := range pips.job {
		img, sz := pipRender(&win, &size, sh, job)
		pips.Lock()
		if pips.shot.key == job.key && pips.shot.rect == job.rect && job.gen >= pips.shot.gen {
			pips.shot.queued = false
			if img != nil {
				pips.shot.img, pips.shot.size, pips.shot.ver = paint.NewImageOp(img), sz, job.ver
				pips.shot.ready = true
			}
		}
		wake := pips.wake
		pips.Unlock()
		if wake != nil {
			wake()
		}
	}
}

// pipDrawPage draws p for a floating snapshot: the background (paper,
// ruling, printed PDF, picture background) at its own place, then the
// page's items with the PDFLeftMargin shift (plan 85) — like the canvas's
// drawPageVisible does for the ink. No eye-comfort veil: the snapshot is
// the page as printed/drawn.
func pipDrawPage(ops *op.Ops, p *document.Page, sh *text.Shaper, minSeg float32, dpi int) {
	pipdraw(ops, p, sh, minSeg, dpi)
}

func pipdraw(ops *op.Ops, p *document.Page, sh *text.Shaper, minSeg float32, dpi int) {
	// Background exactly as DrawPageLOD would: highlights under it, the
	// paper/PDF/picture, highlights over it.
	under, over := p.SplitHighlights(nil)
	draw := func(items []document.Item) {
		for _, it := range items {
			drawItem(ops, it, sh, minSeg, nil)
		}
	}
	if p.Background.Type == "pdf" {
		// Plan 90: a PDF page's printing is not an item — it is a rendered
		// page image in the shared pdfs cache, requested only by the canvas's
		// syncPDFs. The snapshot is rendered off that path, so the cache may
		// be empty and drawPDFBackground would leave bare white paper. Paint
		// the background (paper/under-highlights/ruling), then the PDF image
		// itself, synchronously, when the cache has nothing usable.
		DrawBackgroundUnder(ops, p, func(ops *op.Ops) { draw(under) })
		if pix, sz, ok := pipPDFImage(p, dpi); ok {
			drawPDFImage(ops, p, pix, sz)
		}
	} else {
		DrawBackgroundUnder(ops, p, func(ops *op.Ops) { draw(under) })
	}
	cl := pushBox(ops, 0, 0, p.Width, p.Height)
	left := p.Background.PDFLeftMargin(p.Width)
	tr := op.Affine(f32.AffineId().Offset(f32.Pt(left, 0))).Push(ops)
	draw(over)
	tr.Pop()
	cl.Pop()
}

// pipPDFImage returns the PDF page image for a floating snapshot: the
// shared cache's copy when the canvas already rendered it, otherwise a
// synchronous render at dpi. The dpi is chosen from the snapshot's own
// pixels-per-pt so the crop is sharp (cache copy preferred; a 3 px/pt
// snapshot wants ~216 dpi).
func pipPDFImage(p *document.Page, dpi int) (paint.ImageOp, image.Point, bool) {
	return pdfImageFor(p.Background, dpi)
}

// pipRender draws the whole page (paper, ruling, PDF print, ink, text,
// pictures) at job.pxPer px per pt into a window sized to the area, with
// the area's top-left at the window's origin.
func pipRender(win **headless.Window, size *image.Point, sh *text.Shaper, job pipJob) (*image.RGBA, image.Point) {
	p := job.snap
	r := job.rect
	w := int((r.Max.X-r.Min.X)*job.pxPer + 0.5)
	h := int((r.Max.Y-r.Min.Y)*job.pxPer + 0.5)
	if w < 1 || h < 1 || w > 4096 || h > 4096 {
		return nil, image.Point{}
	}
	if *win == nil || *size != image.Pt(w, h) {
		if *win != nil {
			(*win).Release()
			*win = nil
		}
		nw, err := headless.NewWindow(w, h)
		if err != nil {
			return nil, image.Point{}
		}
		*win, *size = nw, image.Pt(w, h)
	}
	var ops op.Ops
	// Render the page at pxPer px/pt, shifted so the area's top-left sits at
	// the window's origin; the window size clips the rest.
	//
	// Two pushes, not one composed affine: Gio composes nested transforms as
	// parent*child, so a Scale().Offset() folded into one op offsets the
	// page by (r.Min * s) px instead of r.Min pt and the picture falls off
	// the window. Scale outside, offset (in page pt) inside puts page point
	// (r.Min) at (0,0).
	s := job.pxPer
	sc := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(s, s))).Push(&ops)
	off := op.Affine(f32.AffineId().Offset(f32.Pt(-r.Min.X, -r.Min.Y))).Push(&ops)
	// Plan 90: a PDF page's printing is not an item — it is a rendered page
	// image in the shared pdfs cache, requested only by the canvas's
	// syncPDFs. The snapshot is rendered off that path, so the cache may be
	// empty and drawPDFBackground would leave bare white paper. Pass a
	// representative dpi so pipDrawPage can render synchronously if needed.
	dpi := int(72 * s)
	pipDrawPage(&ops, p, sh, 0.5/s, dpi)
	off.Pop()
	sc.Pop()
	if (*win).Frame(&ops) != nil {
		return nil, image.Point{}
	}
	img := image.NewRGBA(image.Rectangle{Max: image.Pt(w, h)})
	if (*win).Screenshot(img) != nil {
		return nil, image.Point{}
	}
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, image.Point{}, draw.Src)
	return out, image.Pt(w, h)
}

// PipImage returns the picture of the area r on page p for a floating
// window (plan 78), pxPer px per pt. It re-renders lazily when p.Version
// (or the area) changes; a nil ImageOp means "not ready yet" — c.Wake is
// called when it is.
func (c *Canvas) PipImage(p *document.Page, r document.Rect, pxPer float32) (paint.ImageOp, image.Point, bool) {
	pips.Lock()
	defer pips.Unlock()
	if pips.job == nil {
		pips.job = make(chan pipJob, 16)
		go pipWorker()
	}
	pips.wake = c.Wake
	sh := &pips.shot
	same := sh.key == p && sh.rect == r && sh.pxPer == pxPer
	if !same {
		*sh = pipShot{key: p, rect: r, pxPer: pxPer, gen: sh.gen + 1}
	}
	fresh := sh.key == p && sh.rect == r && sh.pxPer == pxPer && sh.ready && sh.ver == p.Version
	if !fresh && !sh.queued {
		sh.queued = true
		pips.job <- pipJob{key: p, snap: p.Snapshot(), rect: r, ver: p.Version, pxPer: pxPer, gen: sh.gen}
	}
	if !sh.ready {
		return paint.ImageOp{}, image.Point{}, false
	}
	return sh.img, sh.size, true
}

// DropPip forgets the snapshot (the window was closed or the notebook
// changed), so the next one starts clean.
func DropPip() {
	pips.Lock()
	pips.shot = pipShot{}
	pips.Unlock()
}
