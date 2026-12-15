package ui

import "dot/internal/canvas"

// CacheStats reports the shared picture caches (canvas.CacheStats) plus
// Home's notebook previews, for the DOT_DEBUG memory report.
func CacheStats() map[string]canvas.CacheStat {
	out := canvas.CacheStats()
	var s canvas.CacheStat
	thumbs.Lock()
	for _, slot := range thumbs.m {
		s.Entries++
		if img := slot.t.img; img != nil {
			if b := img.Bounds(); b.Dx() > 0 && b.Dy() > 0 {
				s.Images++
				s.Bytes += b.Dx() * b.Dy() * 4 // decoded previews are 8-bit RGBA or smaller
			}
		}
	}
	thumbs.Unlock()
	out["home_previews"] = s
	return out
}
