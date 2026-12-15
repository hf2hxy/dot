package ui

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/op"

	"dot/internal/document"
	"dot/internal/export"
)

// TestPDFMarginShot renders a PDF page with a note margin to look at when
// DOT_SHOTS is set. Skipped otherwise.
func TestPDFMarginShot(t *testing.T) {
	dir := os.Getenv("DOT_SHOTS")
	if dir == "" {
		t.Skip("DOT_SHOTS not set")
	}
	tmp := t.TempDir()
	src := filepath.Join(tmp, "source.pdf")
	plain := document.New()
	plain.Pages[0].Width, plain.Pages[0].Height = 480, 640
	plain.Pages[0].TopLayer().Items = append(plain.Pages[0].TopLayer().Items,
		document.NewText(f32.Pt(40, 95), 20, document.Black, "Source text"))
	plain.Pages[0].TopLayer().Items = append(plain.Pages[0].TopLayer().Items,
		document.NewText(f32.Pt(40, 200), 14, document.Black, "more lines here"))
	var raw bytes.Buffer
	if err := export.PDF(&raw, plain); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, raw.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	k := newPaletteApp(t)
	k.home = false
	d := document.NewPDFDocument(src, [][2]float32{{480, 640}})
	d.Pages[0].TopLayer().Items = append(d.Pages[0].TopLayer().Items,
		document.NewText(f32.Pt(10, 300), 14, document.Black, "margin note"))
	k.setDocument(d, "")
	size := image.Pt(1200, 800)
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skip(err)
	}
	defer win.Release()
	var ops op.Ops
	for range 200 {
		k.fullFrame(&ops, size, 1)
		time.Sleep(30 * time.Millisecond)
	}
	win.Frame(&ops)
	img := image.NewRGBA(image.Rectangle{Max: size})
	win.Screenshot(img)
	f, _ := os.Create(dir + "/pdfmargin.png")
	png.Encode(f, img)
	f.Close()
}
