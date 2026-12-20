package canvas

import (
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
)

// Plan 67 rev (19 Dec 16:39): the feed rule compares the screen's bottom
// zone (AutoFeedZone, 0–50%, default 25%) before and after a writing bout:
//
//	1. when the pen came down the zone held NO stroke;
//	2. after the pen rests 2 s the zone HOLDS a stroke.
//
// Both together feed one line.

// linePen draws a stroke with the pen along pts and releases it. No stroke
// feeds on its own: every commit re-arms the 2 s quiet wait, so callers that
// expect a feed must also let the pen rest (settleFrames).
func linePen(c *Canvas, frame func(...pointer.Event), pts []f32.Point) {
	markPen(c, frame, pts)
}

// restFrames is how many 16 ms frames of quiet the rest wait needs (plus a
// little slack for the scroll animation to start).
func restFrames() int { return int(autoFeedRest/(16*time.Millisecond)) + 4 }

// settle runs empty frames (16 ms each) so a deferred feed (short stroke
// waiting for the pen to rest autoFeedRest) can fire, and the scroll
// animation can finish.
func settle(frame func(...pointer.Event), n int) {
	for i := 0; i < n; i++ {
		frame()
	}
}

// markPen draws a short stroke and releases it: its feed is deferred until
// the pen rests (autoFeedRest).
func markPen(c *Canvas, frame func(...pointer.Event), pts []f32.Point) {
	page := c.Doc.Pages[0]
	c.Tool = Pen
	at := func(p f32.Point) f32.Point { return c.toScreen(page, p) }
	ev := func(k pointer.Kind, p f32.Point) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}
	}
	frame(ev(pointer.Press, at(pts[0])))
	for _, p := range pts[1:] {
		frame(ev(pointer.Move, at(p)))
	}
	frame(ev(pointer.Release, at(pts[len(pts)-1])))
}

// feedCanvas is a canvas with one page, auto feed on and the zone at the
// default 25%, ready for pen events.
func feedCanvas(t *testing.T) (*Canvas, func(...pointer.Event)) {
	t.Helper()
	c, frame := addPageCanvas(t)
	c.Doc.Pages[0].TopLayer().Items = nil
	c.AutoPaperFeed = true
	c.AutoFeedZone = 0.25
	frame()
	return c, frame
}

// stripOf is the visible strip of page 0 in page pt.
func stripOf(c *Canvas) (top, bot float32) {
	top = max(0, c.toDoc(f32.Pt(0, 0)).Y-c.pageOrigin(0).Y)
	bot = min(c.Doc.Pages[0].Height, c.toDoc(f32.Pt(0, float32(c.view.Y))).Y-c.pageOrigin(0).Y)
	return top, bot
}

// zoneY is a page-pt y that sits `up` (a share of the view height) above the
// bottom edge of the screen — inside the bottom zone for up < 0.25.
func zoneY(c *Canvas, up float32) float32 {
	top, bot := stripOf(c)
	return bot - (bot-top)*up
}

// zoneStroke is a short stroke lying `up` above the screen's bottom edge.
func zoneStroke(c *Canvas, up float32) *document.Stroke {
	y := zoneY(c, up)
	return &document.Stroke{Width: 2, Points: []f32.Point{{X: 60, Y: y}, {X: 200, Y: y + 6}}}
}

// Plan 49: one line's height follows the page's ruling.
func TestAutoFeedLineByStyle(t *testing.T) {
	mk := func(st document.Style) *document.Page {
		return document.NewPage(595, 842, st, document.White)
	}
	if got := autoFeedLine(mk(document.StyleRuled)); got != document.RuleSpacing {
		t.Errorf("ruled: %v, want RuleSpacing %v", got, document.RuleSpacing)
	}
	if got := autoFeedLine(mk(document.StyleLined)); got != document.RuleSpacing {
		t.Errorf("lined: %v, want RuleSpacing", got)
	}
	if got := autoFeedLine(mk(document.StyleGraph)); got != document.GridSpacing {
		t.Errorf("graph: %v, want GridSpacing", got)
	}
	if got := autoFeedLine(mk(document.StyleDotted)); got != document.GridSpacing {
		t.Errorf("dotted: %v, want GridSpacing", got)
	}
	if got := autoFeedLine(mk(document.StylePlain)); got != 24 {
		t.Errorf("plain: %v, want 24", got)
	}
	inf := document.NewPage(12000, 12000, document.StyleRuled, document.White)
	inf.Infinite = true
	if got := autoFeedLine(inf); got != 24 {
		t.Errorf("infinite: %v, want 24 (text line)", got)
	}
}

// Plan 67 rev: markFeedStart captures condition 1 (动笔前). A clean zone
// arms the baseline; a dirty zone does not, but keeps an earlier clean start
// (one bout = one run, not one stroke); a zone of 0% never counts as
// written, so nothing ever feeds.
func TestFeedZoneBaseline(t *testing.T) {
	c, frame := feedCanvas(t)
	// Empty page: a clean start.
	c.markFeedStart()
	if !c.feedStartClean {
		t.Fatal("a clean bottom zone should arm the baseline")
	}
	// A stroke inside the zone: no fresh baseline.
	page := c.Doc.Pages[0]
	page.TopLayer().Items = []document.Item{zoneStroke(c, 0.1)}
	page.Touch()
	frame()
	c.feedStartClean = false
	c.markFeedStart()
	if c.feedStartClean {
		t.Fatal("a written bottom zone must not arm the baseline")
	}
	// A dirty press keeps an earlier clean start: the bout's later strokes
	// press with the zone already written by its own first stroke.
	c.feedStartClean = true
	c.markFeedStart()
	if !c.feedStartClean {
		t.Fatal("a dirty press must keep the earlier clean start")
	}
	// A stroke above the zone doesn't dirty it.
	page.TopLayer().Items = []document.Item{
		&document.Stroke{Width: 2, Points: []f32.Point{{X: 60, Y: stripTop(c) + 40}, {X: 200, Y: stripTop(c) + 46}}},
	}
	page.Touch()
	frame()
	c.feedStartClean = false
	c.markFeedStart()
	if !c.feedStartClean {
		t.Fatal("a stroke above the zone must not block the baseline")
	}
	// Zone off (0%): never written, so the feed never fires.
	c.AutoFeedZone = 0
	if c.feedReady() {
		t.Fatal("a 0% zone must never count as written")
	}
	// Hidden layer and paper preset layer strokes don't count either.
	c.AutoFeedZone = 0.25
	page.TopLayer().Items = nil
	page.TopLayer().Hidden = true
	page.TopLayer().Items = []document.Item{zoneStroke(c, 0.1)}
	pp := document.PaperLayer("planner")
	pp.Items = []document.Item{zoneStroke(c, 0.1)}
	page.Layers = append(page.Layers, pp)
	page.Touch()
	frame()
	c.feedStartClean = false
	c.markFeedStart()
	if !c.feedStartClean {
		t.Fatal("hidden/paper-layer strokes counted as writing")
	}
}

// stripTop is the visible strip's top edge in page pt.
func stripTop(c *Canvas) float32 {
	top, _ := stripOf(c)
	return top
}

// Plan 67 rev, both conditions: the bout starts on a clean bottom zone and,
// after a stroke lands in the zone and the pen rests 2 s, the view feeds one
// line. The switch off keeps it still.
func TestAutoFeedFeedsWhenWritingReachesZone(t *testing.T) {
	c, frame := feedCanvas(t)
	before := c.pan.Y
	// Write a stroke into the bottom zone (the press sees a clean zone).
	linePen(c, frame, linePts(f32.Pt(200, zoneY(c, 0.1)), f32.Pt(300, zoneY(c, 0.12))))
	if c.scrolling || c.panTarget != before {
		t.Fatalf("a stroke commit alone must not feed (scrolling %v target %v before %v); wait 2 s of rest",
			c.scrolling, c.panTarget, before)
	}
	settle(frame, restFrames())
	if !c.scrolling || c.panTarget <= before {
		t.Fatalf("after 2 s rest with the zone written: scrolling %v target %v (before %v), want scroll up",
			c.scrolling, c.panTarget, before)
	}
	// The switch off: the same commit must not scroll.
	c2, frame2 := feedCanvas(t)
	before2 := c2.pan.Y
	c2.AutoPaperFeed = false
	linePen(c2, frame2, linePts(f32.Pt(200, zoneY(c2, 0.1)), f32.Pt(300, zoneY(c2, 0.12))))
	settle(frame2, restFrames())
	if c2.scrolling || c2.panTarget != before2 {
		t.Fatalf("AutoPaperFeed off: scrolling %v target %v (before %v), want no scroll",
			c2.scrolling, c2.panTarget, before2)
	}
}

// Plan 67 rev, condition 1 fails: the zone already held a stroke when the
// pen came down — nothing feeds, and the commit must not even arm the wait.
func TestAutoFeedBlockedWhenZoneDirtyAtPenDown(t *testing.T) {
	c, frame := feedCanvas(t)
	page := c.Doc.Pages[0]
	page.TopLayer().Items = []document.Item{zoneStroke(c, 0.1)}
	page.Touch()
	frame()
	before := c.pan.Y
	linePen(c, frame, linePts(f32.Pt(200, stripTop(c)+40), f32.Pt(300, stripTop(c)+40)))
	if !c.feedAt.IsZero() {
		t.Fatal("a commit on a dirty baseline must not arm the rest wait")
	}
	settle(frame, restFrames())
	if c.scrolling || c.panTarget != before {
		t.Fatalf("zone dirty at pen-down: pan %v target %v (before %v), want NO feed",
			c.pan.Y, c.panTarget, before)
	}
}

// Plan 67 rev, condition 2 fails: the bout started clean but never reached
// the zone — after the 2 s rest nothing feeds, and the baseline resets so
// the next pen-down starts over.
func TestAutoFeedNeedsZoneStrokeAtRest(t *testing.T) {
	c, frame := feedCanvas(t)
	top := stripTop(c)
	before := c.pan.Y
	linePen(c, frame, linePts(f32.Pt(200, top+40), f32.Pt(300, top+40)))
	if c.feedAt.IsZero() {
		t.Fatal("a clean-start commit should arm the rest wait")
	}
	settle(frame, restFrames()+int(2*time.Second/(16*time.Millisecond)))
	if c.scrolling || c.panTarget != before {
		t.Fatalf("zone clean at rest: scrolling %v target %v (before %v), want no feed",
			c.scrolling, c.panTarget, before)
	}
	if c.feedStartClean {
		t.Fatal("a rest on a still-clean zone must reset the baseline")
	}
}

// Plan 67 rev: repeated rests walk the view up one line at a time while the
// zone stays written (the baseline survives feeds), and stop once the zone
// is clear again.
func TestAutoFeedScrollsUntilZoneClear(t *testing.T) {
	c, frame := feedCanvas(t)
	top, bot := stripOf(c)
	midY := top + (bot-top)*0.4 // commit marks above the zone, fixed page pt
	// The first stroke is WRITTEN into the zone by the pen (a pre-placed
	// stroke would dirty the baseline and nothing would ever feed). Each
	// feed scrolls the view up a line, the stroke walks down the screen and
	// eventually leaves the zone.
	first := true
	commit := func() {
		if first {
			linePen(c, frame, linePts(f32.Pt(200, zoneY(c, 0.1)), f32.Pt(300, zoneY(c, 0.12))))
			first = false
		} else {
			linePen(c, frame, linePts(f32.Pt(200, midY), f32.Pt(260, midY+4)))
		}
		settle(frame, restFrames()) // the pen rests 2 s: the feed may run
		for range 25 {              // let the scroll animation finish and the throttle expire
			frame()
		}
	}
	scrolled := 0
	for i := 0; i < 12; i++ {
		before := c.pan.Y
		commit()
		if c.pan.Y <= before+0.5 {
			break
		}
		scrolled++
	}
	if scrolled == 0 || scrolled >= 12 {
		t.Fatalf("auto feed walked %d times, want a few steps then stop", scrolled)
	}
	// The zone is clear now: one more commit does not scroll.
	before := c.pan.Y
	commit()
	if c.scrolling || c.panTarget != before {
		t.Fatalf("after the zone cleared: scrolling %v target %v (before %v), want no scroll",
			c.scrolling, c.panTarget, before)
	}
}

// Plan 49: at the bottom of an ordinary notebook, the auto feed adds a page
// (OnScrollPastEnd) and then scrolls; an unlimited/single-page-only notebook
// only scrolls.
func TestAutoFeedAddsPageAtEnd(t *testing.T) {
	c, frame := feedCanvas(t)
	// Put the view at the bottom of the document (the visible strip is the
	// page's lower end), then write a stroke into the bottom zone.
	margin := float32(marginDp) * (c.scale / c.Zoom)
	c.pan.Y = c.clampPanY(1e9, margin, float32(c.view.Y))
	c.lastManualScroll = time.Time{}
	frame()
	n := len(c.Doc.Pages)
	linePen(c, frame, linePts(f32.Pt(200, zoneY(c, 0.1)), f32.Pt(300, zoneY(c, 0.12))))
	settle(frame, restFrames())
	if len(c.Doc.Pages) != n+1 {
		t.Fatalf("auto feed at the bottom: %d pages, want %d (a page added)", len(c.Doc.Pages), n+1)
	}
	if !c.scrolling {
		t.Fatal("after adding the page the view should scroll up a line")
	}
}

// Plan 49 calm-down (18 Dec): a short mark does NOT feed on release — the
// feed waits until the pen rests autoFeedRest; frames with no further commit
// make it fire.
func TestAutoFeedWaitsForRestAfterShortMark(t *testing.T) {
	c, frame := feedCanvas(t)
	before := c.pan.Y
	// A short mark landing in the zone: 3 points.
	z := zoneY(c, 0.1)
	markPen(c, frame, []f32.Point{{X: 200, Y: z}, {X: 230, Y: z + 2}, {X: 260, Y: z}})
	if c.scrolling || c.panTarget != before {
		t.Fatalf("short mark fed right away: scrolling %v target %v (before %v)", c.scrolling, c.panTarget, before)
	}
	if c.feedAt.IsZero() {
		t.Fatal("short mark didn't arm the deferred feed")
	}
	// Let the pen rest: after autoFeedRest the feed fires without a commit.
	settle(frame, int(autoFeedRest/(16*time.Millisecond))+3)
	if !c.scrolling || c.panTarget <= before {
		t.Fatalf("after the rest: scrolling %v target %v (before %v), want the feed", c.scrolling, c.panTarget, before)
	}
}

// Plan 49 calm-down (18 Dec): continuous short strokes keep re-arming the
// rest — nothing scrolls while the pen is still writing; the feed only runs
// once the pen stops for autoFeedRest.
func TestAutoFeedNoScrollWhileStillWriting(t *testing.T) {
	c, frame := feedCanvas(t)
	z := zoneY(c, 0.1)
	before := c.pan.Y
	// Five quick short marks into the zone, 200 ms apart (< autoFeedRest):
	// the pen never rests long enough. The first press arms the baseline;
	// the dirty presses keep it.
	for i := 0; i < 5; i++ {
		markPen(c, frame, []f32.Point{{X: 200, Y: z}, {X: 230 + float32(i)*10, Y: z + 2}})
		if c.scrolling || c.panTarget != before {
			t.Fatalf("mark %d: fed while the pen was still writing (scrolling %v, target %v, before %v)",
				i, c.scrolling, c.panTarget, before)
		}
		settle(frame, 8) // ~128 ms
	}
	// Now stop: after the rest the feed runs.
	settle(frame, int(autoFeedRest/(16*time.Millisecond))+4)
	if !c.scrolling || c.panTarget <= before {
		t.Fatalf("after the pen stopped: scrolling %v target %v (before %v), want the feed",
			c.scrolling, c.panTarget, before)
	}
}

// Plan 58: the deferred feed needs the window to wake up when the resting
// wait is over. The only frame source is the timed invalidate emitted at
// commit time: in the real window nothing else asks for a frame while the
// pen rests, so without it checkFeedRest never runs after the 2 s.
func TestAutoFeedSchedulesWakeup(t *testing.T) {
	c, frame := feedCanvas(t)
	before := c.pan.Y
	linePen(c, frame, linePts(f32.Pt(200, zoneY(c, 0.1)), f32.Pt(300, zoneY(c, 0.12))))
	if c.feedAt.IsZero() {
		t.Fatal("commit with the bout reaching the zone didn't arm the rest wait")
	}
	// Now is the test's frame clock (it starts at time.Now and steps 16 ms a
	// frame), so judge against it, not the wall clock.
	if d := c.feedAt.Sub(c.now); d <= 0 || d > autoFeedRest+100*time.Millisecond {
		t.Fatalf("feedAt %v after now, want ~%v", d, autoFeedRest)
	}
	if c.scrolling || c.panTarget != before {
		t.Fatal("a commit alone must not feed; it waits for the rest")
	}
}

// Plan 58: a gate that blocks the deferred feed (a selection or an open text
// box at the 2 s mark) must not drop the wait: once the gate clears, the
// feed still runs without another commit.
func TestAutoFeedRestWaitsOutGate(t *testing.T) {
	c, frame := feedCanvas(t)
	page := c.Doc.Pages[0]
	before := c.pan.Y
	linePen(c, frame, linePts(f32.Pt(200, zoneY(c, 0.1)), f32.Pt(300, zoneY(c, 0.12))))
	if c.feedAt.IsZero() {
		t.Fatal("rest wait not armed")
	}
	// A selection blocks the feed: hold one while the wait expires.
	c.sel = &selection{page: page}
	settle(frame, restFrames()+int(100*time.Millisecond/(16*time.Millisecond)))
	if c.feedAt.IsZero() {
		t.Fatal("a gate must not drop the rest wait")
	}
	if c.scrolling || c.panTarget != before {
		t.Fatal("fed while a selection was open")
	}
	// The selection goes away: the deferred feed runs (no new commit).
	c.sel = nil
	settle(frame, 4)
	if !c.scrolling || c.panTarget <= before {
		t.Fatal("after the selection cleared the deferred feed didn't run")
	}
}
