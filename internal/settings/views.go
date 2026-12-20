package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// ViewState is a notebook's saved reading position (plan 71): the page
// whose centre the view showed, the point on it in page pt, and the zoom.
type ViewState struct {
	Page int
	X, Y float32
	Zoom float32
}

// MaxViews bounds views.json so the file stays a few KB.
const MaxViews = 200

// ViewBook keeps the reading positions in least-recently-used order (the
// last entry is the most recent), so trimming drops the oldest.
type ViewBook struct {
	Order []string
	ByKey map[string]ViewState
}

// ViewStatePath is views.json next to settings.json.
func ViewStatePath() (string, error) {
	p, err := path()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "views.json"), nil
}

// LoadViews reads the saved reading positions (plan 71), keyed by the
// notebook's absolute path, in the file's order. Any error yields an
// empty book: a missing or broken views.json only means "no positions
// yet".
func LoadViews() ViewBook {
	b := ViewBook{ByKey: map[string]ViewState{}}
	p, err := ViewStatePath()
	if err != nil {
		return b
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return b
	}
	var book struct {
		Order []string             `json:"order"`
		Views map[string]ViewState `json:"views"`
	}
	if json.Unmarshal(data, &book) != nil || book.Views == nil {
		return b
	}
	b.ByKey = book.Views
	seen := map[string]bool{}
	for _, k := range book.Order {
		if _, ok := b.ByKey[k]; ok && !seen[k] {
			b.Order = append(b.Order, k)
			seen[k] = true
		}
	}
	// A key missing from the order list (a file edited by hand) still counts.
	for k := range b.ByKey {
		if !seen[k] {
			b.Order = append(b.Order, k)
		}
	}
	for len(b.Order) > MaxViews {
		delete(b.ByKey, b.Order[0])
		b.Order = b.Order[1:]
	}
	return b
}

// Touch records (or moves) key's position to the most recent slot and
// trims the oldest beyond MaxViews.
func (b *ViewBook) Touch(key string, v ViewState) {
	b.ByKey[key] = v
	b.Order = removeString(b.Order, key)
	b.Order = append(b.Order, key)
	for len(b.Order) > MaxViews {
		oldest := b.Order[0]
		b.Order = b.Order[1:]
		delete(b.ByKey, oldest)
	}
}

// SaveViews writes the book atomically (temp file + rename): the order as
// a JSON array, the positions as a JSON object.
func SaveViews(b ViewBook) error {
	p, err := ViewStatePath()
	if err != nil {
		return err
	}
	buf, err := json.MarshalIndent(struct {
		Order []string             `json:"order"`
		Views map[string]ViewState `json:"views"`
	}{b.Order, b.ByKey}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func removeString(s []string, x string) []string {
	out := s[:0]
	for _, v := range s {
		if v != x {
			out = append(out, v)
		}
	}
	return out
}
