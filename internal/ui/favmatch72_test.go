package ui

import (
	"image/color"
	"testing"

	"dot/internal/settings"
)

// Plan 72: the capsule opacity setting clamps to 20–100 and defaults to 85.
func TestToolbarOpacityPct72(t *testing.T) {
	for _, tc := range []struct{ in, want int }{
		{0, 85}, {19, 85}, {20, 20}, {85, 85}, {100, 100}, {120, 85},
	} {
		if got := (settings.Settings{ToolbarOpacity: tc.in}).ToolbarOpacityPct(); got != tc.want {
			t.Errorf("ToolbarOpacity %d → %d, want %d", tc.in, got, tc.want)
		}
	}
}

// Plan 72: the dock centre defaults to 0.5 and clamps to 0–1.
func TestDockCenterFrac72(t *testing.T) {
	for _, tc := range []struct {
		in   float32
		want float32
	}{
		{0, 0.5}, {-1, 0.5}, {0.25, 0.25}, {1, 1}, {1.5, 0.5},
	} {
		if got := (settings.Settings{DockCenter: tc.in}).DockCenterFrac(); got != tc.want {
			t.Errorf("DockCenter %v → %v, want %v", tc.in, got, tc.want)
		}
	}
}

// Plan 72: only neutral greys flip for dark paper; coloured pens keep their
// colour; black-on-light and white-on-dark stay as they are.
func TestFavColorFor72(t *testing.T) {
	black := color.NRGBA{0x10, 0x10, 0x10, 0xff}
	white := color.NRGBA{0xff, 0xff, 0xff, 0xff}
	blue := color.NRGBA{0x33, 0x66, 0xff, 0xff}
	fav := func(c color.NRGBA) settings.PenFav {
		return settings.PenFav{Color: [4]uint8{c.R, c.G, c.B, c.A}}
	}
	a := &App{paperDark: true}
	if got := a.favColorFor(fav(black)); got != penPalette[1] {
		t.Errorf("black on dark: %v, want white", got)
	}
	if got := a.favColorFor(fav(white)); got != white {
		t.Errorf("white on dark: %v, want white unchanged", got)
	}
	if got := a.favColorFor(fav(blue)); got != blue {
		t.Errorf("blue on dark: %v, want blue unchanged", got)
	}
	a.paperDark = false
	if got := a.favColorFor(fav(white)); got != penPalette[0] {
		t.Errorf("white on light: %v, want black", got)
	}
	if got := a.favColorFor(fav(black)); got != black {
		t.Errorf("black on light: %v, want black unchanged", got)
	}
}
