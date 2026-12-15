package canvas

import "image"

// CacheStat is the size of one of the shared picture caches, for the
// DOT_DEBUG memory report. Bytes counts decoded pixels in Go memory; a
// picture that is on screen also has a copy of about that size on the GPU.
type CacheStat struct {
	Entries int `json:"entries"`
	Images  int `json:"images"` // entries holding pixels
	Bytes   int `json:"bytes"`
}

func (s *CacheStat) add(sz image.Point, bpp int) {
	s.Entries++
	if sz.X > 0 && sz.Y > 0 {
		s.Images++
		s.Bytes += sz.X * sz.Y * bpp
	}
}

// CacheStats reports the shared caches: sharp PDF pages, their low
// resolution stand-ins, zoomed-out page pictures and background images.
func CacheStats() map[string]CacheStat {
	out := map[string]CacheStat{}

	var sharp, low CacheStat
	pdfs.Lock()
	for _, e := range pdfs.m {
		if e.low {
			low.add(e.img.Size(), 4)
		} else {
			sharp.add(e.img.Size(), 4)
		}
	}
	pdfs.Unlock()
	out["pdf_sharp"], out["pdf_low"] = sharp, low

	var r CacheStat
	raster.Lock()
	for _, e := range raster.m {
		r.add(e.img.Size(), 4)
	}
	raster.Unlock()
	out["page_pictures"] = r

	var bg CacheStat
	bgImages.Lock()
	for _, e := range bgImages.m {
		bg.add(e.op.Size(), 4)
	}
	bgImages.Unlock()
	out["background_images"] = bg

	return out
}
