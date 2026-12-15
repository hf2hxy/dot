// SPDX-License-Identifier: Unlicense OR MIT

// dot patch (not in upstream Gio).

package app

import "image"

// SetCrosshairImage makes pointer.CursorCrosshair show img, with its hot
// spot in the middle, drawn by the system so it follows the pointer with
// no lag. img is in physical pixels, and scale is pixels per point (as
// gtx.Metric.PxPerDp). A nil img brings back the system crosshair. It
// reports false where image cursors aren't supported (only macOS and
// Windows have them).
func SetCrosshairImage(img *image.NRGBA, scale float32) bool {
	return setCrosshairImage(img, scale)
}
