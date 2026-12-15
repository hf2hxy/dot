// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import (
	"sync/atomic"

	"gioui.org/gpu/internal/driver"
)

// Live counts for the two kinds of GPU memory that grow with content.
var (
	liveImages     atomic.Int64 // image textures (paint.ImageOp uploads)
	liveImageBytes atomic.Int64
	livePaths      atomic.Int64 // cached path vertex buffers
	livePathBytes  atomic.Int64
)

// ResourceStats is a snapshot of live GPU allocations across every
// window and headless context in the process. Textures and Buffers
// cover everything the backend allocated (Metal only for now); Images
// and Paths are the parts of those made for paint.ImageOp uploads and
// cached path vertex data. Bytes are estimates from sizes and formats.
type ResourceStats struct {
	Textures     int64 `json:"textures"`
	TextureBytes int64 `json:"texture_bytes"`
	Buffers      int64 `json:"buffers"`
	BufferBytes  int64 `json:"buffer_bytes"`
	Images       int64 `json:"images"`
	ImageBytes   int64 `json:"image_bytes"`
	Paths        int64 `json:"paths"`
	PathBytes    int64 `json:"path_bytes"`
}

// Stats returns the current live GPU allocations, for memory diagnostics.
func Stats() ResourceStats {
	return ResourceStats{
		Textures:     driver.LiveTextures.Load(),
		TextureBytes: driver.LiveTextureBytes.Load(),
		Buffers:      driver.LiveBuffers.Load(),
		BufferBytes:  driver.LiveBufferBytes.Load(),
		Images:       liveImages.Load(),
		ImageBytes:   liveImageBytes.Load(),
		Paths:        livePaths.Load(),
		PathBytes:    livePathBytes.Load(),
	}
}
