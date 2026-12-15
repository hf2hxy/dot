package ui

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/pdf"
)

// Home's notebook previews are made once per version of each file and
// shared by every window. A .dott file carries its own preview; any other
// notebook (.xopp, .xoj) has to be read in full and its first page drawn,
// which for a big notebook takes hundreds of MB for a moment, so those
// previews are also kept on disk, in the user cache folder, and only
// remade when the file changes.

type thumb struct {
	img   image.Image // nil: no preview (the notebook couldn't be read)
	pages int
	pdf   bool
}

// thumbSlot is the preview of one version (size and time) of a file.
type thumbSlot struct {
	size int64
	mod  time.Time
	once sync.Once
	t    thumb
}

var thumbs = struct {
	sync.Mutex
	m map[string]*thumbSlot // by path: only the newest version is kept
}{m: map[string]*thumbSlot{}}

// noteThumb returns the preview of the notebook at path, making it at
// most once per version of the file across all windows. heavy reports
// whether this call had to read the whole notebook.
func noteThumb(path string) (t thumb, heavy bool) {
	info, err := os.Stat(path)
	if err != nil {
		return thumb{}, false
	}
	thumbs.Lock()
	s := thumbs.m[path]
	if s == nil || s.size != info.Size() || !s.mod.Equal(info.ModTime()) {
		s = &thumbSlot{size: info.Size(), mod: info.ModTime()}
		thumbs.m[path] = s
	}
	thumbs.Unlock()
	s.once.Do(func() { s.t, heavy = makeThumb(path, info) })
	return s.t, heavy
}

func makeThumb(path string, info fs.FileInfo) (thumb, bool) {
	if document.IsDott(path) {
		if b, pages, err := document.DottPreview(path); err == nil && len(b) > 0 {
			if img, _, err := image.Decode(bytes.NewReader(b)); err == nil {
				return thumb{img: img, pages: pages}, false
			}
		}
	}
	file := thumbFile(path, info)
	if t, ok := readThumbFile(file); ok {
		return t, false
	}
	if strings.EqualFold(filepath.Ext(path), ".pdf") { // a PDF itself: its first page
		sizes, err := pdf.PageSizes(path)
		if err != nil || len(sizes) == 0 {
			return thumb{}, true
		}
		t := thumb{pages: len(sizes), pdf: true}
		if img, err := export.Thumbnail(document.NewPDFDocument(path, sizes[:1]).Pages[0], 300, 420); err == nil {
			t.img = img
			writeThumbFile(file, t)
		}
		return t, true
	}
	d, err := document.OpenFile(path)
	if err != nil || len(d.Pages) == 0 {
		return thumb{}, true
	}
	p := d.Pages[0]
	t := thumb{pages: len(d.Pages), pdf: p.Background.Type == "pdf"}
	if img, err := export.Thumbnail(p, 300, 420); err == nil {
		t.img = img
		writeThumbFile(file, t)
	}
	return t, true
}

// thumbMagic starts each preview file; change it when previews are drawn
// differently, and old ones are remade.
const thumbMagic = "dotthmb1"

// thumbDir is where previews are kept on disk ("" if there's nowhere).
func thumbDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "dot", "thumbs")
}

// thumbFile names the preview of one version of the file at path.
func thumbFile(path string, info fs.FileInfo) string {
	dir := thumbDir()
	if dir == "" {
		return ""
	}
	h := sha256.Sum256(fmt.Appendf(nil, "%s\x00%d\x00%d", path, info.Size(), info.ModTime().UnixNano()))
	return filepath.Join(dir, hex.EncodeToString(h[:16])+".thumb")
}

// A preview file is thumbMagic, the page count (uint32), a PDF flag byte,
// then the picture as PNG.
func readThumbFile(file string) (thumb, bool) {
	if file == "" {
		return thumb{}, false
	}
	b, err := os.ReadFile(file)
	if err != nil || len(b) < len(thumbMagic)+5 || string(b[:len(thumbMagic)]) != thumbMagic {
		return thumb{}, false
	}
	b = b[len(thumbMagic):]
	t := thumb{pages: int(binary.LittleEndian.Uint32(b)), pdf: b[4] == 1}
	img, err := png.Decode(bytes.NewReader(b[5:]))
	if err != nil {
		return thumb{}, false
	}
	t.img = img
	now := time.Now()
	os.Chtimes(file, now, now) // in use: not pruned
	return t, true
}

func writeThumbFile(file string, t thumb) {
	if file == "" || t.img == nil {
		return
	}
	var buf bytes.Buffer
	buf.WriteString(thumbMagic)
	binary.Write(&buf, binary.LittleEndian, uint32(t.pages))
	pdf := byte(0)
	if t.pdf {
		pdf = 1
	}
	buf.WriteByte(pdf)
	if err := png.Encode(&buf, t.img); err != nil {
		return
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	pruneThumbs.Do(func() { go pruneThumbFiles(dir, thumbKeep) })
	tmp, err := os.CreateTemp(dir, "*.tmp") // two windows may write at once
	if err != nil {
		return
	}
	_, err = tmp.Write(buf.Bytes())
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil || os.Rename(tmp.Name(), file) != nil {
		os.Remove(tmp.Name())
	}
}

// Previews not used for thumbKeep are deleted (old versions of edited
// notebooks, notebooks since deleted), once a run.
const thumbKeep = 60 * 24 * time.Hour

var pruneThumbs sync.Once

func pruneThumbFiles(dir string, keep time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".thumb") && !strings.HasSuffix(name, ".tmp") {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > keep {
			os.Remove(filepath.Join(dir, name))
		}
	}
}
