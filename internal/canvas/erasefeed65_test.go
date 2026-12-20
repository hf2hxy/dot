package canvas

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
)

// eraseFeedSetup builds a page with a stroke up top for the eraser to hit
// (outside the bottom zone) and returns the canvas, frame pump, the screen
// point of the upper stroke and a page-pt point inside the bottom zone for
// the pen to write into. Nothing is pre-placed inside the zone: the feed's
// condition 1 (plan 67 rev) needs a clean zone at pen-down.
func eraseFeedSetup(t *testing.T) (*Canvas, func(...pointer.Event), f32.Point, f32.Point, float32) {
	t.Helper()
	c, frame := addPageCanvas(t)
	page := c.Doc.Pages[0]
	page.TopLayer().Items = nil
	c.AutoPaperFeed = true
	c.AutoFeedZone = 0.25
	top := stripTop(c)
	upper := &document.Stroke{Width: 2, Points: []f32.Point{{X: 60, Y: top + 10}, {X: 200, Y: top + 14}}}
	page.TopLayer().Items = []document.Item{upper}
	page.Touch()
	frame()
	return c, frame, c.toScreen(page, f32.Pt(120, top+12)), f32.Pt(240, zoneY(c, 0.1)), top
}

func eraseEv(k pointer.Kind, p f32.Point) pointer.Event {
	return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
}

// Plan 66 (user, 19 Dec; rest 2 s since 20 Dec): the rest is defined by
// STROKES only — the eraser neither starts nor stops that clock. So an eraser
// picked up after a pen commit does NOT cancel the armed feed: the gesture
// gate just holds it while the eraser is down, and on release the feed runs
// if the rest has passed and the spatial rule holds.
func TestEraseDoesNotStopTheRestClock(t *testing.T) {
	c, frame, ep, z, _ := eraseFeedSetup(t)

	// 1. a pen commit INTO the zone arms the deferred feed (the press saw a
	//    clean zone; the stroke gives condition 2).
	linePen(c, frame, linePts(z, z.Add(f32.Pt(80, 2))))
	if c.feedAt.IsZero() {
		t.Fatal("pen commit didn't arm the rest wait")
	}

	// 2. erase while the wait is pending, holding past the 2 s mark.
	c.Tool, c.EraserMode = Eraser, EraseStroke
	frame(eraseEv(pointer.Press, ep))
	settle(frame, restFrames())
	if c.scrolling {
		t.Fatal("fed while the eraser was still held")
	}
	if c.feedAt.IsZero() {
		t.Fatal("the eraser gesture cancelled the stroke rest clock")
	}

	// 3. release: the armed feed runs (2 s have passed since the last stroke).
	before := c.panTarget
	frame(eraseEv(pointer.Release, ep))
	settle(frame, 4)
	if !c.scrolling || c.panTarget <= before {
		t.Fatalf("erase release did not fire the armed feed: scrolling=%v panTarget=%v before=%v",
			c.scrolling, c.panTarget, before)
	}
	if !c.feedAt.IsZero() {
		t.Fatal("feedAt left armed after feeding")
	}
}

// Plan 65 control: erasing with no prior pen commit never feeds.
func TestEraseAloneNeverFeeds(t *testing.T) {
	c, frame, ep, _, _ := eraseFeedSetup(t)
	c.Tool, c.EraserMode = Eraser, EraseStroke
	frame(eraseEv(pointer.Press, ep))
	settle(frame, restFrames())
	frame(eraseEv(pointer.Release, ep))
	settle(frame, 4)
	if c.scrolling || !c.feedAt.IsZero() {
		t.Fatal("erasing alone armed/fired a feed")
	}
}

// Plan 65 control: with no erase gesture, the ordinary deferred feed still
// fires after the pen rests — the fix must not disable auto-feed itself.
func TestPenFeedStillWorksWithoutErase(t *testing.T) {
	c, frame, _, z, _ := eraseFeedSetup(t)
	linePen(c, frame, linePts(z, z.Add(f32.Pt(80, 2))))
	if c.feedAt.IsZero() {
		t.Fatal("pen commit didn't arm the rest wait")
	}
	before := c.panTarget
	settle(frame, restFrames())
	if !c.scrolling || c.panTarget <= before {
		t.Fatal("ordinary pen feed stopped working")
	}
}
