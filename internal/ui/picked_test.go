package ui

import (
	"bytes"
	"mime"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/pdf"
	"dot/internal/settings"
)

// namedOnly is what Android's picker gives: a file's name, no path.
type namedOnly struct{ name string }

func (n namedOnly) Name() string { return n.name }

// On a tablet a picked file with only a name ("Syllabus.pdf") is copied
// into the notebooks folder under that name and opened from there (it used
// to be opened as a path: "no such file or directory"); on a desktop the
// picker's path is used as always.
func TestPickedFile(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "x.pdf")
	if got := pickedPath(namedOnly{abs}); got != abs {
		t.Errorf("a full path: got %q", got)
	}
	got := pickedPath(namedOnly{"MPPSC 2027 Syllabus.pdf"})
	if touchUI && got != "" || !touchUI && got != "MPPSC 2027 Syllabus.pdf" {
		t.Errorf("a bare name: got %q (touchUI %v)", got, touchUI)
	}
	if got := pickedName(namedOnly{"MPPSC 2027 Syllabus.pdf"}, "d"); got != "MPPSC 2027 Syllabus.pdf" {
		t.Errorf("name: got %q", got)
	}
	if got := pickedName(struct{}{}, "d"); got != "d" {
		t.Errorf("no name: got %q", got)
	}

	var buf bytes.Buffer
	if err := export.PDF(&buf, document.New()); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a := &App{cfg: settings.Settings{SaveDir: dir}}
	p, err := a.keepCopy("MPPSC 2027 Syllabus.pdf", buf.Bytes())
	if err != nil || p != filepath.Join(dir, "MPPSC 2027 Syllabus.pdf") {
		t.Fatalf("keepCopy: %q, %v", p, err)
	}
	if sizes, err := pdf.PageSizes(p); err != nil || len(sizes) == 0 {
		t.Fatalf("the kept PDF doesn't open: %v, %v", sizes, err)
	}
	if again, _ := a.keepCopy("MPPSC 2027 Syllabus.pdf", buf.Bytes()); again != p {
		t.Errorf("the same file again: %q, want it reused", again)
	}
	other, _ := a.keepCopy("MPPSC 2027 Syllabus.pdf", []byte("%PDF other"))
	if other != filepath.Join(dir, "MPPSC 2027 Syllabus 2.pdf") {
		t.Errorf("another file with the name: %q", other)
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, buf.Bytes()) {
		t.Error("the first copy was overwritten")
	}
}

// Android's picker turns each extension into a file type, which needs the
// dot; a notebook's (".dott") has none, so Open lets any file be picked.
func TestPickerTypes(t *testing.T) {
	img := pickerTypes([]string{"png", "jpg", "jpeg", "gif"})
	if !slices.Equal(img, []string{".png", ".jpg", ".jpeg", ".gif"}) {
		t.Errorf("images: %q", img)
	}
	for _, e := range append(img, pickerTypes([]string{"pdf"})...) {
		if mime.TypeByExtension(e) == "" {
			t.Errorf("%s has no file type", e)
		}
	}
	if got := pickerTypes([]string{"dott", "ink", "xopp", "xoj", "pdf"}); got != nil {
		t.Errorf("Open: %q, want any file", got)
	}
}

// A picked PDF with no path is kept out of sight (its notebook is what
// Home shows); on a tablet a PDF with a notebook of its name beside it is
// hidden. A desktop shows every PDF, as always.
func TestKeepPDFHidden(t *testing.T) {
	dir := t.TempDir()
	a := &App{cfg: settings.Settings{SaveDir: dir}}
	p, err := a.keepPDF("Notes.pdf", []byte("%PDF x"))
	if err != nil || p != filepath.Join(dir, ".pdfs", "Notes.pdf") {
		t.Fatalf("keepPDF: %q, %v", p, err)
	}
	beside := filepath.Join(dir, "Lecture.pdf")
	os.WriteFile(beside, []byte("%PDF y"), 0o644)
	if hiddenPDF(beside) {
		t.Error("a PDF on its own is hidden")
	}
	os.WriteFile(filepath.Join(dir, "Lecture.dott"), []byte("x"), 0o644)
	if hiddenPDF(beside) != touchUI {
		t.Errorf("a PDF beside its notebook: hidden %v, want %v (touchUI)", hiddenPDF(beside), touchUI)
	}
}
