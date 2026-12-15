package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// Moving a notebook to the Trash: its card burns away like paper, from
// the bottom up, leaving ash that floats off, and the cards after it
// slide into the gap. With motion off (Settings) it simply goes.

const (
	trashFor  = 1000 * time.Millisecond // the card burning away
	reflowFor = 650 * time.Millisecond  // the others moving up
)

// reapTrashed takes the notebooks that have finished breaking apart off
// Home, and keeps frames coming while any is.
func (a *App) reapTrashed(gtx C) {
	h := &a.homeUI
	if len(h.fading) == 0 {
		return
	}
	var keep []*noteInfo
	for _, n := range h.fading {
		if gtx.Now.Sub(n.dying) < trashFor {
			keep = append(keep, n)
			continue
		}
		a.dropNote(n)
		h.reflowAt = gtx.Now
	}
	h.fading = keep
	gtx.Execute(op.InvalidateCmd{})
}

// cardShift is how far from its place in the grid (at, in px) n's card is
// drawn: after a notebook goes, the cards after it glide to their new
// places instead of jumping there.
func (a *App) cardShift(gtx C, n *noteInfo, at f32.Point) image.Point {
	h := &a.homeUI
	if motionOff || !n.placed || h.reflowAt.IsZero() || gtx.Now.Sub(h.reflowAt) > reflowFor {
		n.pos, n.posAt, n.placed = at, gtx.Now, true
		return image.Point{}
	}
	dt := float64(max(0, min(gtx.Now.Sub(n.posAt), maxStep)))
	n.posAt = gtx.Now
	k := float32(1 - math.Exp(-dt/float64(85*time.Millisecond)))
	n.pos = n.pos.Add(at.Sub(n.pos).Mul(k))
	d := n.pos.Sub(at)
	if abs32(d.X) < 0.5 && abs32(d.Y) < 0.5 {
		n.pos = at
		return image.Point{}
	}
	gtx.Execute(op.InvalidateCmd{})
	return image.Pt(int(math.Round(float64(d.X))), int(math.Round(float64(d.Y))))
}

// shatterCard draws n's card breaking apart, w wide, over the cards
// around it.
func (a *App) shatterCard(gtx C, n *noteInfo, w int) D {
	m := op.Record(gtx.Ops)
	d := a.shatter(gtx, n, w)
	op.Defer(gtx.Ops, m.Stop())
	return d
}

func glowDot(ops *op.Ops, at f32.Point, r float32, c color.NRGBA, a float32) {
	if a <= 0 || r <= 0 {
		return
	}
	for k, f := range [...]float32{2.4, 1.6, 1} { // soft halo, then the core
		rr := r * f
		alpha := a * [...]float32{0.1, 0.25, 1}[k]
		e := image.Rect(int(at.X-rr), int(at.Y-rr), int(at.X+rr+1), int(at.Y+rr+1))
		paint.FillShape(ops, withAlpha(c, uint8(255*min(1, alpha))), clip.Ellipse(e).Op(ops))
	}
}

// Fire's colours, from the hottest.
var (
	fireWhite  = color.NRGBA{0xff, 0xf4, 0xc8, 0xff}
	fireYellow = color.NRGBA{0xff, 0xc8, 0x3d, 0xff}
	fireOrange = color.NRGBA{0xff, 0x7a, 0x1a, 0xff}
	fireRed    = color.NRGBA{0xe0, 0x3a, 0x12, 0xff}
	scorch     = color.NRGBA{0x7a, 0x42, 0x14, 0xff}
	toast      = color.NRGBA{0xc9, 0x8a, 0x3c, 0xff}
	char       = color.NRGBA{0x1c, 0x12, 0x0c, 0xff}
	ashGrey    = color.NRGBA{0x5a, 0x55, 0x50, 0xff}
	smokeGrey  = color.NRGBA{0x8a, 0x86, 0x82, 0xff}
)

// ashFlake draws a small turning flake of ash at at, glowing hot (1) to
// cold grey (0).
func ashFlake(ops *op.Ops, seed int, at f32.Point, sz float32, turn float64, hot, alpha float32) {
	if alpha <= 0 {
		return
	}
	var fk clip.Path
	fk.Begin(ops)
	for v := range 4 {
		ang := turn + float64(v)*math.Pi/2 + float64(noise(seed, v, 95))*0.6
		rr := sz * (0.6 + 0.5*noise(seed, v, 96))
		pt := at.Add(f32.Pt(float32(math.Cos(ang))*rr, float32(math.Sin(ang))*rr*(0.5+0.5*float32(math.Abs(math.Cos(turn))))))
		if v == 0 {
			fk.MoveTo(pt)
		} else {
			fk.LineTo(pt)
		}
	}
	fk.Close()
	flake := clip.Outline{Path: fk.End()}.Op()
	if hot > 0 {
		glowDot(ops, at, sz*0.7, fireOrange, hot*alpha*0.45)
	}
	paint.FillShape(ops, withAlpha(mixC(ashGrey, mixC(fireOrange, fireYellow, 0.4), hot), uint8(255*alpha)), flake)
}

// shatter burns the card away like paper: it catches at the bottom, a
// flickering line of fire creeps up it (the paper browning and charring
// just ahead), small flames lick along the edge, and glowing flakes of ash
// break off and float up, cooling to grey, with sparks and a little smoke.
func (a *App) shatter(gtx C, n *noteInfo, w int) D {
	th := thumbHeight(w)
	size := image.Pt(w, th+gtx.Dp(50))
	p := min(1, max(0, float32(gtx.Now.Sub(n.dying))/float32(trashFor)))
	gtx.Execute(op.InvalidateCmd{})
	if p >= 1 {
		return D{Size: size}
	}
	dp := gtx.Metric.PxPerDp
	rad := gtx.Dp(8)
	secs := float32(gtx.Now.Sub(n.dying).Seconds())
	W, H := float32(w), float32(th)

	// The name under the card goes first: the fire starts down there.
	if p < 0.16 {
		k := p / 0.16
		o := paint.PushOpacity(gtx.Ops, 1-k)
		t := op.Offset(image.Pt(gtx.Dp(2), th+gtx.Dp(8)+int(k*float32(gtx.Dp(4))))).Push(gtx.Ops)
		l := material.Body2(a.th, n.name)
		l.Font.Weight, l.Color, l.MaxLines, l.TextSize = font.Medium, cText, 1, unit.Sp(13.5)
		lg := gtx
		lg.Constraints.Min = image.Point{}
		lg.Constraints.Max.X = w - gtx.Dp(4)
		l.Layout(lg)
		t.Pop()
		o.Pop()
	}

	// Where the fire is: y of the burning edge at x, at progress q. It
	// climbs from below the card to above it, the middle leading, the
	// edge rippling and flickering.
	const burnFrom, burnTo = 0.03, 0.84
	lead := 22 * dp
	frontAt := func(x, q float32) float32 {
		k := min(1, max(0, (q-burnFrom)/(burnTo-burnFrom)))
		k = k*k*(3-2*k)*0.35 + k*0.65 // steady, easing in and out a little
		base := H + lead + 6*dp - (H+lead+30*dp)*k
		u := (x - W/2) / (W * 0.45)
		bulge := lead * float32(math.Exp(-float64(u*u)))
		ripple := 4.5*dp*float32(math.Sin(float64(x*0.075/dp+secs*7))) +
			2.5*dp*float32(math.Sin(float64(x*0.19/dp-secs*11))) +
			1.2*dp*float32(math.Sin(float64(x*0.47/dp+secs*19)))
		return base - bulge + ripple
	}
	front := func(q float32) []f32.Point {
		const steps = 48
		pts := make([]f32.Point, steps+1)
		for i := range pts {
			x := W * float32(i) / steps
			pts[i] = f32.Pt(x, frontAt(x, q))
		}
		return pts
	}
	edge := front(p)
	// band: the region from offset above the edge down to the edge.
	band := func(above float32) clip.PathSpec {
		var path clip.Path
		path.Begin(gtx.Ops)
		path.MoveTo(f32.Pt(-2, edge[0].Y-above))
		for _, pt := range edge[1:] {
			path.LineTo(f32.Pt(pt.X, pt.Y-above))
		}
		path.LineTo(f32.Pt(W+2, edge[len(edge)-1].Y))
		for i := len(edge) - 1; i >= 0; i-- {
			path.LineTo(edge[i])
		}
		path.Close()
		return path.End()
	}
	line := func() clip.PathSpec {
		var path clip.Path
		path.Begin(gtx.Ops)
		path.MoveTo(edge[0])
		for _, pt := range edge[1:] {
			path.LineTo(pt)
		}
		return path.End()
	}
	burning := edge[len(edge)/2].Y > -12*dp // the fire is still on the card

	// Smoke, behind everything: soft puffs that rise and spread.
	for i := range 16 {
		r1, r2, r3 := noise(i, 3, 71), noise(i, 3, 72), noise(i, 3, 73)
		born := burnFrom + (burnTo-burnFrom)*r1
		age := (p - born) / (0.3 + 0.25*r2)
		if age <= 0 || age >= 1 {
			continue
		}
		x := W * (0.1 + 0.8*r3)
		at := f32.Pt(x+float32(math.Sin(float64(age*3+r1*7)))*8*dp, frontAt(x, born)-age*(60+50*r2)*dp)
		rr := (8 + 26*age) * dp
		e := image.Rect(int(at.X-rr), int(at.Y-rr), int(at.X+rr), int(at.Y+rr))
		paint.FillShape(gtx.Ops, withAlpha(smokeGrey, uint8(13*(1-age)*min(1, age*4))), clip.Ellipse(e).Op(gtx.Ops))
	}

	// The paper not yet burnt: above the edge.
	{
		card := clip.UniformRRect(image.Rect(0, 0, w, th), rad).Push(gtx.Ops)
		var path clip.Path
		path.Begin(gtx.Ops)
		path.MoveTo(f32.Pt(-2, -2))
		path.LineTo(f32.Pt(W+2, -2))
		path.LineTo(f32.Pt(W+2, edge[len(edge)-1].Y))
		for i := len(edge) - 1; i >= 0; i-- {
			path.LineTo(edge[i])
		}
		path.LineTo(f32.Pt(-2, edge[0].Y))
		path.Close()
		paper := clip.Outline{Path: path.End()}.Op().Push(gtx.Ops)
		paint.Fill(gtx.Ops, cardBG)
		drawThumb(gtx, n, w, th)
		// Heat: the whole sheet warms a little as the fire nears.
		paint.Fill(gtx.Ops, withAlpha(fireOrange, uint8(22*min(1, p/0.25))))
		paper.Pop()
		// Browning ahead of the fire, darker towards it, then the char.
		for _, s := range [...]struct {
			up float32
			c  color.NRGBA
			a  uint8
		}{{30, toast, 45}, {18, toast, 80}, {10, scorch, 120}, {5, scorch, 170}, {2.4, char, 240}} {
			b := clip.Outline{Path: band(s.up * dp)}.Op().Push(gtx.Ops)
			paint.Fill(gtx.Ops, withAlpha(s.c, s.a))
			b.Pop()
		}
		card.Pop()
	}

	// The burning edge itself: a glowing line, flickering.
	if burning {
		flick := 0.85 + 0.15*float32(math.Sin(float64(secs*31)))
		card := clip.UniformRRect(image.Rect(-gtx.Dp(6), -gtx.Dp(6), w+gtx.Dp(6), th+gtx.Dp(6)), rad).Push(gtx.Ops)
		for _, s := range [...]struct {
			wd float32
			c  color.NRGBA
			a  float32
		}{{14, fireRed, 0.14}, {8, fireOrange, 0.3}, {3.6, fireYellow, 0.85}, {1.3, fireWhite, 0.95}} {
			paint.FillShape(gtx.Ops, withAlpha(s.c, uint8(255*s.a*flick)), clip.Stroke{Path: line(), Width: s.wd * dp}.Op())
		}
		card.Pop()

		// Flames licking up along the edge.
		for j := range 11 {
			r1, r2 := noise(j, 5, 81), noise(j, 5, 82)
			x := W * (float32(j) + 0.2 + 0.6*r1) / 11
			y := frontAt(x, p)
			if y < -4*dp || y > H+4*dp {
				continue
			}
			ht := (10 + 13*r2) * dp * (0.65 + 0.35*float32(math.Sin(float64(secs*(17+9*r1)+float32(j)))))
			sway := float32(math.Sin(float64(secs*9+float32(j)*1.7))) * 2.5 * dp
			for k, layer := range [...]struct {
				wf, hf float32
				c      color.NRGBA
				a      uint8
			}{{1, 1, fireOrange, 150}, {0.55, 0.62, fireYellow, 210}} {
				_ = k
				wb := (3.2 + 2*r1) * dp * layer.wf
				h := ht * layer.hf
				var fl clip.Path
				fl.Begin(gtx.Ops)
				fl.MoveTo(f32.Pt(x-wb, y+1*dp))
				fl.QuadTo(f32.Pt(x-wb, y-h*0.55), f32.Pt(x+sway, y-h))
				fl.QuadTo(f32.Pt(x+wb, y-h*0.55), f32.Pt(x+wb, y+1*dp))
				fl.Close()
				paint.FillShape(gtx.Ops, withAlpha(layer.c, layer.a), clip.Outline{Path: fl.End()}.Op())
			}
		}
	}

	// Ash: flakes that break off the edge, glowing, and float up as they
	// cool to grey, turning and wavering.
	for i := range 55 {
		r1, r2, r3, r4 := noise(i, 1, 91), noise(i, 1, 92), noise(i, 1, 93), noise(i, 1, 94)
		born := burnFrom + 0.02 + (burnTo-burnFrom)*r1
		age := (p - born) / (0.32 + 0.3*r2)
		if age <= 0 || age >= 1 {
			continue
		}
		x := W * r3
		y0 := frontAt(x, born)
		if y0 < -6*dp || y0 > H+2*dp {
			continue
		}
		at := f32.Pt(x+float32(math.Sin(float64(age*5+r4*8)))*7*dp+(r4-0.5)*30*dp*age, y0-age*(45+55*r2)*dp)
		ashFlake(gtx.Ops, i, at, (1.4+2.2*r4)*dp, float64(age*(4+6*r2)+r1*6), max(0, 1-age*2.6), (1-age)*min(1, age*8))
	}

	// Sparks: quick bright specks flying up from the fire.
	for i := range 34 {
		r1, r2, r3 := noise(i, 2, 101), noise(i, 2, 102), noise(i, 2, 103)
		born := burnFrom + (burnTo-burnFrom)*r1
		age := (p - born) / (0.14 + 0.16*r2)
		if age <= 0 || age >= 1 {
			continue
		}
		x := W * r3
		y0 := frontAt(x, born)
		if y0 < -6*dp || y0 > H+2*dp {
			continue
		}
		at := f32.Pt(x+(r2-0.5)*40*dp*age, y0-age*(50+70*r1)*dp)
		glowDot(gtx.Ops, at, (0.6+0.7*r2)*dp, mixC(fireYellow, fireWhite, 0.4), (1-age)*(1-age))
	}
	return D{Size: size}
}

// mixC is a mixed k of the way from a to b.
func mixC(a, b color.NRGBA, k float32) color.NRGBA {
	m := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*k + 0.5) }
	return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 0xff}
}

// drawThumb draws n's first page filling a w×th card, as noteCard does.
func drawThumb(gtx C, n *noteInfo, w, th int) {
	if n.thumbSize.X <= 0 {
		return
	}
	sx, sy := float32(w)/float32(n.thumbSize.X), float32(th)/float32(n.thumbSize.Y)
	s, pos := max(sx, sy), f32.Point{}
	if n.thumbSize.X > n.thumbSize.Y {
		s = min(sx, sy)
		pos.Y = (float32(th) - float32(n.thumbSize.Y)*s) / 2
	} else {
		pos.X = (float32(w) - float32(n.thumbSize.X)*s) / 2
	}
	t := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(s, s)).Offset(pos)).Push(gtx.Ops)
	n.thumb.Filter = paint.FilterLinear
	n.thumb.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	t.Pop()
}

// noise is a steady pseudo-random number in [0, 1) for piece i, j.
func noise(i, j, k int) float32 {
	x := uint32(i*73856093 ^ j*19349663 ^ k*83492791)
	x ^= x >> 13
	x *= 0x5bd1e995
	x ^= x >> 15
	return float32(x%10000) / 10000
}

// ---- cards finding their places ----

const (
	cardInFor  = 260 * time.Millisecond
	thumbInFor = 220 * time.Millisecond
)

// watchOrder notices the cards changing order or set in the same place (a
// pin, a sort, a search, a rename, a new notebook), so they glide.
func (a *App) watchOrder(gtx C, shown []*noteInfo) {
	h := &a.homeUI
	if h.known == nil { // what's there when Home first shows isn't new
		h.known = map[string]bool{}
		for _, n := range shown {
			h.known[n.path] = true
		}
	}
	var b strings.Builder
	for _, n := range shown {
		b.WriteString(n.path)
		b.WriteByte(0)
	}
	fmt.Fprint(&b, h.pinned, h.byName)
	where := a.homePage() + "\x00" + a.homeDir()
	if order := b.String(); order != h.order {
		if h.order != "" && where == h.orderAt && !motionOff {
			h.reflowAt = gtx.Now
		}
		h.order = order
	}
	h.orderAt = where
}

// cardIn starts n's card growing and fading into view when it wasn't
// there a moment ago (a search match, a new notebook); the returned func
// ends it.
func (a *App) cardIn(gtx C, n *noteInfo, w int) func() {
	h := &a.homeUI
	if h.known == nil {
		h.known = map[string]bool{}
	}
	fresh := !h.known[n.path] && time.Since(n.mod) < time.Minute // made just now
	h.known[n.path] = true
	gliding := !h.reflowAt.IsZero() && gtx.Now.Sub(h.reflowAt) < reflowFor
	if !motionOff && (fresh || gliding && n.drawn != h.frame-1) {
		n.bornAt = gtx.Now
	}
	n.drawn = h.frame
	el := gtx.Now.Sub(n.bornAt)
	if n.bornAt.IsZero() || el >= cardInFor || motionOff {
		return func() {}
	}
	gtx.Execute(op.InvalidateCmd{})
	k := float32(ease(float64(max(0, el)) / float64(cardInFor)))
	s := 0.9 + 0.1*k
	mid := f32.Pt(float32(w)/2, float32(thumbHeight(w))/2)
	o := paint.PushOpacity(gtx.Ops, k)
	t := op.Affine(f32.AffineId().Scale(mid, f32.Pt(s, s))).Push(gtx.Ops)
	return func() { t.Pop(); o.Pop() }
}

// thumbIn is how far n's picture is into fading in, having just arrived.
func (a *App) thumbIn(gtx C, n *noteInfo) float32 {
	el := gtx.Now.Sub(n.thumbAt)
	if n.thumbAt.IsZero() || el >= thumbInFor || motionOff {
		return 1
	}
	gtx.Execute(op.InvalidateCmd{})
	return float32(ease(float64(max(0, el)) / float64(thumbInFor)))
}
