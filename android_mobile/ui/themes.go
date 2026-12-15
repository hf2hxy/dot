package ui

import (
	"image/color"

	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/canvas"
	"dot/internal/settings"
)

var (
	gSun  = iconGlyph(icons.ImageWBSunny)
	gMoon = iconGlyph(icons.ImageBrightness3)
)

// toggleTheme switches between light and dark everywhere, and keeps it.
func (a *App) toggleTheme() {
	applyTheme(!lightTheme, a.th)
	a.cfg.Theme = themeName(lightTheme)
	settings.Save(a.collectSettings())
	if a.pane != nil { // a split view's other side shares the window
		a.pane.cfg.Theme = a.cfg.Theme
	}
}

// Light and dark themes. Every screen draws with the colours below
// (cText, cardBG, …), read fresh each frame, so switching the theme
// changes the whole app at once: Home, Analytics, the toolbar, panels,
// dialogs, the desk around the pages. Paper keeps the colour it was given.

type palette struct {
	surface, surface2, border, text, muted, shadow        color.NRGBA
	homeBG, cardBG, cardHover, cardLine, cardLineHi, well color.NRGBA
	desk                                                  color.NRGBA
	accent                                                color.NRGBA
	button, buttonLine                                    color.NRGBA // a quiet button
	track, mark                                           color.NRGBA // a switch's groove, and what slides in it
}

var darkPalette = palette{
	surface: rgb(0x222329), surface2: rgb(0x2e2f38), border: rgb(0x3a3b45),
	text: rgb(0xececf1), muted: rgb(0x9a9ba8), shadow: color.NRGBA{0, 0, 0, 0x55},
	homeBG: rgb(0x141519), cardBG: rgb(0x1c1d23), cardHover: rgb(0x212229),
	cardLine: rgb(0x2a2b33), cardLineHi: rgb(0x4a4b58), well: rgb(0x17181d),
	desk: rgb(0x17181c), accent: canvas.Accent,
	button: rgb(0x1c1d23), buttonLine: rgb(0x2a2b33), track: rgb(0x1c1d23), mark: rgb(0x3a3b45),
}

// The light theme is warm and easy on the eyes: cream pages, a pale
// sage-teal sidebar, teal for what's chosen.
var lightPalette = palette{
	surface: rgb(0xfdfaef), surface2: rgb(0xeeebdb), border: rgb(0xd8d5c0),
	text: rgb(0x23281f), muted: rgb(0x62685a), shadow: color.NRGBA{0x3a, 0x36, 0x1c, 0x24},
	homeBG: rgb(0xf3f0e2), cardBG: rgb(0xfaf7ea), cardHover: rgb(0xfffdf4),
	cardLine: rgb(0xdcd8c3), cardLineHi: rgb(0xb5b299), well: rgb(0xe3eae0),
	desk: rgb(0xdedfd0), accent: rgb(0x0c7c73),
	button: rgb(0xfffdf5), buttonLine: rgb(0xccc8b0), track: rgb(0xe7e5d3), mark: rgb(0xfffef8),
}

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff}
}

// Quiet buttons and switches (see palette).
var buttonBG, buttonLine, trackBG, markBG = darkPalette.button, darkPalette.buttonLine, darkPalette.track, darkPalette.mark

// lightTheme is true while the light theme is on.
var lightTheme bool

// accents are the main colours to choose from; the first is the theme's own.
// White reads on all of them.
var accents = []struct {
	name string
	c    color.NRGBA
}{{"", color.NRGBA{}}, {"blue", rgb(0x2f7be8)}, {"green", rgb(0x2a9160)}, {"orange", rgb(0xd2691a)}, {"red", rgb(0xd9434a)}, {"pink", rgb(0xcf4296)}}

// accentName is the accent chosen, and uiScale how big everything but the
// page is, in %: the same in every window.
var (
	accentName string
	uiScale    = defaultUIScale
)

// setUIScale takes a saved size; anything odd is 100.
func setUIScale(pct int) {
	uiScale = defaultUIScale
	if pct >= 80 && pct <= 140 {
		uiScale = pct
	}
}

// scaled is gtx with everything drawn k times as big.
func scaled(gtx C, k float32) C {
	gtx.Metric.PxPerDp *= k
	gtx.Metric.PxPerSp *= k
	return gtx
}

// applyTheme switches every colour of the app to the light or dark theme.
func applyTheme(light bool, th *material.Theme) {
	p := darkPalette
	if light {
		p = lightPalette
	}
	lightTheme = light
	for _, c := range accents {
		if c.name == accentName && c.name != "" {
			p.accent = c.c
		}
	}
	cSurface, cSurface2, cBorder, cText, cMuted, cShadow = p.surface, p.surface2, p.border, p.text, p.muted, p.shadow
	homeBG, cardBG, cardHover, cardLine, cardLineHi, previewWell = p.homeBG, p.cardBG, p.cardHover, p.cardLine, p.cardLineHi, p.well
	cAccent, buttonBG, buttonLine, trackBG, markBG = p.accent, p.button, p.buttonLine, p.track, p.mark
	canvas.SetLightDesk(light, p.desk)
	if th != nil {
		th.Palette.Fg, th.Palette.Bg = cText, cSurface
	}
}

// themeName is how settings keep it.
func themeName(light bool) string {
	if light {
		return "light"
	}
	return "dark"
}
