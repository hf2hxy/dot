package ui

import (
	"fmt"
	"image"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// The style panel (colour & thickness) and the selection's action bar
// float over the page. Both can be dragged off their usual spot: a
// handle band across the top of the style panel, and a grab dot at the
// left of the action bar; each takes the pointer with a Grab on press,
// so its Drag events come to it alone. The offset is kept while the
// panel stays open and forgotten when it closes.
//
// Both are a little see-through by default and each has an opacity
// slider of its own (styleOpacity / barOpacity), drawn by the panels.

type panelDrag struct {
	styleTag struct{} // pointer target of the style panel's handle
	barTag   struct{} // and of the action bar's grab dot

	style, bar         f32.Point // px offset from the usual place
	styleOn, barOn     bool      // the handle is held
	styleID, barID     pointer.ID
	styleAt, barAt     f32.Point      // pointer position when the drag began
	styleFrom, barFrom f32.Point      // the offset when the drag began
	styleLast, barLast f32.Point      // previous pointer position (window px)
	barRect            image.Rectangle // where the action bar was last drawn
	styleRect          image.Rectangle // where the style panel was last drawn
	stylePos, barPos   image.Point     // top-left (window px) of each, as last drawn

	// How solid each panel is (0–1); 0 means the default (panelAlpha).
	styleOpacity, barOpacity float32
	// The panels' opacity sliders (their widget state).
	styleOpF, barOpF widget.Float
}

const (
	// panelAlpha is how see-through the floating panels are until their
	// opacity slider is moved.
	panelAlpha = 0.85
	// handleH is the height (dp) of the style panel's drag band: the
	// whole top strip of the panel takes the drag.
	handleH = 28
)

// alpha is the style panel's (or the action bar's) opacity, the default
// when its slider hasn't been moved.
func (p *panelDrag) alpha(style bool) float32 {
	v := p.barOpacity
	if style {
		v = p.styleOpacity
	}
	if v <= 0 {
		return panelAlpha
	}
	return min(1, v)
}

// styleHandle is the style panel's drag handle: a strip across the top
// of the panel (handleH dp tall) with a short rounded bar drawn in the
// middle. Pressing anywhere on the strip grabs the pointer and drags
// the panel by a.panelDrag.style. w is the panel's inner width in px.
func (a *App) styleHandle(gtx C, w int) D {
	d := &a.panelDrag
	hh := gtx.Dp(handleH)
	sz := image.Pt(w, hh)
	bw, bh := gtx.Dp(44), gtx.Dp(4)
	bar := image.Rect((w-bw)/2, (hh-bh)/2, (w+bw)/2, (hh+bh)/2)
	// The hit area is the whole strip.
	area := clip.Rect{Max: sz}.Push(gtx.Ops)
	event.Op(gtx.Ops, &d.styleTag)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.styleTag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			d.styleOn, d.styleID = true, e.PointerID
			d.styleAt, d.styleFrom = e.Position, d.style
			d.styleLast = e.Position.Add(f32.Pt(float32(d.stylePos.X), float32(d.stylePos.Y)))
			// Keep the drag, even as the pointer leaves the strip.
			gtx.Execute(pointer.GrabCmd{Tag: &d.styleTag, ID: e.PointerID})
		case pointer.Drag:
			if !d.styleOn || e.PointerID != d.styleID {
				continue
			}
			// Use the window position: positions local to the handle move
			// with the panel, which would cancel half the drag.
			p := e.Position.Add(f32.Pt(float32(d.stylePos.X), float32(d.stylePos.Y)))
			d.style = d.style.Add(p.Sub(d.styleLast))
			d.styleLast = p
			gtx.Execute(op.InvalidateCmd{})
		case pointer.Release, pointer.Cancel:
			if e.PointerID == d.styleID {
				d.styleOn = false
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
	// Paint the handle: a small bar in the middle, a little stronger
	// while held.
	col := cBorder
	if d.styleOn {
		col = cAccent
	}
	paint.FillShape(gtx.Ops, col, clip.UniformRRect(bar, bh/2).Op(gtx.Ops))
	cursor := pointer.CursorGrab
	if d.styleOn {
		cursor = pointer.CursorGrabbing
	}
	cursor.Add(gtx.Ops)
	area.Pop()
	return D{Size: sz}
}

// handleBarDrag is the action bar's grab dot: a tall rounded bar at the
// left edge of the pill; pressing it grabs the pointer and dragging it
// moves the bar by a.panelDrag.bar.
func (a *App) handleBarDrag(gtx C) D {
	d := &a.panelDrag
	sz := image.Pt(gtx.Dp(16), gtx.Dp(28))
	area := clip.Rect{Max: sz}.Push(gtx.Ops)
	event.Op(gtx.Ops, &d.barTag)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.barTag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			d.barOn, d.barID = true, e.PointerID
			d.barAt, d.barFrom = e.Position, d.bar
			d.barLast = e.Position.Add(f32.Pt(float32(d.barPos.X), float32(d.barPos.Y)))
			gtx.Execute(pointer.GrabCmd{Tag: &d.barTag, ID: e.PointerID})
		case pointer.Drag:
			if !d.barOn || e.PointerID != d.barID {
				continue
			}
			p := e.Position.Add(f32.Pt(float32(d.barPos.X), float32(d.barPos.Y)))
			d.bar = d.bar.Add(p.Sub(d.barLast))
			d.barLast = p
			gtx.Execute(op.InvalidateCmd{})
		case pointer.Release, pointer.Cancel:
			if e.PointerID == d.barID {
				d.barOn = false
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
	// A tall rounded grip with two short lines inside.
	col := cMuted
	if d.barOn {
		col = cAccent
	}
	grip := image.Rect(gtx.Dp(5), gtx.Dp(6), gtx.Dp(11), sz.Y-gtx.Dp(6))
	paint.FillShape(gtx.Ops, withAlpha(col, 0x40), clip.UniformRRect(grip, gtx.Dp(3)).Op(gtx.Ops))
	for _, y := range []int{gtx.Dp(10), gtx.Dp(15)} {
		r := image.Rect(gtx.Dp(7), y, gtx.Dp(9), y+gtx.Dp(3))
		paint.FillShape(gtx.Ops, col, clip.UniformRRect(r, gtx.Dp(1)).Op(gtx.Ops))
	}
	cursor := pointer.CursorGrab
	if d.barOn {
		cursor = pointer.CursorGrabbing
	}
	cursor.Add(gtx.Ops)
	area.Pop()
	return D{Size: sz}
}

// clampOffset keeps an offset inside the window for a panel of size sz
// whose usual place is at base (top-left px).
func clampOffset(off, base f32.Point, sz, win image.Point) f32.Point {
	x := base.X + off.X
	y := base.Y + off.Y
	x = max(0, min(x, float32(win.X-sz.X)))
	y = max(0, min(y, float32(win.Y-sz.Y)))
	return f32.Pt(x-base.X, y-base.Y)
}

// atShift places w aligned by dir as at/atRect do, then shifted by off
// (px), keeping it inside the window. alpha is the panel's opacity
// (0–1). It returns where w landed.
//
// The widget is measured, then laid out at the shifted offset; the
// pointer handlers inside it see positions in its own frame and the
// layout is not recorded into a macro, so a drag's coordinates are the
// panel's.
func (a *App) atShift(gtx C, dir layout.Direction, in layout.Inset, off f32.Point, alpha float32, w layout.Widget) image.Rectangle {
	// Measure first to know where to put it.
	rec := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	d := w(g)
	rec.Stop() // measured only; drawn below at the shifted place
	sz := d.Size
	base := dir.Position(sz, gtx.Constraints.Max.Sub(image.Pt(gtx.Dp(in.Left)+gtx.Dp(in.Right), gtx.Dp(in.Top)+gtx.Dp(in.Bottom)))).Add(image.Pt(gtx.Dp(in.Left), gtx.Dp(in.Top)))
	off = clampOffset(off, f32.Pt(float32(base.X), float32(base.Y)), sz, gtx.Constraints.Max)
	pos := base.Add(image.Pt(int(off.X), int(off.Y)))
	a.panelDrag.stylePos = pos
	t := op.Offset(pos).Push(gtx.Ops)
	if alpha > 0 && alpha < 1 {
		o := paint.PushOpacity(gtx.Ops, alpha)
		w(gtx)
		o.Pop()
	} else {
		w(gtx)
	}
	t.Pop()
	return image.Rectangle{Min: pos, Max: pos.Add(sz)}
}

// panelOpacitySlider is a floating panel's opacity control: a compact
// slider (10%–100%) with the value shown. f is the slider's own state
// and field is the panel's opacity (0 means the default, panelAlpha).
func (a *App) panelOpacitySlider(gtx C, f *widget.Float, field *float32) D {
	cur := *field
	if cur <= 0 {
		cur = panelAlpha
	}
	if !f.Dragging() {
		f.Value = cur
	}
	if f.Update(gtx) {
		*field = f.Value
	}
	return layout.Inset{Left: 12, Right: 12, Bottom: 8}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return a.text(gtx, "Opacity", cMuted, 12) }),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(120), gtx.Dp(120)
				return layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx C) D {
					s := material.Slider(a.th, f)
					s.Color = cAccent
					return s.Layout(gtx)
				})
			}),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Dp(42)
				return a.text(gtx, fmt.Sprintf("%.0f%%", cur*100), cText, 12)
			}),
		)
	})
}
