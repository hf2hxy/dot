package ui

import (
	"dot/internal/canvas"
	"dot/internal/document"
)

// Which PDFs a window shows, so their memory can be given back once none
// does (see canvas.UsePDFs). A notebook left for Home counts as not shown.

// pdfShown is what an App last reported: enough to notice a change
// without walking the pages every frame.
type pdfShown struct {
	doc   *document.Document
	pages int
	home  bool
}

// reportPDFs tells the canvas package which PDFs this window (both sides
// of a split view) shows, when that may have changed.
func (a *App) reportPDFs() {
	sides := []*App{a}
	if a.pane != nil {
		sides = append(sides, a.pane)
	}
	changed := len(sides) != a.pdfSides
	for _, s := range sides {
		now := pdfShown{s.doc, 0, s.home}
		if s.doc != nil {
			now.pages = len(s.doc.Pages)
		}
		if now != s.pdfLast {
			if now.home && !s.pdfLast.home {
				s.cv.DropCaches() // its pages are out of sight
			}
			s.pdfLast, changed = now, true
		}
	}
	if !changed {
		return
	}
	a.pdfSides = len(sides)
	paths := map[string]bool{}
	for _, s := range sides {
		if s.home || s.doc == nil {
			continue
		}
		for _, p := range s.doc.Pages {
			if b := p.Background; b.Type == "pdf" && b.PDFPath != "" {
				paths[b.PDFPath] = true
			}
		}
	}
	canvas.UsePDFs(a.w, paths)
}
