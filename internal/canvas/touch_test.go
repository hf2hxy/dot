package canvas

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	inp "dot/internal/input"
)

// The tablet gestures are switched on for Android only (touchUI); the logic
// is the same everywhere, so it's tested here by feeding touch() directly.

type touchTest struct {
	t   *testing.T
	c   *Canvas
	gtx layout.Context
	now time.Duration
}

func newTouchTest(t *testing.T) *touchTest {
	c, _ := addPageCanvas(t)
	var ops op.Ops
	return &touchTest{t: t, c: c, now: time.Second,
		gtx: layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Constraints: layout.Exact(image.Pt(1000, 1600))}}
}

// finger sends a touch event dt after the last one; it reports whether
// touch() used it up.
func (tt *touchTest) finger(k pointer.Kind, id pointer.ID, x, y float32, dt time.Duration) bool {
	tt.now += dt
	return tt.c.touch(tt.gtx, pointer.Event{Kind: k, Source: pointer.Touch, PointerID: id, Position: f32.Pt(x, y), Time: tt.now})
}

func (tt *touchTest) pen(k pointer.Kind, dt time.Duration) {
	tt.now += dt
	tt.c.touch(tt.gtx, pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(500, 500), Time: tt.now})
}

func TestTouchPinch(t *testing.T) {
	tt := newTouchTest(t)
	c := tt.c
	z0 := c.Zoom
	if tt.finger(pointer.Press, 1, 400, 800, 0) {
		t.Fatal("one finger was taken for a pinch")
	}
	c.gesture, c.live = gInk, nil // as if the finger had started writing
	if !tt.finger(pointer.Press, 2, 600, 800, 10*time.Millisecond) {
		t.Fatal("the second finger didn't start a pinch")
	}
	if c.gesture != gNone {
		t.Fatal("the first finger's stroke wasn't cancelled by the pinch")
	}
	tt.finger(pointer.Drag, 1, 300, 800, 200*time.Millisecond)
	tt.finger(pointer.Drag, 2, 700, 800, 10*time.Millisecond) // 200 → 400 px apart
	if r := c.Zoom / z0; math.Abs(float64(r)-2) > 0.05 {
		t.Fatalf("zoom went ×%.2f, want ×2", r)
	}
	c.touchState().penSeen = true // with a pen around, the finger left down pans on
	if !tt.finger(pointer.Release, 2, 700, 800, 10*time.Millisecond) || c.gesture != gPan || c.panLast != f32.Pt(300, 800) {
		t.Fatalf("after lifting a finger: gesture %v from %v, want a pan from the other finger", c.gesture, c.panLast)
	}
	if tt.finger(pointer.Release, 1, 300, 800, 10*time.Millisecond) {
		t.Fatal("the last finger's release was still taken by the pinch")
	}
}

func TestTouchTapsUndoAndRedo(t *testing.T) {
	tt := newTouchTest(t)
	undos, redos := 0, 0
	tt.c.OnUndo, tt.c.OnRedo = func() { undos++ }, func() { redos++ }

	tt.finger(pointer.Press, 1, 400, 800, 0)
	tt.finger(pointer.Press, 2, 500, 800, 20*time.Millisecond)
	tt.finger(pointer.Release, 1, 401, 800, 80*time.Millisecond)
	tt.finger(pointer.Release, 2, 500, 801, 10*time.Millisecond)
	if undos != 1 || redos != 0 {
		t.Fatalf("two-finger tap: %d undos, %d redos", undos, redos)
	}

	for i, x := range []float32{300, 400, 500} {
		tt.finger(pointer.Press, pointer.ID(i+1), x, 800, 15*time.Millisecond)
	}
	for i, x := range []float32{300, 400, 500} {
		tt.finger(pointer.Release, pointer.ID(i+1), x, 800, 15*time.Millisecond)
	}
	if undos != 1 || redos != 1 {
		t.Fatalf("three-finger tap: %d undos, %d redos", undos, redos)
	}

	// A slow one, or one that moves (a pinch), does neither.
	tt.finger(pointer.Press, 1, 400, 800, time.Second)
	tt.finger(pointer.Press, 2, 500, 800, 10*time.Millisecond)
	tt.finger(pointer.Release, 1, 400, 800, 600*time.Millisecond)
	tt.finger(pointer.Release, 2, 500, 800, 10*time.Millisecond)
	tt.finger(pointer.Press, 1, 400, 800, time.Second)
	tt.finger(pointer.Press, 2, 500, 800, 10*time.Millisecond)
	tt.finger(pointer.Drag, 2, 700, 800, 30*time.Millisecond)
	tt.finger(pointer.Release, 1, 400, 800, 30*time.Millisecond)
	tt.finger(pointer.Release, 2, 700, 800, 10*time.Millisecond)
	if undos != 1 || redos != 1 {
		t.Fatalf("a slow tap or a pinch undid or redid: %d undos, %d redos", undos, redos)
	}
}

func TestPalmRejection(t *testing.T) {
	tt := newTouchTest(t)
	if tt.c.fingerWrites() != touchUI {
		t.Fatal("before any pen, a finger should write (on a tablet)")
	}
	tt.finger(pointer.Press, 9, 800, 1200, 0) // the hand comes down first
	tt.pen(pointer.Press, 50*time.Millisecond)
	if !tt.finger(pointer.Drag, 9, 790, 1190, 10*time.Millisecond) {
		t.Fatal("a palm moved while the pen was writing")
	}
	if !tt.finger(pointer.Press, 8, 700, 1200, 10*time.Millisecond) {
		t.Fatal("a touch while the pen was down wasn't ignored")
	}
	tt.pen(pointer.Release, 100*time.Millisecond)
	if !tt.finger(pointer.Press, 7, 700, 1200, 100*time.Millisecond) {
		t.Fatal("a touch just after the pen lifted wasn't ignored")
	}
	if tt.finger(pointer.Press, 6, 700, 1200, time.Second) {
		t.Fatal("a touch long after the pen was still ignored")
	}
	if tt.c.touchState().penSeen != true || (touchUI && tt.c.fingerWrites()) {
		t.Fatal("after the pen, fingers should move the page")
	}
}

func TestTouchFlick(t *testing.T) {
	tt := newTouchTest(t)
	c := tt.c
	c.touchState().penSeen = true
	tt.finger(pointer.Press, 1, 500, 1200, 0)
	c.gesture, c.panLast = gPan, f32.Pt(500, 1200) // what the canvas does with it
	y := float32(1200)
	for range 5 { // up, fast: 40 px per 16 ms
		y -= 40
		tt.finger(pointer.Drag, 1, 500, y, 16*time.Millisecond)
	}
	before := c.pan.Y
	tt.finger(pointer.Release, 1, 500, y, 5*time.Millisecond)
	if !c.scrolling || c.panTarget <= before+500 {
		t.Fatalf("a fast flick up didn't glide on: scrolling %v, target %.0f from %.0f", c.scrolling, c.panTarget, before)
	}
}

// fakePen is a native pen hook whose readings come from its eraser end.
type fakePen struct{}

func (fakePen) Name() string         { return "fake" }
func (fakePen) Attach(app.ViewEvent) {}
func (fakePen) At(time.Duration) (inp.Reading, bool) {
	return inp.Reading{Pressure: 0.5, Eraser: true}, true
}

func TestPenEraserEnd(t *testing.T) {
	tt := newTouchTest(t)
	tt.c.Input = inp.NewProviderFor(fakePen{})
	tt.c.Tool = Pen
	tt.pen(pointer.Press, 0)
	if tt.c.Tool != Eraser {
		t.Fatalf("the eraser end gave tool %v", tt.c.Tool)
	}
	tt.pen(pointer.Release, 100*time.Millisecond)
	if tt.c.Tool != Pen {
		t.Fatalf("after the eraser end, tool %v, want the pen back", tt.c.Tool)
	}
}
