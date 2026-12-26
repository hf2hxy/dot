package ui

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/widget/material"

	"dot/internal/document"
)

// Plan 95: a copy/cut in one App (one split pane or window) is pasted by
// another App, and each paste keeps the receiving App's ink sequence in sync.
func TestSharedInkAcrossApps95(t *testing.T) {
	sharedInk.mu.Lock()
	sharedInk.items, sharedInk.seq = nil, 0
	sharedInk.mu.Unlock()

	th := material.NewTheme()
	a, b := splitSide(th), splitSide(th)
	stroke := func() *document.Stroke {
		return &document.Stroke{Width: 2, Points: []f32.Point{{10, 10}, {40, 40}}}
	}

	a.doc.Pages[0].TopLayer().Items = append(a.doc.Pages[0].TopLayer().Items, stroke())
	a.cv.SelectAll()
	a.noteCopy(false)
	if a.copiedInkSeq == 0 {
		t.Fatal("noteCopy did not publish to the shared ink clipboard")
	}

	b.paste()
	if got := len(b.doc.Pages[0].TopLayer().Items); got != 1 {
		t.Fatalf("second App pasted %d items, want 1", got)
	}
	if b.copiedInkSeq != a.copiedInkSeq {
		t.Fatalf("receiving App's ink seq %d != source %d", b.copiedInkSeq, a.copiedInkSeq)
	}
	// A second paste in the receiving App still finds the ink.
	b.paste()
	if got := len(b.doc.Pages[0].TopLayer().Items); got != 2 {
		t.Fatalf("second paste in receiving App gave %d items, want 2", got)
	}

	// Cut in the source App publishes newer ink and removes it from the source.
	a.cv.SelectAll()
	a.noteCopy(true)
	if got := len(a.doc.Pages[0].TopLayer().Items); got != 0 {
		t.Fatalf("Cut left %d items in the source App", got)
	}
	b.paste()
	if got := len(b.doc.Pages[0].TopLayer().Items); got != 3 {
		t.Fatalf("paste of cut ink gave %d items, want 3", got)
	}
}
