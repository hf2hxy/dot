// SPDX-License-Identifier: Unlicense OR MIT

package driver

import "sync/atomic"

// Live GPU allocations made through a backend, for memory diagnostics
// (dot: DOT_DEBUG). Backends add on create and subtract on release.
var (
	LiveTextures     atomic.Int64
	LiveTextureBytes atomic.Int64
	LiveBuffers      atomic.Int64
	LiveBufferBytes  atomic.Int64
)

// TextureBytes estimates the GPU memory of a width×height texture with
// bpp bytes per pixel; a full mipmap chain adds about a third.
func TextureBytes(width, height, bpp int, mipmap bool) int64 {
	n := int64(width) * int64(height) * int64(bpp)
	if mipmap {
		n += n / 3
	}
	return n
}
