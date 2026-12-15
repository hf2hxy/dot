// SPDX-License-Identifier: Unlicense OR MIT

// dot patch (not in upstream Gio).

package app

import (
	"image"
	"sync"
	"unsafe"

	syscall "golang.org/x/sys/windows"
)

var (
	dotGDI32             = syscall.NewLazySystemDLL("gdi32.dll")
	dotUser32            = syscall.NewLazySystemDLL("user32.dll")
	procCreateDIBSection = dotGDI32.NewProc("CreateDIBSection")
	procCreateBitmap     = dotGDI32.NewProc("CreateBitmap")
	procDeleteObject     = dotGDI32.NewProc("DeleteObject")
	procCreateIconIndir  = dotUser32.NewProc("CreateIconIndirect")
	procDestroyCursor    = dotUser32.NewProc("DestroyCursor")
)

// The crosshair image's cursor handle. The one it replaced lives until
// the next change, as a window may still be showing it until the pointer
// moves (WM_SETCURSOR picks up the new one).
var crosshair struct {
	sync.Mutex
	cur, prev syscall.Handle
}

func crosshairImage() syscall.Handle {
	crosshair.Lock()
	defer crosshair.Unlock()
	return crosshair.cur
}

func setCrosshairImage(img *image.NRGBA, _ float32) bool {
	var h syscall.Handle
	if img != nil {
		if h = createCursor(img); h == 0 {
			return false
		}
	}
	crosshair.Lock()
	if crosshair.prev != 0 {
		procDestroyCursor.Call(uintptr(crosshair.prev))
	}
	crosshair.prev, crosshair.cur = crosshair.cur, h
	crosshair.Unlock()
	return true
}

// bitmapInfoHeader mirrors BITMAPINFOHEADER.
type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// iconInfo mirrors ICONINFO.
type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  syscall.Handle
	HbmColor syscall.Handle
}

// createCursor makes an alpha cursor from img, hot spot in the middle.
func createCursor(img *image.NRGBA) syscall.Handle {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return 0
	}
	bi := bitmapInfoHeader{Size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	color, _, _ := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if color == 0 || bits == nil {
		return 0
	}
	defer procDeleteObject.Call(color)
	// Premultiplied BGRA, top row first.
	dst := unsafe.Slice((*byte)(bits), w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(b.Min.X+x, b.Min.Y+y)
			i := (y*w + x) * 4
			a := uint32(c.A)
			dst[i+0] = byte(uint32(c.B) * a / 255)
			dst[i+1] = byte(uint32(c.G) * a / 255)
			dst[i+2] = byte(uint32(c.R) * a / 255)
			dst[i+3] = c.A
		}
	}
	// The monochrome mask is required but unused with an alpha bitmap.
	maskBits := make([]byte, (w+15)/16*2*h)
	mask, _, _ := procCreateBitmap.Call(uintptr(w), uintptr(h), 1, 1, uintptr(unsafe.Pointer(&maskBits[0])))
	if mask == 0 {
		return 0
	}
	defer procDeleteObject.Call(mask)
	ii := iconInfo{XHotspot: uint32(w / 2), YHotspot: uint32(h / 2), HbmMask: syscall.Handle(mask), HbmColor: syscall.Handle(color)}
	cur, _, _ := procCreateIconIndir.Call(uintptr(unsafe.Pointer(&ii)))
	return syscall.Handle(cur)
}
