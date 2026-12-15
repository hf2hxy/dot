package pdf

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// textPDF writes a two-page PDF (612×792 pt) with "Hello dot search" at
// x=100, baseline y=700 (PDF space, y up), 20 pt Helvetica. The second page
// is the same but displayed turned 90° clockwise.
func textPDF(t *testing.T) string {
	t.Helper()
	content := "BT /F1 20 Tf 100 700 Td (Hello dot search) Tj ET"
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 6 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Rotate 90 /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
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
	path := filepath.Join(t.TempDir(), "text.pdf")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPageTextAndRects(t *testing.T) {
	path := textPDF(t)
	txt, err := PageText(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := string(txt)
	i := strings.Index(s, "dot")
	if i < 0 {
		t.Fatalf("text %q has no %q", s, "dot")
	}
	start := len([]rune(s[:i]))
	boxes, _, err := TextRects(path, 0, [][2]int{{start, 3}})
	if err != nil {
		t.Fatal(err)
	}
	if len(boxes[0]) != 1 {
		t.Fatalf("want 1 box, got %v", boxes[0])
	}
	b := boxes[0][0]
	// Top-left origin: the baseline at y=700 (PDF) is 92 pt from the top.
	// "Hello " in 20 pt Helvetica is about 59 pt wide.
	if b[0] < 150 || b[0] > 170 || b[1] < 70 || b[3] > 100 || b[2] <= b[0] {
		t.Fatalf("box %v not where %q is drawn", b, "dot")
	}

	// The turned page: displayed 792 wide, the text runs down the page
	// near the right edge (x ≈ 792-700 from the right side).
	boxes, _, err = TextRects(path, 1, [][2]int{{start, 3}})
	if err != nil {
		t.Fatal(err)
	}
	r := boxes[0][0]
	if r[0] < 690 || r[2] > 720 || r[1] < 150 || r[3] > 190 || r[3] <= r[1] {
		t.Fatalf("turned page box %v not where %q is drawn", r, "dot")
	}
}

func TestCharBoxes(t *testing.T) {
	path := textPDF(t)
	boxes, size, err := CharBoxes(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if size != [2]float32{612, 792} {
		t.Fatalf("size %v", size)
	}
	// "Hello dot search": 14 letters, the two spaces left out.
	if len(boxes) != 14 {
		t.Fatalf("%d boxes, want 14", len(boxes))
	}
	// One line: shared top and bottom around the baseline (792-700 = 92
	// from the top), left to right from x=100.
	for i, b := range boxes {
		if b[1] != boxes[0][1] || b[3] != boxes[0][3] {
			t.Errorf("box %d %v not level with %v", i, b, boxes[0])
		}
		if i > 0 && b[0] < boxes[i-1][0] {
			t.Errorf("box %d %v left of the one before", i, b)
		}
	}
	if b := boxes[0]; b[0] < 99 || b[0] > 101 || b[1] > 92 || b[3] < 92 || b[3]-b[1] < 15 {
		t.Errorf("first box %v, want from x≈100 around y=92", b)
	}
}
