// Package ink turns raw pointer samples into smooth, pressure-shaped
// strokes. It is pure Go and independent of the UI.
//
// Pipeline per sample:
//
//	position  -> stabiliser (EMA, strength = Smoothing)
//	pressure  -> EMA -> response curve (Sensitivity) -> pen style range
//	direction -> nib angle (calligraphy only)
//
// On Finish the polyline is resampled along a Catmull-Rom spline so
// corners become curves, and the ends are tapered.
package ink

import (
	"math"
	"time"

	"gioui.org/f32"
)

type Style int

const (
	Fountain    Style = iota // strong pressure response
	Ballpoint                // nearly constant width
	Brush                    // very wide dynamic range
	Calligraphy              // width depends on stroke direction (45° nib)
	Fineliner                // crisp, perfectly even line
	Marker                   // thick felt tip, even
	Signature                // speed-sensitive: slow is bold, fast is fine
	Rainbow                  // like Fountain, in colours that cycle along the line
	Glitter                  // a gel pen with sparkles in the ink
)

var StyleNames = []string{"Fountain", "Ballpoint", "Brush", "Calligraphy", "Fineliner", "Marker", "Signature", "Rainbow", "Glitter"}

// Even reports whether a style draws one width with no tapered ends.
func (s Style) Even() bool { return s == Ballpoint || s == Fineliner || s == Marker }

// Config is the user-tunable feel of the pen.
type Config struct {
	Sensitivity float32 // 0 = needs a hard press, 1 = feather light
	Smoothing   float32 // 0 = raw input, 1 = heavy stabiliser
	Taper       bool    // thin start and end
}

func DefaultConfig() Config { return Config{Sensitivity: 0.6, Smoothing: 0.45, Taper: true} }

// widthRange is the min/max width factor (times base width) per style.
func (s Style) widthRange() (lo, hi float32) {
	switch s {
	case Ballpoint:
		return 0.8, 1.15
	case Brush:
		return 0.06, 2.8
	case Calligraphy:
		return 0.55, 1.35
	case Fineliner:
		return 0.9, 0.9
	case Marker:
		return 1.9, 2.3
	case Signature:
		return 0.3, 1.7
	case Glitter:
		return 1.1, 1.7
	}
	return 0.15, 1.9
}

// Curve maps raw pressure 0..1 through a gamma curve set by sensitivity:
// sensitivity 1 -> gamma ~0.3 (light touch is already thick),
// sensitivity 0 -> gamma ~3.3 (needs a firm press).
func (c Config) Curve(p float32) float32 {
	p = clamp(p, 0, 1)
	gamma := math.Pow(2, float64(0.5-c.Sensitivity)*3.4)
	return float32(math.Pow(float64(p), gamma))
}

// Engine builds one stroke.
type Engine struct {
	Cfg   Config
	Style Style
	Base  float32 // nominal width in pt

	Points []f32.Point
	Widths []float32
	// Pauses are the indices into Points where the pen deliberately paused
	// for pauseMark or more (plan 43): a vertex of a one-stroke polyline.
	Pauses []int

	pos      f32.Point // stabilised position
	pressure float32   // smoothed pressure
	real     bool
	length   float32 // arc length so far
	speed    float32 // smoothed pt moved per frame (Signature)
	lastRaw   f32.Point
	lastT     time.Duration
	lastPause time.Duration

	// Incremental spline for the live preview: segments before the last
	// two input points never change, so they are smoothed once and kept.
	sPts  []f32.Point
	sWs   []float32
	sDone int
}

// liveSpacing matches Finish, so the stroke doesn't change shape on lift.
const liveSpacing = 1.2

// tuned is the sample interval the smoothing was tuned for: one sample per
// 60 Hz frame. Pens that report every sample (several per frame) are
// smoothed by time, so they feel the same, not more jittery.
const tuned = time.Second / 60

// PauseMark is a deliberate mid-stroke pause (plan 43): shorter than
// holdSnap (550 ms), so a pause marks a polyline vertex while a longer
// hold still snaps the stroke as before. Exported so the canvas can
// schedule its wake-up frames; a var so tests can shorten it.
var PauseMark = 300 * time.Millisecond

// Begin starts a stroke at time t (the pointer event's). real reports
// whether pressure came from hardware.
func (e *Engine) Begin(pt f32.Point, pressure float32, real bool, t time.Duration) {
	e.Points, e.Widths, e.Pauses = e.Points[:0], e.Widths[:0], e.Pauses[:0]
	e.sPts, e.sWs, e.sDone = e.sPts[:0], e.sWs[:0], 0
	e.pos, e.pressure, e.real, e.length = pt, pressure, real, 0
	e.speed, e.lastRaw, e.lastT, e.lastPause = 0, pt, t, 0
	e.Points = append(e.Points, pt)
	e.Widths = append(e.Widths, e.width(pressure, f32.Point{}))
}

// Add feeds the next raw sample, taken at time t. minDist (pt) drops
// jitter-level moves.
//
// NoteRest is called by the canvas from wake-up frames while the pen is
// still (no pointer events arrive then): once d is a full PauseMark the
// last recorded point is reserved as a pause, so the ring can show while
// the pen rests. Add's own pause check skips a point already reserved.
// NoteRest's reserve is only provisional: if the pen is still resting
// when the stroke snaps at holdSnap, checkHold drops it (see
// DropRestPauses) — a hold at the END is a hold-snap, not a polyline.
func (e *Engine) NoteRest(d time.Duration) {
	if d < PauseMark || len(e.Points) == 0 || e.PausedAtLast() {
		return
	}
	// A stylus resting on the paper keeps jittering a few px, so Points
	// grows even while the pen "rests": a pause already recorded at a
	// point within a few pt of the newest one is the SAME rest, not a new
	// corner. (The canvas only calls NoteRest while lastMove is not
	// refreshed — i.e. the pen has not really moved.)
	if n := len(e.Pauses); n > 0 {
		if d := hypot(e.Points[len(e.Points)-1].Sub(e.Points[e.Pauses[n-1]])); d < restSlop {
			return
		}
	}
	e.Pauses = append(e.Pauses, len(e.Points)-1)
	e.lastPause = e.lastT
}

// restSlop is how far the newest point may be from a recorded pause and
// still count as the same rest (stylus jitter), in pt.
const restSlop = 6

// DropRestPause removes the pause of the current rest if the pen has not
// really moved on from it (the canvas calls it only after holdSnap of
// stillness: a hold at the end is a hold-snap, not a mid-stroke corner).
// Judged by distance, not a flag: the resting pen keeps sending samples
// (a held mouse writes Move events every frame) which clear any flags,
// so the last pause is "this rest" while the pen is still within a few
// points of it.
func (e *Engine) DropRestPause() {
	if len(e.Pauses) == 0 || len(e.Points) == 0 {
		return
	}
	if hypot(e.Points[len(e.Points)-1].Sub(e.Points[e.Pauses[len(e.Pauses)-1]])) < restSlop {
		e.Pauses = e.Pauses[:len(e.Pauses)-1]
		e.lastPause = 0
	}
}

// PausedAtLast reports whether the newest point is already a pause.
func (e *Engine) PausedAtLast() bool {
	return len(e.Pauses) > 0 && e.Pauses[len(e.Pauses)-1] == len(e.Points)-1
}

func (e *Engine) Add(pt f32.Point, pressure float32, minDist float32, t time.Duration) {
	// k is how many tuned frames this sample covers; each smoothing step
	// is scaled to it. Unknown or equal times count as one frame.
	k := float32(1)
	if dt := t - e.lastT; dt > 0 && t > 0 {
		if dt >= PauseMark && t > e.lastPause && len(e.Points) > 0 && !e.PausedAtLast() {
			// Plan 43: the pen rested before moving again — the point it
			// rested on is a deliberate corner. lastPause keeps one pause
			// from repeating if the timestamp is odd; the jitter filter
			// only skips appending, so index len(Points)-1 is the last
			// recorded sample either way. NoteRest (canvas wake-up) may
			// already have reserved this same rest; PausedAtLast or the
			// distance rule in NoteRest keeps it to one entry.
			e.Pauses = append(e.Pauses, len(e.Points)-1)
			e.lastPause = t
		}
		k = min(4, float32(dt)/float32(tuned))
	}
	e.lastT = t
	step := func(a float32) float32 { return 1 - float32(math.Pow(float64(1-a), float64(k))) }
	e.speed += (hypot(pt.Sub(e.lastRaw))/k - e.speed) * step(0.25)
	e.lastRaw = pt
	alpha := 1 - 0.75*clamp(e.Cfg.Smoothing, 0, 1)
	e.pos = e.pos.Add(pt.Sub(e.pos).Mul(step(alpha)))
	beta := float32(0.35)
	if !e.real {
		beta = 0.2
	}
	e.pressure += (pressure - e.pressure) * step(beta)

	last := e.Points[len(e.Points)-1]
	d := e.pos.Sub(last)
	dist := hypot(d)
	if dist < minDist {
		return
	}
	e.length += dist
	e.Points = append(e.Points, e.pos)
	e.Widths = append(e.Widths, e.width(e.pressure, d.Div(dist)))
}

func (e *Engine) width(p float32, dir f32.Point) float32 {
	lo, hi := e.Style.widthRange()
	w := e.Base * (lo + (hi-lo)*e.Cfg.Curve(p))
	if e.Style == Signature {
		// Speed, not pressure: lingering pools ink, a quick flick is hairline.
		slow := 1 - clamp(e.speed/5, 0, 1)
		w = e.Base * (lo + (hi-lo)*slow*slow)
	}
	if e.Style == Calligraphy && dir != (f32.Point{}) {
		// A flat nib held at 45°: thin along the nib, full across it.
		nib := f32.Pt(float32(math.Sqrt2/2), -float32(math.Sqrt2/2))
		cross := float32(math.Abs(float64(dir.X*nib.Y - dir.Y*nib.X)))
		w *= 0.15 + 0.85*cross
	}
	if e.Cfg.Taper && !e.Style.Even() {
		// Start taper over the first 6pt.
		w *= 0.35 + 0.65*clamp(e.length/6, 0, 1)
	}
	return w
}

// Live returns the stroke as it should look right now: the same
// Catmull-Rom smoothing Finish applies, plus a short tail to the raw pen
// position so the ink stays under the nib (the stabiliser lags slightly).
func (e *Engine) Live(raw f32.Point) ([]f32.Point, []float32) {
	n := len(e.Points)
	for ; e.sDone <= n-3; e.sDone++ {
		e.sPts, e.sWs = segment(e.Points, e.Widths, e.sDone, liveSpacing, e.sPts, e.sWs)
	}
	pts := append(e.sPts[:len(e.sPts):len(e.sPts)], f32.Point{})[:len(e.sPts)]
	ws := append(e.sWs[:len(e.sWs):len(e.sWs)], 0)[:len(e.sWs)]
	for i := e.sDone; i < n-1; i++ {
		pts, ws = segment(e.Points, e.Widths, i, liveSpacing, pts, ws)
	}
	pts, ws = append(pts, e.Points[n-1]), append(ws, e.Widths[n-1])
	if d := raw.Sub(e.Points[n-1]); hypot(d) > 0.3 {
		pts, ws = append(pts, raw), append(ws, e.Widths[n-1])
	}
	return pts, ws
}

// Finish returns the final stroke: spline-resampled, end-tapered.
func (e *Engine) Finish(release f32.Point) ([]f32.Point, []float32) {
	if d := release.Sub(e.Points[len(e.Points)-1]); hypot(d) > 0.3 {
		e.Points = append(e.Points, release)
		e.Widths = append(e.Widths, e.Widths[len(e.Widths)-1])
	}
	pts, ws := Resample(e.Points, e.Widths, 1.2)
	if e.Cfg.Taper && !e.Style.Even() && !e.real {
		TaperEnd(pts, ws, 8)
	}
	return pts, ws
}

// Resample subdivides each segment along a centripetal-ish Catmull-Rom
// spline so that no step is longer than spacing (pt).
func Resample(pts []f32.Point, ws []float32, spacing float32) ([]f32.Point, []float32) {
	if len(pts) < 3 {
		return append([]f32.Point(nil), pts...), append([]float32(nil), ws...)
	}
	out := make([]f32.Point, 0, len(pts)*2)
	ow := make([]float32, 0, len(pts)*2)
	n := len(pts)
	for i := 0; i < n-1; i++ {
		out, ow = segment(pts, ws, i, spacing, out, ow)
	}
	out = append(out, pts[n-1])
	ow = append(ow, ws[n-1])
	return out, ow
}

// segment appends the spline samples of segment i (pts[i] up to, not
// including, pts[i+1]).
func segment(pts []f32.Point, ws []float32, i int, spacing float32, out []f32.Point, ow []float32) ([]f32.Point, []float32) {
	n := len(pts)
	at := func(i int) f32.Point { return pts[max(0, min(n-1, i))] }
	p0, p1, p2, p3 := at(i-1), at(i), at(i+1), at(i+2)
	steps := int(math.Ceil(float64(hypot(p2.Sub(p1)) / spacing)))
	steps = max(1, min(24, steps))
	for s := 0; s < steps; s++ {
		t := float32(s) / float32(steps)
		out = append(out, catmull(p0, p1, p2, p3, t))
		ow = append(ow, ws[i]+(ws[i+1]-ws[i])*t)
	}
	return out, ow
}

func catmull(p0, p1, p2, p3 f32.Point, t float32) f32.Point {
	t2, t3 := t*t, t*t*t
	f := func(a, b, c, d float32) float32 {
		return 0.5 * (2*b + (-a+c)*t + (2*a-5*b+4*c-d)*t2 + (-a+3*b-3*c+d)*t3)
	}
	return f32.Pt(f(p0.X, p1.X, p2.X, p3.X), f(p0.Y, p1.Y, p2.Y, p3.Y))
}

// TaperEnd narrows the last `over` pt of the stroke down to 25%.
func TaperEnd(pts []f32.Point, ws []float32, over float32) {
	var acc float32
	for i := len(pts) - 1; i > 0 && acc < over; i-- {
		ws[i] *= 0.25 + 0.75*clamp(acc/over, 0, 1)
		acc += hypot(pts[i].Sub(pts[i-1]))
	}
}

func hypot(p f32.Point) float32 { return float32(math.Hypot(float64(p.X), float64(p.Y))) }

func clamp(v, lo, hi float32) float32 { return max(lo, min(hi, v)) }
