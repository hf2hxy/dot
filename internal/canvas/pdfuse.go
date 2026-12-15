package canvas

import (
	"sync"
	"time"
	"weak"

	"dot/internal/pdf"
)

// Giving PDF memory back. Each window says which PDFs it shows (UsePDFs);
// a notebook left for Home, or closed, shows none. Once a PDF has been
// out of sight for pdfForget, its page pictures go; once PDFium has been
// idle for pdfIdle with nothing on screen needing what it holds, it shuts
// down. Both come back by themselves when a PDF is shown again.

const (
	pdfForget  = 30 * time.Second
	pdfIdle    = 60 * time.Second
	pdfCleanup = 15 * time.Second // how often to look
)

var pdfUse = struct {
	sync.Mutex
	by      map[any]map[string]bool // owner (a window) -> PDFs it shows
	gone    map[string]time.Time    // PDF -> when it was last shown
	started bool
}{by: map[any]map[string]bool{}, gone: map[string]time.Time{}}

// UsePDFs records the PDFs owner shows now (nil or empty: none, e.g. Home
// or a closed window).
func UsePDFs(owner any, paths map[string]bool) {
	pdfUse.Lock()
	defer pdfUse.Unlock()
	if len(paths) == 0 {
		delete(pdfUse.by, owner)
	} else {
		pdfUse.by[owner] = paths
	}
	if !pdfUse.started {
		pdfUse.started = true
		go func() {
			for range time.Tick(pdfCleanup) {
				trimPDFs(time.Now(), pdfForget, pdfIdle)
			}
		}()
	}
}

// pdfsInUse is every PDF some window shows. pdfUse must be locked.
func pdfsInUse() map[string]bool {
	all := map[string]bool{}
	for _, ps := range pdfUse.by {
		for p := range ps {
			all[p] = true
		}
	}
	return all
}

// trimPDFs drops the pictures of PDFs out of sight for forget, then lets
// PDFium stop if it has been idle for idle. It reports what it freed.
func trimPDFs(now time.Time, forget, idle time.Duration) (dropped int, stopped bool) {
	pdfUse.Lock()
	inUse := pdfsInUse()
	for p := range inUse {
		delete(pdfUse.gone, p)
	}
	pdfs.Lock()
	for k, e := range pdfs.m {
		if inUse[k.path] || e.pending != 0 {
			continue
		}
		left, ok := pdfUse.gone[k.path]
		if !ok {
			pdfUse.gone[k.path] = now
			continue
		}
		if now.Sub(left) >= forget {
			delete(pdfs.m, k)
			dropped++
		}
	}
	for p, left := range pdfUse.gone { // forget PDFs with nothing left to drop
		if now.Sub(left) >= forget && !hasPDF(p) {
			delete(pdfUse.gone, p)
		}
	}
	pdfs.Unlock()
	pdfUse.Unlock()
	hlForget(inUse)
	stopped = pdf.Trim(inUse, idle)
	if dropped > 0 || stopped {
		releaseMemory()
	}
	return dropped, stopped
}

// hasPDF reports whether any picture of path is cached. pdfs must be locked.
func hasPDF(path string) bool {
	for k := range pdfs.m {
		if k.path == path {
			return true
		}
	}
	return false
}

// hlForget drops the letter boxes of PDFs no longer shown.
func hlForget(inUse map[string]bool) {
	hlText.Lock()
	defer hlText.Unlock()
	keep := hlText.order[:0]
	for _, k := range hlText.order {
		if inUse[k.path] {
			keep = append(keep, k)
		} else {
			delete(hlText.m, k)
		}
	}
	hlText.order = keep
}

// DropCaches lets go of the recorded pages (and the page pictures they
// hold) while the notebook is out of sight, e.g. on Home. They are
// recorded again when it is shown.
func (c *Canvas) DropCaches() {
	clear(c.caches)
	pdfs.Lock()
	delete(pdfs.shown, weak.Make(c))
	pdfs.Unlock()
}
