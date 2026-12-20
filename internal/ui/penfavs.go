package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/ink"
	"dot/internal/settings"
)

// Pen favourites: saved pen setups in the toolbar, right after the colour
// & thickness button, always one tap (or key 1–8) away. The + after them
// saves the pen in hand.

const maxFavs = 8

// currentFav is the active pen as a favourite.
func (a *App) currentFav() settings.PenFav {
	cv := a.cv
	arr := func(c color.NRGBA) [4]uint8 { return [4]uint8{c.R, c.G, c.B, c.A} }
	if cv.Tool == canvas.Highlighter {
		return settings.PenFav{Highlighter: true, Color: arr(cv.HighlighterColor), Width: cv.HighlighterWidth}
	}
	return settings.PenFav{Style: int(cv.PenStyle), Color: arr(cv.PenColor), Width: cv.PenWidth}
}

// favColorFor maps a favourite pen's colour for the current paper (plan 72,
// route A: instant, never written back). Only neutral greys flip: a black
// pen on dark paper turns white, a white pen on light paper turns black;
// coloured pens (deep blue, red…) keep their colour. Alpha is kept.
func (a *App) favColorFor(f settings.PenFav) color.NRGBA {
	c := color.NRGBA{f.Color[0], f.Color[1], f.Color[2], f.Color[3]}
	if f.Highlighter {
		return c
	}
	hi, lo := max(c.R, max(c.G, c.B)), min(c.R, min(c.G, c.B))
	if hi-lo > 40 { // a colour, not a grey: leave it
		return c
	}
	darkPen := document.IsDark(c)
	if darkPen != a.paperDark { // the pen already contrasts with the paper
		return c
	}
	flip := penPalette[map[bool]int{true: 1, false: 0}[a.paperDark]]
	flip.A = c.A
	return flip
}

// useFav switches to favourite i.
func (a *App) useFav(i int) {
	if i >= len(a.cfg.PenFavs) {
		return
	}
	f := a.cfg.PenFavs[i]
	cv := a.cv
	c := a.favColorFor(f)
	a.arrowSel, cv.SelectBox = false, false
	a.lassoAuto = false // plan 33
	if f.Highlighter {
		cv.SetTool(canvas.Highlighter)
		cv.HighlighterColor, cv.HighlighterWidth = c, f.Width
		return
	}
	cv.SetTool(canvas.Pen)
	cv.PenStyle, cv.PenColor, cv.PenWidth = ink.Style(min(f.Style, len(ink.StyleNames)-1)), c, f.Width
}

func (a *App) favClicks(gtx C) {
	for i := range a.favBtns {
		if a.favBtns[i].Clicked(gtx) {
			a.useFav(i)
		}
	}
	changed := false
	for i := range a.favDel {
		if a.favDel[i].Clicked(gtx) && i < len(a.cfg.PenFavs) {
			a.cfg.PenFavs = append(a.cfg.PenFavs[:i], a.cfg.PenFavs[i+1:]...)
			changed = true
		}
	}
	if a.favAdd.Clicked(gtx) && len(a.cfg.PenFavs) < maxFavs {
		a.cfg.PenFavs = append(a.cfg.PenFavs, a.currentFav())
		changed = true
		a.notify(fmt.Sprintf("Saved as favourite %d", len(a.cfg.PenFavs)))
	}
	if changed {
		a.saveSettings()
	}
}

// favRow is the favourites in the toolbar, then a + to save the pen in
// hand (shown with the pen or highlighter, when there's room for more).
func (a *App) favRow(gtx C) D {
	writing := a.cv.Tool == canvas.Pen || a.cv.Tool == canvas.Highlighter || a.tourUI.on // the tour points at ☆
	cur := a.currentFav()
	var ch []layout.FlexChild
	for i, f := range a.cfg.PenFavs {
		ch = append(ch, layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: dockGap(), Right: dockGap()}.Layout(gtx, func(gtx C) D { return a.favButton(gtx, i, f, writing && f == cur) })
		}))
	}
	if writing && len(a.cfg.PenFavs) < maxFavs {
		tip := "Save this pen as a favourite"
		if len(a.cfg.PenFavs) == 0 {
			tip = "Save this pen as a favourite: it stays here, one click away"
		}
		ch = append(ch, layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: dockGap()}.Layout(gtx, func(gtx C) D { return a.dockBtn(gtx, &a.favAdd, gStar, false, tip, false) })
		}))
	}
	if len(ch) == 0 {
		a.favRowW = 0
		return D{}
	}
	ch = append([]layout.FlexChild{layout.Rigid(dockSep)}, ch...)
	d := layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
	a.favRowW = d.Size.X
	return d
}

// favButton draws favourite i: a short stroke in its colour, thickness
// and pen type; hovering shows its key and a × to remove it.
func (a *App) favButton(gtx C, i int, f settings.PenFav, active bool) D {
	sz := gtx.Dp(dockSize())
	d := a.favBtns[i].Layout(gtx, func(gtx C) D {
		r := image.Rectangle{Max: image.Pt(sz, sz)}
		// A little sheet of paper, so any ink (even black) shows on it.
		paper := color.NRGBA{0xee, 0xee, 0xf2, 0xff}
		if !a.favBtns[i].Hovered() && !active {
			paper = color.NRGBA{0xdc, 0xdc, 0xe3, 0xff}
		}
		tile := r.Inset(gtx.Dp(2))
		ring := clip.Ellipse(r.Inset(1)).Path(gtx.Ops)
		if plainDock { // the normal bar's little sheets of paper
			tile = r.Inset(gtx.Dp(3))
			paint.FillShape(gtx.Ops, paper, clip.UniformRRect(tile, gtx.Dp(7)).Op(gtx.Ops))
			ring = clip.UniformRRect(r.Inset(1), gtx.Dp(9)).Path(gtx.Ops)
		} else {
			paint.FillShape(gtx.Ops, paper, clip.Ellipse(tile).Op(gtx.Ops))
		}
		if active {
			paint.FillShape(gtx.Ops, cAccent, clip.Stroke{Path: ring, Width: float32(gtx.Dp(2))}.Op())
		}
		col := a.favColorFor(f)
		if f.Highlighter {
			col.A = 0xa0
		}
		// A little "s" curve, as thick as the pen (within reason).
		s := float32(sz)
		w := max(1.5, min(f.Width*float32(gtx.Dp(1))*0.9, s*0.3))
		var pts []f32.Point
		var ws []float32
		for k := 0; k <= 24; k++ {
			t := float32(k) / 24
			pts = append(pts, f32.Pt(s*0.2+s*0.6*t, s*0.5+s*0.16*float32(math.Sin(float64(t)*2*math.Pi))))
			ws = append(ws, w)
		}
		st := &document.Stroke{Color: col, Width: w, Points: pts, Widths: ws,
			Rainbow: !f.Highlighter && ink.Style(f.Style) == ink.Rainbow, Glitter: !f.Highlighter && ink.Style(f.Style) == ink.Glitter}
		canvas.DrawStroke(gtx.Ops, st)
		// Its key, small in the corner.
		nt := op.Offset(image.Pt(tile.Max.X-gtx.Dp(8), tile.Max.Y-gtx.Dp(11))).Push(gtx.Ops)
		a.text(gtx, strconv.Itoa(i+1), color.NRGBA{0x70, 0x72, 0x7c, 0xff}, 8)
		nt.Pop()
		if a.favBtns[i].Hovered() {
			kind := "Highlighter"
			if !f.Highlighter {
				kind = ink.StyleNames[min(f.Style, len(ink.StyleNames)-1)]
			}
			a.tooltip(gtx, fmt.Sprintf("Favourite %d: %s · %.1f pt  (press %d)", i+1, kind, f.Width, i+1), image.Pt(sz/2, sz+gtx.Dp(6)))
		}
		return D{Size: r.Max}
	})
	// The × to remove it, over the top-right corner while hovered.
	if a.favBtns[i].Hovered() || a.favDel[i].Hovered() {
		x := gtx.Dp(14)
		t := op.Offset(image.Pt(sz-x+gtx.Dp(3), -gtx.Dp(3))).Push(gtx.Ops)
		a.favDel[i].Layout(gtx, func(gtx C) D {
			r := image.Rectangle{Max: image.Pt(x, x)}
			paint.FillShape(gtx.Ops, cDanger, clip.Ellipse(r).Op(gtx.Ops))
			arm, th := x/4, max(1, gtx.Dp(1))
			c := x / 2
			for _, k := range []int{1, -1} {
				var p clip.Path
				p.Begin(gtx.Ops)
				p.MoveTo(f32.Pt(float32(c-arm), float32(c-k*arm)))
				p.LineTo(f32.Pt(float32(c+arm), float32(c+k*arm)))
				paint.FillShape(gtx.Ops, cWhite, clip.Stroke{Path: p.End(), Width: float32(th)}.Op())
			}
			return D{Size: r.Max}
		})
		t.Pop()
	}
	return d
}
