package pdf

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tinyPDF writes a one-page PDF (300 x 200 pt) and returns its path.
func tinyPDF(t *testing.T) string {
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] >>",
	}
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	p := filepath.Join(t.TempDir(), "tiny.pdf")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTrimStopsAndRestarts(t *testing.T) {
	a, b := tinyPDF(t), tinyPDF(t)
	Trim(nil, 0) // start clean: other tests leave PDFs open
	if _, err := PageSizes(a); err != nil {
		t.Fatal(err)
	}
	if !Running() {
		t.Fatal("engine should be running")
	}
	if Trim(nil, time.Hour) {
		t.Fatal("stopped although it was just used")
	}
	if Trim(map[string]bool{a: true}, 0) {
		t.Fatal("stopped although its only PDF is still shown")
	}
	if _, err := PageSizes(b); err != nil {
		t.Fatal(err)
	}
	if !Trim(map[string]bool{a: true}, 0) {
		t.Fatal("kept running with a PDF no longer shown (b)")
	}
	if Running() {
		t.Fatal("engine should have stopped")
	}
	start := time.Now()
	sizes, err := PageSizes(a) // starts again, reopens a
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("restart + open: %v", time.Since(start))
	if len(sizes) != 1 || sizes[0] != [2]float32{300, 200} {
		t.Fatalf("sizes after restart = %v", sizes)
	}
	if img, err := Render(a, 0, 72); err != nil || img.Bounds().Dx() != 300 {
		t.Fatalf("render after restart: %v, %v", err, img)
	}
	if !Trim(nil, 0) {
		t.Fatal("kept running with no PDF shown")
	}
}
