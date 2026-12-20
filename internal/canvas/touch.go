package canvas

import (
	"fmt"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
)

// Tablet gestures, for fingers and the pen. Only used where touchUI is set
// (Android); a desktop's touch screen keeps the behaviour it has always had.
// On Android a pen arrives as a Mouse pointer and a finger as a Touch.
//
//   - A finger writes with the tool until a pen has been used; from then
//     on a finger moves the page (as in note apps on tablets).
//   - Palm rejection: while the pen is down, and briefly after, touches are
//     ignored, so a hand resting on the screen neither writes nor pans.
//   - Two fingers pinch to zoom around their middle and move the page; a
//     second finger cancels the stroke the first one had begun.
//   - A quick tap with two fingers undoes; with three, redoes.
//   - A flick keeps the page scrolling, slowing down.
//   - The pen's eraser end erases, whatever the tool.

const (
	palmAfterPen = 400 * time.Millisecond // touches ignored this long after the pen lifts
	tapMax       = 300 * time.Millisecond // a multi-finger tap is quicker than this…
	tapSlop      = 12                     // …and moves less than this (dp)
	flickMin     = 400                    // px/s: slower releases don't glide
	flickTime    = 0.3                    // s: how far a flick glides, as time at its speed
)

type touchState struct {
	touches map[pointer.ID]f32.Point
	order   []pointer.ID // fingers in the order they came down

	pinching bool
	dist     float32
	mid      f32.Point

	// A tap with several fingers: when the first came down, how many came
	// down in all, and how far they moved.
	tapStart time.Duration
	tapMost  int
	tapMoved float32

	penSeen bool          // a pen has written here: fingers move the page
	penDown bool          // the pen is touching now
	penUp   time.Duration // when it last lifted
	erasing bool          // the pen's eraser end is down: the tool it replaced is in tool
	tool    Tool          // the tool the eraser end replaced

	// The finger moving the page, for a flick: its last position, time and speed.
	panAt  f32.Point
	panT   time.Duration
	panVel f32.Point
}

var touchStates map[*Canvas]*touchState // made on the first touch

func (c *Canvas) touchState() *touchState {
	if touchStates == nil {
		touchStates = map[*Canvas]*touchState{}
	}
	t := touchStates[c]
	if t == nil {
		t = &touchState{touches: map[pointer.ID]f32.Point{}}
		touchStates[c] = t
	}
	return t
}

// fingerWrites: a single finger uses the tool (no pen used yet).
func (c *Canvas) fingerWrites() bool { return touchUI && !c.touchState().penSeen }

// touch takes a pointer event first, and reports whether it was used up
// here (then the canvas mustn't also act on it).
func (c *Canvas) touch(gtx layout.Context, e pointer.Event) bool {
	t := c.touchState()
	if e.Source != pointer.Touch {
		c.pen(e, t)
		return false
	}
	// Palm rejection.
	if t.penDown || (t.penUp != 0 && e.Time-t.penUp < palmAfterPen) {
		if e.Kind == pointer.Release || e.Kind == pointer.Cancel {
			t.forget(e.PointerID)
		}
		return true
	}
	switch e.Kind {
	case pointer.Press:
		if _, ok := t.touches[e.PointerID]; !ok {
			t.order = append(t.order, e.PointerID)
		}
		t.touches[e.PointerID] = e.Position
		if len(t.order) == 1 {
			t.tapStart, t.tapMost, t.tapMoved = e.Time, 1, 0
			t.panAt, t.panT, t.panVel = e.Position, e.Time, f32.Point{}
		}
		t.tapMost = max(t.tapMost, len(t.order))
		if len(t.order) >= 2 && !t.pinching {
			t.pinching = true
			t.dist, t.mid = t.measure()
			diagLog("touch-pinch", e, fmt.Sprintf("fingers=%d dist=%.1f tool=%d", len(t.order), t.dist, c.Tool))
			if c.gesture == gInk { // the first finger's stroke was the start of a pinch
				c.live = nil
			}
			c.gesture, c.zooming, c.scrolling = gNone, false, false
			return true
		}
		return t.pinching
	case pointer.Drag, pointer.Move:
		old, ok := t.touches[e.PointerID]
		if !ok {
			return false
		}
		t.touches[e.PointerID] = e.Position
		t.tapMoved += hypot(e.Position.Sub(old)) / gtx.Metric.PxPerDp
		if !t.pinching {
			if c.gesture == gPan && e.Time > t.panT { // speed, smoothed, for a flick
				dt := float32((e.Time - t.panT).Seconds())
				v := e.Position.Sub(t.panAt).Mul(1 / dt)
				t.panVel = t.panVel.Mul(0.4).Add(v.Mul(0.6))
				t.panAt, t.panT = e.Position, e.Time
			}
			return false
		}
		dist, mid := t.measure()
		if t.dist > 0 && dist > 0 {
			c.zoomAt(mid, dist/t.dist)
		}
		c.pan = c.pan.Sub(mid.Sub(t.mid))
		t.dist, t.mid = dist, mid
		c.lastManualScroll = gtx.Now // plan 49: pinching pans by hand
		c.updateTransform(gtx)
		return true
	case pointer.Release, pointer.Cancel:
		t.forget(e.PointerID)
		if len(t.order) == 0 && e.Kind == pointer.Release && t.tapMost >= 2 &&
			e.Time-t.tapStart < tapMax && t.tapMoved < tapSlop*float32(t.tapMost) {
			t.pinching = false
			c.gesture = gNone
			if t.tapMost == 2 && c.OnUndo != nil {
				c.OnUndo()
			} else if t.tapMost == 3 && c.OnRedo != nil {
				c.OnRedo()
			}
			return true
		}
		if !t.pinching {
			if e.Kind == pointer.Release && c.gesture == gPan && len(t.order) == 0 &&
				e.Time-t.panT < 80*time.Millisecond && hypot(t.panVel) > flickMin {
				// A flick: let go while moving, and the page glides on.
				c.panTarget, c.scrolling = c.pan.Y-t.panVel.Y*flickTime, true
				c.lastManualScroll = gtx.Now // plan 49: a flick is hand scrolling too
			}
			return false
		}
		if len(t.order) < 2 {
			t.pinching = false
			c.gesture = gNone
			if len(t.order) == 1 && !c.fingerWrites() { // the finger left down moves the page on
				c.gesture, c.panLast = gPan, t.touches[t.order[0]]
			}
		} else {
			t.dist, t.mid = t.measure()
		}
		return true
	}
	return false
}

// pen notes what the pen is doing, for palm rejection, and swaps in the
// eraser while its eraser end is down.
func (c *Canvas) pen(e pointer.Event, t *touchState) {
	switch e.Kind {
	case pointer.Press:
		t.penSeen, t.penDown = true, true
		for id := range t.touches { // a hand already down is a palm now
			t.forget(id)
		}
		t.pinching = false
		if c.Input != nil && c.Input.EraserAt(e.Time) && !t.erasing {
			t.erasing, t.tool = true, c.Tool
			c.Tool = Eraser
		}
	case pointer.Release, pointer.Cancel:
		t.penDown, t.penUp = false, e.Time
		if t.erasing { // finishing the stroke goes by the gesture, not the tool
			t.erasing = false
			c.Tool = t.tool
		}
	}
}

func (t *touchState) forget(id pointer.ID) {
	delete(t.touches, id)
	for i, o := range t.order {
		if o == id {
			t.order = append(t.order[:i], t.order[i+1:]...)
			break
		}
	}
}

// measure is the distance between the first two fingers and their midpoint.
func (t *touchState) measure() (float32, f32.Point) {
	a, b := t.touches[t.order[0]], t.touches[t.order[1]]
	d := b.Sub(a)
	return float32(math.Hypot(float64(d.X), float64(d.Y))), a.Add(b).Mul(0.5)
}
