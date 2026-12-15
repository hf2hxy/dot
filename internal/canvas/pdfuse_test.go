package canvas

import (
	"testing"
	"time"
)

func TestTrimPDFsDropsPagesOutOfSight(t *testing.T) {
	pdfs.Lock()
	saved := pdfs.m
	pdfs.m = map[pdfKey]*pdfEntry{
		{"/a.pdf", 0}: {dpi: 144},
		{"/a.pdf", 1}: {dpi: 144},
		{"/b.pdf", 0}: {dpi: 144},
		{"/b.pdf", 1}: {dpi: 144, pending: 216}, // mid-render: kept for now
	}
	pdfs.Unlock()
	defer func() { pdfs.Lock(); pdfs.m = saved; pdfs.Unlock() }()
	owner := new(int)
	UsePDFs(owner, map[string]bool{"/a.pdf": true})
	defer UsePDFs(owner, nil)

	t0 := time.Now()
	if n, _ := trimPDFs(t0, 30*time.Second, time.Hour); n != 0 {
		t.Fatalf("dropped %d at once; should wait", n)
	}
	if n, _ := trimPDFs(t0.Add(10*time.Second), 30*time.Second, time.Hour); n != 0 {
		t.Fatalf("dropped %d before the wait was up", n)
	}
	if n, _ := trimPDFs(t0.Add(31*time.Second), 30*time.Second, time.Hour); n != 1 {
		t.Fatalf("dropped %d, want 1 (b page 0)", n)
	}
	pdfs.Lock()
	_, a0 := pdfs.m[pdfKey{"/a.pdf", 0}]
	_, b1 := pdfs.m[pdfKey{"/b.pdf", 1}]
	pdfs.Unlock()
	if !a0 || !b1 {
		t.Fatal("dropped a page still shown, or one being rendered")
	}

	// Leaving a.pdf (Home): its pages go once the wait is up.
	UsePDFs(owner, nil)
	t1 := t0.Add(40 * time.Second)
	trimPDFs(t1, 30*time.Second, time.Hour)
	if n, _ := trimPDFs(t1.Add(31*time.Second), 30*time.Second, time.Hour); n != 2 {
		t.Fatalf("dropped %d of a.pdf's pages, want 2", n)
	}
}
