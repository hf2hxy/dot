//go:build !windows

package canvas

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"dot/internal/document"
	"dot/internal/pdf"
)

// rssMB is this process's resident memory as the OS sees it.
func rssMB() float64 {
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(os.Getpid())).Output()
	if err != nil {
		return 0
	}
	kb, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return float64(kb) / 1024
}

// heapMB is the live Go heap after a collection (PDFium's WebAssembly
// memory included: wazero keeps it in Go memory).
func heapMB() float64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.HeapAlloc) / (1 << 20)
}

// TestPerfFind times searching a real PDF and the memory it holds:
//
//	FIND_PDF=/path/book.pdf go test ./internal/canvas -run PerfFind -v
func TestPerfFind(t *testing.T) {
	path := os.Getenv("FIND_PDF")
	if path == "" {
		t.Skip("FIND_PDF not set")
	}
	base, baseRSS := heapMB(), rssMB()
	t0 := time.Now()
	sizes, err := pdf.PageSizes(path)
	if err != nil {
		t.Fatal(err)
	}
	doc := document.NewPDFDocument(path, sizes)
	c := &Canvas{Doc: doc}
	opened, openedHeap := time.Since(t0), heapMB()
	fmt.Printf("%d pages · open %v · heap %.0f → %.0f MB (PDF engine + file)\n",
		len(sizes), opened.Round(time.Millisecond), base, openedHeap)

	search := func(q string) (time.Duration, time.Duration, int, bool) {
		start := time.Now()
		c.Find(q)
		var first time.Duration
		for {
			_, total, more, searching, _ := c.FindStatus()
			if total > 0 && first == 0 {
				first = time.Since(start)
			}
			if !searching {
				return first, time.Since(start), total, more
			}
			time.Sleep(time.Millisecond)
		}
	}
	idle := cpuTime()
	time.Sleep(time.Second)
	fmt.Printf("idle with the PDF open, bar closed: CPU %v in 1 s\n", (cpuTime() - idle).Round(time.Microsecond))

	c.FindOpen()
	cpu0 := cpuTime()
	for _, q := range []string{"the", "network", "neural network", "zzzqqq", "the"} {
		findText.Lock()
		had := len(findText.m)
		findText.Unlock()
		first, all, n, more := search(q)
		findText.Lock()
		read := len(findText.m) - had
		findText.Unlock()
		label := "warm (text in memory)"
		if read > 0 {
			label = fmt.Sprintf("read %d pages' text", read)
		}
		plus := ""
		if more {
			plus = "+"
		}
		fmt.Printf("  %-16q %5d%-1s matches · first after %-10v all in %-10v %s\n",
			q, n, plus, first.Round(time.Millisecond), all.Round(time.Millisecond), label)
	}
	fmt.Printf("CPU used by the 5 searches: %v\n", (cpuTime() - cpu0).Round(time.Millisecond))

	// What the screen asks for: the boxes of one page of matches.
	c.find.mu.Lock()
	var p *document.Page
	for q, idx := range c.find.byPage {
		if p == nil || len(idx) > len(c.find.byPage[p]) {
			p = q
		}
	}
	n := len(c.find.byPage[p])
	c.find.mu.Unlock()
	if p != nil {
		t0 := time.Now()
		c.wantBoxes(p)
		for {
			c.find.mu.Lock()
			done := c.find.hits[c.find.byPage[p][0]].boxed
			c.find.mu.Unlock()
			if done {
				break
			}
			time.Sleep(100 * time.Microsecond)
		}
		fmt.Printf("highlight boxes for a page with %d matches: %v\n", n, time.Since(t0).Round(100*time.Microsecond))
	}

	findText.Lock()
	chars := 0
	for _, pt := range findText.m {
		chars += len(pt.text)
	}
	pages := len(findText.m)
	findText.Unlock()
	open := heapMB()
	fmt.Printf("bar open: %d pages of text, %d chars · heap %.0f MB (+%.1f MB for search) · RSS %.0f MB\n",
		pages, chars, open, open-openedHeap, rssMB())

	c.FindClose()
	time.Sleep(2500 * time.Millisecond) // releaseMemory hands memory back after ~2 s
	closed := heapMB()
	fmt.Printf("bar closed: heap %.0f MB (%.1f MB freed) · RSS %.0f MB (process started at %.0f MB)\n",
		closed, open-closed, rssMB(), baseRSS)
	idle = cpuTime()
	time.Sleep(time.Second)
	fmt.Printf("idle after closing: CPU %v in 1 s\n", (cpuTime() - idle).Round(time.Microsecond))
}
