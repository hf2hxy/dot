package ui

import (
	"fmt"
	"image/color"
	"strconv"
	"time"

	"dot/internal/settings"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/ink"
)

var toolOrder = []canvas.Tool{canvas.Select, canvas.Pen, canvas.Highlighter, canvas.Eraser, canvas.Shape, canvas.Fill, canvas.Text, canvas.Laser, canvas.Hand}

// styleSelection applies the selection's style sliders and toggle, and
// otherwise keeps them showing the selection's current style. A slider
// drag previews live and becomes one undo step when let go.
func (a *App) styleSelection(gtx C) {
	cv := a.cv
	if a.sketchB.Update(gtx) {
		cv.Sketch = a.sketchB.Value
		if a.shapeSel() {
			cv.SetSelectionSketch(cv.Sketch)
		}
	} else {
		a.sketchB.Value = cv.Sketch
	}
	if a.shapeRound.Update(gtx) {
		cv.ShapeCorner = a.shapeRound.Value
		if a.shapeSel() {
			cv.SetSelectionCorners(cv.ShapeCorner, a.shapeRound.Dragging())
		}
	} else if !a.shapeRound.Dragging() {
		a.shapeRound.Value = cv.ShapeCorner
	}
	st, ok := cv.SelectionStyle()
	if !ok {
		return
	}
	switch {
	case a.selW.Update(gtx):
		cv.SetSelectionWidth(logMap(a.selW.Value, 0.2, 12), a.selW.Dragging())
	case a.selRound.Update(gtx):
		cv.SetSelectionCorners(a.selRound.Value, a.selRound.Dragging())
	case a.selOpacity.Update(gtx):
		cv.SetSelectionOpacity(uint8(0.1*255+a.selOpacity.Value*0.9*255), a.selOpacity.Dragging())
	case a.barOpacity.Update(gtx):
		cv.SetSelectionOpacity(uint8(0.1*255+a.barOpacity.Value*0.9*255), a.barOpacity.Dragging())
	case a.boxUI.barW.Update(gtx):
		cv.SetSelectionWidth(logMap(a.boxUI.barW.Value, 0.2, 12), a.boxUI.barW.Dragging())
	case a.boxUI.barRound.Update(gtx):
		cv.SetSelectionCorners(a.boxUI.barRound.Value, a.boxUI.barRound.Dragging())
	case a.boxUI.barOutOp.Update(gtx):
		cv.SetSelectionOutlineOpacity(uint8(max(0.05, a.boxUI.barOutOp.Value)*255), a.boxUI.barOutOp.Dragging())
	case a.boxUI.barFillOp.Update(gtx):
		cv.SetSelectionFillOpacity(uint8(max(0.05, a.boxUI.barFillOp.Value)*255), a.boxUI.barFillOp.Dragging())
	case a.selSketchB.Update(gtx):
		cv.SetSelectionSketch(a.selSketchB.Value)
	default:
		if !a.styleDragging() {
			cv.CommitRestyle()
			a.selW.Value = logUnmap(st.Width, 0.2, 12)
			a.selRound.Value = st.Corner
			a.selOpacity.Value = (float32(st.Opacity)/255 - 0.1) / 0.9
			a.barOpacity.Value = a.selOpacity.Value
			a.boxUI.barW.Value, a.boxUI.barRound.Value = a.selW.Value, a.selRound.Value
			a.boxUI.barOutOp.Value = float32(st.Color.A) / 255
			if st.Fill.A > 0 {
				a.boxUI.barFillOp.Value = float32(st.Fill.A) / 255
			}
			a.selSketchB.Value = st.Sketch
		}
	}
}

// startEyedropper closes the panel and waits for a tap on the page; the
// colour found there goes where a palette colour would (pen, highlighter,
// text, or the selection).
func (a *App) startEyedropper() {
	a.showStyle = false
	a.cv.StartPick(func(c color.NRGBA) {
		a.applyToolColor(c, true)
		a.notify(fmt.Sprintf("Picked #%02X%02X%02X", c.R, c.G, c.B))
	})
}

// zoomCycle is the sequence the zoom-percentage double-click steps through:
// 100%, 200%, 300%, then back to 100% (plan 23; 12-18: step changed from
// 50% to 100%).
var zoomCycle = [...]float32{1, 2, 3}

// nextZoomCycle returns the smallest preset clearly above cur, wrapping to
// 100% once cur reaches the top. The epsilon keeps a just-reached preset
// (subject to float rounding) from being skipped on the next double-click.
func nextZoomCycle(cur float32) float32 {
	const eps = float32(0.001)
	for _, z := range zoomCycle {
		if z > cur+eps {
			return z
		}
	}
	return zoomCycle[0]
}

// zoomPctClicked handles a click on the zoom percentage: two clicks inside
// 400ms advance the zoom one step through zoomCycle (plan 18, changed to a
// cycle in plan 23). While a zoom animation is running the target is used as
// the base, so repeated double-clicks walk 100→200→300→100.
func (a *App) zoomPctClicked(now time.Time) {
	if !a.zoomPctAt.IsZero() && now.Sub(a.zoomPctAt) < 400*time.Millisecond {
		cur := a.cv.Zoom
		if a.cv.IsZooming() {
			cur = a.cv.ZoomTarget()
		}
		a.cv.ZoomTo(nextZoomCycle(cur))
		a.zoomPctAt = time.Time{}
		return
	}
	a.zoomPctAt = now
}

// pickArrow switches to the arrow (object select) tool: drag a box.
func (a *App) pickArrow() {
	a.cv.SetTool(canvas.Select)
	a.arrowSel, a.cv.SelectBox = true, true
	a.lassoAuto = false
}

// pickLasso is V / the lasso button. It records the tool it came from
// (draw-and-hold snap, plan 19, needs the snapshot on an empty-space tap,
// plan 33). Pressing it again while already in a hand-picked lasso goes
// back to that tool, mirroring the eraser's "press E again to cancel"
// (plan 69; user, 21 Dec: "press V twice returns to the original mode").
// A lasso the user did not pick — a draw-and-hold snap (lassoAuto) — stays
// put, so V does not yank it back to the pen.
func (a *App) pickLasso() {
	if a.cv.IsDragging() {
		return
	}
	if a.toolActive(canvas.Select) {
		if a.lassoAuto { // snapped into the lasso by a draw-and-hold: stay
			return
		}
		a.cv.SetTool(a.lassoBefore)
		a.arrowSel, a.cv.SelectBox = a.lassoBeforeArrow, a.lassoBeforeArrow
		a.lassoAuto, a.showStyle = false, false
		return
	}
	a.enterLassoFrom(a.cv.Tool, a.arrowSel, false)
}

// enterLassoFrom records what to go back to (tool + arrow flag) and
// switches to lasso mode. Shared by the V pick and a draw-and-hold snap
// (plan 19), so the snapshot is always taken on entry. auto marks the snap
// path (plan 33): tapping empty space then restores the tool.
func (a *App) enterLassoFrom(t canvas.Tool, arrow, auto bool) {
	a.lassoBefore, a.lassoBeforeArrow = t, arrow
	a.lassoAuto = auto
	a.cv.SetTool(canvas.Select)
	a.arrowSel, a.cv.SelectBox = false, false
	a.showStyle = false
}

// onSnappedToLasso: a draw-and-hold stroke snapped into a shape and was
// auto-selected. Enter lasso mode (so its handles and whole-object drag
// work), remembering the tool it came from so a tap on empty space
// (plan 33) goes back to it.
func (a *App) onSnappedToLasso() {
	a.enterLassoFrom(a.cv.Tool, a.arrowSel, true)
}

// onLassoCleared (plan 33): a tap on empty space dropped the selection
// while in lasso. If that lasso came from a draw-and-hold snap, go back
// to the tool the snap started from; a lasso the user picked by hand stays.
func (a *App) onLassoCleared() {
	if !a.lassoAuto || !a.toolActive(canvas.Select) {
		return
	}
	a.cv.SetTool(a.lassoBefore)
	a.arrowSel, a.cv.SelectBox = a.lassoBeforeArrow, a.lassoBeforeArrow
	a.lassoAuto = false
}

// onLassoBlankTap (plan 76, user 21 Dec): a lasso click on empty space that
// picked up nothing leaves the lasso — back to the tool it came from,
// whether it was hand-picked (V) or came from a snap (plan 33).
func (a *App) onLassoBlankTap() {
	if !a.toolActive(canvas.Select) {
		return
	}
	a.cv.SetTool(a.lassoBefore)
	a.arrowSel, a.cv.SelectBox = a.lassoBeforeArrow, a.lassoBeforeArrow
	a.lassoAuto = false
}

// toolActive reports whether t's dock button is the current tool. The
// lasso and the arrow are both the Select tool.
func (a *App) toolActive(t canvas.Tool) bool {
	return a.cv.Tool == t && !(t == canvas.Select && a.arrowSel)
}

// handleClicks applies every button press for this frame before layout.
func (a *App) handleClicks(gtx C) {
	a.instClicks(gtx)
	a.morphClicks(gtx)
	cv := a.cv
	for i := range a.tools {
		if a.tools[i].Clicked(gtx) {
			t := toolOrder[i]
			if t == canvas.Select { // the lasso button is an ordinary tool pick now (plan 37)
				a.pickLasso()
				continue
			}
			if a.toolActive(t) {
				a.showStyle = !a.showStyle // tap the active tool for its options
			} else {
				cv.SetTool(t)
				a.arrowSel, cv.SelectBox = false, false
				a.lassoAuto = false // a tool picked by hand drops the snap lasso (plan 33)
				// Shapes and Fill need a choice first: show their panel.
				// Laser only switches to the tool; a second tap on the active
				// laser opens its panel (user, 20 Dec).
				a.showStyle = t == canvas.Shape || t == canvas.Fill
			}
		}
	}
	if a.arrowBtn.Clicked(gtx) {
		if a.arrowSel && cv.Tool == canvas.Select {
			a.showStyle = !a.showStyle
		} else {
			a.pickArrow()
		}
	}
	if a.styleBtn.Clicked(gtx) {
		a.showStyle = !a.showStyle
	}
	if a.backdrop.Clicked(gtx) {
		a.showMenu, a.showStyle, a.showHelp = false, false, false
	}
	if a.homeLogo.Clicked(gtx) {
		a.goHome()
	}
	if a.menuBtn.Clicked(gtx) {
		a.showMenu = !a.showMenu
	}
	if a.undoBtn.Clicked(gtx) {
		a.undo()
	}
	if a.redoBtn.Clicked(gtx) {
		a.redo()
	}
	if a.pagesBtn.Clicked(gtx) {
		// Plan 57: the pages panel is auto-hiding (pointer near the left edge
		// brings it out). The button just summons it right now — no pin: it
		// hides again once the pointer moves away (user, 18 Dec: "光标唤出
		// 并没有生效" — the old click pinned it open and it never hid again).
		a.showPages = true
		a.pagesShownAt = gtx.Now
	}
	if a.setupBtn.Clicked(gtx) {
		// Plan 61: like Pages, the panel auto-hides (pointer near the right
		// edge summons it). The button just brings it out now — clicking
		// again must not pin it open. Moving the pointer away closes it.
		a.showSetup = true
		a.setupShownAt = gtx.Now
		a.stickerUI.on = false
	}
	if a.helpBtn.Clicked(gtx) {
		a.showHelp = !a.showHelp
	}

	// Menu.
	actions := []func(){a.goHome, a.newNotebook, func() { a.newWindow("") }, a.newProfileWindow, a.doOpen, a.choosePDF, func() { a.doSave(false, false) }, func() { a.doSave(true, false) },
		a.insertImageFile, a.insertPDFPages, a.insertImagePage, a.exportPDF, a.exportPNG, func() { a.showHelp = true }, a.replayTour,
		a.openPalette}
	for i := range actions {
		if menuItemShown(i) && a.menuItems[i].Clicked(gtx) {
			a.showMenu = false
			actions[i]()
		}
	}
	if a.menuSettings.Clicked(gtx) {
		a.showMenu = false
		a.openSettings()
	}
	if a.saveFolderBtn.Clicked(gtx) {
		a.showMenu = false
		a.chooseSaveFolder()
	}
	if a.revealFolderBtn.Clicked(gtx) {
		a.showMenu = false
		a.revealSaveFolder()
	}
	if a.cornersBtn.Clicked(gtx) { // a tablet's eye button
		a.cfg.KeepButtons = !a.cfg.KeepButtons
		a.saveSettings()
	}
	if a.checkUpdBtn.Clicked(gtx) {
		a.showMenu = false
		a.notify("Checking for updates…")
		a.checkUpdate(true)
	}
	if a.autoUpdBtn.Clicked(gtx) {
		a.toggleUpdateChecks()
	}
	if a.getUpdBtn.Clicked(gtx) {
		if rel, ok := newerRelease(); ok {
			a.getUpdate(rel)
		}
	}
	for i := range a.recent {
		if a.recent[i].Clicked(gtx) && i < len(a.cfg.Recent) {
			a.showMenu = false
			a.openAsync(a.cfg.Recent[i], nil)
		}
	}

	// Style panel.
	for i := range a.colors {
		if !a.colors[i].Clicked(gtx) {
			continue
		}
		if cv.Tool == canvas.Highlighter {
			if i < len(hiPalette) {
				a.applyToolColor(hiPalette[i], true)
			}
		} else {
			a.applyToolColor(penPalette[i], true)
		}
	}
	for i := range a.recentClicks {
		if a.recentClicks[i].Clicked(gtx) && i < len(a.recentColors) {
			a.applyToolColor(a.recentColors[i], true)
		}
	}
	if a.customPen.Clicked(gtx) {
		a.showPenPicker = !a.showPenPicker
	}
	if a.customPaper.Clicked(gtx) {
		a.showPaperPicker = !a.showPaperPicker
	}
	for i := range a.paperPresetBtns {
		if a.paperPresetBtns[i].Clicked(gtx) {
			a.setPaperColor(paperPresets[i].c, true)
		}
	}
	for i := range a.penStyles {
		if a.penStyles[i].Clicked(gtx) {
			cv.PenStyle = ink.Style(i)
		}
	}
	for i := range a.shapeKinds {
		if a.shapeKinds[i].Clicked(gtx) {
			cv.ShapeKind = ink.Gallery[i]
		}
	}
	for i := range a.lineStyles {
		if a.lineStyles[i].Clicked(gtx) {
			if cv.Tool == canvas.Select && cv.HasSelection() {
				cv.SetSelectionLineStyle(lineStyles[i].style)
			} else {
				cv.LineStyle = lineStyles[i].style
				if a.shapeSel() {
					cv.SetSelectionLineStyle(cv.LineStyle)
				}
			}
		}
	}
	if a.fillNone.Clicked(gtx) {
		a.applyFill(color.NRGBA{}, true)
	}
	for i := range a.fillColors {
		if a.fillColors[i].Clicked(gtx) {
			a.applyFill(penPalette[i], true)
		}
	}
	if a.customFill.Clicked(gtx) {
		a.showFillPicker = !a.showFillPicker
	}
	if a.fillOpacity.Update(gtx) {
		if cv.FillColor.A > 0 {
			cv.FillColor.A = uint8(max(0.1, a.fillOpacity.Value) * 255)
			if a.shapeSel() {
				cv.SetSelectionFillOpacity(cv.FillColor.A, a.fillOpacity.Dragging())
			}
		}
	} else if cv.FillColor.A > 0 {
		a.fillOpacity.Value = float32(cv.FillColor.A) / 255
	}
	for i := range a.eraseModes {
		if a.eraseModes[i].Clicked(gtx) {
			cv.EraserMode = canvas.EraserMode(i)
		}
	}
	// Text style: the same controls in the Text panel and the floating
	// format bar; they apply to new text and to the text being edited.
	fam, bold, italic, size, col := cv.TextStyle()
	restyle := func() { cv.SetTextStyle(fam, bold, italic, size, col) }
	for i := range a.textSizeBtns {
		if a.textSizeBtns[i].Clicked(gtx) {
			size = textSizes[i]
			restyle()
		}
	}
	for _, dd := range []*fontDrop{&a.panelFont, &a.fmtFont} {
		if dd.btn.Clicked(gtx) {
			dd.open = !dd.open
		}
		for i, f := range canvas.FontFamilies {
			if dd.items[i].Clicked(gtx) {
				fam, dd.open = f, false
				restyle()
			}
		}
	}
	if !cv.Editing() {
		a.fmtFont.open = false
	}
	// B and I while typing: the selected words if there are some (marked
	// **bold**, *italic*), else the whole box, as before.
	if a.boldBtn.Clicked(gtx) || a.fmtBold.Clicked(gtx) && !cv.FormatText("bold") {
		bold = !bold
		restyle()
	}
	if a.italicBtn.Clicked(gtx) || a.fmtItalic.Clicked(gtx) && !cv.FormatText("italic") {
		italic = !italic
		restyle()
	}
	if a.fmtList.Clicked(gtx) {
		cv.FormatText("bullet")
	}
	if a.fmtTask.Clicked(gtx) {
		cv.FormatText("task")
	}
	if a.fmtSmaller.Clicked(gtx) {
		size = max(6, size-2)
		restyle()
	}
	if a.fmtBigger.Clicked(gtx) {
		size = min(200, size+2)
		restyle()
	}
	for i := range a.fmtColors {
		if a.fmtColors[i].Clicked(gtx) {
			a.applyToolColor(a.selPalette()[i], true)
		}
	}
	if a.penW.Update(gtx) {
		cv.PenWidth = logMap(a.penW.Value, 0.2, 12)
		if a.shapeSel() {
			cv.SetSelectionWidth(cv.PenWidth, a.penW.Dragging())
		}
	} else {
		a.penW.Value = logUnmap(cv.PenWidth, 0.2, 12)
	}
	// Laser look sliders (plan 16). Core width 1–5 pt, default 3 (plan 32).
	if a.laserWidth.Update(gtx) {
		cv.LaserWidth = 1 + a.laserWidth.Value*4 // 0..1 -> 1..5 pt (plan 32/34)
	} else {
		w := cv.LaserWidth
		if w <= 0 {
			w = 3
		}
		a.laserWidth.Value = max(0, min(1, (w-1)/4))
	}
	if a.laserGlow.Update(gtx) {
		cv.LaserGlow = 0.01 + a.laserGlow.Value*1.49 // 0..1 -> 0.01..1.5 (plan 34)
	} else {
		g := cv.LaserGlow
		if g <= 0 {
			g = 1
		}
		a.laserGlow.Value = max(0, min(1, (g-0.01)/1.49))
	}
	if a.hiW.Update(gtx) {
		cv.HighlighterWidth = logMap(a.hiW.Value, 2, 40)
	} else {
		a.hiW.Value = logUnmap(cv.HighlighterWidth, 2, 40)
	}
	if a.erW.Update(gtx) {
		cv.EraserRadius = logMap(a.erW.Value, 2, 50)
	} else {
		a.erW.Value = logUnmap(cv.EraserRadius, 2, 50)
	}
	if a.sensF.Update(gtx) {
		cv.Ink.Sensitivity = a.sensF.Value
	} else {
		a.sensF.Value = cv.Ink.Sensitivity
	}
	if a.smoothF.Update(gtx) {
		cv.Ink.Smoothing = a.smoothF.Value
	} else {
		a.smoothF.Value = cv.Ink.Smoothing
	}
	if a.taperB.Update(gtx) {
		cv.Ink.Taper = a.taperB.Value
	} else {
		a.taperB.Value = cv.Ink.Taper
	}
	if a.snapB.Update(gtx) {
		cv.SnapShapes = a.snapB.Value
	} else {
		a.snapB.Value = cv.SnapShapes
	}
	if a.hlSnapB.Update(gtx) {
		cv.HighlightSnap = a.hlSnapB.Value
	} else {
		a.hlSnapB.Value = cv.HighlightSnap
	}
	// Plan 69: auto cancel after erasing (the eraser panel's toggle, same
	// setting as Settings → Writing → Eraser switches back).
	if a.erRevertB.Update(gtx) {
		cv.EraserRevert = a.erRevertB.Value
	} else {
		a.erRevertB.Value = cv.EraserRevert
	}
	// Plan 49: auto paper feed switch (Settings → Writing). The switch is a
	// canvas setting like the other pen toggles; keep the two in step.
	// The switch (Settings → Writing → Auto paper feed). Same pattern as the
	// pen toggles above: the click flips widget.Bool.Value and handleClicks
	// copies it to the canvas. (Early builds never copied it; the canvas
	// setting never changed and the feature never ran from the UI.)
	if a.autoFeedB.Update(gtx) {
		cv.AutoPaperFeed = a.autoFeedB.Value
	} else {
		a.autoFeedB.Value = cv.AutoPaperFeed
	}
	// Plan 67 rev: the bottom zone the before/after feed rule compares,
	// 0–50% of the view height; the slider itself runs 0–1.
	if a.feedZoneF.Update(gtx) {
		cv.AutoFeedZone = a.feedZoneF.Value * 0.5
	} else {
		a.feedZoneF.Value = cv.AutoFeedZone / 0.5
	}
	// Plan 72: the tool bar capsule's opacity (20–100%, slider runs 0–1).
	if a.toolbarOpacityF.Update(gtx) {
		a.cfg.ToolbarOpacity = int(20 + a.toolbarOpacityF.Value*80 + 0.5)
	} else {
		a.toolbarOpacityF.Value = (float32(a.cfg.ToolbarOpacityPct()) - 20) / 80
	}
	// Plan 76: eye-comfort veil strength (the slider in Page setup).
	// The slider is the switch: 0 means off, any value above 0 turns the
	// veil on and scales it; min is no longer clamped to 0.01 (user, 22 Dec).
	if a.comfortStrengthF.Update(gtx) {
		a.cfg.ComfortStrength = max(0, min(1, a.comfortStrengthF.Value))
		a.applyComfort()
		if !a.comfortStrengthF.Dragging() {
			a.saveSettings()
		}
	} else {
		a.comfortStrengthF.Value = a.cfg.ComfortStrengthFrac()
	}
	// Pen dot size (1–6 dp) and its glow.
	if a.penDotSizeF.Update(gtx) {
		cv.PenDotSize = 1 + a.penDotSizeF.Value*5
	} else {
		size := cv.PenDotSize
		if size <= 0 {
			size = 3 // the default
		}
		a.penDotSizeF.Value = (size - 1) / 5
	}
	if a.penDotGlowB.Update(gtx) {
		cv.PenDotGlow = a.penDotGlowB.Value
	} else {
		a.penDotGlowB.Value = cv.PenDotGlow
	}
	// Selection bar.
	if touchUI && a.selCleanInk.Clicked(gtx) && cv.CanCleanInk() {
		if cv.CleanSelectedInk() == 0 {
			a.notify("No ink needed smoothing")
		}
	}
	if a.selDelete.Clicked(gtx) {
		cv.DeleteSelection()
	}
	// Edit graph, on a graph's bar. Like every button on the bar, it's
	// handled here, before the bar is drawn: drawing a button uses up
	// clicks nobody has handled yet.
	if a.graphUI.edit.Clicked(gtx) && !a.graphUI.on {
		a.openGraphDialog(gtx)
	}
	for _, b := range []struct {
		c interface {
			Clicked(C) bool
		}
		op string
	}{{&a.tblAddRow, "addRow"}, {&a.tblAddCol, "addCol"}, {&a.tblDelRow, "delRow"}, {&a.tblDelCol, "delCol"}, {&a.tblHeader, "header"}} {
		if b.c.Clicked(gtx) {
			cv.TableOp(b.op)
		}
	}
	if a.selDup.Clicked(gtx) {
		cv.DuplicateSelection()
	}
	if a.dropper.Clicked(gtx) {
		a.startEyedropper()
	}
	a.favClicks(gtx)
	a.stickerClicks(gtx)
	if a.stickersBtn.Clicked(gtx) {
		a.stickerUI.on = !a.stickerUI.on
		a.showSetup = false
	}
	if a.selSticker.Clicked(gtx) {
		a.saveSticker()
	}
	if a.splitBtn.Clicked(gtx) {
		a.toggleSplit()
	}
	if a.selExport.Clicked(gtx) {
		a.selExporting = true
	}
	if a.selExportBack.Clicked(gtx) {
		a.selExporting = false
	}
	if a.selCopyPNG.Clicked(gtx) {
		a.exportSelection("copy")
	}
	if a.selPNG.Clicked(gtx) {
		a.exportSelection("png")
	}
	if a.selSVG.Clicked(gtx) {
		a.exportSelection("svg")
	}
	if a.selLink.Clicked(gtx) {
		a.openLinkDialog(gtx)
	}
	if a.selLock.Clicked(gtx) {
		cv.LockSelection()
	}
	if a.unlockAll.Clicked(gtx) {
		cv.UnlockAll()
	}
	if a.unlockOne.Clicked(gtx) {
		cv.UnlockHinted()
	}
	if a.zoomBtn.Clicked(gtx) {
		cv.ToggleZoomWindow()
	}
	for i := range a.zoomCtl {
		if a.zoomCtl[i].Clicked(gtx) {
			switch i {
			case 0, 1, 2:
				cv.ZoomStep(i)
			case 3:
				cv.ZoomWindowScale(1.25)
			case 4:
				cv.ZoomWindowScale(0.8)
			case 5:
				cv.ToggleZoomWindow()
			}
		}
	}
	if a.selFront.Clicked(gtx) {
		cv.Arrange(true)
	}
	if a.selBack.Clicked(gtx) {
		cv.Arrange(false)
	}
	if a.selGroup.Clicked(gtx) {
		if cv.SelectionGrouped() {
			cv.Ungroup()
		} else {
			cv.Group()
		}
	}
	a.styleSelection(gtx)
	a.editShape(gtx)
	if a.selCopy.Clicked(gtx) {
		cv.Copy()
		a.notify("Copied — paste with " + kb(kSC, "V").label())
	}
	if a.selCrop.Clicked(gtx) {
		cv.StartCrop()
	}
	if a.selComfort.Clicked(gtx) { // plan 76: toggle the picture's eye-comfort veil
		cv.ToggleImageComfort()
	}
	if a.cropDone.Clicked(gtx) {
		cv.ApplyCrop()
	}
	if a.cropCancel.Clicked(gtx) {
		cv.CancelCrop()
	}
	if a.selCut.Clicked(gtx) {
		cv.Cut()
	}
	for i := range a.selColors {
		if a.selColors[i].Clicked(gtx) {
			c := a.selPalette()[i]
			cv.RecolorSelection(c)
			a.addRecent(c)
		}
	}
	if a.selectAll.Clicked(gtx) {
		cv.SelectAll()
	}

	// Zoom & page navigation.
	if a.zoomIn.Clicked(gtx) {
		cv.ZoomBy(1.2)
	}
	if a.zoomOut.Clicked(gtx) {
		cv.ZoomBy(1 / 1.2)
	}
	if a.fit.Clicked(gtx) {
		cv.FitWidth()
	}
	// Double-click the zoom percentage → exact 100% (plan 18). Same 400ms
	// window as the canvas's own double-click detection.
	if a.zoomPct.Clicked(gtx) {
		a.zoomPctClicked(gtx.Now)
	}
	if a.pagePrev.Clicked(gtx) {
		cv.ScrollToPage(cv.Current() - 1)
	}
	if a.pageNext.Clicked(gtx) {
		cv.ScrollToPage(cv.Current() + 1)
	}
	if a.addPage.Clicked(gtx) {
		a.insertPage(a.newPageLikeCurrent())
	}

	// Page management.
	cur := cv.Current()
	if a.pageUp.Clicked(gtx) && cur > 0 {
		a.hist.Do(a.doc, &document.MovePage{From: cur, To: cur - 1})
		cv.ScrollToPage(cur - 1)
	}
	if a.pageDown.Clicked(gtx) && cur+1 < len(a.doc.Pages) {
		a.hist.Do(a.doc, &document.MovePage{From: cur, To: cur + 1})
		cv.ScrollToPage(cur + 1)
	}
	if a.pageDup.Clicked(gtx) {
		a.insertPage(a.doc.Pages[cur].Clone())
	}
	if a.pageDel.Clicked(gtx) {
		if len(a.doc.Pages) > 1 {
			cv.ClearSelection()
			a.hist.Do(a.doc, &document.DeletePage{Index: cur})
			if k := keyLabel(actUndo); k != "" {
				a.notify("Page deleted — " + k + " to undo")
			} else {
				a.notify("Page deleted — Undo brings it back")
			}
		} else {
			a.notify("A notebook needs at least one page")
		}
	}
	for i := range a.thumbClicks {
		if a.thumbClicks[i].Clicked(gtx) {
			// A pointer click on a thumbnail is a minimap jump: pageDrag's
			// release (pageDragEvents, later this frame) centres the view on
			// the clicked spot (thumbJump -> CentreOnPoint). Scrolling to the
			// page's top here too would set panTarget to the top first, and
			// the animate step would visibly jump up before gliding down to
			// the spot (user, 22 Dec: "先靠顶，然后滑到我要的位置"). Only a
			// click that is not a pointer press in the pages list (e.g. the
			// keyboard activating a focused thumbnail) scrolls to the page.
			if a.pageDrag.on && a.pageDrag.from == i {
				continue
			}
			cv.ScrollToPage(i)
		}
	}

	// Page setup.
	for i := range a.paperStyles {
		if a.paperStyles[i].Clicked(gtx) {
			a.setPaperStyle(document.Styles[i])
		}
	}
	for i := range a.paperSizes {
		if a.paperSizes[i].Clicked(gtx) {
			s := document.PaperSizes[i]
			a.setSize(s.W, s.H)
		}
	}
	if a.unlimitedBtn.Clicked(gtx) {
		a.makeUnlimited()
	}
	if a.scrollBtn.Clicked(gtx) {
		a.makeScroll()
	}
	for i := range a.orient {
		if a.orient[i].Clicked(gtx) {
			landscape := i == 1
			a.applyFormat(func(f *document.PageFormat) {
				if (f.W > f.H) != landscape && !f.Infinite { // an unlimited canvas has no orientation
					f.W, f.H = f.H, f.W
				}
			})
		}
	}
	for i := range a.scope {
		if a.scope[i].Clicked(gtx) {
			a.allPages = i == 1
		}
	}
	if a.closePages.Clicked(gtx) {
		a.showPages, a.pagesPin = false, false
	}
	if a.closeSetup.Clicked(gtx) {
		a.showSetup, a.setupPin = false, false
	}
	// Plan 57 follow-up (user, 19 Dec): each panel carries a pin. Pinned,
	// the panel stays open and the auto-hide no longer applies; unpinning
	// drops it back to the auto-hide rule (the linger countdown starts from
	// this frame, so with the pointer away it closes after the same grace
	// as a hover-opened panel).
	if a.pinPages.Clicked(gtx) {
		a.pagesPin = !a.pagesPin
		if a.pagesPin {
			a.showPages = true
		} else {
			a.pagesShownAt = gtx.Now
		}
	}
	if a.pinSetup.Clicked(gtx) {
		a.setupPin = !a.setupPin
		if a.setupPin {
			a.showSetup = true
		} else {
			a.setupShownAt = gtx.Now
		}
	}
	if a.bgImageBtn.Clicked(gtx) {
		a.chooseBackgroundImage()
	}
	if a.bgRemoveBtn.Clicked(gtx) {
		a.applyFormat(func(f *document.PageFormat) {
			if f.Background.Type == "pixmap" {
				f.Background.Type = "solid"
			}
		})
	}
	// Soften: preview while dragging, one undo step when released.
	curPage := a.doc.Pages[cv.Current()]
	if a.softenF.Update(gtx) {
		a.softenDragging = true
	}
	if a.softenDragging && !a.softenF.Dragging() {
		a.softenDragging = false
		v := a.softenF.Value * 0.9
		a.applyFormat(func(f *document.PageFormat) {
			if f.Background.Type == "pixmap" {
				f.Background.Soften = v
			}
		})
	} else if !a.softenDragging {
		a.softenF.Value = curPage.Background.Soften / 0.9
	}
	// PDF note margin (0–100% of the PDF's width, half on each side):
	// preview while dragging, one undo step when released. The page widens
	// on both sides; the canvas pins the page's own middle on screen for the
	// length of the drag (plan 03, user 23 Dec) so the printed words (the
	// PDF sits centred on the page) do not move.
	if a.pdfMarginF.Update(gtx) {
		if !a.pdfMarginDragging {
			a.pdfMarginDragging = true
			a.cv.PinPDFCentre()
		}
	}
	if a.pdfMarginDragging && !a.pdfMarginF.Dragging() {
		a.pdfMarginDragging = false
		v := a.pdfMarginF.Value * document.PDFMarginMax
		a.applyFormat(func(f *document.PageFormat) {
			if f.Background.Type == "pdf" {
				pdfW := f.W / (1 + f.Background.PDFMargin)
				f.Background.PDFMargin = v
				f.W = pdfW * (1 + v)
			}
		})
		a.cv.ReleasePDFCentre()
	} else if !a.pdfMarginDragging {
		a.pdfMarginF.Value = curPage.Background.PDFMargin / document.PDFMarginMax
		if curPage.Background.Type != "pdf" {
			a.pdfMarginF.Value = 0
		}
	}
	if a.setDefault.Clicked(gtx) {
		p := a.doc.Pages[cv.Current()]
		c := p.Background.Color
		a.cfg.DefaultPage = settings.PageTemplate{W: p.Width, H: p.Height,
			Style: string(p.Background.StyleOr(document.StylePlain)), Color: [4]uint8{c.R, c.G, c.B, c.A}}
		if p.Background.Type == "pixmap" {
			a.cfg.DefaultPage.ImagePath, a.cfg.DefaultPage.Soften = p.Background.ImagePath, p.Background.Soften
		}
		a.cfg.DefaultPage.Infinite = p.Infinite
		a.cfg.DefaultPage.Scroll = p.Scroll
		a.saveSettings()
		a.notify("New notebooks will start with this page")
	}
	if a.resetDefault.Clicked(gtx) {
		a.cfg.DefaultPage = settings.PageTemplate{}
		a.saveSettings()
		a.notify("New notebooks: back to A4 lined white")
	}
	if a.customApply.Clicked(gtx) {
		w, err1 := strconv.ParseFloat(a.customW.Text(), 32)
		h, err2 := strconv.ParseFloat(a.customH.Text(), 32)
		if err1 != nil || err2 != nil || w < 10 || h < 10 || w > 5000 || h > 5000 {
			a.notify("Custom size must be 10–5000 mm")
		} else {
			w, h := document.MM(float32(w)), document.MM(float32(h))
			a.applyFormat(func(f *document.PageFormat) { f.W, f.H = w, h })
		}
	}
}
