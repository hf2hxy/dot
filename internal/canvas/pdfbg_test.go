package canvas

import (
	"image"
	"testing"
	"weak"

	"gioui.org/op/paint"
)

// rendered is a cached PDF page of w×h pixels at dpi.
func rendered(w, h, dpi int, lastUsed uint64) *pdfEntry {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	return &pdfEntry{img: paint.NewImageOp(img), pix: img, dpi: dpi, lastUsed: lastUsed}
}

func withPDFs(t *testing.T, m map[pdfKey]*pdfEntry) {
	t.Helper()
	pdfs.Lock()
	saved := pdfs.m
	pdfs.m = m
	pdfs.Unlock()
	b, lb := pdfBudget, pdfLowBudget
	t.Cleanup(func() {
		pdfs.Lock()
		pdfs.m = saved
		pdfs.Unlock()
		pdfBudget, pdfLowBudget = b, lb
	})
}

// Sharp pages past the budget shrink to stand-ins, least recently seen
// first; pages on screen or rendering are left alone.
func TestEvictPDFsShrinksOldest(t *testing.T) {
	const now = 1000
	withPDFs(t, map[pdfKey]*pdfEntry{
		{"a", 0}: rendered(400, 400, 288, 100), // seen longest ago: shrinks first
		{"a", 1}: rendered(400, 400, 288, 200), // next
		{"a", 2}: rendered(400, 400, 288, 300), // kept: fits once 0 and 1 go
		{"a", 3}: rendered(400, 400, 288, now), // on screen
		{"a", 4}: {lastUsed: 100},              // never rendered: dropped
	})
	pdfBudget = 3 * 400 * 400 * 4 // five sharp pages: two must go
	busy := rendered(400, 400, 288, 50)
	busy.pending = 288 // rendering: kept as is
	pdfs.m[pdfKey{"a", 5}] = busy

	pdfs.Lock()
	jobs, _ := evictPDFs(now)
	pdfs.Unlock()
	var shrunk []int
	for _, j := range jobs {
		shrunk = append(shrunk, j.key.page)
	}
	if len(shrunk) != 2 || shrunk[0] != 0 || shrunk[1] != 1 {
		t.Fatalf("shrinking pages %v, want [0 1]", shrunk)
	}
	if pdfs.m[pdfKey{"a", 4}] != nil {
		t.Error("never-rendered page kept")
	}

	shrinkPDFs(jobs, nil)
	for _, i := range []int{0, 1} {
		e := pdfs.m[pdfKey{"a", i}]
		if e == nil || !e.low || e.dpi != pdfLowDPI || e.img.Size() != image.Pt(100, 100) {
			t.Fatalf("page %d: want a 100×100 stand-in at %d dpi, got %+v", i, pdfLowDPI, e)
		}
	}
	for _, i := range []int{2, 3, 5} {
		if e := pdfs.m[pdfKey{"a", i}]; e == nil || e.low {
			t.Errorf("page %d shrunk, want kept sharp", i)
		}
	}
}

// Stand-ins beyond their own budget are dropped, oldest first.
func TestEvictPDFsDropsOldStandIns(t *testing.T) {
	const now = 1000
	low := func(lastUsed uint64) *pdfEntry {
		e := rendered(100, 100, pdfLowDPI, lastUsed)
		e.low = true
		return e
	}
	withPDFs(t, map[pdfKey]*pdfEntry{
		{"a", 0}: low(100),
		{"a", 1}: low(200),
		{"a", 2}: low(now), // on screen
	})
	pdfLowBudget = 2 * 100 * 100 * 4
	pdfs.Lock()
	_, dropped := evictPDFs(now)
	pdfs.Unlock()
	if !dropped || pdfs.m[pdfKey{"a", 0}] != nil || pdfs.m[pdfKey{"a", 1}] == nil || pdfs.m[pdfKey{"a", 2}] == nil {
		t.Fatalf("want only the oldest stand-in dropped, have %v", pdfs.m)
	}
}

// A sharp render that lands while a page is being shrunk wins.
func TestShrinkLosesToNewerRender(t *testing.T) {
	const now = 1000
	withPDFs(t, map[pdfKey]*pdfEntry{{"a", 0}: rendered(400, 400, 288, 100)})
	pdfBudget = 1
	pdfs.Lock()
	jobs, _ := evictPDFs(now)
	e := pdfs.m[pdfKey{"a", 0}]
	fresh := image.NewRGBA(image.Rect(0, 0, 400, 400))
	e.img, e.pix, e.low, e.shrinking = paint.NewImageOp(fresh), fresh, false, false // as renderPDF does
	e.gen++
	pdfs.Unlock()
	shrinkPDFs(jobs, nil)
	if e.low || e.img.Size() != image.Pt(400, 400) {
		t.Fatal("stale shrink replaced a newer sharp render")
	}
}

// A page another window still has on screen stays sharp, however long ago
// that window last drew.
func TestEvictPDFsKeepsOtherWindowsPages(t *testing.T) {
	const now = 1000
	withPDFs(t, map[pdfKey]*pdfEntry{
		{"a", 0}: rendered(400, 400, 288, 100),
		{"a", 1}: rendered(400, 400, 288, 200),
	})
	other := &Canvas{}
	pdfs.shown[weak.Make(other)] = map[pdfKey]bool{{"a", 0}: true}
	pdfBudget = 1
	pdfs.Lock()
	jobs, _ := evictPDFs(now)
	pdfs.Unlock()
	if len(jobs) != 1 || jobs[0].key.page != 1 {
		t.Fatalf("shrinking %v, want only page 1", jobs)
	}
	other.DropCaches() // it went Home
	pdfs.Lock()
	jobs, _ = evictPDFs(now)
	pdfs.Unlock()
	if len(jobs) != 1 || jobs[0].key.page != 0 {
		t.Fatalf("shrinking %v, want page 0", jobs)
	}
}
