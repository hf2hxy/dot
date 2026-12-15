package ui

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/x/explorer"

	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/pdf"
)

func awaitExportWorker(t *testing.T, a *App) {
	t.Helper()
	select {
	case fn := <-a.results:
		fn()
	case <-time.After(15 * time.Second):
		t.Fatal("background PDF worker did not complete")
	}
}

func TestPDFExportIgnoresStaleOptionsCancellationAndNotebook(t *testing.T) {
	for _, change := range []string{"options", "cancel", "notebook"} {
		t.Run(change, func(t *testing.T) {
			a := exportTestApp(2) // no native picker; stale callbacks must not open it.
			a.saveExport()
			s := &a.exportUI
			if !s.busy || s.pending == nil || s.picking {
				t.Fatal("Export should register a background request without opening the picker")
			}
			switch change {
			case "options":
				s.header.SetText("Different options")
			case "cancel":
				a.cancelExport()
				a.exportPDF()
				a.updateExport([]int{0, 1})
			case "notebook":
				a.setDocument(document.New(), "")
			}
			awaitExportWorker(t, a)
			if s.data != nil || s.pending != nil || s.picking || s.busy || s.err != nil {
				t.Fatalf("stale render was published: %+v", s.key)
			}
			if !s.on {
				a.exportPDF()
			}
			pages, _ := a.exportPages()
			a.updateExport(pages)
			awaitExportWorker(t, a)
			if s.data == nil || s.err != nil {
				t.Fatal("discarding stale data prevented the next export")
			}
		})
	}
}

func TestPDFExportJobUsesCapturedPagesAndOptions(t *testing.T) {
	a := exportTestApp(2)
	a.exportUI.header.SetText("Captured header")
	j := a.exportJob([]int{1}, "")
	a.exportUI.header.SetText("Changed header")
	a.doc.Pages[1].TopLayer().Items = append(a.doc.Pages[1].TopLayer().Items,
		document.NewText(f32.Pt(40, 100), 12, document.Black, "Live draft"))
	a.doc.Pages[1].Width += 100
	d := j.document()
	if len(d.Pages) != 1 || len(d.Pages[0].Layers[0].Items) != 0 ||
		d.Pages[0].TopLayer().Items[0].(*document.RawElement).Text() != "Captured header" ||
		d.Pages[0].Width == a.doc.Pages[1].Width {
		t.Fatal("off-thread job read changed widget/page data")
	}
}

type exportDestination struct {
	n        int
	writeErr error
	closeErr error
	closed   bool
}

func (d *exportDestination) Write(_ []byte) (int, error) { return d.n, d.writeErr }
func (d *exportDestination) Close() error                { d.closed = true; return d.closeErr }

func TestPDFExportDestinationErrors(t *testing.T) {
	b := []byte("rendered PDF")
	closedErr := errors.New("failed to publish")
	writeErr := errors.New("disk full")
	for _, tc := range []struct {
		d    exportDestination
		want error
	}{
		{exportDestination{n: len(b)}, nil},
		{exportDestination{n: 1}, io.ErrShortWrite},
		{exportDestination{n: 1, writeErr: writeErr}, writeErr},
		{exportDestination{n: len(b), closeErr: closedErr}, closedErr},
	} {
		err := saveExportFile(func(name string) (io.WriteCloser, error) {
			if name != "notes.pdf" {
				t.Fatalf("wrong requested name %s", name)
			}
			return &tc.d, nil
		}, "notes.pdf", b)
		if !errors.Is(err, tc.want) || !tc.d.closed {
			t.Fatalf("failed to retain write/close error and close the stream: %v", err)
		}
	}
	err := saveExportFile(func(string) (io.WriteCloser, error) {
		return nil, explorer.ErrUserDecline
	}, "notes.pdf", b)
	if !errors.Is(err, explorer.ErrUserDecline) {
		t.Fatalf("native cancel not propagated: %v", err)
	}
}

func TestPDFExportReopensMixedPagesAndRefusesBlankFallback(t *testing.T) {
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "source.pdf")
	plain := document.New()
	plain.Pages[0].Width, plain.Pages[0].Height = 480, 640
	plain.Pages[0].TopLayer().Items = append(plain.Pages[0].TopLayer().Items,
		document.NewText(f32.Pt(40, 95), 20, document.Black, "Source text"))
	var raw bytes.Buffer
	if err := export.PDF(&raw, plain); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath, raw.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	d := document.NewPDFDocument(sourcePath, [][2]float32{{480, 640}})
	d.Pages[0].Background.PDFMargin = 0 // this test is about mixed pages, not margins
	d.Pages[0].Width = 480
	d.Pages[0].TopLayer().Items = append(d.Pages[0].TopLayer().Items,
		document.NewText(f32.Pt(40, 170), 22, document.Black, "Fresh annotation"))
	d.Pages = append(d.Pages, document.NewPage(360, 420, document.StylePlain, document.White))
	b, err := renderExportPDF(d, export.Original)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "export.pdf")
	if err := saveExportFile(func(name string) (io.WriteCloser, error) { return os.Create(filepath.Join(dir, name)) }, "export.pdf", b); err != nil {
		t.Fatal(err)
	}
	sizes, err := pdf.PageSizes(path)
	if err != nil || len(sizes) != 2 || sizes[0] != [2]float32{480, 640} || sizes[1] != [2]float32{360, 420} {
		t.Fatalf("reopened wrong PDF pages: %v %v", sizes, err)
	}
	img, err := pdf.Render(path, 0, 72)
	if err != nil {
		t.Fatal(err)
	}
	inkIn := func(y0, y1 int) bool {
		for y := y0; y < y1; y++ {
			for x := 35; x < 260; x++ {
				if img.RGBAAt(x, y).R < 80 {
					return true
				}
			}
		}
		return false
	}
	if !inkIn(90, 130) || !inkIn(160, 205) {
		t.Fatal("reopened PDF lost original text or fresh annotation")
	}
	for _, src := range []string{"", filepath.Join(dir, "missing.pdf"), filepath.Join(dir, "zero.pdf"), filepath.Join(dir, "bad.pdf"), sourcePath} {
		switch filepath.Base(src) {
		case "zero.pdf":
			if err := os.WriteFile(src, nil, 0600); err != nil {
				t.Fatal(err)
			}
		case "bad.pdf":
			if err := os.WriteFile(src, []byte("not a PDF"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		bad := document.NewPDFDocument(src, [][2]float32{{480, 640}})
		if src == sourcePath {
			bad.Pages[0].Background.PDFPage = 99
		}
		if data, err := renderExportPDF(bad, export.Original); data != nil || err == nil || !strings.Contains(err.Error(), "page 1") {
			t.Fatalf("silently exported %q as a blank or wrong page: %d bytes, %v", src, len(data), err)
		}
	}
}
