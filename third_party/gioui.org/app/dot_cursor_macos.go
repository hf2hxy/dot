// SPDX-License-Identifier: Unlicense OR MIT

//go:build darwin && !ios

// dot patch (not in upstream Gio).

package app

/*
#include <AppKit/AppKit.h>

__attribute__ ((visibility ("hidden"))) void gio_setCrosshairImage(const uint8_t *rgba, int w, int h, CGFloat scale);
*/
import "C"

import (
	"image"
	"unsafe"
)

func setCrosshairImage(img *image.NRGBA, scale float32) bool {
	if img == nil {
		C.gio_setCrosshairImage(nil, 0, 0, 1)
		return true
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 || scale <= 0 {
		return false
	}
	pix := make([]byte, 0, w*h*4)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		i := img.PixOffset(b.Min.X, y)
		pix = append(pix, img.Pix[i:i+w*4]...)
	}
	// The C side copies the pixels before returning.
	C.gio_setCrosshairImage((*C.uint8_t)(unsafe.Pointer(&pix[0])), C.int(w), C.int(h), C.CGFloat(scale))
	return true
}
