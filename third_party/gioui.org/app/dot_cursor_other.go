// SPDX-License-Identifier: Unlicense OR MIT

//go:build !windows && !(darwin && !ios)

// dot patch (not in upstream Gio).

package app

import "image"

func setCrosshairImage(*image.NRGBA, float32) bool { return false }
