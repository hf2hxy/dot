package live

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"dot/internal/document"
)

// Assets are the files pages' backgrounds use (annotated PDFs,
// pictures). Each computer keeps them under its own paths; between
// computers they're named by a hash of their content, and sent once.
type Assets struct {
	Dir string // where received files go

	mu     sync.Mutex
	keyOf  map[string]string // local path → key
	pathOf map[string]string // key → local path
	shared map[string]bool   // keys everyone has
}

// NewAssets keeps received files in dir.
func NewAssets(dir string) *Assets {
	return &Assets{Dir: dir, keyOf: map[string]string{}, pathOf: map[string]string{}, shared: map[string]bool{}}
}

const keyPrefix = "asset:"

// key is a file's key, read once.
func (a *Assets) key(path string) string {
	a.mu.Lock()
	k, ok := a.keyOf[path]
	a.mu.Unlock()
	if ok {
		return k
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	k = hex.EncodeToString(h.Sum(nil)[:12])
	a.mu.Lock()
	a.keyOf[path], a.pathOf[k] = k, path
	a.mu.Unlock()
	return k
}

func bgFile(b *document.Background) *string {
	switch {
	case b.Type == "pdf" && b.PDFPath != "":
		return &b.PDFPath
	case b.Type == "pixmap" && b.ImagePath != "":
		return &b.ImagePath
	}
	return nil
}

// Share marks every background file in d as one everyone has (those of a
// snapshot).
func (a *Assets) Share(d *document.Document) {
	for _, p := range d.Pages {
		if f := bgFile(&p.Background); f != nil {
			if k := a.key(*f); k != "" {
				a.mu.Lock()
				a.shared[k] = true
				a.mu.Unlock()
			}
		}
	}
}

// toKeys names b's file by its key.
func (a *Assets) toKeys(b *document.Background) {
	if f := bgFile(b); f != nil && !strings.HasPrefix(*f, keyPrefix) {
		if k := a.key(*f); k != "" {
			*f = keyPrefix + k
		}
	}
}

// fromKeys points b at this computer's copy of its file.
func (a *Assets) fromKeys(b *document.Background) {
	f := bgFile(b)
	if f == nil || !strings.HasPrefix(*f, keyPrefix) {
		return
	}
	a.mu.Lock()
	path, ok := a.pathOf[strings.TrimPrefix(*f, keyPrefix)]
	a.mu.Unlock()
	if ok {
		*f = path
		return
	}
	*b = document.Background{Type: "solid", Style: document.StylePlain, Color: b.Color} // the file never came
	if b.Color.A == 0 {
		b.Color.R, b.Color.G, b.Color.B, b.Color.A = 0xff, 0xff, 0xff, 0xff
	}
}

// need is the message sending b's file, if others don't have it yet.
func (a *Assets) need(b document.Background) []Msg {
	f := bgFile(&b)
	if f == nil {
		return nil
	}
	k := a.key(*f)
	a.mu.Lock()
	have := k == "" || a.shared[k]
	a.mu.Unlock()
	if have {
		return nil
	}
	data, err := os.ReadFile(*f)
	if err != nil {
		return nil
	}
	a.mu.Lock()
	a.shared[k] = true
	a.mu.Unlock()
	return []Msg{{T: "asset", Key: k, Name: filepath.Base(*f), Data: data}}
}

// receive keeps a file someone sent.
func (a *Assets) receive(m Msg) {
	if m.Key == "" || strings.ContainsAny(m.Key, `/\.`) {
		return
	}
	name := filepath.Base(m.Name)
	if name == "." || name == "/" || name == "" {
		name = "file"
	}
	path := filepath.Join(a.Dir, m.Key+"-"+name)
	if err := os.MkdirAll(a.Dir, 0o700); err != nil {
		return
	}
	if err := os.WriteFile(path, m.Data, 0o600); err != nil {
		return
	}
	a.mu.Lock()
	a.keyOf[path], a.pathOf[m.Key], a.shared[m.Key] = m.Key, path, true
	a.mu.Unlock()
}
