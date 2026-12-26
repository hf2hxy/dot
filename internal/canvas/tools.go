package canvas

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"dot/internal/document"
	"dot/internal/ink"
	"dot/internal/stats"
)

// SetTool switches tools, finishing any text edit and dropping the
// selection when leaving the select tool.
//
// Picking the eraser this way remembers the tool used before it, so once
// an erasing stroke is done the canvas can switch back (see revertEraser).
// The pen's eraser end swaps the tool itself (touch.go) and never passes
// through here, so the two never mix.
func (c *Canvas) SetTool(t Tool) {
	if c.editing != nil {
		c.commitText()
	}
	c.ApplyCrop()
	if t != Select {
		c.ClearSelection()
	}
	c.lockHint = nil
	if t == Eraser && c.Tool != Eraser {
		prev := c.Tool
		// The eraser goes back to the tool it covered when that is the pen
		// or the text tool (user, 19 Dec 22:58: "这个原模式要么是笔模式，要么是
		// text 模式，如果之前的模式是 lasso，那就返回 lasso 之前的模式").
		// Lasso or any other tool is not a writing tool to return to: look
		// through it to the last writing tool in the session, and only
		// enable the revert when there is one.
		if !writingTool(prev) {
			prev = c.lastWritingTool
		}
		c.toolBefore, c.eraserRevert = prev, c.EraserRevert && writingTool(prev)
	} else if t == Eraser && c.Tool == Eraser {
		// Plan 69 follow-up (user, 19 Dec 23:21): the auto-cancel has a
		// second cause — pressing E again while the eraser is active means
		// "I don't want to erase any more": cancel back to the tool the
		// eraser covered, same rule as after an erasing stroke.
		if c.eraserRevert {
			prev := c.toolBefore
			c.eraserRevert = false
			c.Tool = prev
			if writingTool(prev) {
				c.lastWritingTool = prev
			}
			return
		}
	} else if t != Eraser {
		c.eraserRevert = false // picked another tool by hand: nothing to go back to
	}
	c.Tool = t
	if writingTool(t) && t != Eraser {
		c.lastWritingTool = t
	}
}

// writingTool reports whether t is a writing tool the eraser can revert
// to (user, 19 Dec 22:58: pen or text — and the highlighter, which the
// existing test also returns to).
func writingTool(t Tool) bool { return t == Pen || t == Highlighter || t == Text }

// revertEraser goes back to the tool that was in use before the eraser
// was picked, once an erasing stroke is over. It does nothing when the
// stroke erased nothing or the eraser was not picked from the tool bar
// (the pen's eraser end restores its own tool).
func (c *Canvas) revertEraser(erased bool) {
	if !c.eraserRevert || !erased {
		return
	}
	prev := c.toolBefore
	c.eraserRevert = false
	if prev == Eraser {
		return
	}
	c.SetTool(prev)
}

func (c *Canvas) press(gtx layout.Context, e pointer.Event) {
	c.snapHeld = e.Modifiers.Contain(key.ModAlt) // plan 28: snapping only while held
	if touchUI {
		// Plan 30: on a touch screen a tap is the only hint there is, so
		// the selection's handles float up on the press and hide again as
		// soon as the press is for something else (a new stroke, a lasso,
		// another shape).
		c.showHandles = c.sel != nil && image.Pt(int(e.Position.X), int(e.Position.Y)).In(c.selScreenRect())
	}
	if c.crop != nil {
		if c.cropPress(e.Position) {
			c.gesture, c.gPage = gCrop, c.crop.page
		} else {
			c.ApplyCrop() // clicking elsewhere finishes the crop
		}
		return
	}
	if c.Tool == Select { // a table's border: drag it to resize the column or row
		if page, pt, ok := c.pageAt(e.Position); ok {
			if d, ok := tableBorderAt(page, pt, 4/c.scale); ok {
				c.tdrag, c.gesture, c.gPage, c.gStart = d, gTableBorder, page, pt
				return
			}
		}
	}
	if c.Tool != Eraser && c.Tool != Laser {
		if page, pt, ok := c.pageAt(e.Position); ok && c.toggleTaskAt(page, pt) {
			c.gesture = gNone // a checkbox in a text box, ticked
			return
		}
	}
	double := e.Time-c.lastTap < 400*time.Millisecond && hypot(e.Position.Sub(c.lastTapAt)) < 8
	c.lastTap, c.lastTapAt = e.Time, e.Position
	if double && (c.Tool == Select || c.Tool == Shape) {
		// Excalidraw-style: double-click a shape to type inside it.
		if page, pt, ok := c.pageAt(e.Position); ok {
			if _, _, hit := c.shapeAt(page, pt); hit || c.arrowAt(page, pt) != nil {
				c.ClearSelection()
				c.startText(page, pt)
				return
			}
		}
	}
	if double && c.sel != nil {
		// Double-clicking the selection's box (its border, or the empty part
		// inside it) asks for the action bar, which otherwise stays hidden.
		if image.Pt(int(e.Position.X), int(e.Position.Y)).In(c.selScreenRect()) {
			c.showBar = true
			return
		}
	}
	// A shape just drawn stays selected with the Shape tool, its handles
	// working, until the next one is started. A stroke made by draw-and-hold
	// is selected too (the pen stays the tool), so its handles can be
	// dragged right away; pressing anywhere else starts a new stroke.
	if (c.Tool == Select || c.Tool == Shape || c.Tool == Pen || c.Tool == Highlighter) && c.sel != nil {
		// Plan 70 §七: the handles keep their original priority (a press on a
		// handle edits the shape). Only the body drag got wider: the gMove
		// test below also accepts the capsule along the selected line.
		if i, ok := c.bendHandleAt(e.Position); ok {
			c.dragHandle = i // plan 36: only the dragged handle shows while moving
			c.startBend(i)
			return
		}
		if i, ok := c.sproutHandleAt(e.Position); ok {
			c.dragHandle = i
			c.startConnect(i, e.Position)
			return
		}
		if c.rotHandleAt(e.Position) {
			c.dragHandle = 0
			c.lift()
			b := c.sel.bounds
			c.sel.pivot = b.Min.Add(b.Max).Mul(0.5)
			c.sel.rotFrom = angleOf(c.local(c.sel.page, e.Position).Sub(c.sel.pivot))
			c.gesture, c.gPage = gRotate, c.sel.page
			return
		}
		if i, ok := c.vertexHandleAt(e.Position); ok {
			c.dragHandle = i
			c.startVertex(i)
			return
		}
		if corner, ok := c.handleAt(e.Position); ok {
			c.dragHandle = corner
			b := c.sel.bounds
			cs := [4]f32.Point{b.Min, {X: b.Max.X, Y: b.Min.Y}, b.Max, {X: b.Min.X, Y: b.Max.Y}}
			c.lift()
			c.sel.anchor, c.gStart = cs[(corner+2)%4], cs[corner]
			c.gesture, c.gPage = gScale, c.sel.page
			return
		}
		if side, ok := c.edgeHandleAt(e.Position); ok {
			c.dragHandle = side
			// A side handle stretches one way only: the opposite side stays
			// put (measured along the lines' middles, so it doesn't creep).
			b, _ := c.SelectionBox()
			mid := b.Min.Add(b.Max).Mul(0.5)
			ends := [4]f32.Point{{X: mid.X, Y: b.Min.Y}, {X: b.Max.X, Y: mid.Y}, {X: mid.X, Y: b.Max.Y}, {X: b.Min.X, Y: mid.Y}}
			c.lift()
			c.sel.anchor, c.gStart = ends[(side+2)%4], ends[side]
			c.stretchY = side%2 == 0
			c.gesture, c.gPage = gStretch, c.sel.page
			return
		}
		// Plan 70 §七 A2: the box OR the capsule along the selected stroke —
		// a thin line has almost no box height, so the capsule is what makes
		// the body draggable anywhere along it. (Widened from 10dp to 16dp
		// with the user's "范围再适当加宽一点".)
		if c.Tool == Select && (image.Pt(int(e.Position.X), int(e.Position.Y)).In(c.selScreenRect()) || c.selStrokeHit(e.Position)) {
			c.lift()
			c.gesture, c.gPage, c.gStart = gMove, c.sel.page, c.local(c.sel.page, e.Position)
			return
		}
	}
	c.lockHint = nil
	page, pt, ok := c.pageAt(e.Position)
	if !ok {
		// Off the paper there's nothing to draw on: drag moves the view
		// (and dragging up past the last page adds one).
		c.ClearSelection()
		c.gesture, c.panLast = gPan, e.Position
		return
	}
	if c.follow != nil && c.follow.page == page && (c.Tool == Pen || c.Tool == Highlighter) {
		pt = c.follow.project(pt) // starting on the instrument's edge
	} else {
		c.follow = nil
	}
	c.gPage, c.gStart, c.gLast = page, pt, pt
	switch c.Tool {
	case Pen, Highlighter:
		c.ClearSelection()                                                   // the shape selected after a draw-and-hold lets go
		c.pauseMarkAt, c.pauseRingPage, c.pauseMarked = time.Time{}, nil, -1 // plan 43: ring & pause tracking start clean
		c.gesture = gInk
		c.markFeedStart() // plan 67 rev: condition 1 — the bottom zone before the pen came down
		pressure, real := c.Input.Begin(pt, e.Time)
		c.engine.Cfg, c.engine.Style, c.engine.Base = c.Ink, c.PenStyle, c.PenWidth
		s := &document.Stroke{Tool: document.ToolPen, Color: c.PenColor, Width: c.PenWidth, Style: c.LineStyle}
		if c.Tool == Highlighter {
			s.Style = ""
			c.engine.Cfg.Taper, c.engine.Style, c.engine.Base = false, ink.Ballpoint, c.HighlighterWidth
			s.Tool, s.Color, s.Width = document.ToolHighlighter, c.HighlighterColor, c.HighlighterWidth
			if c.HighlightSnap {
				prefetchHighlight(page) // the PDF's letters, ready by the time the pen lifts
			}
		}
		c.engine.Begin(pt, pressure, real, e.Time)
		c.inkT = e.Time
		s.Points = c.engine.Points
		if c.Tool == Pen {
			s.Widths = c.engine.Widths
		}
		s.Rainbow = c.Tool == Pen && c.PenStyle == ink.Rainbow
		s.Glitter = c.Tool == Pen && c.PenStyle == ink.Glitter
		c.live, c.snapped = s, false
		c.lastMove, c.moveAt = gtx.Now, e.Position
	case Shape:
		c.ClearSelection() // the shape drawn before lets go
		c.gesture = gShape
		c.live = &document.Stroke{Tool: document.ToolPen, Color: c.PenColor, Width: c.PenWidth,
			Style: c.LineStyle, Points: ink.Build(c.ShapeKind, pt, pt), Sketch: c.Sketch}
		if c.ShapeKind.Bendable() {
			c.live.Shape, c.live.Ctrl = ink.ShapeNames[c.ShapeKind], []f32.Point{pt, pt, pt}
			c.hot = [2]*document.Stroke{c.snapTarget(page, pt, nil), nil} // starting on a box sticks to it
		}
		if c.ShapeKind.Closed() {
			c.live.Fill = c.FillColor
		}
	case Fill:
		c.pour(page, pt)
		stats.Count("fill")
	case Eraser:
		c.gesture, c.erased = gErase, nil
		c.eraseAt(pt)
	case Laser:
		stats.Count("laser")
		c.gesture = gLaser
		c.lasers = append(c.lasers, laserStroke{page: page, pts: []f32.Point{pt}})
	case Text:
		if c.textTargetAt(page, pt) {
			c.startText(page, pt) // a text box, or a shape or arrow to label
		} else {
			c.gesture = gTextBox // a new box: a click, or a drag to set its width
		}
	case Select:
		// Plan 78 (user, 24 Dec): Shift + drag draws a rectangle exactly as
		// large as the user drags it (whatever is inside gets selected; if
		// nothing is, the bar still offers "Float window" of that area).
		shift := e.Modifiers&key.ModShift != 0
		// Plan 70 §七 B2: pressing near a stroke (senseSlop) selects it and
		// goes straight to dragging — one step, no lasso. Shift keeps the
		// old blank behaviour (a lasso) for deliberate marquee work.
		if !shift {
			if l, it, _, ok := c.pickStroke(page, pt, senseSlop/c.scale); ok && l != nil && it != nil {
				if _, isStroke := it.(*document.Stroke); isStroke {
					c.ClearSelection()
					c.sel = newSelection(page, expandGroups(page, []selItem{{l, it}}))
					c.showBar = false
					c.lift()
					c.gesture, c.gPage, c.gStart = gMove, c.sel.page, c.local(c.sel.page, e.Position)
					return
				}
			}
		}
		// Plan 33: a press on empty space (handles and the selected box
		// are handled above) drops the selection. If the lasso was
		// entered by a draw-and-hold snap, the app switches back to the
		// tool it came from while still in Select, so no lasso starts.
		had := c.sel != nil
		c.ClearSelection()
		if had && c.OnLassoCleared != nil {
			c.OnLassoCleared()
			if c.Tool != Select {
				return
			}
		}
		c.lassoRectOn = false
		c.gesture, c.lasso = gLasso, append(c.lasso[:0], pt)
		c.lassoBox = shift
	}
}

func (c *Canvas) drag(gtx layout.Context, e pointer.Event) {
	// Plan 28: snapping only while the modifier is held. (User, 21 Dec: the
	// hold-drag no longer snaps on its own — the plan-70 once-only bypass is
	// gone, so a hold-drag snaps only with Option held, like any drag.)
	c.snapHeld = e.Modifiers.Contain(key.ModAlt)
	if c.gPage == nil {
		return
	}
	if c.gesture == gCrop {
		c.cropDrag(e.Position)
		return
	}
	// Plan 63 defence: these gestures all act on c.sel. If the selection was
	// removed mid-drag (e.g. Delete) without resetting the gesture, bailing
	// out here prevents a nil-pointer panic in the switch below. The primary
	// fix is endSelectionGesture() at the delete site; this is the safety net.
	switch c.gesture {
	case gMove, gRotate, gScale, gStretch, gVertex:
		if c.sel == nil {
			c.gesture = gNone
			return
		}
	}
	pt := c.local(c.gPage, e.Position)
	switch c.gesture {
	case gTextBox:
		c.gLast = pt
	case gTableBorder:
		if d := c.tdrag; d != nil {
			if d.row {
				d.delta = pt.Y - c.gStart.Y
			} else {
				d.delta = pt.X - c.gStart.X
			}
		}
	case gInstMove, gInstRotate:
		c.instDrag(pt)
	case gInk:
		pt = c.guided(pt)
		if e.Kind == pointer.Release {
			return
		}
		if c.snapped {
			// Plan 70: while a held shape sits under the pen, small drift
			// keeps it resting; a real move past the slop grabs the shape —
			// commit, select, pick up the end handle — without lifting.
			// Only a line (straight / single bend / S) or an arrow can be
			// grabbed this way; other shapes keep the old dead zone and are
			// committed and selected on pen-up as before.
			if d := e.Position.Sub(c.moveAt); d.X*d.X+d.Y*d.Y > holdSlop*holdSlop &&
				(c.live.Shape == ink.ShapeNames[ink.Line] || c.live.Shape == ink.ShapeNames[ink.Arrow]) &&
				len(c.live.Ctrl) >= 3 {
				c.startHoldDrag()
			}
			return
		}
		// Only a real move restarts the draw-and-hold countdown. A stylus
		// held on the paper still jitters a few px; comparing against a fixed
		// anchor with a generous slop keeps that noise from cancelling the
		// snap every frame (plans 38-40).
		if d := e.Position.Sub(c.moveAt); d.X*d.X+d.Y*d.Y > holdSlop*holdSlop {
			c.lastMove, c.moveAt = gtx.Now, e.Position
		}
		// Samples Windows bundled into this event come first. (Not in the
		// zoom window, which maps positions with its own scale.)
		if c.zoom == nil || !c.zoom.inPanel {
			for _, m := range c.Input.Merged(e.Time) {
				if m.T > c.inkT && m.T < e.Time {
					c.engine.Add(c.guided(c.local(c.gPage, e.Position.Add(m.Off))), m.Pressure, 0.6/c.scale, m.T)
					c.inkT = m.T
				}
			}
		}
		pressure, _ := c.Input.Next(pt, e.Time)
		c.engine.Add(pt, pressure, 0.6/c.scale, e.Time)
		c.inkT = e.Time
		c.liveAt, c.liveStale = pt, true
	case gShape:
		if e.Modifiers.Contain(key.ModShift) { // square / circle / 45° line
			pt = ink.Constrain(c.ShapeKind, c.gStart, pt)
		}
		if c.live.Ctrl != nil {
			c.live.Ctrl = []f32.Point{c.gStart, c.gStart.Add(pt).Mul(0.5), pt}
			c.live.Points = ink.Curve(c.ShapeKind, c.gStart, c.live.Ctrl[1], pt)
			c.hot[1] = c.snapTarget(c.gPage, pt, c.hot[0])
			aim(c.live, c.hot[0], c.hot[1])
		} else {
			c.shapeOutline(c.live, c.ShapeKind, c.gStart, pt)
		}
	case gBend:
		c.dragBend(pt)
	case gVertex:
		c.dragVertex(pt)
	case gConnect:
		c.dragConnect(pt)
	case gErase:
		c.eraseAt(pt)
	case gLaser:
		l := &c.lasers[len(c.lasers)-1]
		if d := pt.Sub(l.pts[len(l.pts)-1]); d.X*d.X+d.Y*d.Y > sq(1.5/c.scale) {
			l.pts = append(l.pts, pt)
		}
	case gLasso:
		if c.SelectBox || c.lassoBox { // the rectangle from the press to here
			a := c.gStart
			c.lasso = append(c.lasso[:0], a, f32.Pt(pt.X, a.Y), pt, f32.Pt(a.X, pt.Y))
			c.lassoMove = gtx.Now
		} else if d := pt.Sub(c.lasso[len(c.lasso)-1]); d.X*d.X+d.Y*d.Y > sq(2/c.scale) {
			c.lasso = append(c.lasso, pt)
			c.lassoMove = gtx.Now
		}
	case gMove:
		c.sel.move, c.guides = c.snapMove(pt.Sub(c.gStart))
	case gRotate:
		r := angleOf(pt.Sub(c.sel.pivot)) - c.sel.rotFrom
		if e.Modifiers.Contain(key.ModShift) { // snap to 15°
			r = float32(math.Round(float64(r)/(math.Pi/12)) * (math.Pi / 12))
		}
		c.sel.rot = r
	case gScale:
		h := c.gStart.Sub(c.sel.anchor)
		v := pt.Sub(c.sel.anchor)
		if e.Modifiers.Contain(key.ModShift) { // Shift: width and height each follow the pointer
			c.sel.scale = 1
			if h.X != 0 {
				c.sel.sx = stretchFactor(v.X / h.X)
			}
			if h.Y != 0 {
				c.sel.sy = stretchFactor(v.Y / h.Y)
			}
		} else if l2 := h.X*h.X + h.Y*h.Y; l2 > 0 {
			c.sel.sx, c.sel.sy = 1, 1
			c.sel.scale = max(0.05, min(20, (v.X*h.X+v.Y*h.Y)/l2))
		}
	case gStretch:
		h := c.gStart.Sub(c.sel.anchor)
		v := pt.Sub(c.sel.anchor)
		if c.stretchY && h.Y != 0 {
			c.sel.sy = stretchFactor(v.Y / h.Y)
		} else if !c.stretchY && h.X != 0 {
			c.sel.sx = stretchFactor(v.X / h.X)
		}
	}
	c.gLast = pt
}

func (c *Canvas) release(gtx layout.Context, e pointer.Event) {
	c.snapHeld = e.Modifiers.Contain(key.ModAlt) // plan 28: snapping only while held
	// Plan 70: a hold-drag committed its stroke already (startHoldDrag), so
	// the release is a bend finish — but for the auto feed it still counts
	// as the commit of a pen stroke (plan 49's wasInk).
	wasInk := c.gesture == gInk || c.holdDrag // plan 49: only a pen stroke commit may feed the paper
	c.holdDrag = false
	switch c.gesture {
	case gInk:
		if !c.snapped {
			pts, ws := c.engine.Finish(c.guided(c.local(c.gPage, e.Position)))
			if c.follow != nil { // smoothing rounds a little off a curve: back onto the edge
				for i, p := range pts {
					pts[i] = c.follow.project(p)
				}
			}
			c.live.Points = pts
			if c.live.Widths != nil {
				c.live.Widths = ws
			}
			if c.live.Tool == document.ToolHighlighter && c.HighlightSnap {
				if pts, w, ok := snapHighlight(c.gPage, c.live.Points, c.live.Width); ok {
					c.live.Points, c.live.Width = pts, w
				}
			}
		}
		if len(c.live.Points) == 1 { // a tap leaves a dot
			c.live.Points = append(c.live.Points, c.live.Points[0].Add(f32.Pt(0.01, 0)))
			if c.live.Widths != nil {
				c.live.Widths = append(c.live.Widths, c.live.Widths[0])
			}
		}
		c.History.Do(c.Doc, &document.AddItem{Page: c.gPage, Layer: c.gPage.TopLayer(), Item: c.live})
		c.appendItem(c.gPage, c.live)
		stats.Count("stroke")
		if c.live.Tool == document.ToolHighlighter {
			stats.Count("highlight")
		} else if int(c.PenStyle) < len(ink.StyleNames) {
			stats.Count("pen." + ink.StyleNames[c.PenStyle])
		}
		if c.snapped { // made by draw-and-hold: select it, so its handles can be dragged right away
			c.sel = newSelection(c.gPage, []selItem{{c.gPage.TopLayer(), c.live}})
			c.showBar = false
			if c.OnSnapped != nil {
				c.OnSnapped()
			}
		}
	case gShape:
		if d := c.gLast.Sub(c.gStart); d.X*d.X+d.Y*d.Y > 1 {
			c.History.Do(c.Doc, &document.AddItem{Page: c.gPage, Layer: c.gPage.TopLayer(), Item: c.live})
			c.appendItem(c.gPage, c.live)
			stats.Count("shape")
			// Select it, so it can be resized, bent or restyled right away.
			c.sel = newSelection(c.gPage, []selItem{{c.gPage.TopLayer(), c.live}})
			c.showBar = false
		}
	case gBend:
		c.finishBend()
	case gVertex:
		c.finishVertex()
	case gConnect:
		c.finishConnect(e.Position)
	case gErase:
		erased := len(c.erased) > 0
		if erased {
			c.History.Push(c.Doc, c.erased) // already applied while dragging
			stats.Count("erase")
		}
		c.erased = nil
		// Plan 66 (user, 19 Dec; rest 2 s since 20 Dec): the rest is defined
		// by STROKES only — the eraser neither starts nor stops that clock.
		// So an erasing gesture does NOT cancel a deferred feed an earlier
		// pen commit armed; the gesture gate holds it, and once the eraser is
		// released the feed runs if the rest has passed and the spatial rule
		// holds.
		c.revertEraser(erased)
	case gLaser:
		c.lasers[len(c.lasers)-1].end = c.now
	case gLasso:
		tap := len(c.lasso) < 3 || polyLen(c.lasso) < 6/c.scale
		c.selectLasso(c.gPage, c.lasso)
		if c.sel != nil {
			stats.Count("lasso")
		}
		if tap && c.sel == nil && c.OnLassoBlankTap != nil {
			// Plan 76 (user, 21 Dec): a lasso tap on empty space — a click,
			// not a drawn loop — leaves the lasso, whatever tool it came
			// from. Checked at release so a press doesn't exit before a loop
			// can be drawn.
			c.OnLassoBlankTap()
		}
		// Plan 78: a Shift-dragged rectangle stays as the "Float window"
		// area until the float bar goes. The selection (if any) is the
		// usual one, from selectLasso above.
		if c.lassoBox && !tap && c.gPage != nil {
			pts := polyBoundsRect(c.lasso)
			if len(pts) == 4 {
				c.lassoRect = document.Rect{Min: pts[0], Max: pts[2]}
				c.lassoRectPg, c.lassoRectOn = c.gPage, true
			}
			c.lassoBox = false
		}
	case gMove, gScale, gStretch, gRotate:
		c.bake()
	case gCrop:
		c.crop.handle = -1
	case gTextBox:
		c.finishTextBox()
	case gTableBorder:
		c.finishTableDrag()
	}
	c.gesture, c.live, c.gPage, c.hot, c.guides, c.follow = gNone, nil, nil, [2]*document.Stroke{}, nil, nil
	c.dragHandle = -1 // plan 36: no handle is being dragged any more
	if wasInk {
		// Plan 49: a pen stroke just committed — the only event that may feed
		// the paper (scroll up one line near the bottom). The only condition
		// is the bottom zone holding a stroke (18 Dec 23:12).
		c.checkAutoFeed(gtx)
	}
}

// cancelGesture discards an in-progress gesture (e.g. on pointer.Cancel)
// without committing unfinished ink, shapes, bends, or connectors.
func (c *Canvas) cancelGesture() {
	c.follow, c.tdrag = nil, nil
	switch c.gesture {
	case gBend:
		if c.bend != nil {
			delete(c.skip, c.bend.old)
			if c.bend.label != nil {
				delete(c.skip, c.bend.label)
			}
			c.bend = nil
		}
	case gVertex:
		if c.ver != nil {
			delete(c.skip, c.ver.old)
			c.ver = nil
		}
	case gConnect:
		c.conn = nil
	case gErase:
		erased := len(c.erased) > 0
		if erased {
			c.History.Push(c.Doc, c.erased)
		}
		c.erased = nil
		c.revertEraser(erased)
	case gLaser:
		if len(c.lasers) > 0 {
			c.lasers[len(c.lasers)-1].end = c.now
		}
	case gLasso:
		c.lasso = nil
		c.lassoBox = false
	case gMove, gScale, gStretch, gRotate:
		if c.sel != nil {
			c.bake()
		}
	case gCrop:
		if c.crop != nil {
			c.crop.handle = -1
		}
	}
	c.gesture, c.live, c.gPage, c.hot, c.guides = gNone, nil, nil, [2]*document.Stroke{}, nil
	c.snapped, c.liveStale, c.holdDrag = false, false, false // plan 70: reset the hold-drag flag too
	c.dragHandle = -1                                        // plan 36
}

// refreshLive updates the stroke being written from the pen engine, once
// a frame: a pen can deliver several samples a frame, and the preview,
// which costs more as the stroke grows, is only drawn once.
func (c *Canvas) refreshLive() {
	if !c.liveStale {
		return
	}
	c.liveStale = false
	if c.gesture != gInk || c.snapped || c.live == nil {
		return
	}
	pts, ws := c.engine.Live(c.liveAt)
	c.live.Points = pts
	if c.live.Widths != nil {
		c.live.Widths = ws
	}
}

// checkLassoHold: keeping the pen still at the end of a lasso (without
// lifting it) selects what it circled and turns into a move, so the
// selection can be dragged right away.
func (c *Canvas) checkLassoHold(gtx layout.Context) {
	if c.gesture != gLasso || c.sel != nil {
		return
	}
	if len(c.lasso) < 3 || polyLen(c.lasso) < 12/c.scale {
		return
	}
	if wait := c.lassoMove.Add(holdSnap); gtx.Now.Before(wait) {
		gtx.Execute(op.InvalidateCmd{At: wait})
		return
	}
	// The pen never lifted, so the move gesture's origin is the point
	// where it stopped. Without this, gMove measures its drag from the
	// lasso's start (gStart), and the selection box jumps by the whole
	// start→hold distance (the item still lands in the right place
	// because it's only baked on release).
	holdPt := c.lasso[len(c.lasso)-1]
	if c.SelectBox && len(c.lasso) == 4 { // rectangle: the pen is at lasso[2], not the last corner
		holdPt = c.lasso[2]
	}
	// Plan 62: select the rectangle enclosed by four lines — horizontal and
	// vertical through the lasso's start and its hold (pen-stop) point — not
	// the freehand path the pen happened to draw. On the way in, the lasso
	// can wander anywhere; the two corners are what matter. If the trail
	// closed into a loop (start ≈ stop), those four lines collapse to one
	// point; fall back to the rectangle the whole trail spans.
	region := selectRect(c.lasso[0], holdPt)
	if hypot(holdPt.Sub(c.lasso[0])) < 12/c.scale {
		region = polyBoundsRect(c.lasso)
	}
	c.selectLasso(c.gPage, region)
	if c.sel == nil {
		return
	}
	c.lasso = c.lasso[:0]
	c.gStart = holdPt
	c.gesture = gMove
}

// checkHold implements "draw and hold": keeping the pen still for a
// moment at the end of a stroke snaps it to a clean shape.
//
// Plan 43 (user decision, 18 Dec, overriding plan 28 for hold-snap): a
// pause is the ONLY trigger for one-stroke shapes — no Option/Alt and no
// setting switches it on. A mid-stroke pause (see ink/engine.go
// pauseMark) gives a polyline — a V, a straight angle, several sides —
// and resting at the end gives a held shape: arrow, line, parabola or
// closed shape. The user's three observations (hold Option first, draw,
// rests at the end -> snaps) are the intended behaviour.
func (c *Canvas) checkHold(gtx layout.Context) {
	if c.gesture != gInk || c.snapped || len(c.engine.Points) < 5 || c.follow != nil {
		return
	}
	// The pen rests: no pointer events arrive (Gio does not repaint while
	// the pen is still), so schedule wake-ups at the pause mark and at
	// holdSnap to run the checks below even with a silent pen.
	rested := gtx.Now.Sub(c.lastMove)
	if wait := c.lastMove.Add(ink.PauseMark); gtx.Now.Before(wait) {
		gtx.Execute(op.InvalidateCmd{At: wait})
	} else {
		c.engine.NoteRest(rested) // provisional pause at the newest point (shows the ring)
	}
	// The pause ring shows a mid-stroke pause was recorded (always on).
	if pause := c.engine.Pauses; len(pause) > 0 {
		if last := pause[len(pause)-1]; last != c.pauseMarked {
			c.pauseMarked = last
			c.pauseMarkAt, c.pauseMarkPt, c.pauseRingPage = gtx.Now, c.engine.Points[last], c.gPage
		}
	}
	if wait := c.lastMove.Add(holdSnap); gtx.Now.Before(wait) {
		gtx.Execute(op.InvalidateCmd{At: wait})
		return
	}
	// The pen has been still for the full holdSnap: if it never moved on
	// from the newest point, any pause there was a hold, not a corner —
	// drop it so the stroke can hold-snap to its shape (plan 43: a
	// deliberate pause is one the pen moved on from).
	c.engine.DropRestPause()
	kind, pts := ink.RecognizeWith(c.engine.Points, c.engine.Pauses)
	c.lastMove = gtx.Now.Add(holdSnap) // don't retry every frame
	if kind == ink.NoShape {
		return
	}
	// Make the shape the Shape tool would have drawn: same fields, same
	// handles when selected (a line's two ends and middle bend handle; a
	// rectangle's corners and edges; a triangle's corners; an ellipse).
	switch kind {
	case ink.Arrow:
		if len(pts) == 2 {
			a, b := snapAxis(pts[0], pts[1]) // plan 48: near-axis arrows go level/upright
			c.live.Shape = ink.ShapeNames[ink.Arrow]
			c.live.Ctrl = []f32.Point{a, a.Add(b).Mul(0.5), b}
			c.live.Points = ink.Curve(ink.Arrow, a, c.live.Ctrl[1], b)
		}
	case ink.Line:
		if len(pts) == 2 {
			a, b := pts[0], pts[1]
			c.live.Shape = ink.ShapeNames[ink.Line]
			c.live.Ctrl = []f32.Point{a, a.Add(b).Mul(0.5), b}
			c.live.Points = ink.Curve(ink.Line, a, c.live.Ctrl[1], b)
			// Plan 43/44: a snapped line has the ordinary three handles
			// (ends and middle), like a line dragged with the Shape tool;
			// the plan-39 quarter-handle machinery is gone.
		} else if len(pts) == 3 {
			// A single-bend curve is a Line whose bend handle is not
			// at the midpoint (plan 39).
			c.live.Shape = ink.ShapeNames[ink.Line]
			c.live.Ctrl = append([]f32.Point(nil), pts...)
			c.live.Points = ink.Curve(ink.Line, pts[0], pts[1], pts[2])
		} else if len(pts) == 4 {
			// An S-curve is a Line held as a cubic Bézier (plan 40).
			c.live.Shape = ink.ShapeNames[ink.Line]
			c.live.Ctrl = append([]f32.Point(nil), pts...)
			c.live.Points = ink.Curve3(ink.Line, pts[0], pts[1], pts[2], pts[3])
		}
	case ink.Rect, ink.Ellipse:
		lo, hi := pointsBox(pts)
		c.buildOutline(c.live, kind, lo, hi, 0)
	case ink.Triangle:
		// Use the three corners the stroke actually has (pts is closed:
		// corner 0 repeated at the end), not an upright isosceles template.
		if len(pts) >= 4 {
			c.live.Shape = ""
			c.live.Verts = append([]f32.Point(nil), pts[:3]...)
			c.live.Corner = 0
			c.live.Points = ink.RoundPoly(c.live.Verts, 0)
		} else {
			lo, hi := pointsBox(pts)
			c.buildOutline(c.live, ink.Triangle, lo, hi, 0)
		}
	case ink.Polyline:
		// Plan 43: an open polyline from a paused one-stroke drawing. Its
		// vertices are the paused points, kept chain-style in Verts (plan 44
		// adds a bend control per side); Points is the straight sides.
		c.live.Shape = ink.ShapeNames[ink.Polyline]
		c.live.Verts = append([]f32.Point(nil), pts...)
		c.live.Corner = 0
		c.live.Points = ink.PolylinePoints(c.live.Verts)
	case ink.Polygon:
		// Plan 42: an irregular polygon keeps its corners in Verts, so it
		// gets the same draggable vertex handles as a triangle or box.
		lo, hi := pointsBox(pts)
		if v := ink.OutlineVerts(pts, hypot(hi.Sub(lo))); len(v) >= 3 {
			c.live.Shape = ""
			c.live.Verts = append([]f32.Point(nil), v...)
			c.live.Corner = 0
			c.live.Points = ink.RoundPoly(c.live.Verts, 0)
		} else {
			c.live.Points = pts
		}
	default: // other shapes keep the simplified outline
		c.live.Points = pts
	}
	if kind.Closed() && c.live.Fill.A == 0 { // a closed shape gets a faint tint under it
		c.live.Fill = faintTint(c.live.Color)
	}
	c.snapped = true
	if c.live.Widths != nil {
		c.live.Widths = nil
	}
}

// startHoldDrag implements plan 70: the pen moved past the stillness slop
// after a draw-and-hold snap, without lifting. The held shape is committed
// right away (the same commit a snapped release would do), selected, and
// its end handle is picked up as a bend drag (gBend): the far end stays
// anchored while the tip turns / stretches under the pen. (User, 21 Dec:
// the hold-drag no longer snaps on its own — the plan-70 once-only snapping
// is off; the drag snaps only while Option is held, plan 28 as for any drag.)
func (c *Canvas) startHoldDrag() {
	c.History.Do(c.Doc, &document.AddItem{Page: c.gPage, Layer: c.gPage.TopLayer(), Item: c.live})
	c.appendItem(c.gPage, c.live)
	stats.Count("stroke")
	if c.live.Tool == document.ToolHighlighter {
		stats.Count("highlight")
	} else if int(c.PenStyle) < len(ink.StyleNames) {
		stats.Count("pen." + ink.StyleNames[c.PenStyle])
	}
	c.sel = newSelection(c.gPage, []selItem{{c.gPage.TopLayer(), c.live}})
	c.showBar = false
	if c.OnSnapped != nil {
		c.OnSnapped()
	}
	// The ink session is over (the shape replaced its points); clear the
	// pause ring so it does not survive into the drag. engine.Begin resets
	// itself on the next press.
	c.pauseMarkAt, c.pauseRingPage, c.pauseMarked = time.Time{}, nil, -1 // plan 43 leftovers
	c.snapped = false                                                    // consumed by the drag
	c.holdDrag = true                                                    // release must still feed the paper (plan 49)
	// (User, 21 Dec: no c.snapHeld = true here — the hold-drag no longer
	// snaps without Option; drag() keeps snapHeld to the modifier as usual.)
	c.startBend(len(c.live.Ctrl) - 1) // the end handle: index 2, or 3 on an S-curve
}

// snapAxis snaps a one-stroke arrow's shaft (a→b) to horizontal or vertical
// only when it is drawn nearly level (±10° of the x axis) or nearly upright
// (80°–100°) — plan 48, as adjusted by the user on 18 Dec (no 45° rule).
// The tail a stays put; only the corresponding coordinate of the tip moves,
// so the arrow's direction and the length of its main component are kept.
func snapAxis(a, b f32.Point) (f32.Point, f32.Point) {
	dx, dy := b.X-a.X, b.Y-a.Y
	deg := float32(math.Atan2(math.Abs(float64(dy)), math.Abs(float64(dx)))) * 180 / math.Pi // 0..90
	switch {
	case deg <= 10: // within ±10° of the x axis → level
		return a, f32.Pt(b.X, a.Y)
	case deg >= 80: // within 10° of the y axis (80°–100°) → upright
		return a, f32.Pt(a.X, b.Y)
	}
	return a, b // any other angle: left as drawn
}

// faintTint is the light, mostly transparent tint laid under a closed
// shape made by "draw and hold": the pen's colour at very low opacity, so
// the page stays readable and words show through.
func faintTint(c color.NRGBA) color.NRGBA {
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 28}
}

// isFaintTint reports whether f is a tint like faintTint's (alpha ≤ 32):
// the auto tint under snapped shapes, not a fill the user chose.
func isFaintTint(f color.NRGBA) bool { return f.A > 0 && f.A <= 32 }

// ---- eraser ----

func (c *Canvas) eraseAt(pt f32.Point) {
	page := c.gPage
	for _, l := range page.Layers {
		if l.Hidden {
			continue
		}
		for i := len(l.Items) - 1; i >= 0; i-- {
			// Plan 69 (user, 19 Dec): the eraser also removes a text box
			// (*document.RawElement with Name "text"): touching its box
			// removes the whole text element (partial character erasing is
			// not attempted). Locked boxes and other raw elements (images,
			// etc.) stay untouched.
			if r, ok := l.Items[i].(*document.RawElement); ok {
				if r.Name == "text" && !document.IsLocked(r) {
					if b, ok := document.ItemBounds(r); ok && b.Expand(c.EraserRadius).Contains(pt) {
						cmd := &document.RemoveItem{Page: page, Layer: l, Item: r}
						cmd.Apply(c.Doc)
						c.erased = append(c.erased, cmd)
					}
				}
				continue
			}
			s, ok := l.Items[i].(*document.Stroke)
			if !ok || s.Locked {
				continue
			}
			// The eraser on the faint tint inside a closed shape removes
			// just the tint, leaving the outline; a stroke on the outline
			// still goes through the usual remove / split path.
			if isFaintTint(s.Fill) && len(s.Points) > 2 && s.Bounds().Expand(c.EraserRadius).Contains(pt) &&
				pointInPoly(pt, s.Points) {
				n := s.Clone()
				n.Fill = color.NRGBA{}
				cmd := &document.Splice{Page: page, Layer: l, Old: s, New: []document.Item{n}}
				cmd.Apply(c.Doc)
				c.erased = append(c.erased, cmd)
				continue
			}
			if !s.Bounds().Expand(c.EraserRadius).Contains(pt) || !hits(s, pt, c.EraserRadius) {
				continue
			}
			var cmd document.Command
			if c.EraserMode == ErasePartial {
				pieces, changed := splitStroke(s, pt, c.EraserRadius)
				if !changed {
					continue
				}
				cmd = &document.Splice{Page: page, Layer: l, Old: s, New: pieces}
				c.puffStroke(page, s, pt, false)
			} else {
				cmd = &document.RemoveItem{Page: page, Layer: l, Item: s}
				c.puffStroke(page, s, pt, true)
			}
			cmd.Apply(c.Doc)
			c.erased = append(c.erased, cmd)
		}
	}
}

func hits(s *document.Stroke, p f32.Point, r float32) bool {
	for i := range s.Points {
		a := s.Points[i]
		b := a
		if i+1 < len(s.Points) {
			b = s.Points[i+1]
		}
		lim := r + s.WidthAt(i)/2
		if segDist2(p, a, b) <= lim*lim {
			return true
		}
	}
	return false
}

// splitStroke cuts the part of s within r of p, returning the pieces left.
func splitStroke(s *document.Stroke, p f32.Point, r float32) ([]document.Item, bool) {
	// Densify so a long segment can be cut in the middle.
	step := max(r/3, 0.3)
	var pts []f32.Point
	var ws []float32
	for i, a := range s.Points {
		pts, ws = append(pts, a), append(ws, s.WidthAt(i))
		if i+1 == len(s.Points) {
			break
		}
		b := s.Points[i+1]
		d := b.Sub(a)
		n := int(hypot(d) / step)
		for k := 1; k < n; k++ {
			t := float32(k) / float32(n)
			pts = append(pts, a.Add(d.Mul(t)))
			ws = append(ws, s.WidthAt(i)+(s.WidthAt(i+1)-s.WidthAt(i))*t)
		}
	}
	var pieces []document.Item
	changed := false
	start := -1
	flush := func(end int) {
		if start >= 0 && end-start >= 2 {
			n := &document.Stroke{Tool: s.Tool, Color: s.Color, Width: s.Width, Extra: s.Extra,
				Points: append([]f32.Point(nil), pts[start:end]...)}
			if s.Widths != nil {
				n.Widths = append([]float32(nil), ws[start:end]...)
			}
			pieces = append(pieces, n)
		}
		start = -1
	}
	for i, q := range pts {
		if d := q.Sub(p); d.X*d.X+d.Y*d.Y < r*r {
			changed = true
			flush(i)
			continue
		}
		if start < 0 {
			start = i
		}
	}
	flush(len(pts))
	return pieces, changed
}

func hypot(p f32.Point) float32 {
	return float32(sqrt(float64(p.X*p.X + p.Y*p.Y)))
}

func segDist2(p, a, b f32.Point) float32 {
	ab, ap := b.Sub(a), p.Sub(a)
	l2 := ab.X*ab.X + ab.Y*ab.Y
	t := float32(0)
	if l2 > 0 {
		t = max(0, min(1, (ap.X*ab.X+ap.Y*ab.Y)/l2))
	}
	d := ap.Sub(ab.Mul(t))
	return d.X*d.X + d.Y*d.Y
}

// ---- selection ----

type selItem struct {
	layer *document.Layer
	item  document.Item
}

type selection struct {
	page  *document.Page
	items []selItem
	// followers: arrows stuck to the selection, re-aimed as it moves.
	followers []follower
	bounds    document.Rect // page pt, before the live transform
	lifted    bool
	drawing   *op.Ops // the lifted items, recorded once (see draw)
	drawn     op.CallOp
	move      f32.Point
	scale     float32
	anchor    f32.Point
	// rot turns the selection about pivot (radians, clockwise); rotFrom
	// is the pointer's angle when the turn began.
	rot, rotFrom float32
	pivot        f32.Point
	// sx, sy stretch the width and height on their own (about anchor);
	// unlike scale they leave line thickness alone. 0 means 1.
	sx, sy float32
}

// draw draws the lifted items. They don't change while they're dragged, so
// they are recorded once: drawn anew each frame, moving a full page's ink
// kept two cores busy. veil (plan 76) lets a picture keep its eye-comfort
// veil while it is dragged.
func (s *selection) draw(ops *op.Ops, veil *Canvas) {
	if s.drawing == nil {
		s.drawing = new(op.Ops)
		m := op.Record(s.drawing)
		items := make([]document.Item, len(s.items))
		for i, si := range s.items {
			items[i] = si.item
		}
		drawItems(s.drawing, items, 0, veil)
		s.drawn = m.Stop()
	}
	s.drawn.Add(ops)
}

// stretch is the selection's live width and height factors.
func (s *selection) stretch() (float32, float32) {
	sx, sy := s.sx, s.sy
	if sx == 0 {
		sx = 1
	}
	if sy == 0 {
		sy = 1
	}
	return sx, sy
}

// stretchFactor keeps a dragged stretch from collapsing or turning
// inside out.
func stretchFactor(f float32) float32 { return max(0.02, min(50, f)) }

func (s *selection) transform() (f32.Affine2D, float32) {
	sc := s.scale
	if sc == 0 {
		sc = 1
	}
	sx, sy := s.stretch()
	return f32.AffineId().Scale(s.anchor, f32.Pt(sc*sx, sc*sy)).Rotate(s.pivot, s.rot).Offset(s.move), sc
}

func newSelection(page *document.Page, items []selItem) *selection {
	if len(items) == 0 {
		return nil
	}
	s := &selection{page: page, items: items}
	s.recomputeBounds()
	return s
}

func (s *selection) recomputeBounds() {
	first := true
	for _, si := range s.items {
		r, ok := document.ItemBounds(si.item)
		if !ok {
			continue
		}
		if first {
			s.bounds, first = r, false
			continue
		}
		s.bounds.Min = f32.Pt(min(s.bounds.Min.X, r.Min.X), min(s.bounds.Min.Y, r.Min.Y))
		s.bounds.Max = f32.Pt(max(s.bounds.Max.X, r.Max.X), max(s.bounds.Max.Y, r.Max.Y))
	}
}

func (c *Canvas) HasSelection() bool { return c.sel != nil }

// IsDragging reports whether a selection is being moved or reshaped
// (used to ignore shortcut-driven tool switches mid-gesture).
func (c *Canvas) IsDragging() bool {
	switch c.gesture {
	case gMove, gScale, gStretch, gRotate, gVertex, gBend:
		return true
	}
	return false
}

func (c *Canvas) ClearSelection() {
	c.CommitRestyle()
	if c.sel != nil && c.sel.lifted {
		c.bake()
	}
	c.sel = nil
	c.showBar = false
	c.showHandles = false
	c.lassoRectOn, c.lassoRectPg = false, nil // plan 78: the bar's area goes with the selection
}

// SelectionRect is the selection's on-screen box.
func (c *Canvas) SelectionRect() (image.Rectangle, bool) {
	if c.sel == nil || c.gesture == gMove || c.gesture == gScale || c.gesture == gStretch || c.gesture == gRotate || c.gesture == gVertex {
		return image.Rectangle{}, false
	}
	return c.selScreenRect(), true
}

// SelectionBarRect is the selection's on-screen box when the action bar
// should show: a selection no longer pops the bar by itself (it only
// shows its handles); a double-click on the box or its empty part asks
// for it (see press).
//
// Plan 78: a Shift-dragged rectangle shows the bar at the rectangle
// itself, even with nothing selected inside it (then only "Float window"
// is offered).
func (c *Canvas) SelectionBarRect() (image.Rectangle, bool) {
	if c.LassoRectOn() {
		return c.lassoRectScreen(), true
	}
	if !c.showBar {
		return image.Rectangle{}, false
	}
	return c.SelectionRect()
}

// LassoRectOn reports whether a Shift-dragged rectangle is live (plan 78).
func (c *Canvas) LassoRectOn() bool {
	return c.lassoRectOn && c.lassoRectPg != nil && c.gesture != gLasso
}

// LassoRect returns the live rectangle in page items' coordinates.
func (c *Canvas) LassoRect() (document.Rect, bool) {
	if !c.LassoRectOn() {
		return document.Rect{}, false
	}
	return c.lassoRect, true
}

// LassoRectPage is the page the live rectangle was drawn on.
func (c *Canvas) LassoRectPage() *document.Page {
	if !c.LassoRectOn() {
		return nil
	}
	return c.lassoRectPg
}

// LassoRectScreen is the live rectangle's on-screen box.
func (c *Canvas) LassoRectScreen() (image.Rectangle, bool) {
	if !c.LassoRectOn() {
		return image.Rectangle{}, false
	}
	return c.lassoRectScreen(), true
}

// ClearLassoRect drops the rectangle when its bar is dismissed.
func (c *Canvas) ClearLassoRect() {
	c.lassoRectOn, c.lassoRectPg, c.lassoRect = false, nil, document.Rect{}
}

func (c *Canvas) lassoRectScreen() image.Rectangle {
	r := c.lassoRect
	lo := c.toScreen(c.lassoRectPg, r.Min)
	hi := c.toScreen(c.lassoRectPg, r.Max)
	return image.Rect(int(lo.X), int(lo.Y), int(hi.X), int(hi.Y))
}

// ShowSelectionBar is whether the action bar is showing for the
// selection (its own row in the UI).
func (c *Canvas) ShowSelectionBar() bool { return c.showBar }

// selectionHasStroke reports whether the current selection holds at least one
// pen/ink stroke (plan 68: only such selections get the dotted box outline).
func (c *Canvas) selectionHasStroke() bool {
	if c.sel == nil {
		return false
	}
	for _, si := range c.sel.items {
		if _, ok := si.item.(*document.Stroke); ok {
			return true
		}
	}
	return false
}

// selectionMoving reports whether the selection is in motion right now
// (plan 68 follow-up): being dragged as a whole (gMove), or reshaped by a
// handle (dragging: bend / connect / rotate / vertex / scale / stretch).
// At rest the gesture is gNone and the dotted box shows; in motion it hides.
func (c *Canvas) selectionMoving(handleDragging bool) bool {
	return c.gesture == gMove || handleDragging
}

// selectionBoxDotted reports whether the selection's dotted box is drawn.
// Plan 68: it shows for a selection that holds a stroke while it is at
// rest (not being moved or reshaped). Plan 76 (21 Dec): a lasso hold that
// selected a rectangle and armed a move (gesture gMove, no displacement
// yet) is also at rest — its box gets the same dotted outline, whatever
// the items (text or images too).
func (c *Canvas) selectionBoxDotted(handleDragging bool) bool {
	heldStill := c.gesture == gMove && c.sel != nil && c.sel.move == (f32.Point{})
	return (c.selectionHasStroke() || heldStill) && (!c.selectionMoving(handleDragging) || heldStill)
}

func (c *Canvas) selScreenRect() image.Rectangle {
	if c.sel == nil {
		return image.Rectangle{}
	}
	m, _ := c.sel.transform()
	bd := c.sel.bounds
	lo, hi := f32.Pt(1e9, 1e9), f32.Pt(-1e9, -1e9)
	for _, q := range []f32.Point{bd.Min, bd.Max, {X: bd.Min.X, Y: bd.Max.Y}, {X: bd.Max.X, Y: bd.Min.Y}} {
		p := c.toScreen(c.sel.page, m.Transform(q)) // all four corners: it may be turning
		lo, hi = f32.Pt(min(lo.X, p.X), min(lo.Y, p.Y)), f32.Pt(max(hi.X, p.X), max(hi.Y, p.Y))
	}
	const pad = 8
	return image.Rect(int(lo.X)-pad, int(lo.Y)-pad, int(hi.X)+pad, int(hi.Y)+pad)
}

func (c *Canvas) handleAt(p f32.Point) (int, bool) {
	r := c.selScreenRect()
	cs := [4]image.Point{r.Min, {X: r.Max.X, Y: r.Min.Y}, r.Max, {X: r.Min.X, Y: r.Max.Y}}
	for i, q := range cs {
		if d := p.Sub(f32.Pt(float32(q.X), float32(q.Y))); d.X*d.X+d.Y*d.Y < 14*14 {
			return i, true
		}
	}
	return 0, false
}

// handleStyle picks how a selection handle is painted (plan 30): normally
// a tiny, barely-there dot so the selection stays clean; larger and lit up
// under the mouse, or while it is being dragged.
func (c *Canvas) handleStyle(gtx layout.Context, hot bool) (r int, fill color.NRGBA) {
	grow := hot || (c.gesture != gNone && c.gesture != gMove)
	if grow {
		r = gtx.Dp(5)
		fill = Accent
	} else {
		r = max(2, gtx.Dp(2))
		fill = Accent
		fill.A = 0x66
	}
	return r, fill
}

// dragging reports whether a selection handle is being dragged right now
// (plan 36), and which one.
func (c *Canvas) dragging() (int, bool) {
	switch c.gesture {
	case gBend, gConnect, gRotate, gVertex, gScale, gStretch:
		return c.dragHandle, true
	}
	return -1, false
}

func (c *Canvas) drawSelectionChrome(gtx layout.Context) {
	if c.sel == nil {
		// Plan 78: a Shift-dragged rectangle with nothing selected keeps its
		// dashed outline on screen while its bar is up.
		if c.LassoRectOn() {
			r := c.lassoRectScreen()
			pts := []f32.Point{{X: float32(r.Min.X), Y: float32(r.Min.Y)}, {X: float32(r.Max.X), Y: float32(r.Min.Y)},
				{X: float32(r.Max.X), Y: float32(r.Max.Y)}, {X: float32(r.Min.X), Y: float32(r.Max.Y)}}
			fill := Accent
			fill.A = 0x14
			paint.FillShape(gtx.Ops, fill, clip.Rect(r).Op())
			dashedPolyline(gtx, pts, true, 3.4)
		}
		return
	}
	// Plan 30: on a touch screen the handles only float up after a tap on
	// the selection. With a mouse they always show (tiny), and grow under
	// the pointer.
	if touchUI && !c.showHandles {
		return
	}
	// Plan 36: while one handle is being dragged, hide the rest — only the
	// handle under the pointer is drawn, so the shape itself stays clear.
	dragIdx, dragging := c.dragging()
	r := c.selScreenRect()
	// Plan 68 (user, 19 Dec): when strokes are selected, wrap the selection
	// in a dotted rectangle (the four edges of the selection box). Plan 27
	// had removed this outline; it is back, dotted, and only for selections
	// that hold at least one stroke. Coordinates are screen px (no page
	// transform here), so the dot diameter is 2 px, not scaled.
	// Plan 68 follow-up (user, 13:15): two states — at rest the dotted box
	// shows; while the selection is moving (dragged / scaled / rotated /
	// vertex or bend handle dragged / connector pulled) it is hidden.
	// Plan 76 (user, 21 Dec): a lasso hold that selects a rectangle and arms
	// a move has gesture gMove but no displacement yet — treat it as at rest
	// so its box gets the same dotted outline (any selection items, not
	// only strokes).
	if c.selectionBoxDotted(dragging) {
		dottedPolyline(gtx, []f32.Point{
			f32.Pt(float32(r.Min.X), float32(r.Min.Y)),
			f32.Pt(float32(r.Max.X), float32(r.Min.Y)),
			f32.Pt(float32(r.Max.X), float32(r.Max.Y)),
			f32.Pt(float32(r.Min.X), float32(r.Max.Y)),
		}, true, 2)
	}
	// A polygon's own corner handles replace the box's resize corners and
	// edge bars: dragging a corner reshapes the shape freely.
	vhs, polygon := c.vertexHandles()
	if !polygon {
		for i, q := range []image.Point{r.Min, {X: r.Max.X, Y: r.Min.Y}, r.Max, {X: r.Min.X, Y: r.Max.Y}} {
			if dragging && !(c.gesture == gScale && i == dragIdx) {
				continue
			}
			hr, col := c.handleStyle(gtx, c.hovering && hypot(c.hover.Sub(f32.Pt(float32(q.X), float32(q.Y)))) < 14)
			rect := image.Rect(q.X-hr, q.Y-hr, q.X+hr, q.Y+hr)
			paint.FillShape(gtx.Ops, col, clip.Ellipse(rect).Op(gtx.Ops))
			if col.A == 0xff { // the hovered handle gets the white core back
				paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, 255}, clip.Ellipse(rect.Inset(1)).Op(gtx.Ops))
			}
		}
	}
	// Side handles: tiny bars along each edge, for stretching one way.
	if hs, shown, ok := c.edgeHandles(); ok {
		for i, q := range hs {
			if !shown[i] {
				continue
			}
			if dragging && !(c.gesture == gStretch && i == dragIdx) {
				continue
			}
			p := image.Pt(int(q.X), int(q.Y))
			hot := c.hovering && hypot(c.hover.Sub(q)) < 10
			long, short := gtx.Dp(5), max(2, gtx.Dp(2))
			if hot || c.gesture == gStretch {
				long, short = gtx.Dp(7), gtx.Dp(3)
			}
			hw, hh := long, short
			if i%2 == 1 {
				hw, hh = short, long
			}
			bar := image.Rect(p.X-hw, p.Y-hh, p.X+hw, p.Y+hh)
			col := Accent
			col.A = 0x66
			if hot || c.gesture == gStretch {
				col = Accent
			}
			paint.FillShape(gtx.Ops, col, clip.UniformRRect(bar, max(1, hh)).Op(gtx.Ops))
		}
	}
	// The rotate handle: a round knob on a short stalk off the bottom-right
	// corner (clear of the selection bar, the resize corners and the +s).
	if p, ok := c.rotHandle(); ok {
		if !dragging || c.gesture == gRotate {
			hot := (c.hovering && c.rotHandleAt(c.hover)) || c.gesture == gRotate
			var stalk clip.Path
			stalk.Begin(gtx.Ops)
			stalk.MoveTo(f32.Pt(float32(r.Max.X), float32(r.Max.Y)))
			stalk.LineTo(p)
			scol := Accent
			scol.A = 0x66
			sw := float32(1)
			if hot {
				scol, sw = Accent, 1.5
			}
			paint.FillShape(gtx.Ops, scol, clip.Stroke{Path: stalk.End(), Width: sw}.Op())
			kr, kcol := c.handleStyle(gtx, hot)
			knob := image.Rect(int(p.X)-kr, int(p.Y)-kr, int(p.X)+kr, int(p.Y)+kr)
			paint.FillShape(gtx.Ops, kcol, clip.Ellipse(knob).Op(gtx.Ops))
			if kcol.A == 0xff { // lit up: white core and the turning arrow
				paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, 255}, clip.Ellipse(knob.Inset(gtx.Dp(2))).Op(gtx.Ops))
				var arc clip.Path
				arc.Begin(gtx.Ops)
				ar := float32(kr) * 0.45
				for k := 0; k <= 10; k++ {
					ang := -2.4 + 3.6*float64(k)/10
					q := p.Add(f32.Pt(ar*float32(math.Cos(ang)), ar*float32(math.Sin(ang))))
					if k == 0 {
						arc.MoveTo(q)
					} else {
						arc.LineTo(q)
					}
				}
				paint.FillShape(gtx.Ops, Accent, clip.Stroke{Path: arc.End(), Width: max(1, float32(gtx.Dp(1.2)))}.Op())
			}
		}
	}
	// Bend handles: a line/arrow's ends + bend handle(s); a plan-44
	// polyline's vertices + per-side midpoints. When bend handles are up,
	// they already include the polyline's corners, so the polygon-style
	// vertex dots are skipped to avoid drawing them twice.
	bhs, hasBend := c.bendHandles()
	// Vertex handles: one dot at each corner of a polygon shape.
	if polygon && !hasBend {
		for i, q := range vhs {
			if dragging && !(c.gesture == gVertex && i == dragIdx) {
				continue
			}
			pr, col := c.handleStyle(gtx, c.hovering && hypot(c.hover.Sub(q)) < 14)
			rect := image.Rect(int(q.X)-pr, int(q.Y)-pr, int(q.X)+pr, int(q.Y)+pr)
			paint.FillShape(gtx.Ops, col, clip.Ellipse(rect).Op(gtx.Ops))
			if col.A == 0xff {
				paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, 255}, clip.Ellipse(rect.Inset(1)).Op(gtx.Ops))
			}
		}
	}
	// Bend handles: the two ends and the middle of a line/arrow.
	if hasBend {
		poly := c.sel != nil && len(c.sel.items) == 1 && c.sel.items[0].item != nil
		if s, ok := c.sel.items[0].item.(*document.Stroke); ok {
			poly = polyLine(s)
		}
		for i, q := range bhs {
			if dragging && !(c.gesture == gBend && i == dragIdx) {
				continue
			}
			pr, col := c.handleStyle(gtx, c.hovering && hypot(c.hover.Sub(q)) < 14)
			rect := image.Rect(int(q.X)-pr, int(q.Y)-pr, int(q.X)+pr, int(q.Y)+pr)
			paint.FillShape(gtx.Ops, col, clip.Ellipse(rect).Op(gtx.Ops))
			// The middle handle is a filled dot; the ends have a white core.
			// A polyline: vertices (indices 0..N) have a white core, side
			// midpoints are filled dots.
			mid := i == 1 && len(bhs) == 3
			if poly {
				n := (len(bhs) - 1) / 2 // N sides: handles are N+1 vertices, then N midpoints
				mid = i > n
			}
			if col.A == 0xff && !mid {
				paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, 255}, clip.Ellipse(rect.Inset(gtx.Dp(2))).Op(gtx.Ops))
			}
		}
	}
}

// edgeHandles: on-screen middles of the selection's top, right, bottom
// and left edges. None on a line or arrow (it has its own handles), or
// along an edge too short on screen to keep them clear of the corners.
func (c *Canvas) edgeHandles() (hs [4]f32.Point, shown [4]bool, ok bool) {
	if c.sel == nil || c.bend != nil || c.crop != nil || (c.gesture != gNone && c.gesture != gStretch) {
		return hs, shown, false
	}
	if _, ok := c.bendHandles(); ok {
		return hs, shown, false
	}
	r := c.selScreenRect()
	const minEdge = 44 // px: shorter, and the handle would crowd the corners
	mx, my := float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2
	hs = [4]f32.Point{{X: mx, Y: float32(r.Min.Y)}, {X: float32(r.Max.X), Y: my}, {X: mx, Y: float32(r.Max.Y)}, {X: float32(r.Min.X), Y: my}}
	shown = [4]bool{r.Dx() >= minEdge, r.Dy() >= minEdge, r.Dx() >= minEdge, r.Dy() >= minEdge}
	return hs, shown, shown[0] || shown[1]
}

// edgeHandleAt is the side handle (0 top, 1 right, 2 bottom, 3 left) at p.
func (c *Canvas) edgeHandleAt(p f32.Point) (int, bool) {
	hs, shown, ok := c.edgeHandles()
	if !ok {
		return 0, false
	}
	for i, q := range hs {
		if shown[i] && hypot(q.Sub(p)) < 10 {
			return i, true
		}
	}
	return 0, false
}

// rotHandle is where the rotate knob sits, off the selection's bottom-right.
func (c *Canvas) rotHandle() (f32.Point, bool) {
	if c.sel == nil || c.bend != nil || c.crop != nil || (c.gesture != gNone && c.gesture != gRotate) {
		return f32.Point{}, false
	}
	r := c.selScreenRect()
	return f32.Pt(float32(r.Max.X)+22, float32(r.Max.Y)+22), true
}

func (c *Canvas) rotHandleAt(p f32.Point) bool {
	h, ok := c.rotHandle()
	return ok && hypot(h.Sub(p)) < 12
}

func angleOf(d f32.Point) float32 { return float32(math.Atan2(float64(d.Y), float64(d.X))) }

// selectRect returns the four corners of the rectangle enclosed by the
// horizontal and vertical lines through two points (the lasso's start and
// pen-stop, plan 62). Order is TL → TR → BR → BL; min/max make it work
// whichever corner the pen stopped at. A degenerate rectangle (one axis
// zero) still returns four points so callers can treat it uniformly.
func selectRect(a, b f32.Point) []f32.Point {
	x0, x1 := min(a.X, b.X), max(a.X, b.X)
	y0, y1 := min(a.Y, b.Y), max(a.Y, b.Y)
	return []f32.Point{f32.Pt(x0, y0), f32.Pt(x1, y0), f32.Pt(x1, y1), f32.Pt(x0, y1)}
}

// polyBoundsRect returns the four corners of the axis-aligned bounding box
// of a trail. Used when a lasso closes into a loop (start ≈ stop): the four
// lines through the two points collapse, so the rectangle spanned by the
// whole trail stands in for it.
func polyBoundsRect(pts []f32.Point) []f32.Point {
	if len(pts) == 0 {
		return nil
	}
	x0, y0, x1, y1 := pts[0].X, pts[0].Y, pts[0].X, pts[0].Y
	for _, p := range pts[1:] {
		x0, x1 = min(x0, p.X), max(x1, p.X)
		y0, y1 = min(y0, p.Y), max(y1, p.Y)
	}
	return []f32.Point{f32.Pt(x0, y0), f32.Pt(x1, y0), f32.Pt(x1, y1), f32.Pt(x0, y1)}
}

func (c *Canvas) selectLasso(page *document.Page, poly []f32.Point) {
	var items []selItem
	tap := len(poly) < 3 || polyLen(poly) < 6/c.scale
	if tap {
		// Plan 70 §七 A1: a tap picks the stroke nearest within pickSlop
		// (10dp; was 4dp and topmost wins), so thin lines are easy to hit and
		// a parallel neighbour doesn't steal the pick.
		if l, it, _, ok := c.pickStroke(page, poly[0], pickSlop/c.scale); ok {
			items = []selItem{{l, it}}
		}
	}
	for _, l := range page.Layers {
		if l.Hidden {
			continue
		}
		for _, it := range l.Items {
			if document.IsLocked(it) {
				continue
			}
			if tap {
				// Strokes were picked above by pickStroke (nearest wins);
				// other items (text, pictures) keep the box hit test.
				if _, isStroke := it.(*document.Stroke); !isStroke && hitItem(it, poly[0], 4/c.scale) {
					items = []selItem{{l, it}}
				}
				continue
			}

			if insideLasso(it, poly) {
				items = append(items, selItem{l, it})
			}
		}
	}
	if tap && len(items) == 1 {
		// A tapped arrow carries its label along.
		if s, ok := items[0].item.(*document.Stroke); ok {
			if lb, l := arrowLabel(page, s); lb != nil {
				items = append(items, selItem{l, lb})
			}
		}
		// A tapped shape carries its label along.
		if s, ok := items[0].item.(*document.Stroke); ok && closedOutline(s) {
			for _, l := range page.Layers {
				for _, it := range l.Items {
					if r, ok := it.(*document.RawElement); ok && r.Name == "text" {
						if b, ok := document.ItemBounds(r); ok && pointInPoly(b.Min.Add(b.Max).Mul(0.5), s.Points) {
							items = append(items, selItem{l, it})
						}
					}
				}
			}
		}
	}
	c.sel = newSelection(page, expandGroups(page, items))
	c.showBar = false
	if tap && c.sel == nil { // tapped something locked? offer to unlock it
		c.hintLocked(page, poly[0])
	}
}

func hitItem(it document.Item, p f32.Point, r float32) bool {
	if s, ok := it.(*document.Stroke); ok {
		if !s.Bounds().Expand(r).Contains(p) {
			return false
		}
		// Clicking anywhere inside a box or filled shape picks it, like
		// Excalidraw; open ink still needs a click on the line.
		if (s.Fill.A > 0 || closedOutline(s)) && pointInPoly(p, s.Points) {
			return true
		}
		return hits(s, p, r)
	}
	b, ok := document.ItemBounds(it)
	return ok && b.Contains(p)
}

// insideLasso: a stroke is picked up when the lasso touches any part of
// it (a sample point inside, or a segment crossing the lasso's edge), so
// circling part of a line takes the whole line. Boxes need their centre.
func insideLasso(it document.Item, poly []f32.Point) bool {
	if s, ok := it.(*document.Stroke); ok {
		for _, p := range s.Points {
			if pointInPoly(p, poly) {
				return true
			}
		}
		// No sample fell inside: the stroke may still cut through the
		// lasso edge between samples.
		for i := 0; i+1 < len(s.Points); i++ {
			for j := 0; j < len(poly); j++ {
				if _, hit := cross(s.Points[i], s.Points[i+1], poly[j], poly[(j+1)%len(poly)]); hit {
					return true
				}
			}
		}
		return false
	}
	b, ok := document.ItemBounds(it)
	return ok && pointInPoly(b.Min.Add(b.Max).Mul(0.5), poly)
}

func pointInPoly(p f32.Point, poly []f32.Point) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

func polyLen(poly []f32.Point) float32 {
	var l float32
	for i := 1; i < len(poly); i++ {
		l += hypot(poly[i].Sub(poly[i-1]))
	}
	return l
}

// lift hides the selected items from the cached page so a drag only
// redraws the selection, not the whole page.
func (c *Canvas) lift() {
	c.CommitRestyle()
	s := c.sel
	if s.lifted {
		return
	}
	for _, si := range s.items {
		c.skip[si.item] = true
	}
	s.lifted, s.move, s.scale, s.anchor, s.rot, s.sx, s.sy = true, f32.Point{}, 1, f32.Point{}, 0, 1, 1
	c.findFollowers()
	s.page.Touch()
}

// bake writes the live transform into the document as one undo step.
func (c *Canvas) bake() {
	s := c.sel
	if s == nil || !s.lifted {
		return
	}
	for _, si := range s.items {
		delete(c.skip, si.item)
	}
	for _, f := range s.followers {
		delete(c.skip, f.old)
		if f.label != nil {
			delete(c.skip, f.label)
		}
	}
	followers := s.followers
	s.lifted, s.followers, s.drawing, s.drawn = false, nil, nil, op.CallOp{}
	m, sc := s.transform()
	if sx, sy := s.stretch(); s.move == (f32.Point{}) && sc == 1 && s.rot == 0 && sx == 1 && sy == 1 {
		s.page.Touch()
		return
	}
	var batch document.Batch
	in := map[document.Item]bool{}
	for _, si := range s.items {
		in[si.item] = true
	}
	for _, f := range followers {
		n := s.followed(f)
		batch = append(batch, &document.Splice{Page: s.page, Layer: f.layer, Old: f.old, New: []document.Item{n}})
		if f.label != nil {
			batch = append(batch, &document.Splice{Page: s.page, Layer: f.llayer, Old: f.label, New: []document.Item{carried(f.label, f.old, n)}})
		}
	}
	for i, si := range s.items {
		n := document.Turned(si.item, m, sc, s.rot)
		if a, ok := si.item.(*document.Stroke); ok && a.Bind != 0 {
			n.(*document.Stroke).Bind = s.keptBind(a, in)
		}
		if ns, ok := n.(*document.Stroke); ok {
			rebox(ns) // a stretched rounded box keeps round corners
		}
		batch = append(batch, &document.Splice{Page: s.page, Layer: si.layer, Old: si.item, New: []document.Item{n}})
		s.items[i].item = n
	}
	c.History.Do(c.Doc, batch)
	s.move, s.scale, s.rot, s.sx, s.sy = f32.Point{}, 1, 0, 1, 1
	s.recomputeBounds()
}

func (c *Canvas) DeleteSelection() {
	if c.sel == nil {
		return
	}
	c.bake()
	var batch document.Batch
	for _, si := range c.sel.items {
		batch = append(batch, &document.RemoveItem{Page: c.sel.page, Layer: si.layer, Item: si.item})
	}
	c.History.Do(c.Doc, batch)
	c.sel = nil
	// Plan 63: a lasso hold can leave gesture==gMove (or another transform)
	// while the pen/button is still down. The deleted selection is gone, but
	// the next pointer.Move would still enter drag()'s `case gMove` and
	// dereference the now-nil c.sel — the crash in the stack trace. End the
	// stale gesture here so no drag can act on a selection that no longer
	// exists. (The drag() guard is a second line of defence.)
	c.endSelectionGesture()
}

// endSelectionGesture ends an in-progress gesture that acts on c.sel when the
// selection has been (or is being) removed. Leaving such a gesture live makes
// drag()/release() dereference a nil c.sel. Called after deleting a selection.
func (c *Canvas) endSelectionGesture() {
	switch c.gesture {
	case gMove, gRotate, gScale, gStretch, gVertex:
		c.gesture = gNone
		c.guides = nil
		c.dragHandle = -1
	}
}

func (c *Canvas) RecolorSelection(col color.NRGBA) bool {
	if c.sel == nil {
		return false
	}
	c.bake()
	var batch document.Batch
	for i, si := range c.sel.items {
		n := document.Recolored(si.item, col)
		if n == si.item {
			continue
		}
		batch = append(batch, &document.Splice{Page: c.sel.page, Layer: si.layer, Old: si.item, New: []document.Item{n}})
		c.sel.items[i].item = n
	}
	if len(batch) > 0 {
		c.History.Do(c.Doc, batch)
	}
	return true
}

// RecolorPageText flips the text on page p for a paper colour change (plan
// 55): black text (dark) becomes white on dark paper and white becomes dark
// on light paper — the same rule matchInkColor uses for the pen, applied
// to what is already written. Coloured text (red, yellow, …) keeps its
// colour. The changes are one batch: the caller applies it with the paper's
// SetFormat command so one undo brings back both. p's layers are touched
// so the page repaints.
func RecolorPageText(p *document.Page) document.Batch {
	dark := p.DarkGround()
	var batch document.Batch
	for _, l := range p.Layers {
		for _, it := range l.Items {
			if document.IsLocked(it) {
				continue
			}
			switch e := it.(type) {
			case *document.RawElement:
				if e.Name != "text" {
					continue
				}
				col := e.Color()
				// Same rule as the pen in matchInkColor: a dark (black) text
				// on a dark paper turns white; a light (white) text on a
				// light paper turns dark.
				if target, ok := flipInk(col, dark); ok {
					ne := e.Clone()
					ne.SetAttr("color", document.ColorString(target))
					batch = append(batch, &document.Splice{Page: p, Layer: l, Old: it, New: []document.Item{ne}})
				}
			case *document.Stroke:
				// Handwritten ink / highlighter (plan 55 follow-up): same rule
				// as the pen — black strokes turn white on dark paper and
				// white strokes turn dark on light paper. Coloured pens
				// (red, yellow, blue…) keep their colour; Fill follows too.
				if e.Rainbow {
					continue // rainbow cycling keeps its own colours
				}
				target, ok := flipInk(e.Color, dark)
				if !ok {
					continue
				}
				ns := e.Clone()
				ns.Color = target
				if ns.Fill.A > 0 {
					if f, ok := flipInk(ns.Fill, dark); ok {
						ns.Fill = f
					}
				}
				batch = append(batch, &document.Splice{Page: p, Layer: l, Old: it, New: []document.Item{ns}})
			}
		}
	}
	return batch
}

// flipInk is the black/white ink rule shared by text, strokes and the pen:
// black (#101010) on dark paper → white, white (#ffffff) on light paper →
// dark; anything else (colours, already-readable ink) is left alone.
func flipInk(c color.NRGBA, dark bool) (color.NRGBA, bool) {
	black := c.R == 0x10 && c.G == 0x10 && c.B == 0x10
	light := c.R == 0xff && c.G == 0xff && c.B == 0xff
	if black && dark {
		return color.NRGBA{0xff, 0xff, 0xff, c.A}, true
	}
	if light && !dark {
		return color.NRGBA{0x10, 0x10, 0x10, c.A}, true
	}
	return c, false
}

func (c *Canvas) Copy() []document.Item {
	if c.sel == nil {
		return nil
	}
	c.bake()
	c.clipboard = c.clipboard[:0]
	for _, si := range c.sel.items {
		c.clipboard = append(c.clipboard, si.item)
	}
	return slices.Clone(c.clipboard)
}

func (c *Canvas) Cut() []document.Item {
	items := c.Copy()
	c.DeleteSelection()
	return items
}

// ClipboardItems and SetClipboard let the UI share the ink clipboard between
// App instances (split panes, extra windows) without exposing the canvas field.
func (c *Canvas) ClipboardItems() []document.Item { return slices.Clone(c.clipboard) }
func (c *Canvas) SetClipboard(items []document.Item) {
	c.clipboard = append(c.clipboard[:0], items...)
}

// HasClipboard reports whether ink has been copied inside dot!.
func (c *Canvas) HasClipboard() bool { return len(c.clipboard) > 0 }

// Paste drops the clipboard onto the current page, offset so it is visible
// as a copy, and selects it. Kept for DuplicateSelection's +14,+14 cascade.
func (c *Canvas) Paste() { c.pasteItems(f32.Pt(14, 14), false) }

// PasteAt drops the clipboard centred on the pointer's point on the page
// (or the view centre when the pointer isn't over a page), as planned for
// cross-note paste: what you point at is where the ink lands.
func (c *Canvas) PasteAt() { c.pasteItems(f32.Point{}, true) }

func (c *Canvas) pasteItems(at f32.Point, pointer bool) {
	if len(c.clipboard) == 0 {
		return
	}
	c.bake()
	page := c.Doc.Pages[c.Current()]
	if pointer {
		page, at = c.pasteAnchor()
	}
	m := f32.AffineId().Offset(f32.Pt(14, 14))
	if pointer {
		var b document.Rect
		first := true
		for _, it := range c.clipboard {
			r, ok := document.ItemBounds(it)
			if !ok {
				continue
			}
			if first {
				b, first = r, false
				continue
			}
			b.Min = f32.Pt(min(b.Min.X, r.Min.X), min(b.Min.Y, r.Min.Y))
			b.Max = f32.Pt(max(b.Max.X, r.Max.X), max(b.Max.Y, r.Max.Y))
		}
		off := at.Sub(b.Min.Add(b.Max).Mul(0.5))
		for n := 0; n < 8 && c.spotTaken(page, b.Min.X+off.X, b.Min.Y+off.Y); n++ {
			off = off.Add(f32.Pt(14, 14))
		}
		m = f32.AffineId().Offset(off)
	}
	layer := page.TopLayer()
	var batch document.Batch
	var items []selItem
	regroup := map[string]string{} // a pasted copy is a new group, not the original's
	for _, it := range c.clipboard {
		n := document.Transformed(it, m, 1)
		if g := document.GroupOf(n); g != "" {
			if regroup[g] == "" {
				regroup[g] = newGroupID()
			}
			n = document.Grouped(n, regroup[g])
		}
		batch = append(batch, &document.AddItem{Page: page, Layer: layer, Item: n})
		items = append(items, selItem{layer, n})
	}
	c.History.Do(c.Doc, batch)
	c.clipboard = c.clipboard[:0]
	for _, si := range items {
		c.clipboard = append(c.clipboard, si.item) // next paste offsets again
	}
	c.Tool = Select
	c.sel = newSelection(page, items)
	c.showBar = false
}

func (c *Canvas) DuplicateSelection() {
	if c.sel == nil {
		return
	}
	saved := slices.Clone(c.clipboard)
	c.Copy()
	c.Paste()
	c.clipboard = saved
}

func (c *Canvas) SelectAll() {
	page := c.Doc.Pages[c.Current()]
	var items []selItem
	for _, l := range page.Layers {
		if l.Hidden {
			continue
		}
		for _, it := range l.Items {
			if !document.IsLocked(it) {
				items = append(items, selItem{l, it})
			}
		}
	}
	c.Tool = Select
	c.sel = newSelection(page, items)
	c.showBar = false
}

// ---- text ----

type textEdit struct {
	page   *document.Page
	pos    f32.Point
	layer  *document.Layer
	old    *document.RawElement
	size   float32
	color  color.NRGBA
	family string
	bold   bool
	italic bool
	focus  bool
	// Labels typed into a shape wrap to the shape and are centred in it.
	centered bool
	// onArrow: a label on a line/arrow, centred on mid with paper behind it.
	onArrow bool
	mid     f32.Point
	center  f32.Point
	boxW    float32
	// rich: a formatted box (bold, lists, tasks); wrap: its width, or 0.
	rich bool
	wrap float32
	// cell: typing in a table's cell (table.go).
	cell *cellEdit
}

func (c *Canvas) startText(page *document.Page, pt f32.Point) {
	if ref, row, col, ok := cellAt(page, pt); ok { // in a table: type in its cell
		c.startCellEdit(ref, row, col)
		return
	}
	te := &textEdit{page: page, size: c.TextSize, color: c.PenColor, layer: page.TopLayer(), focus: true,
		family: c.TextFont, bold: c.TextBold, italic: c.TextItalic, rich: true}
	for li := len(page.Layers) - 1; li >= 0 && te.old == nil; li-- {
		l := page.Layers[li]
		for i := len(l.Items) - 1; i >= 0; i-- {
			r, ok := l.Items[i].(*document.RawElement)
			if !ok || r.Name != "text" || document.IsLocked(r) {
				continue
			}
			if b, _ := document.ItemBounds(r); b.Expand(3).Contains(pt) {
				te.old, te.layer = r, l
				break
			}
		}
	}
	if te.old != nil {
		te.pos = f32.Pt(te.old.Float("x"), te.old.Float("y"))
		te.size, te.color = te.old.Float("size"), te.old.Color()
		te.family, te.bold, te.italic = ParseFont(te.old.Attr("font"))
		te.rich, te.wrap = document.IsRich(te.old), te.old.Float(document.WrapAttr)
		if te.old.Attr("inkBg") != "" {
			w, h := measureText(te.old.Attr("font"), te.size, te.old.Text())
			te.onArrow, te.mid = true, te.pos.Add(f32.Pt(w/2, h/2))
		}
		if w := te.old.Float("inkWidth"); w > 0 {
			te.centered, te.boxW = true, w
			te.center = f32.Pt(te.pos.X+w/2, 0)
			if s, _, ok := c.shapeAt(page, pt); ok {
				te.center = s.Bounds().Min.Add(s.Bounds().Max).Mul(0.5)
			} else {
				_, h := measureWrapped(te.old.Attr("font"), te.size, te.old.Text(), w)
				te.center.Y = te.pos.Y + h/2
			}
		}
		c.editor.SetText(te.old.Text())
		c.skip[te.old] = true
		page.Touch()
	} else {
		te.pos = pt.Sub(f32.Pt(0, te.size*0.6))
		c.editor.SetText("")
		if a := c.arrowAt(page, pt); a != nil { // on a line or arrow: label its middle
			te.rich = false // a label stays plain
			te.onArrow, te.mid = true, arrowMid(a)
			te.pos = te.mid.Sub(f32.Pt(0, te.size*0.6))
		} else if s, _, ok := c.shapeAt(page, pt); ok { // typing in a box: label it
			te.rich = false
			c.labelIn(te, s)
		}
	}
	c.editing = te
}

// EditingRect is the on-screen box of the text being edited.
func (c *Canvas) EditingRect() (image.Rectangle, bool) {
	if c.editing == nil {
		return image.Rectangle{}, false
	}
	return c.editRect, true
}

// SetTextStyle changes the font/style/size/colour for new text and for the
// text being edited, keeping the keyboard focus in the text box.
func (c *Canvas) SetTextStyle(family string, bold, italic bool, size float32, col color.NRGBA) {
	c.TextFont, c.TextBold, c.TextItalic, c.TextSize = family, bold, italic, size
	if te := c.editing; te != nil {
		te.family, te.bold, te.italic, te.size, te.color = family, bold, italic, size, col
		te.focus = true
	}
}

// SetEditingColour recolours the text being edited (plan 47 follow-up): the
// paper changed under it, so its colour follows the paper like the pen does.
// A no-op when no text is being edited.
func (c *Canvas) SetEditingColour(col color.NRGBA) {
	if te := c.editing; te != nil {
		te.color = col
	}
}

// FlipEditingText brings the text being edited in line with the paper's
// dark/light side (plan 55): on dark paper a black text box turns white; on
// light paper a white one turns dark — the same black/white rule as
// RecolorPageText and the pen. Coloured text keeps its colour. It is
// idempotent per paper side (calling it again with the same paper leaves
// the colour alone), so a dragged colour wheel can call it every frame.
// Returns true if it changed the colour.
func (c *Canvas) FlipEditingText(paperDark bool) bool {
	te := c.editing
	if te == nil {
		return false
	}
	col := te.color
	black := col.R == 0x10 && col.G == 0x10 && col.B == 0x10
	light := col.R == 0xff && col.G == 0xff && col.B == 0xff
	if black && paperDark {
		te.color = color.NRGBA{0xff, 0xff, 0xff, col.A}
		return true
	}
	if light && !paperDark {
		te.color = color.NRGBA{0x10, 0x10, 0x10, col.A}
		return true
	}
	return false
}

// TextStyle is the style in effect: the edited text's, else the defaults.
func (c *Canvas) TextStyle() (family string, bold, italic bool, size float32, col color.NRGBA) {
	if te := c.editing; te != nil {
		return te.family, te.bold, te.italic, te.size, te.color
	}
	return c.TextFont, c.TextBold, c.TextItalic, c.TextSize, c.PenColor
}

// FinishText commits the text being edited, if any.
func (c *Canvas) FinishText() { c.commitText() }

func (c *Canvas) commitText() {
	te := c.editing
	c.editing = nil
	if te == nil {
		return
	}
	txt := strings.TrimRight(c.editor.Text(), " \n")
	if te.cell != nil {
		c.commitCell(te, txt)
		return
	}
	fontAttr := FontAttr(te.family, te.bold, te.italic)
	if te.old != nil {
		delete(c.skip, te.old)
		te.page.Touch()
		o := te.old
		if txt == o.Text() && fontAttr == o.Attr("font") && te.size == o.Float("size") && te.color == o.Color() &&
			te.rich == document.IsRich(o) {
			return
		}
		var repl []document.Item
		if n := c.textNow(te); n != nil {
			repl = append(repl, n)
		}
		c.History.Do(c.Doc, &document.Splice{Page: te.page, Layer: te.layer, Old: te.old, New: repl})
		return
	}
	if n := c.textNow(te); n != nil {
		c.History.Do(c.Doc, &document.AddItem{Page: te.page, Layer: te.layer, Item: n})
		stats.Count("text")
	}
}

// textNow is the item the text being edited makes, as it stands (nil
// when it's empty).
func (c *Canvas) textNow(te *textEdit) document.Item {
	txt := strings.TrimRight(c.editor.Text(), " \n")
	if txt == "" {
		return nil
	}
	fontAttr := FontAttr(te.family, te.bold, te.italic)
	if te.old != nil {
		o := te.old
		{
			n := o.Clone()
			n.SetText(txt)
			if te.centered {
				_, h := measureWrapped(fontAttr, te.size, txt, te.boxW)
				n.SetAttr("y", document.FormatNum(te.center.Y-h/2))
			}
			n.SetAttr("font", fontAttr)
			n.SetAttr("size", document.FormatNum(te.size))
			n.SetAttr("color", document.ColorString(te.color))
			if te.rich {
				n.SetAttr(document.RichAttr, "1")
			}
			if te.onArrow {
				p := centredAt(te.mid, fontAttr, te.size, txt)
				n.SetAttr("x", document.FormatNum(p.X))
				n.SetAttr("y", document.FormatNum(p.Y))
			}
			return n
		}
	}
	{
		pos := te.pos
		if te.centered {
			_, h := measureWrapped(fontAttr, te.size, txt, te.boxW)
			pos = f32.Pt(te.center.X-te.boxW/2, te.center.Y-h/2)
		}
		if te.onArrow {
			pos = centredAt(te.mid, fontAttr, te.size, txt)
		}
		el := document.NewText(pos, te.size, te.color, txt)
		el.SetAttr("font", fontAttr)
		if te.onArrow {
			el.SetAttr("inkBg", document.ColorString(te.page.Background.Color))
		}
		if te.centered {
			el.SetAttr("inkWidth", document.FormatNum(te.boxW))
		}
		if te.rich {
			el.SetAttr(document.RichAttr, "1")
			if te.wrap > 0 {
				el.SetAttr(document.WrapAttr, document.FormatNum(te.wrap))
			}
		}
		return el
	}
}

func (c *Canvas) layoutEditor(gtx layout.Context) {
	te := c.editing
	if te == nil || c.Theme == nil {
		return
	}
	if n := c.editor.Len(); n != c.typed { // typing counts as use
		c.typed = n
		stats.Active(gtx.Now)
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &c.editor, Name: key.NameEscape},
			key.Filter{Focus: &c.editor, Name: key.NameTab, Optional: key.ModShift})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == key.NameTab { // in a table: on to the next cell (Shift: back)
			if te.cell != nil {
				c.nextCell(e.Modifiers.Contain(key.ModShift))
				return
			}
			continue
		}
		c.commitText()
		return
	}
	at := c.toScreen(te.page, te.pos)
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = max(gtx.Dp(120), int((te.page.Width-te.pos.X)*c.scale))
	if te.centered {
		w := int(te.boxW * c.scale)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
	} else if te.wrap > 0 { // a box that wraps: the editor wraps at its width too
		w := int(te.wrap * c.scale)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
	}
	ed := material.Editor(c.Theme, &c.editor, "Type here…")
	if te.rich && c.editor.Len() == 0 {
		ed.Hint = "Type here… **bold**, *italic*, - list, [ ] task"
	}
	if te.centered {
		ed.Editor.Alignment = text.Middle
		ed.Hint = ""
	}
	ed.Font = GioFont(te.family, te.bold, te.italic)
	ed.TextSize = unit.Sp(te.size * c.scale / gtx.Metric.PxPerSp)
	ed.Color = te.color
	ed.HintColor = color.NRGBA{0x90, 0x90, 0x98, 0xff}
	ed.SelectionColor = color.NRGBA{Accent.R, Accent.G, Accent.B, 0x60}
	ed.LineHeightScale = 1.15
	m := op.Record(gtx.Ops)
	dims := ed.Layout(gtx)
	call := m.Stop()
	if te.centered { // keep the growing text vertically centred in the shape
		mid := c.toScreen(te.page, te.center)
		at = f32.Pt(mid.X-float32(dims.Size.X)/2, mid.Y-float32(dims.Size.Y)/2)
	}
	defer op.Offset(image.Pt(int(at.X), int(at.Y))).Push(gtx.Ops).Pop()
	box := image.Rectangle{Max: dims.Size}.Inset(-gtx.Dp(4))
	c.editRect = box.Add(image.Pt(int(at.X), int(at.Y)))
	paint.FillShape(gtx.Ops, Accent, clip.Stroke{Path: clip.UniformRRect(box, gtx.Dp(3)).Path(gtx.Ops), Width: 1}.Op())
	call.Add(gtx.Ops)
	if te.focus {
		gtx.Execute(key.FocusCmd{Tag: &c.editor})
		te.focus = false
	}
}

// pour fills the topmost shape or loop under pt with FillColor (or
// clears its fill when FillColor is "none"). Hand-drawn loops count too:
// the outline is treated as closed.
func (c *Canvas) pour(page *document.Page, pt f32.Point) {
	for li := len(page.Layers) - 1; li >= 0; li-- {
		l := page.Layers[li]
		if l.Hidden {
			continue
		}
		for i := len(l.Items) - 1; i >= 0; i-- {
			s, ok := l.Items[i].(*document.Stroke)
			if !ok || len(s.Points) < 3 || s.Tool == document.ToolHighlighter ||
				!s.Bounds().Contains(pt) || !pointInPoly(pt, s.Points) {
				continue
			}
			if s.Locked {
				return
			}
			if s.Fill == c.FillColor {
				return
			}
			n := s.Clone()
			n.Fill = c.FillColor
			c.History.Do(c.Doc, &document.Splice{Page: page, Layer: l, Old: s, New: []document.Item{n}})
			return
		}
	}
}

// RefillSelection sets the fill of the selected shapes (A == 0 removes it).
func (c *Canvas) RefillSelection(fill color.NRGBA) bool {
	if c.sel == nil {
		return false
	}
	c.bake()
	var batch document.Batch
	for i, si := range c.sel.items {
		s, ok := si.item.(*document.Stroke)
		if !ok || len(s.Points) < 3 || s.Fill == fill {
			continue
		}
		n := s.Clone()
		n.Fill = fill
		batch = append(batch, &document.Splice{Page: c.sel.page, Layer: si.layer, Old: s, New: []document.Item{n}})
		c.sel.items[i].item = n
	}
	if len(batch) > 0 {
		c.History.Do(c.Doc, batch)
	}
	return true
}

// closedOutline reports whether a stroke encloses an area (a box, circle,
// hand-drawn loop...).
func closedOutline(s *document.Stroke) bool {
	if len(s.Points) < 4 || s.Ctrl != nil {
		return false
	}
	b := s.Bounds()
	size := max(b.Max.X-b.Min.X, b.Max.Y-b.Min.Y)
	return hypot(s.Points[0].Sub(s.Points[len(s.Points)-1])) < max(size*0.15, 4)
}

// shapeAt finds the topmost closed shape containing pt.
func (c *Canvas) shapeAt(page *document.Page, pt f32.Point) (*document.Stroke, *document.Layer, bool) {
	for li := len(page.Layers) - 1; li >= 0; li-- {
		l := page.Layers[li]
		if l.Hidden {
			continue
		}
		for i := len(l.Items) - 1; i >= 0; i-- {
			s, ok := l.Items[i].(*document.Stroke)
			if ok && !s.Locked && s.Tool != document.ToolHighlighter && closedOutline(s) &&
				s.Bounds().Contains(pt) && pointInPoly(pt, s.Points) {
				return s, l, true
			}
		}
	}
	return nil, nil, false
}

// centredAt is where text goes so that it is centred on mid.
func centredAt(mid f32.Point, fontAttr string, size float32, txt string) f32.Point {
	w, h := measureText(fontAttr, size, txt)
	return mid.Sub(f32.Pt(w/2, h/2))
}

// measureText returns a text element's size in pt.
func measureText(fontAttr string, size float32, txt string) (float32, float32) {
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(1<<20, 1<<20)}}
	fam, b, i := ParseFont(fontAttr)
	d := widget.Label{LineHeightScale: 1.15}.Layout(gtx, Shaper(), GioFont(fam, b, i), unit.Sp(size), txt, op.CallOp{})
	return float32(d.Size.X), float32(d.Size.Y)
}

// ---- bendable lines & arrows ----

type bendState struct {
	old, cur *document.Stroke
	layer    *document.Layer
	handle   int              // 0 start, 1 middle (bend), 2 end
	t        float32          // where on the curve a quarter handle sits (plan 39)
	sa, sb   *document.Stroke // shapes the ends are stuck to
	label    *document.RawElement
	llayer   *document.Layer
}

// bendHandles: on-screen start, middle and end of a selected line/arrow.
// polyCtrls returns the per-side control points of a plan-44 polyline:
// s.Ctrl[i] for side verts[i]→verts[i+1], the chord midpoint for any side
// without one (a straight side). len == len(verts)-1.
func polyCtrls(s *document.Stroke) []f32.Point {
	n := len(s.Verts) - 1
	if n < 1 {
		return nil
	}
	cs := make([]f32.Point, n)
	for i := 0; i < n; i++ {
		if i < len(s.Ctrl) {
			cs[i] = s.Ctrl[i]
		} else {
			cs[i] = s.Verts[i].Add(s.Verts[i+1]).Mul(0.5)
		}
	}
	return cs
}

// polyLine reports whether s is a plan-43 open polyline.
func polyLine(s *document.Stroke) bool {
	return s.Shape == ink.ShapeNames[ink.Polyline]
}

// bendHandles returns the on-screen handles of a selected bendable shape:
//   - a line/arrow: start, bend handle(s), end (quadratic: the curve
//     point at the middle; cubic S-curve: both control points directly,
//     plan 40);
//   - a polyline (plan 44): every vertex, then the midpoint of every side
//     (index 0..N are the N+1 vertices, N+1..2N the N side handles).
func (c *Canvas) bendHandles() ([]f32.Point, bool) {
	if c.sel == nil || len(c.sel.items) != 1 || c.sel.lifted {
		return nil, false
	}
	s, ok := c.sel.items[0].item.(*document.Stroke)
	if !ok {
		return nil, false
	}
	if c.bend != nil {
		s = c.bend.cur
	}
	var pts []f32.Point
	if polyLine(s) {
		n := len(s.Verts) - 1
		if n < 1 {
			return nil, false
		}
		cs := polyCtrls(s)
		pts = append(pts, s.Verts...)
		for i := 0; i < n; i++ {
			pts = append(pts, ink.MidPoint(s.Verts[i], cs[i], s.Verts[i+1]))
		}
	} else if len(s.Ctrl) >= 3 && len(s.Ctrl) <= 4 {
		if len(s.Ctrl) == 3 {
			a, ctl, b := s.Ctrl[0], s.Ctrl[1], s.Ctrl[2]
			pts = []f32.Point{a, ink.MidPoint(a, ctl, b), b}
		} else {
			pts = s.Ctrl
		}
	} else {
		return nil, false
	}
	hs := make([]f32.Point, len(pts))
	for i, p := range pts {
		hs[i] = c.toScreen(c.sel.page, p)
	}
	return hs, true
}

func (c *Canvas) bendHandleAt(p f32.Point) (int, bool) {
	hs, ok := c.bendHandles()
	if !ok {
		return 0, false
	}
	for i, q := range hs {
		if hypot(q.Sub(p)) < 13 {
			return i, true
		}
	}
	return 0, false
}

func (c *Canvas) startBend(i int) {
	si := c.sel.items[0]
	old := si.item.(*document.Stroke)
	c.bend = &bendState{old: old, cur: old.Clone(), layer: si.layer, handle: i}
	c.bend.sa, c.bend.sb = stuckShapes(c.sel.page, old)
	if c.bend.label, c.bend.llayer = arrowLabel(c.sel.page, old); c.bend.label != nil {
		c.skip[c.bend.label] = true
	}
	c.skip[old] = true
	c.sel.page.Touch()
	c.gesture, c.gPage = gBend, c.sel.page
}

func (c *Canvas) dragBend(pt f32.Point) {
	bs := c.bend
	s := bs.cur
	if polyLine(s) {
		c.dragBendPolyline(s, bs, pt)
		return
	}
	kind := ink.ShapeByName(s.Shape)
	last := len(s.Ctrl) - 1
	if len(s.Ctrl) == 4 {
		// Cubic S-curve: drag either control point directly; moving an
		// end carries the neighbouring control point with it (plan 40).
		switch bs.handle {
		case 0:
			d := pt.Sub(s.Ctrl[0])
			s.Ctrl[0], s.Ctrl[1] = pt, s.Ctrl[1].Add(d)
		case 3:
			d := pt.Sub(s.Ctrl[3])
			s.Ctrl[3], s.Ctrl[2] = pt, s.Ctrl[2].Add(d)
		default:
			s.Ctrl[bs.handle] = pt
		}
		s.Points = ink.Curve3(kind, s.Ctrl[0], s.Ctrl[1], s.Ctrl[2], s.Ctrl[3])
	} else {
		a, ctl, b := s.Ctrl[0], s.Ctrl[1], s.Ctrl[2]
		mid := ink.MidPoint(a, ctl, b)
		switch bs.handle {
		case 0:
			a = pt
		case 2:
			b = pt
		default:
			mid = pt
		}
		if bs.handle != 1 { // moving an end keeps the bend's shape
			ctl = ink.ControlFor(a, mid.Add(a.Add(b).Mul(0.5).Sub(s.Ctrl[0].Add(s.Ctrl[2]).Mul(0.5))), b)
		} else {
			ctl = ink.ControlFor(a, mid, b)
		}
		s.Ctrl = []f32.Point{a, ctl, b}
		s.Points = ink.Curve(kind, a, ctl, b)
	}
	s.Invalidate()
	// Dropping an end on a box sticks it there; pulling it off unsticks it.
	switch bs.handle {
	case 0:
		bs.sa = c.snapTarget(c.gPage, pt, bs.sb)
		c.hot = [2]*document.Stroke{bs.sa, nil}
	case last:
		bs.sb = c.snapTarget(c.gPage, pt, bs.sa)
		c.hot = [2]*document.Stroke{nil, bs.sb}
	}
	aim(s, bs.sa, bs.sb)
}

// dragBendPolyline drags a handle of a plan-44 polyline. Handles are the
// N+1 vertices (indices 0..N) followed by the N side midpoints (N+1..2N):
//   - a side midpoint bends only its own side: ctrl[i] so the side passes
//     through the pointer (ControlFor), the other sides untouched;
//   - a vertex moves and the neighbouring sides keep their bend shape the
//     way a bent line's end does (tools.go dragBend): the curve's midpoint
//     keeps its offset from the chord midpoint; its control follows.
//     Ends snap/stick like a line's.
func (c *Canvas) dragBendPolyline(s *document.Stroke, bs *bendState, pt f32.Point) {
	n := len(s.Verts) - 1
	if n < 1 {
		return
	}
	cs := polyCtrls(s)
	h := bs.handle
	if h > n { // side midpoint k (0-based side index = h-(n+1))
		k := h - (n + 1)
		if k >= 0 && k < n {
			cs[k] = ink.ControlFor(s.Verts[k], pt, s.Verts[k+1])
		}
	} else if h >= 0 && h <= n {
		// Move vertex h; each side touching it keeps the curve's midpoint
		// offset from its chord (mid_old - chordMid_old) at the new chord.
		oldMid := make([]f32.Point, 0, 2)
		side := make([]int, 0, 2)
		for _, k := range []int{h - 1, h} {
			if k >= 0 && k < n {
				side = append(side, k)
				oldMid = append(oldMid, ink.MidPoint(s.Verts[k], cs[k], s.Verts[k+1]))
			}
		}
		oldV := append([]f32.Point(nil), s.Verts...)
		s.Verts[h] = pt
		for j, k := range side {
			oldChord := oldV[k].Add(oldV[k+1]).Mul(0.5)
			newChord := s.Verts[k].Add(s.Verts[k+1]).Mul(0.5)
			mid := newChord.Add(oldMid[j].Sub(oldChord))
			cs[k] = ink.ControlFor(s.Verts[k], mid, s.Verts[k+1])
		}
	}
	s.Ctrl = cs
	s.Points = ink.CurveChain(s.Verts, cs)
	s.Invalidate()
	// Dropping an end on a box sticks it there; pulling it off unsticks it.
	// Note: aim() is only for a line/arrow's Ctrl (3 or 4 points) — a
	// polyline's Ctrl is one point per side, so it must not go through
	// aim(); the end still snaps (the hot highlight shows the target).
	switch h {
	case 0:
		bs.sa = c.snapTarget(c.gPage, pt, bs.sb)
		c.hot = [2]*document.Stroke{bs.sa, nil}
	case n:
		bs.sb = c.snapTarget(c.gPage, pt, bs.sa)
		c.hot = [2]*document.Stroke{nil, bs.sb}
	}
}

func (c *Canvas) finishBend() {
	bs := c.bend
	c.bend = nil
	delete(c.skip, bs.old)
	batch := document.Batch{&document.Splice{Page: c.gPage, Layer: bs.layer, Old: bs.old, New: []document.Item{bs.cur}}}
	items := []selItem{{bs.layer, bs.cur}}
	if bs.label != nil {
		delete(c.skip, bs.label)
		n := carried(bs.label, bs.old, bs.cur)
		batch = append(batch, &document.Splice{Page: c.gPage, Layer: bs.llayer, Old: bs.label, New: []document.Item{n}})
		items = append(items, selItem{bs.llayer, n})
	}
	c.History.Do(c.Doc, batch)
	c.sel = newSelection(c.gPage, items)
	c.showBar = false
}

// labelIn sets up a text edit as a label for shape s: wrapped to the
// shape's width, centred, in a colour that reads on the shape's fill.
func (c *Canvas) labelIn(te *textEdit, s *document.Stroke) {
	b := s.Bounds()
	te.centered = true
	te.center = b.Min.Add(b.Max).Mul(0.5)
	te.boxW = max(20, (b.Max.X-b.Min.X)*0.84)
	if s.Fill.A > 0x60 && document.IsDark(s.Fill) == document.IsDark(te.color) {
		te.color = document.Black
		if document.IsDark(s.Fill) {
			te.color = document.White
		}
	}
	te.pos = te.center.Sub(f32.Pt(te.boxW/2, te.size*0.6))
}

// measureWrapped returns a text's size in pt when wrapped to width w.
func measureWrapped(fontAttr string, size float32, txt string, w float32) (float32, float32) {
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(int(w), 1<<20)}}
	fam, b, i := ParseFont(fontAttr)
	d := widget.Label{LineHeightScale: 1.15, Alignment: text.Middle}.Layout(gtx, Shaper(), GioFont(fam, b, i), unit.Sp(size), txt, op.CallOp{})
	return float32(d.Size.X), float32(d.Size.Y)
}

// Baseline is how far below a text's top its first line sits, in pt.
func Baseline(fontAttr string, size float32) float32 {
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Max: image.Pt(1<<20, 1<<20)}}
	fam, b, i := ParseFont(fontAttr)
	d := widget.Label{LineHeightScale: 1.15}.Layout(gtx, Shaper(), GioFont(fam, b, i), unit.Sp(size), "x", op.CallOp{})
	return float32(d.Size.Y - d.Baseline)
}

// MeasureLine is a single line's width in pt (for PDF text layout).
func MeasureLine(fontAttr string, size float32, line string) float32 {
	w, _ := measureText(fontAttr, size, line)
	return w
}
