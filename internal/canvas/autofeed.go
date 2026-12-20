package canvas

import (
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"

	"dot/internal/document"
)

// Plan 49 — 自动进纸: while writing, when the pen's bout began on a clean
// bottom zone and ends (2 s of rest) with that zone holding ink, the view
// glides up one line — and keeps going after each rest while the zone stays
// written (and, on an ordinary multi-page notebook at the very bottom, a
// page is added).
//
// 触发时机 (user, 18 Dec): the ONLY event that triggers it is the commit of
// a pen stroke (release of gInk) and it must pass every gate below. It must
// never fight reading or other gestures.
//
// Plan 67 rev (user, 19 Dec 16:39) — the spatial rule is a before/after
// comparison of the screen's bottom zone, replacing the bottom-up 5% row
// scan of the first 67 cut:
//
//  1. when the pen came down (动笔前), the bottom zone held NO stroke;
//  2. after the pen rests 2 s, the bottom zone HOLDS a stroke.
//
// Both together feed one line. The zone's share of the screen height is a
// slider, 0–50%, default 25% (Canvas.AutoFeedZone).
const (
	// Plan 67 rev: the compared zone is the bottom AutoFeedZone share of the
	// view height (0–0.5, default 0.25). 0 disables the zone (never feeds).
	autoFeedZoneDefault = 0.25
	autoFeedZoneMax     = 0.5
	autoFeedThrottle    = 600 * time.Millisecond
	autoFeedManualHold  = 500 * time.Millisecond // quiet time after hand scrolling
	// autoFeedRest is how long the pen must rest (no new commit) before the
	// deferred feed runs (user, 20 Dec: 2 s, was 3 s). New commits re-arm the
	// wait: writing never gets the paper yanked under the pen.
	autoFeedRest = 2 * time.Second
)

// bandHasStroke is bandHasInk for the relaxed rule (12-18): only pen/ink
// strokes count as "written" — text boxes, images, tables, shapes or a
// plain RawElement never push the paper. Hidden layers and the paper preset
// layer are skipped; a stroke is any *document.Stroke (pen, highlighter).
func bandHasStroke(p *document.Page, y0, y1 float32) bool {
	for _, l := range p.Layers {
		if l.Hidden || l.IsPaper() {
			continue
		}
		for _, it := range l.Items {
			if _, ok := it.(*document.Stroke); !ok {
				continue
			}
			b, ok := document.ItemBounds(it)
			if !ok {
				continue
			}
			if b.Max.Y >= y0 && b.Min.Y <= y1 {
				return true
			}
		}
	}
	return false
}

// viewStrip is the visible part of the current page in page pt: the screen's
// top and bottom edges clamped to the page. ok is false when there is
// nothing sensible to scan (no pages, no layout yet, or the strip is empty).
func (c *Canvas) viewStrip() (top, bot float32, ok bool) {
	if len(c.Doc.Pages) == 0 || c.scale <= 0 || c.view.Y <= 0 {
		return 0, 0, false
	}
	i := c.Current()
	p := c.Doc.Pages[i]
	docTop := c.toDoc(f32.Pt(0, 0)).Y
	docBot := c.toDoc(f32.Pt(0, float32(c.view.Y))).Y
	o := c.pageOrigin(i)
	top = max(0, docTop-o.Y)
	bot = min(p.Height, docBot-o.Y)
	return top, bot, bot > top
}

// zoneHasStroke reports whether the bottom AutoFeedZone share of the screen
// strip (top..bot, page pt) holds a stroke on the current page — the user's
// condition 2 when checked at the 2 s rest, and the baseline of condition 1
// when checked at pen-down (via markFeedStart). share 0 means the zone is
// off: it never holds a stroke.
func (c *Canvas) zoneHasStroke(top, bot float32) bool {
	if bot <= top {
		return false
	}
	share := min(max(c.AutoFeedZone, 0), autoFeedZoneMax)
	if share <= 0 {
		return false
	}
	y0 := max(top, bot-(bot-top)*share)
	return bandHasStroke(c.Doc.Pages[c.Current()], y0, bot)
}

// markFeedStart records the user's condition 1 (动笔前): called at the start
// of an ink stroke (tools.go press), it arms the bout when the bottom zone
// is clean. A dirty zone keeps an earlier clean start, so one bout of
// several strokes — the first landing in the zone — still counts as one run
// (re-snapshotting per stroke would kill every feed after the first). A hand
// scroll clears the flag (canvas.go), and a rest check clears it when the
// bout never reached the zone (checkFeedRest).
func (c *Canvas) markFeedStart() {
	if c.feedStartClean {
		return
	}
	top, bot, ok := c.viewStrip()
	if ok && !c.zoneHasStroke(top, bot) {
		c.feedStartClean = true
	}
}

// autoFeedLine is one written line's height in page pt for p's ruling: the
// ruling's spacing follows the layout (ruled/lined 24 pt, graph/dotted
// 14.17 pt, plain or unlimited 24 pt).
func autoFeedLine(p *document.Page) float32 {
	const def = 24
	if p == nil {
		return def
	}
	if p.Infinite || p.Background.Type == "pdf" {
		return def
	}
	switch p.Background.Style {
	case document.StyleRuled, document.StyleLined:
		return document.RuleSpacing
	case document.StyleGraph, document.StyleDotted:
		return document.GridSpacing
	}
	return def
}

// bandHasInk reports whether any visible item on p intersects the page-pt
// band y0..y1 across the page's full width. Hidden layers are skipped, and
// so is the paper preset layer (a header or stamp locked into the template is
// not the user's writing), and a PDF page's background is never an item.
func bandHasInk(p *document.Page, y0, y1 float32) bool {
	for _, l := range p.Layers {
		if l.Hidden || l.IsPaper() {
			continue
		}
		for _, it := range l.Items {
			b, ok := document.ItemBounds(it)
			if !ok {
				continue
			}
			if b.Max.Y >= y0 && b.Min.Y <= y1 {
				return true
			}
		}
	}
	return false
}

// visibleBlankRatio sweeps the page strip (top..bot, page pt) in bands one
// line high and returns the share of bands with no ink, and how many bands
// were swept. ratio 1 means the strip is all blank; 0 means it is all ink.
func visibleBlankRatio(p *document.Page, top, bot, line float32) (ratio float32, total int) {
	if p == nil || bot <= top || line <= 0 {
		return 1, 0
	}
	blank := 0
	for y := top; y < bot; y += line {
		y1 := min(y+line, bot)
		total++
		if !bandHasInk(p, y, y1) {
			blank++
		}
	}
	if total == 0 {
		return 1, 0
	}
	return float32(blank) / float32(total), total
}

// checkAutoFeed runs on every pen commit (release of gInk, tools.go — plan
// 49: the only trigger). Plan 67 rev: the wait is armed when the writing
// bout began on a clean bottom zone (condition 1, markFeedStart at press).
// checkFeedRest (every frame) then feeds once 2 s pass without a new commit
// AND the zone has gained a stroke (condition 2). A stroke landing never
// feeds by itself.
func (c *Canvas) checkAutoFeed(gtx layout.Context) {
	if !c.AutoPaperFeed {
		return
	}
	if c.gesture != gNone || c.scrolling || c.zooming || c.follow != nil || c.sel != nil || c.editing != nil {
		return
	}
	if !c.pauseMarkAt.IsZero() {
		return
	}
	now := gtx.Now
	if !c.lastFeed.IsZero() && now.Sub(c.lastFeed) < autoFeedThrottle {
		return
	}
	if !c.lastManualScroll.IsZero() && now.Sub(c.lastManualScroll) < autoFeedManualHold {
		return
	}
	// Arm the 2 s rest wait when the bout began on a clean bottom zone;
	// checkFeedRest (every frame) feeds once it has passed. Wake the window
	// up again when the wait is over: the pen has rested and nothing else
	// will ask for a frame, so without this timed invalidate checkFeedRest
	// would never run in the real app (plan 58).
	if c.feedStartClean {
		c.feedAt = now.Add(autoFeedRest)
		gtx.Execute(op.InvalidateCmd{At: c.feedAt})
	}
}

// feedReady reports the user's condition 2 on the current page and view
// (plan 67 rev): the bottom AutoFeedZone share of the screen holds a stroke.
func (c *Canvas) feedReady() bool {
	top, bot, ok := c.viewStrip()
	return ok && c.zoneHasStroke(top, bot)
}

// checkFeedRest is called from Canvas.Layout on every frame: the deferred
// feed (2 s of rest) runs once the wait has passed without a new commit and
// both of the user's conditions hold — the bout began on a clean bottom zone
// (feedStartClean) and the zone now holds a stroke. When the zone is still
// clean at the rest mark, the bout never reached the bottom: the wait and
// the baseline both reset, and the next pen-down starts over.
func (c *Canvas) checkFeedRest(gtx layout.Context) {
	if !c.AutoPaperFeed || c.feedAt.IsZero() {
		return
	}
	now := gtx.Now
	if now.Before(c.feedAt) {
		return
	}
	if c.gesture != gNone || c.scrolling || c.zooming || c.follow != nil || c.sel != nil || c.editing != nil {
		return
	}
	if !c.pauseMarkAt.IsZero() {
		return
	}
	if !c.lastFeed.IsZero() && now.Sub(c.lastFeed) < autoFeedThrottle {
		return
	}
	if !c.lastManualScroll.IsZero() && now.Sub(c.lastManualScroll) < autoFeedManualHold {
		return
	}
	c.feedAt = time.Time{}
	if !c.feedReady() {
		c.feedStartClean = false
		return
	}
	c.feedNow(gtx, now)
}

// feedNow does the actual feed: scroll up one line (adding a page at the
// bottom of an ordinary notebook).
func (c *Canvas) feedNow(gtx layout.Context, now time.Time) {
	top, bot, ok := c.viewStrip()
	if !ok {
		return
	}
	i := c.Current()
	p := c.Doc.Pages[i]
	if !c.zoneHasStroke(top, bot) {
		return
	}
	pxPerDp := c.scale / c.Zoom
	margin := marginDp * pxPerDp
	vh := float32(c.view.Y)
	line := autoFeedLine(p)
	stepPx := line * c.scale
	want := c.pan.Y + stepPx
	clamped := c.clampPanY(want, margin, vh)
	if clamped < want-0.5 && c.OnScrollPastEnd != nil {
		c.OnScrollPastEnd()
		c.layoutPages()
		want = c.pan.Y + stepPx
		clamped = c.clampPanY(want, margin, vh)
	}
	c.panTarget, c.scrolling = clamped, true
	c.lastFeed = now
	gtx.Execute(op.InvalidateCmd{})
}

// strokesOnLaterPages reports whether any page after i holds a stroke, used
// by the relaxed auto feed to decide whether the notebook has ink further
// down that the view should travel to.
func (c *Canvas) strokesOnLaterPages(i int) bool {
	for j := i + 1; j < len(c.Doc.Pages); j++ {
		p := c.Doc.Pages[j]
		if bandHasStroke(p, 0, p.Height+1) {
			return true
		}
	}
	return false
}
