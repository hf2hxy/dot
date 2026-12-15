package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestAvatarCropAndKeep(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	forgetAvatar()
	// A wide picture: red on the left, green in the middle, blue on the right.
	src := image.NewRGBA(image.Rect(0, 0, 900, 300))
	for y := range 300 {
		for x := range 900 {
			c := color.RGBA{0, 200, 0, 255}
			if x < 300 {
				c = color.RGBA{200, 0, 0, 255}
			} else if x >= 600 {
				c = color.RGBA{0, 0, 200, 255}
			}
			src.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, src)
	if err := saveAvatar(&buf); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(avatarPath())
	if err != nil {
		t.Fatal("not kept:", err)
	}
	img, _ := png.Decode(bytes.NewReader(b))
	if img.Bounds().Dx() != avatarPx || img.Bounds().Dy() != avatarPx {
		t.Errorf("size %v, want %d square", img.Bounds(), avatarPx)
	}
	if r, g, _, _ := img.At(avatarPx/2, avatarPx/2).RGBA(); g>>8 < 150 || r>>8 > 50 {
		t.Errorf("not the middle of the picture: %v", img.At(avatarPx/2, avatarPx/2))
	}
	if _, _, ok := avatarImage(); !ok {
		t.Error("not shown after saving")
	}
	removeAvatar()
	if _, _, ok := avatarImage(); ok {
		t.Error("still shown after removing")
	}
	if err := saveAvatar(bytes.NewReader([]byte("not a picture"))); err == nil {
		t.Error("took something that isn't a picture")
	}
}
