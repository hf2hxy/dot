package canvas

import (
	"image"
	"math"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/document"
	inp "dot/internal/input"
)

// In split view two canvases draw every frame and share the PDF page
// cache. The side open longer must not evict the pages the newer side is
// showing because the newer side's own frame count is still small.
func TestSplitViewKeepsOtherSidesPDFPages(t *testing.T) {
	pdfs.Lock()
	saved := pdfs.m
	pdfs.m = map[pdfKey]*pdfEntry{}
	pdfs.Unlock()
	t.Cleanup(func() {
		pdfs.Lock()
		pdfs.m = saved
		pdfs.Unlock()
	})

	// A missing file fails to render at once, leaving an idle entry.
	path := filepath.Join(t.TempDir(), "missing.pdf")
	left := document.New()
	right := document.New()
	right.Pages[0].Background = document.Background{Type: "pdf", PDFPath: path}

	th := material.NewTheme()
	mk := func(doc *document.Document) func() {
		c := New(doc, &document.History{}, inp.NewProvider(), th)
		var r input.Router
		now := time.Now()
		return func() {
			var ops op.Ops
			now = now.Add(16 * time.Millisecond)
			gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: now,
				Constraints: layout.Exact(image.Pt(800, 1200)), Source: r.Source()}
			c.Layout(gtx)
			r.Frame(&ops)
		}
	}
	drawLeft := mk(left)
	for range 300 { // the left side has been open a while
		drawLeft()
	}
	drawRight := mk(right) // split view opens on a PDF
	drawLeft()
	drawRight()
	key := pdfKey{path, 0}
	for range 2000 { // up to 10 s: the PDF engine may be compiling (cold cache)
		pdfs.Lock()
		idle := pdfs.m[key] != nil && pdfs.m[key].pending == 0
		pdfs.Unlock()
		if idle {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Fill the cache past its budget with pages that are never stale, so
	// the shown page is the only one eviction may pick.
	defer func(b int) { pdfBudget = b }(pdfBudget)
	pdfBudget = 1
	pdfs.Lock()
	for i := 1; i <= 3; i++ {
		img := paint.NewImageOp(image.NewRGBA(image.Rect(0, 0, 4, 4)))
		pdfs.m[pdfKey{path, i}] = &pdfEntry{img: img, dpi: 72, lastUsed: math.MaxUint64}
	}
	shown := pdfs.m[key]
	pdfs.Unlock()
	if shown == nil || shown.pending != 0 {
		t.Fatal("PDF render never finished")
	}

	for range 50 {
		drawLeft()
		drawRight()
	}
	pdfs.Lock()
	kept := pdfs.m[key] == shown
	pdfs.Unlock()
	if !kept {
		t.Fatal("the older side evicted the PDF page the newer side is showing")
	}
}
