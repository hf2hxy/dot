package ui

import (
	"sync"

	"dot/internal/clipboard"
	"dot/internal/document"
)

// sharedInk is the in-process ink clipboard, shared by every App instance
// (Home note switches, split panes, extra windows). A copy is kept as a slice
// of document.Item pointers already owned by the source document; paste always
// clones them through document.Transformed before adding them to another page.
type inkClip struct {
	mu    sync.Mutex
	items []document.Item
	seq   uint64
}

var sharedInk = &inkClip{}

func (k *inkClip) set(items []document.Item) uint64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.items = append([]document.Item(nil), items...)
	k.seq++
	return k.seq
}

func (k *inkClip) takeNewer(seen uint64) ([]document.Item, uint64, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.seq <= seen || len(k.items) == 0 {
		return nil, k.seq, false
	}
	return append([]document.Item(nil), k.items...), k.seq, true
}

func (k *inkClip) get() ([]document.Item, uint64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]document.Item(nil), k.items...), k.seq
}

// noteCopy runs Copy or Cut on the canvas and publishes the ink to the shared
// clipboard. Kept in one place so the shortcut, Edit menu and selection bar
// buttons all record the same system-clipboard mark and ink sequence.
func (a *App) noteCopy(cut bool) {
	if cut {
		a.cv.Cut()
	} else {
		a.cv.Copy()
	}
	a.copyMark = clipboard.ChangeCount()
	if items := a.cv.ClipboardItems(); len(items) > 0 {
		a.copiedInkSeq = sharedInk.set(items)
	}
}

func (a *App) pasteInk(items []document.Item, seq uint64) {
	a.copiedInkSeq = seq
	a.copyMark = clipboard.ChangeCount()
	a.cv.SetClipboard(items)
	a.cv.PasteAt()
}
