package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"dot/internal/document"
	"dot/internal/pdf"
	"dot/internal/stats"
)

// openPDFTouch is openPDF on a tablet: the same, but its notes are looked
// for in the background (a .dott holds the whole PDF, so reading it froze
// the screen for a moment), and nothing pops up to say it opened.
func (a *App) openPDFTouch(path string) {
	if a.doc.Dirty {
		a.saveNow(a.savePath())
	}
	stem := filepath.Join(a.cfg.Dir(), strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	newExt := a.newExt()
	a.loading = filepath.Base(path)
	a.async(func() func() {
		for _, ext := range []string{".dott", ".ink", ".xopp"} {
			d, err := document.OpenFile(stem + ext)
			if err != nil || len(d.Pages) == 0 || d.Pages[0].Background.Type != "pdf" {
				continue
			}
			// A .dott holds its own copy of the PDF; match by name or content.
			if p := d.Pages[0].Background.PDFPath; pdfMatches(p, path) {
				return func() {
					a.loading = ""
					a.setDocument(d, stem+ext)
					a.home = false
				}
			}
		}
		// Never overwrite an unrelated notebook that happens to share the name.
		notes := stem + newExt
		for i := 2; ; i++ {
			if _, err := os.Stat(notes); err != nil {
				break
			}
			notes = fmt.Sprintf("%s %d%s", stem, i, newExt)
		}
		sizes, err := pdf.PageSizes(path)
		var keep string
		if err == nil {
			keep, err = a.keepPDFCopy(path)
		}
		return func() {
			a.loading = ""
			if err != nil {
				a.notify("Couldn't open PDF: " + err.Error())
				return
			}
			a.setDocument(document.NewPDFDocument(keep, sizes), notes)
			stats.Count("pdf.open")
			a.home = false
			a.doSave(false, true) // create the notebook in the save folder right away
		}
	})
}
