package ui

import (
	"image"
	"image/png"
	"os"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/op"
)

// TestI18nShot renders Home and the Settings page with the Chinese
// interface to look at when UI_SNAP is set. Skipped otherwise.
func TestI18nShot(t *testing.T) {
	dir := os.Getenv("UI_SNAP")
	if dir == "" {
		t.Skip("UI_SNAP not set")
	}
	defer applyTheme(false, nil)
	motionOff = true
	defer func() { motionOff = false }()
	k := newPaletteApp(t)
	size := image.Pt(1600, 1100)
	var ops op.Ops
	shot := func(name string) {
		win, err := headless.NewWindow(size.X, size.Y)
		if err != nil {
			t.Skip(err)
		}
		defer win.Release()
		k.fullFrame(&ops, size, 1)
		win.Frame(&ops)
		img := image.NewRGBA(image.Rectangle{Max: size})
		win.Screenshot(img)
		f, _ := os.Create(dir + "/" + name + ".png")
		png.Encode(f, img)
		f.Close()
	}
	shot("i18n-home")
	k.openSettings()
	k.settingsUI.over = true
	for range 4 {
		k.fullFrame(&ops, size, 1)
	}
	shot("i18n-settings")
	k.settingsUI.over = false
	k.settingsUI.on = false
}
