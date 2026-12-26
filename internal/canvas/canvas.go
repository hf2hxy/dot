// Package canvas is the zoomable, continuously scrolling multi-page view
// and the tools that act on it.
package canvas

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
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
	"dot/internal/input"
	"dot/internal/stats"
)

type Tool int

const (
	Select Tool = iota
	Pen
	Highlighter
	Eraser
	Shape
	Text
	Laser
	Hand
	Fill // paint bucket: tap inside a shape or loop to fill it
)

type EraserMode int

const (
	EraseStroke  EraserMode = iota // whole strokes
	ErasePartial                   // only what the eraser touches
)

const (
	// pageGap is the vertical gap between pages (page pt). Kept tiny — about
	// 2 pt — so consecutive pages read as almost joined (2026-12-18, user:
	// "页与页之间的纵向距离…小到几乎看不见，非常微小").
	pageGap   = 2
	marginDp  = 32 // dp around the page column
	minZoom   = 0.1
	maxZoom   = 8
	cacheKeep = 180 // frames an off-screen page keeps its recorded ops
	holdSnap  = 550 * time.Millisecond
	// holdSlop is how far the pen may drift while "held still" for draw-and-hold.
	// A stylus resting on a tablet keeps reporting a few px of noise; that must
	// not restart the snap countdown, or no stroke ever snaps (plans 38-40).
	holdSlop = 12 // screen px
)

var (
	DeskColor = color.NRGBA{0x17, 0x18, 0x1c, 0xff}
	// lightDesk: the app's light theme is on, so marks drawn on the desk
	// (the add-page ring, page labels) are dark instead of white.
	lightDesk   bool
	shadowColor = color.NRGBA{0, 0, 0, 0x60}
	Accent      = color.NRGBA{0x8b, 0x6c, 0xff, 0xff}
)

// sharedFrame counts frames across every canvas. The caches all canvases
// share (PDF pages, page pictures) are stamped with it rather than with a
// canvas's own frame count, which starts at zero when the canvas opens: in
// split view the newer side's smaller count made the other side's visible
// pages look ancient, so they were evicted and re-rendered every frame.
var sharedFrame atomic.Uint64

// framesSince is how many shared frames ago stamp was taken (0 if another
// window stamped it after this frame began).
func framesSince(now, stamp uint64) uint64 {
	if stamp >= now {
		return 0
	}
	return now - stamp
}

// pageCache holds a page's recorded drawing: the paper, plus the ink in
// chunks of consecutive items (in document order, so stacking is kept).
// Each chunk is its own op list: an edit re-records only the chunk it
// touches, other chunks stay cached on the GPU, and chunks whose bounds
// are off screen aren't drawn at all (a big win when zoomed in).
type pageCache struct {
	bg       op.Ops
	bgCall   op.CallOp
	bgKey    string
	bgVer    uint64 // PDF/picture backgrounds re-render: follow Version too
	chunks   []*inkChunk
	version  uint64
	valid    bool
	lastUsed uint64
	lod      float32 // detail level the ink was recorded at
	full     op.Ops  // everything, for thumbnails
	fullCall op.CallOp
	fullVer  uint64
}

type inkChunk struct {
	items  []document.Item
	ops    op.Ops
	call   op.CallOp
	bounds document.Rect
}

const chunkItems = 48 // items per chunk: small enough to re-record fast

// lodFor picks a detail level (minimum point spacing, pt) for a zoom of
// scale px/pt: none at normal zoom, coarser as pages get small. Steps
// (not a continuous value) so zooming doesn't re-record every frame.
func lodFor(scale float32) float32 {
	switch {
	case scale >= 1:
		return 0
	case scale >= 0.5:
		return 1.2
	case scale >= 0.25:
		return 2.4
	}
	return 4.8
}

type Canvas struct {
	Doc     *document.Document
	History *document.History
	Input   *input.Provider
	Theme   *material.Theme

	Tool             Tool
	PenColor         color.NRGBA
	PenWidth         float32 // pt
	PenStyle         ink.Style
	Ink              ink.Config
	HighlighterColor color.NRGBA
	HighlighterWidth float32
	// HighlightSnap straightens highlights drawn along a line and fits
	// them to the words under them.
	HighlightSnap bool
	EraserRadius  float32
	EraserMode    EraserMode
	ShapeKind     ink.Shape
	// LineStyle is the pen/shape pattern: "", "dash", "dot", "dashdot".
	LineStyle string
	// FillColor fills new shapes and is what the Fill tool pours;
	// A == 0 means "no fill" (the Fill tool then removes fills).
	FillColor  color.NRGBA
	TextSize   float32
	TextFont   string // "Sans", "Serif", "Mono"
	TextBold   bool
	TextItalic bool
	// SelectBox makes the Select tool drag out a rectangle (like most
	// apps) instead of a free-hand lasso.
	SelectBox bool
	// SnapShapes turns a stroke into a clean shape when the pen is held
	// still at the end ("draw and hold").
	SnapShapes bool
	// ComfortColor and ComfortStrength are the eye-comfort veil laid over
	// images and PDF pages (plan 76): the RGB of the veil and its opacity
	// 0–1. Strength 0 is off. Set from the settings by the app.
	ComfortColor    color.NRGBA
	ComfortStrength float32
	// AutoPaperFeed scrolls the page up one line when writing nears the
	// bottom (plan 49); off by default.
	AutoPaperFeed bool
	// AutoFeedZone is how much of the screen's bottom (0–0.5 of the view
	// height) the before/after rule compares (plan 67 rev, 19 Dec): the
	// bout must start with the zone clean and end its 2 s rest with the
	// zone written. 0 disables the zone; the default (0.25) comes from
	// settings.
	AutoFeedZone float32
	// SpacePan is set while the space bar is held: drag pans.
	SpacePan bool
	// PenCrosshair shows the system's crosshair (+) for the pen and
	// highlighter instead of the pen dot.
	PenCrosshair bool
	// PenDotSize is the pen dot's core radius in dp (0 = the default 3),
	// and PenDotGlow draws the soft see-through glow around it. The dot
	// takes the ink's colour (the highlighter's for the highlighter).
	PenDotSize float32
	PenDotGlow bool
	// ShowDividers draws the bold A4 divider lines on scroll pages.
	ShowDividers bool

	// SetPointerImage, when set, makes the system's crosshair cursor an
	// image (app.SetCrosshairImage), reporting false where it can't.
	SetPointerImage func(img *image.NRGBA, scale float32) bool

	// Wake schedules a frame from another goroutine (window.Invalidate).
	Wake func()
	// OnScrollPastEnd is called when the user keeps scrolling down past the
	// last page (the app adds a new page).
	OnScrollPastEnd func()
	// OnAddPage is called when the + under the last page is clicked.
	OnAddPage func()
	// OnUndo and OnRedo: a two- and three-finger tap on a tablet.
	OnUndo, OnRedo func()
	// OnSnapped is called after a draw-and-hold stroke snaps into a shape and
	// is auto-selected, so the app can switch to lasso mode (plan 19).
	OnSnapped func()
	// OnLassoCleared is called when the Select (lasso) tool's press cleared a
	// selection — a tap on empty space — so the app can switch back to the
	// tool the snap came from (plan 33).
	OnLassoCleared func()
	// OnLassoBlankTap is called when a lasso gesture ends as a click (no
	// loop drawn) and picked up nothing. Plan 76: the app exits the lasso
	// back to the tool it came from, whether hand-picked or not.
	OnLassoBlankTap func()
	// OnPipRect is called when a Shift-dragged selection rectangle is
	// released (plan 78): the page and the rectangle in item coordinates.
	// The app pins a floating snapshot window of that area.
	OnPipRect func(page *document.Page, rect document.Rect)
	// TakePipPointer is asked first for every pointer event (plan 78): a
	// true answer means the floating window took it (it was pressed on the
	// window), so the canvas does nothing with it.
	TakePipPointer func(e pointer.Event) bool
	overscroll     float32
	overAt         time.Time // last scroll that pushed past the end
	addCenter      f32.Point // screen px of the + under the last page
	addRadius      float32   // 0 while it is off screen

	// SharedWindow is set when another canvas shares the window (split
	// view): trackpad pinches then go to whichever is under the pointer.
	SharedWindow bool

	// Zoom is dp per pt; 1 shows an A4 page 595dp wide.
	Zoom float32

	view     image.Point
	scale    float32     // px per pt this frame
	off      f32.Point   // screen px of the document origin
	pan      f32.Point   // px
	wheel    wheelFilter // smooths a drawing tablet's dial (see wheel.go)
	tops     []float32   // y of each page in document pt
	contentW float32
	contentH float32
	current  int

	// active gesture
	gesture  gesture
	gPage    *document.Page
	gStart   f32.Point // page pt
	stretchY bool      // a side-handle drag stretches the height (else the width)
	gLast    f32.Point // page pt
	// lassoRect is the page of the rectangle the user just dragged (plan 78:
	// Shift-drag in the Select tool). It stays until the float bar goes, so
	// the bar offers "Float window" of exactly the area drawn.
	lassoRect   document.Rect
	lassoRectOn bool
	lassoRectPg *document.Page
	lassoBox    bool // this lasso is a Shift-dragged rectangle (plan 78)
	panLast  f32.Point // screen px
	hover    f32.Point // screen px
	hovering bool
	hoverPick document.Item // plan 70 §七 B1: the stroke a tap would select
	pointer  f32.Point // screen px, before the zoom window remaps it

	// pen
	liveAt    f32.Point // page pt: the newest sample, not yet in the preview
	liveStale bool
	typed     int           // the text box's length last frame (typing counts as use)
	inkT      time.Duration // time of the newest sample in the stroke
	engine    ink.Engine
	live      *document.Stroke
	lastMove  time.Time
	moveAt    f32.Point
	snapped   bool
	// pauseMarkAt is when the pen last paused long enough to mark a corner
	// (plan 43); zero = no pause now. It drives the ring at the paused point.
	pauseMarkAt time.Time
	pauseMarkPt f32.Point // page pt
	pauseMarked int       // engine.Pauses index of the ring's pause
	// pauseRingPage is the page the ring is drawn on (gPage at the pause).
	pauseRingPage *document.Page
	// autofeed (plan 49): when the last auto-feed ran and when the user
	// last scrolled by hand (keeps it from fighting reading).
	lastFeed         time.Time
	lastManualScroll time.Time
	// feedAt is when the deferred auto feed is due (after the pen rests);
	// zero means none is pending (plan 49, 18 Dec 23:13).
	feedAt time.Time
	// feedStartClean is the user's condition 1 (plan 67 rev, 动笔前): the
	// bottom zone held no stroke when the pen came down. Set at the press
	// of an ink stroke (markFeedStart), kept while the zone stays written
	// so a bout of several strokes counts as one run, cleared by a hand
	// scroll and by a rest check that finds the zone still clean.
	feedStartClean bool

	// eraser
	erased document.Batch
	// eraserRevert switches back to the tool used before a tool-picked
	// eraser once the erasing gesture is done (pen-eraser end: touch.go
	// has its own swap and never sets this). toolBefore is that tool.
	eraserRevert bool
	toolBefore   Tool
	// lastWritingTool is the last writing tool picked (Pen / Highlighter /
	// Text), for the eraser revert when the eraser was picked over a lasso
	// or another non-writing tool (user, 19 Dec 22:58): the revert then
	// goes back to this one.
	lastWritingTool Tool
	// EraserRevert is the setting behind it (on by default; the
	// settings page can turn it off).
	EraserRevert bool

	// lasso & selection
	lasso     []f32.Point
	lassoMove time.Time // when the lasso last grew (for the hold-to-select)
	sel       *selection
	showBar   bool // the action bar was asked for (double-click on the selection)
	// showHandles (plan 30): on touch screens there is no hover, so the
	// selection's handles are only drawn after a tap on the selection and
	// stay hidden while something else is being drawn or selected.
	showHandles bool
	// dragHandle (plan 36): index of the handle currently being dragged, so
	// while one handle is moving the others hide and only it stays. -1 when
	// nothing is being dragged.
	dragHandle int
	crop       *cropState
	bend       *bendState
	conn       *connState
	ver        *vertexState
	// snapHeld: whether the snap modifier (Option on Mac, Alt elsewhere)
	// is held for the current pointer event. Snapping is off by default
	// and only active while this is true (plan 28).
	snapHeld bool
	// holdDrag (plan 70): the stroke was committed by a hold-drag (the pen
	// kept moving past a draw-and-hold snap without lifting). The release
	// is a bend finish, not a stroke commit — but the auto feed must still
	// see it as one (wasInk).
	holdDrag bool
	// guides: snap lines shown while moving; restyle: a slider drag.
	guides  []guide
	restyle *restyleState
	// Sketch draws new shapes hand-drawn.
	Sketch bool
	// Others is what other people are doing right now, in a live room,
	// page by page (see Remote): shown as it happens, before it's done.
	Others     func() map[*document.Page]Remote
	remote     map[*document.Page]Remote
	remoteHide map[document.Item]bool
	// ShapeCorner rounds new shapes' corners: 0 sharp, 1 as round as they go.
	ShapeCorner float32
	// hot: shapes a connector being drawn will stick to (start, end).
	hot [2]*document.Stroke

	lastTap   time.Duration
	lastTapAt f32.Point

	// text
	editor   widget.Editor
	editing  *textEdit
	editRect image.Rectangle

	skip    map[document.Item]bool
	pfx     pageFX        // pages coming and going (pagefx.go)
	flashes []changeFlash // what an undo or redo changed, lit up
	puffs   []puff        // erased ink going (itemfx.go)
	bnc     *bounce       // a sticker or picture dropping in
	// grown: page version an unlimited page was last checked for room at;
	// centreOn: a spot to bring to the middle of the view next frame.
	grown    map[*document.Page]uint64
	centreOn *pagePoint
	onPick   func(color.NRGBA) // the eyedropper is waiting for a tap
	find     finder            // find in PDF text (the find bar)
	zoom     *zoomWin          // the zoom writing window, when open
	lockHint *lockHint         // a tapped locked item, offered for unlocking
	badges   []badge           // link badges drawn this frame, for clicks
	// OnOpenLink opens a web link (page links are followed here).
	OnOpenLink func(link string)
	// The geometry instrument out (instruments.go), the edge the stroke
	// being drawn follows, and what moving or turning it started from.
	inst                 *instrument
	follow               *edgeGuide
	instGrab             f32.Point
	instFrom, instAngle0 float32
	instDp               float32    // px per dp, as last drawn
	tdrag                *tableDrag // a table border being dragged (table.go)
	clipboard            []document.Item

	caches map[*document.Page]*pageCache
	frame  uint64
	shared uint64 // sharedFrame at the start of this frame

	// Smooth zoom/scroll animations.
	now        time.Time
	lastFrame  time.Time
	zoomTarget float32
	zoomAnchor f32.Point
	zooming    bool
	panTarget  float32
	scrolling  bool
	// pendingView is a saved reading position (plan 71) to apply on the
	// first frame the view is measured — after SetDocument reset the pan.
	pendingView *viewTarget

	// PDF render generations already applied to this canvas's pages.
	pdfSeen map[pdfKey]int

	// Laser pointer strokes (never saved; they fade out).
	lasers []laserStroke
	// Laser look (plan 16). Zero values pick the defaults (bright red,
	// 3pt core, full glow, the original 500/700ms timings), so old
	// settings files need no migration.
	LaserColor color.NRGBA   // base colour
	LaserWidth float32       // core width in pt
	LaserGlow  float32       // glow strength 0–1 (0 means 1, i.e. default)
	LaserHold  time.Duration // fully visible after lifting
	LaserFade  time.Duration // extra fade-out time after the hold
}

type laserStroke struct {
	page *document.Page
	pts  []f32.Point
	end  time.Time // zero while still drawing
}

const (
	laserHold = 500 * time.Millisecond // fully visible after lifting
	laserFade = laserHold + 700*time.Millisecond
)

// Temporary diagnostics for a drawing tablet's dial/wheel (Gaomon etc.):
// its wheel shows up as pointer.Scroll plus short Press/Drag pairs that the
// canvas can't tell apart from a gesture (pinch/pan flips direction on a
// low-resolution dial). Run with XYNOTE_DIAG=1 to log them; remove once the
// wheel handling is tuned.
var (
	wheelDiag = os.Getenv("XYNOTE_DIAG") != ""
	diagMu    sync.Mutex
	diagLast  = map[string]time.Time{}
	diagSeq   int
)

func diagLog(kind string, e pointer.Event, extra string) {
	if !wheelDiag {
		return
	}
	diagMu.Lock()
	now := time.Now()
	if now.Sub(diagLast[kind]) < 100*time.Millisecond {
		diagMu.Unlock()
		return
	}
	diagLast[kind] = now
	diagSeq++
	n := diagSeq
	diagMu.Unlock()
	fmt.Printf("xynote-diag #%d %s kind=%d src=%d id=%d pos=(%.0f,%.0f) scroll=(%.2f,%.2f) precise=%v btns=%v mods=%v %s\n",
		n, kind, e.Kind, e.Source, e.PointerID, e.Position.X, e.Position.Y, e.Scroll.X, e.Scroll.Y, e.ScrollPrecise, e.Buttons, e.Modifiers, extra)
}

// diagWheel logs every scroll event unthrottled (plan 89): the dial sends a
// short burst of ticks and the 100ms throttle in diagLog would drop most of
// them, which is exactly the data needed to tell whether ticks are too few
// to pass wheelDecide or are marked precise. Diagnostic only.
func diagWheel(e pointer.Event, out f32.Point) {
	if !wheelDiag {
		return
	}
	diagMu.Lock()
	diagSeq++
	n := diagSeq
	diagMu.Unlock()
	fmt.Printf("xynote-wheel #%d t=%v scroll=(%.1f,%.1f) precise=%v btns=%v mods=%v out=(%.1f,%.1f)\n",
		n, e.Time, e.Scroll.X, e.Scroll.Y, e.ScrollPrecise, e.Buttons, e.Modifiers, out.X, out.Y)
}

type gesture int

const (
	gNone gesture = iota
	gPan
	gInk
	gShape
	gErase
	gCrop
	gTextBox     // dragging out a text box that wraps
	gTableBorder // dragging a table's column or row border
	gBend
	gLaser
	gInstMove   // moving the ruler (or set square, protractor)
	gInstRotate // turning it by its knob
	gLasso
	gMove
	gScale
	gStretch
	gConnect
	gRotate
	gVertex
)

func New(doc *document.Document, hist *document.History, in *input.Provider, th *material.Theme) *Canvas {
	c := &Canvas{
		Doc: doc, History: hist, Input: in, Theme: th,
		Tool:             Pen,
		PenColor:         color.NRGBA{0x10, 0x10, 0x10, 0xff},
		PenWidth:         1.41,
		Ink:              ink.DefaultConfig(),
		HighlighterColor: color.NRGBA{0xff, 0xe0, 0x00, 0x7f},
		HighlighterWidth: 8.5,
		HighlightSnap:    true,
		EraserRadius:     6,
		ShapeKind:        ink.Rect,
		TextSize:         14,
		TextFont:         "Sans",
		SnapShapes:       true,
		ShowDividers:     true,
		EraserRevert:     true,
		PenDotGlow:       true,
		Zoom:             1.25,
		caches:           map[*document.Page]*pageCache{},
		skip:             map[document.Item]bool{},
		grown:            map[*document.Page]uint64{},
		dragHandle:       -1, // plan 36
	}
	c.editor.Submit = false
	return c
}

// SetDocument swaps in a freshly loaded or new document.
func (c *Canvas) SetDocument(d *document.Document) {
	c.inst, c.follow = nil, nil
	c.Doc = d
	c.live, c.erased, c.gesture, c.sel, c.editing, c.crop = nil, nil, gNone, nil, nil, nil
	c.pan = f32.Point{}
	c.wheel = wheelFilter{}
	clear(c.caches)
	clear(c.skip)
	c.bnc, c.puffs, c.flashes = nil, nil, nil // another notebook
	clear(c.grown)
	if len(d.Pages) > 0 && d.Pages[0].Infinite { // open an unlimited canvas on its content
		c.CentreOn(d.Pages[0], unlimitedHome(d.Pages[0]))
	}
	c.layoutPages() // pages are looked up (pointer, cursor) before the next canvas layout
	ResetImageCache()
	resetRasters()
}

// Busy reports whether a gesture or text edit is in progress (the UI
// suppresses single-key shortcuts then).
func (c *Canvas) Editing() bool { return c.editing != nil }

// Editor is the field text on the page is typed in.
func (c *Canvas) Editor() *widget.Editor { return &c.editor }

// Current is the index of the page nearest the middle of the view.
func (c *Canvas) Current() int { return max(0, min(c.current, len(c.Doc.Pages)-1)) }

// clampPanY keeps vertical scrolling within the document.
func (c *Canvas) clampPanY(y, margin, vh float32) float32 {
	return max(-margin, min(max(0, c.contentH*c.scale+2*margin-vh*0.5), y))
}

// ScrollToPage glides to page i. The target is clamped to where the view
// can actually scroll, so the animation always finishes (an unreachable
// target would keep redrawing forever).
func (c *Canvas) ScrollToPage(i int) {
	c.layoutPages() // pages may have been added since this frame's layout
	if i < 0 || i >= len(c.tops) {
		return
	}
	margin := float32(0)
	if c.Zoom > 0 {
		margin = marginDp * c.scale / c.Zoom
	}
	c.panTarget, c.scrolling = c.clampPanY(c.tops[i]*c.scale, margin, float32(c.view.Y)), true
}

func (c *Canvas) center() f32.Point { return f32.Pt(float32(c.view.X)/2, float32(c.view.Y)/2) }

// ZoomBy smoothly zooms around the centre of the view.
func (c *Canvas) ZoomBy(f float32) {
	base := c.Zoom
	if c.zooming {
		base = c.zoomTarget
	}
	c.animateZoom(base*f, c.center())
}

func (c *Canvas) animateZoom(z float32, at f32.Point) {
	c.zoomTarget, c.zoomAnchor, c.zooming = max(minZoom, min(maxZoom, z)), at, true
}

// fitZoom is the zoom at which the widest page fills the view width.
func (c *Canvas) fitZoom() float32 {
	if c.contentW == 0 || c.scale == 0 {
		return c.Zoom
	}
	pxPerDp := c.scale / c.Zoom
	return min(3, (float32(c.view.X)-2*marginDp*pxPerDp)/(c.contentW*pxPerDp))
}

// FitWidth smoothly zooms so the widest page fills the view width.
func (c *Canvas) FitWidth() { c.animateZoom(c.fitZoom(), c.center()) }

// ZoomTo smoothly zooms to an exact factor z (1 = 100%), keeping the view
// centre fixed. Used by double-clicking the zoom percentage (plan 18).
func (c *Canvas) ZoomTo(z float32) { c.animateZoom(z, c.center()) }

// ZoomTarget is where a zoom animation is heading (or the current zoom).
func (c *Canvas) ZoomTarget() float32 { return c.zoomTarget }

// IsZooming reports whether a zoom animation is running.
func (c *Canvas) IsZooming() bool { return c.zooming }

// ZoomCycle is the preset ladder the zoom goes through, 100%→300% in 100%
// steps (plan 23, shared with the trackpad two-finger double tap, plan 45;
// 12-18: step changed from 50% to 100%).
var ZoomCycle = [...]float32{1, 2, 3}

// NextZoomCycle returns the smallest preset clearly above cur, wrapping
// to 100% once cur reaches the top. The epsilon keeps a just-reached
// preset (subject to float rounding) from being skipped (plan 23: the
// zoom-percentage double-click in internal/ui).
func NextZoomCycle(cur float32) float32 {
	const eps = float32(0.001)
	for _, z := range ZoomCycle {
		if z > cur+eps {
			return z
		}
	}
	return ZoomCycle[0]
}

// NextZoomCycleTouch is NextZoomCycle's rule for the trackpad two-finger
// double tap (smart zoom, plan 45): when cur is already on a preset it
// advances one step (100→200→300→100); from anywhere else (an arbitrary
// zoom) the first tap goes to 100%. This is the "第一次默认到 100%" the
// feature asks for.
func NextZoomCycleTouch(cur float32) float32 {
	const eps = float32(0.001)
	for _, z := range ZoomCycle {
		if cur >= z-eps && cur <= z+eps { // on a preset: advance one step
			return NextZoomCycle(z)
		}
	}
	return ZoomCycle[0] // off-ladder (e.g. 234%, Fit): back to 100% first
}

// animate advances zoom/scroll animations with frame-rate independent
// easing (~70 ms time constant), so they feel the same at 60 or 120 Hz.
func (c *Canvas) animate(gtx layout.Context) {
	dt := c.now.Sub(c.lastFrame)
	c.lastFrame = c.now
	if dt <= 0 || dt > 100*time.Millisecond {
		dt = 16 * time.Millisecond
	}
	k := float32(1 - math.Exp(-dt.Seconds()/0.07))
	if c.zooming {
		z := c.Zoom + (c.zoomTarget-c.Zoom)*k
		if math.Abs(float64(c.zoomTarget-z)) < 0.002*float64(c.zoomTarget) {
			z, c.zooming = c.zoomTarget, false
		}
		c.zoomAt(c.zoomAnchor, z/c.Zoom)
	}
	if c.scrolling {
		before := c.pan.Y
		c.pan.Y += (c.panTarget - c.pan.Y) * k
		// Done when there, or when no longer moving (belt and braces
		// against any target the clamp keeps out of reach).
		if math.Abs(float64(c.panTarget-c.pan.Y)) < 0.5 || math.Abs(float64(c.pan.Y-before)) < 0.05 {
			c.pan.Y, c.scrolling = c.panTarget, false
		}
	}
	// Trackpad pinch and two-finger double tap (smart zoom). They come
	// from the window, not the pointer: when two canvases share a window
	// (split view), only the one under the pointer takes them.
	if !c.SharedWindow || c.hovering {
		z, smart := c.Input.TakeGestures()
		at := c.center()
		if c.hovering {
			at = c.hover
		}
		if z != 1 {
			c.zooming = false
			c.zoomAt(at, z)
		}
		if smart > 0 {
			// Plan 45: the two-finger double tap steps the zoom cycle
			// 100→200→300→100%, starting from 100% when the zoom
			// is not on a preset. While a zoom animation runs the target
			// is the base, so repeated taps walk the ladder.
			cur := c.Zoom
			if c.zooming {
				cur = c.zoomTarget
			}
			c.animateZoom(NextZoomCycleTouch(cur), at)
		}
	}
	if c.zooming || c.scrolling {
		gtx.Execute(op.InvalidateCmd{})
	}
	// Plan 43: the pause ring fades once the pen moves on; keep repainting
	// while it is on so the fade shows.
	if !c.pauseMarkAt.IsZero() {
		if age := gtx.Now.Sub(c.pauseMarkAt); age > ringLife {
			c.pauseMarkAt, c.pauseRingPage = time.Time{}, nil
		} else {
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

// syncPage brings p's cache up to date, re-recording only what changed.
// Off-screen pages drop their caches after cacheKeep frames, so memory
// tracks what is visible rather than document length.
func (c *Canvas) syncPage(p *document.Page) *pageCache {
	pc := c.caches[p]
	if pc == nil {
		pc = new(pageCache)
		c.caches[p] = pc
	}
	pc.lastUsed = c.frame
	lod := lodFor(c.scale)
	// Plan 76 (user, 22 Dec): the veil's state is part of what the paper
	// looks like for a PDF page (its page-level or document-wide switch,
	// colour, strength and the kill switch). It is checked before the
	// early return: dragging the strength slider changes only the canvas
	// value, never p.Version.
	key := bgKey(p)
	pdfPage := p.Background.Type == "pdf"
	if pdfPage {
		key = fmt.Sprint(key, c.pageComfortOn(p), c.comfortAlpha(), c.ComfortColor)
	}
	if pc.valid && pc.version == p.Version && pc.lod == lod && key == pc.bgKey {
		return pc
	}
	// The visible items, in drawing order: highlighter ink first, under
	// the rest. On a PDF page it goes in with the paper, below the PDF's
	// printing (it's redrawn on every edit there anyway).
	under, items := p.SplitHighlights(c.hidden)
	if !pdfPage {
		items = append(under, items...)
	}
	if !pc.valid || key != pc.bgKey || p.Background.Type != "solid" && pc.bgVer != p.Version {
		pc.bg.Reset()
		m := op.Record(&pc.bg)
		if pdfPage {
			DrawBackgroundUnder(&pc.bg, p, func(ops *op.Ops) {
				for _, it := range under {
					drawItem(ops, it, Shaper(), lod, nil)
				}
			})
			// Plan 76: the PDF page's eye-comfort veil, over the whole page
			// (note margins included). Screen only: DrawBackground stays
			// untouched for export.
			c.comfortPage(&pc.bg, p)
		} else {
			DrawBackground(&pc.bg, p)
		}
		pc.bgCall, pc.bgKey, pc.bgVer = m.Stop(), key, p.Version
	}
	// Reuse every old chunk whose items are still there unchanged.
	byStart := map[document.Item]*inkChunk{}
	if pc.valid && pc.lod == lod {
		for _, ch := range pc.chunks {
			byStart[ch.items[0]] = ch
		}
	}
	matches := func(ch *inkChunk, rest []document.Item) bool {
		if ch == nil || len(rest) < len(ch.items) {
			return false
		}
		for k, it := range ch.items {
			if rest[k] != it {
				return false
			}
		}
		return true
	}
	var out []*inkChunk
	for i := 0; i < len(items); {
		if ch := byStart[items[i]]; matches(ch, items[i:]) {
			out = append(out, ch)
			i += len(ch.items)
			continue
		}
		j := i + 1
		for j < len(items) && j-i < chunkItems && !matches(byStart[items[j]], items[j:]) {
			j++
		}
		out = append(out, c.recordChunk(items[i:j], lod))
		i = j
	}
	// Appends make tiny chunks; once there are too many, regroup.
	if len(out) > len(items)/chunkItems*2+8 {
		out = out[:0]
		for i := 0; i < len(items); i += chunkItems {
			out = append(out, c.recordChunk(items[i:min(i+chunkItems, len(items))], lod))
		}
	}
	pc.chunks, pc.version, pc.lod, pc.valid = out, p.Version, lod, true
	return pc
}

// bgKey identifies what the paper looks like.
func bgKey(p *document.Page) string {
	b := p.Background
	return fmt.Sprint(p.Width, p.Height, b.Type, b.Style, b.Color, b.PDFPath, b.PDFPage, b.ImagePath, b.Soften)
}

func (c *Canvas) recordChunk(items []document.Item, lod float32) *inkChunk {
	ch := &inkChunk{items: append([]document.Item(nil), items...)}
	m := op.Record(&ch.ops)
	drawItems(&ch.ops, ch.items, lod, c) // screen: images carry their veil (plan 76)
	for k, it := range ch.items {
		if b, ok := document.ItemBounds(it); ok {
			if s, isStroke := it.(*document.Stroke); isStroke && s.Fill.A > 0 {
				b = s.Bounds()
			}
			if k == 0 {
				ch.bounds = b
			} else {
				ch.bounds = union(ch.bounds, b)
			}
		}
	}
	ch.call = m.Stop()
	return ch
}

func union(a, b document.Rect) document.Rect {
	return document.Rect{Min: f32.Pt(min(a.Min.X, b.Min.X), min(a.Min.Y, b.Min.Y)),
		Max: f32.Pt(max(a.Max.X, b.Max.X), max(a.Max.Y, b.Max.Y))}
}

// drawPageVisible draws p's paper and only the ink chunks overlapping
// view (page pt).
func (c *Canvas) drawPageVisible(ops *op.Ops, p *document.Page, view document.Rect) {
	pc := c.syncPage(p)
	pc.bgCall.Add(ops)
	if p.Infinite && p.Background.Type == "solid" {
		// Rule just the part in view; zoomed far out it's too fine to see.
		if w, h := min(view.Max.X, p.Width)-max(view.Min.X, 0), min(view.Max.Y, p.Height)-max(view.Min.Y, 0); w*h < 4e6 {
			drawRuling(ops, p.RulingIn(view))
		}
	}
	if p.Scroll && p.Background.Type == "solid" && c.ShowDividers {
		drawScrollDividers(ops, p, view)
	}
	cl := pushBox(ops, 0, 0, p.Width, p.Height)
	// Plan 85: annotations use the PDF's own left edge as x=0, the same
	// origin as the printed words (pdfbg.go offsets the PDF by left). So
	// widening the Note margin shifts neither on screen.
	left := p.Background.PDFLeftMargin(p.Width)
	tr := op.Affine(f32.AffineId().Offset(f32.Pt(left, 0))).Push(ops)
	for _, ch := range pc.chunks {
		b := ch.bounds.Expand(4)
		if b.Max.X+left >= view.Min.X && b.Min.X+left <= view.Max.X && b.Max.Y >= view.Min.Y && b.Min.Y <= view.Max.Y {
			ch.call.Add(ops)
		}
	}
	tr.Pop()
	cl.Pop()
}

// PageOps returns p's whole drawing in pt units (for thumbnails).
func (c *Canvas) PageOps(p *document.Page) op.CallOp {
	pc := c.syncPage(p)
	if pc.fullVer != pc.version || pc.fullCall == (op.CallOp{}) {
		pc.full.Reset()
		m := op.Record(&pc.full)
		c.drawPageVisible(&pc.full, p, document.Rect{Min: f32.Pt(-1e9, -1e9), Max: f32.Pt(1e9, 1e9)})
		pc.fullCall, pc.fullVer = m.Stop(), pc.version
	}
	return pc.fullCall
}

// appendItem is kept for callers; chunking makes appends cheap already.
func (c *Canvas) appendItem(p *document.Page, it document.Item) {}

func (c *Canvas) layoutPages() {
	c.tops = c.tops[:0]
	var y, w float32
	for i, p := range c.Doc.Pages {
		c.tops = append(c.tops, y)
		gap := float32(pageGap)
		if p.Scroll && i+1 < len(c.Doc.Pages) && c.Doc.Pages[i+1].Scroll {
			gap = 0 // scroll pages run on as one continuous sheet
		}
		y += p.Height + gap
		w = max(w, p.Width)
	}
	c.contentH = 0
	if n := len(c.Doc.Pages); n > 0 {
		last := c.Doc.Pages[n-1]
		c.contentH = c.tops[n-1] + last.Height
	}
	c.contentW = w
}

func (c *Canvas) updateTransform(gtx layout.Context) {
	c.scale = c.Zoom * gtx.Metric.PxPerDp
	margin := marginDp * gtx.Metric.PxPerDp
	vw, vh := float32(c.view.X), float32(c.view.Y)
	cw := c.contentW * c.scale
	if slack := (cw-vw)/2 + margin; slack > 0 {
		c.pan.X = max(-slack, min(slack, c.pan.X))
	} else {
		c.pan.X = 0
	}
	c.pan.Y = c.clampPanY(c.pan.Y, margin, vh)
	c.off = f32.Pt((vw-cw)/2-c.pan.X, margin*2-c.pan.Y)
}

func (c *Canvas) zoomAt(at f32.Point, f float32) {
	if c.scale == 0 {
		c.Zoom = max(minZoom, min(maxZoom, c.Zoom*f))
		return
	}
	d := c.toDoc(at)
	pxPerDp := c.scale / c.Zoom
	margin := marginDp * pxPerDp
	c.Zoom = max(minZoom, min(maxZoom, c.Zoom*f))
	s := c.Zoom * pxPerDp
	c.pan.X = (float32(c.view.X)-c.contentW*s)/2 - (at.X - d.X*s)
	c.pan.Y = margin*2 - (at.Y - d.Y*s)
	c.scale = s
}

func (c *Canvas) toDoc(p f32.Point) f32.Point { return p.Sub(c.off).Div(c.scale) }

func (c *Canvas) pageIndex(p *document.Page) int {
	for i, q := range c.Doc.Pages {
		if q == p {
			return i
		}
	}
	return -1
}

func (c *Canvas) pageOrigin(i int) f32.Point {
	return f32.Pt((c.contentW-c.Doc.Pages[i].Width)/2, c.tops[i])
}

// inkOrigin is where a page's stored item coordinates start on the sheet.
// On PDF pages the printed content sits centred inside the Note margins
// (pdfbg.go offsets the PDF by PDFLeftMargin), and annotations share that
// origin (plan 85): widening the margin then moves neither on screen. For
// non-PDF pages PDFLeftMargin is 0, so this equals pageOrigin.
func (c *Canvas) inkOrigin(i int) f32.Point {
	p := c.Doc.Pages[i]
	return c.pageOrigin(i).Add(f32.Pt(p.Background.PDFLeftMargin(p.Width), 0))
}

// pageAt finds the page under a screen point and returns the point in
// that page's item coordinates.
func (c *Canvas) pageAt(screen f32.Point) (*document.Page, f32.Point, bool) {
	d := c.toDoc(screen)
	for i, p := range c.Doc.Pages {
		o := c.pageOrigin(i)
		if l := d.Sub(o); l.X >= 0 && l.Y >= 0 && l.X <= p.Width && l.Y <= p.Height {
			return p, d.Sub(c.inkOrigin(i)), true
		}
	}
	return nil, f32.Point{}, false
}

// local maps a screen point into page p's item coordinates.
func (c *Canvas) local(p *document.Page, screen f32.Point) f32.Point {
	if i := c.pageIndex(p); i >= 0 {
		return c.toDoc(screen).Sub(c.inkOrigin(i))
	}
	return f32.Point{}
}

// toScreen maps a page item point to screen px.
func (c *Canvas) toScreen(p *document.Page, pt f32.Point) f32.Point {
	if i := c.pageIndex(p); i >= 0 {
		return c.off.Add(c.inkOrigin(i).Add(pt).Mul(c.scale))
	}
	return f32.Point{}
}

func (c *Canvas) Layout(gtx layout.Context) layout.Dimensions {
	c.frame++
	c.shared = sharedFrame.Add(1)
	c.now = gtx.Now
	c.view = gtx.Constraints.Max
	c.layoutPages()
	c.applyPendingView(gtx)
	c.updateTransform(gtx)
	c.animate(gtx)
	c.updateTransform(gtx)
	c.handleEvents(gtx)
	c.checkFeedRest(gtx)
	c.takeRemote()
	c.checkHold(gtx)
	c.checkLassoHold(gtx)
	c.growUnlimited()
	c.layoutPages() // events may have added pages (the + under the last one)
	c.updateTransform(gtx)
	c.applyCentre(gtx)
	if c.syncFind() {
		c.updateTransform(gtx)
		gtx.Execute(op.InvalidateCmd{}) // the glide to the match
	}
	c.trackPages(gtx)
	c.expireFlashes(gtx)
	c.updateItemFX(gtx)

	defer clip.Rect{Max: c.view}.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, DeskColor)

	var visible []*document.Page
	defer func() { c.syncPDFs(visible) }()
	mid := c.toDoc(f32.Pt(0, float32(c.view.Y)/2)).Y
	bestDist := float32(math.MaxFloat32)
	for i, p := range c.Doc.Pages {
		o := c.pageOrigin(i)
		if dist := float32(math.Abs(float64(o.Y + p.Height/2 - mid))); dist < bestDist {
			bestDist, c.current = dist, i
		}
		o.Y += c.pageShift(i) // gliding to its place after a page came or went
		x0, y0 := c.off.X+o.X*c.scale, c.off.Y+o.Y*c.scale
		x1, y1 := x0+p.Width*c.scale, y0+p.Height*c.scale
		if y1 < 0 || y0 > float32(c.view.Y) || x1 < 0 || x0 > float32(c.view.X) {
			continue // virtualised: off-screen pages cost nothing
		}
		visible = append(visible, p)
		in := c.pageIn(gtx, p, x0, y0, x1, y1)
		if !p.Infinite { // an unlimited canvas has no sheet edge to shade
			r := gtx.Dp(3)
			// A hairline shadow only: with pageGap down to 2pt the old
			// +2/+5px shadow read as a dark band between pages.
			sh := clip.UniformRRect(image.Rect(int(x0)-1, int(y0)+1, int(x1)+1, int(y1)+2), r).Op(gtx.Ops)
			paint.FillShape(gtx.Ops, shadowColor, sh)
		}

		t := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(c.scale, c.scale)).Offset(f32.Pt(x0, y0))).Push(gtx.Ops)
		// The part of this page on screen, in page pt.
		view := document.Rect{Min: f32.Pt(-x0/c.scale, -y0/c.scale),
			Max: f32.Pt((float32(c.view.X)-x0)/c.scale, (float32(c.view.Y)-y0)/c.scale)}
		drawn := false
		if c.scale < rasterBelow && len(c.skip) == 0 && len(c.remoteHide) == 0 && !p.Infinite {
			if img, sz, ok, retry := c.pageRaster(p, c.scale); ok {
				k := p.Width / float32(sz.X) // picture px -> page pt
				it := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(k, k))).Push(gtx.Ops)
				img.Filter = paint.FilterLinear
				img.Add(gtx.Ops)
				paint.PaintOp{}.Add(gtx.Ops)
				it.Pop()
				drawn = true
			} else if gtx.Now.Before(retry) {
				gtx.Execute(op.InvalidateCmd{At: retry}) // ask again once edits pause
			}
		}
		if !drawn {
			c.drawPageVisible(gtx.Ops, p, view)
		}
		cl := pushBox(gtx.Ops, 0, 0, p.Width, p.Height)
		tr := op.Affine(f32.AffineId().Offset(f32.Pt(p.Background.PDFLeftMargin(p.Width), 0))).Push(gtx.Ops)
		c.drawFound(gtx, p)
		c.drawOverlay(gtx, p)
		c.drawFlashes(gtx, p)
		c.drawItemFX(gtx, p)
		tr.Pop()
		cl.Pop()
		t.Pop()
		in()
	}
	c.drawGhosts(gtx)
	c.drawInstrument(gtx)
	c.drawAddPage(gtx)
	c.drawSelectionChrome(gtx)
	c.drawHoverPick(gtx) // plan 70 §七 B1: preview the stroke a tap would pick
	c.drawSproutHandles(gtx)
	c.drawBadges(gtx, visible)
	c.drawLockHint(gtx)
	c.drawCrop(gtx)
	c.drawPauseRing(gtx)
	c.layoutZoom(gtx)
	c.drawPickPreview(gtx)

	if c.Tool == Eraser && c.hovering {
		var path clip.Path
		path.Begin(gtx.Ops)
		circle(&path, c.hover, c.EraserRadius*c.scale)
		paint.FillShape(gtx.Ops, color.NRGBA{0xff, 0xff, 0xff, 0x30}, clip.Outline{Path: path.End()}.Op())
		path.Begin(gtx.Ops)
		circle(&path, c.hover, c.EraserRadius*c.scale)
		paint.FillShape(gtx.Ops, Accent, clip.Stroke{Path: path.End(), Width: 1.5}.Op())
	}
	c.drawToolCursor(gtx) // plan 69: eraser / lasso glyph at the pointer
	c.syncPointer(gtx)
	c.drawPenDot(gtx)

	// Register for input over the whole canvas.
	event.Op(gtx.Ops, c)
	c.cursor().Add(gtx.Ops)

	c.layoutEditor(gtx)

	c.expireLasers(gtx)
	c.evictRasters()
	for p, pc := range c.caches {
		// An off-screen page whose PDF picture was evicted goes now: its
		// recording still points at the picture and would keep it alive.
		if c.frame-pc.lastUsed > cacheKeep || pc.lastUsed != c.frame && pdfEvicted(p) {
			delete(c.caches, p)
		}
	}
	return layout.Dimensions{Size: c.view}
}

func (c *Canvas) cursor() pointer.Cursor {
	switch {
	case c.onPick != nil:
		return pointer.CursorCrosshair
	case c.hovering && c.linkAt(c.hover) != "":
		return pointer.CursorPointer
	case c.gesture == gPan:
		return pointer.CursorGrabbing
	case c.gesture == gInstMove:
		return pointer.CursorGrabbing
	case c.gesture == gNone && c.hovering && c.overAddButton(c.hover):
		return pointer.CursorPointer
	case c.SpacePan || c.Tool == Hand:
		return pointer.CursorGrab
	case c.gesture == gTableBorder:
		if c.tdrag != nil && c.tdrag.row {
			return pointer.CursorRowResize
		}
		return pointer.CursorColResize
	case c.gesture == gNone && c.tableHover():
		cur, _ := c.tableCursor()
		return cur
	case c.gesture == gNone && c.instHover():
		cur, _ := c.instCursor()
		return cur
	case c.Tool == Eraser: // drawn by the canvas
		return pointer.CursorNone
	case c.Tool == Pen, c.Tool == Highlighter:
		if c.PenCrosshair || c.systemDrawsDot() {
			return pointer.CursorCrosshair // plain, or the pen dot drawn by the system
		}
		return pointer.CursorNone // the pen dot, drawn by the canvas
	case c.Tool == Text:
		return pointer.CursorText
	case c.Tool == Fill:
		return pointer.CursorPointer
	case c.Tool == Shape && c.sel != nil && c.hovering:
		if c.rotHandleAt(c.hover) {
			return pointer.CursorGrab
		}
		if _, ok := c.bendHandleAt(c.hover); ok {
			return pointer.CursorPointer
		}
		if i, ok := c.handleAt(c.hover); ok {
			if i%2 == 1 {
				return pointer.CursorNorthEastResize
			}
			return pointer.CursorNorthWestResize
		}
		if i, ok := c.edgeHandleAt(c.hover); ok {
			if i%2 == 0 {
				return pointer.CursorRowResize
			}
			return pointer.CursorColResize
		}
		return pointer.CursorCrosshair
	case c.Tool == Select:
		if c.hovering && c.rotHandleAt(c.hover) {
			return pointer.CursorGrab
		}
		if _, ok := c.sproutHandleAt(c.hover); ok && c.hovering {
			return pointer.CursorPointer
		}
		if c.sel != nil && c.hovering {
			if i, ok := c.handleAt(c.hover); ok {
				if i%2 == 1 { // top-right, bottom-left
					return pointer.CursorNorthEastResize
				}
				return pointer.CursorNorthWestResize
			}
			if i, ok := c.edgeHandleAt(c.hover); ok {
				if i%2 == 0 {
					return pointer.CursorRowResize
				}
				return pointer.CursorColResize
			}
			if image.Pt(int(c.hover.X), int(c.hover.Y)).In(c.selScreenRect()) || c.selStrokeHit(c.hover) {
				return pointer.CursorAllScroll
			}
		}
		// Plan 69: in lasso mode the canvas draws a lasso glyph at the pointer
		// (drawToolCursor), so the system cursor is hidden; Select objects
		// (rectangle) keeps the plain arrow.
		if !c.SelectBox {
			return pointer.CursorNone
		}
		return pointer.CursorDefault
	}
	return pointer.CursorCrosshair
}

// penDot is the pen and highlighter pointer: a small dot in the ink's
// colour, ringed so it shows on any paper. It doesn't grow with the pen
// (unlike the eraser's circle), so the ink trailing it by a frame stays
// hidden under it. r is 0 for the other tools and with PenCrosshair.
//
// With a glow (halo > 0) the dot has a soft see-through halo fading out
// to transparent around the solid core: easy to spot, without hiding the
// words under it.
type penDot struct {
	r         float32 // px: the solid core
	halo      float32 // px: outer radius of the glow (0 = none)
	col, ring color.NRGBA
}

// penDotCoreAlpha is the opacity of the dot's core, and penDotGlowPeak
// the opacity of the glow where it leaves the core (it fades to 0 at halo).
const (
	penDotCoreAlpha = 0.78 // enough to see, a little see-through
	penDotGlowPeak  = 0.42
	penDotDefaultDp = 3.0
)

func (c *Canvas) penDot(gtx layout.Context) penDot {
	if c.PenCrosshair || c.Tool != Pen && c.Tool != Highlighter {
		return penDot{}
	}
	col := c.PenColor
	if c.Tool == Highlighter {
		col = c.HighlighterColor
	}
	col.A = 0xff // a see-through highlighter dot would be hard to find
	ring := color.NRGBA{0xff, 0xff, 0xff, 0xd0}
	if lum := 0.299*float32(col.R) + 0.587*float32(col.G) + 0.114*float32(col.B); lum > 150 {
		ring = color.NRGBA{0x17, 0x18, 0x1c, 0xc0}
	}
	size := c.PenDotSize
	if size <= 0 {
		size = penDotDefaultDp
	}
	r := float32(gtx.Dp(unit.Dp(size)))
	var halo float32
	if c.PenDotGlow {
		halo = r * 2.6
	}
	return penDot{r: r, halo: halo, col: col, ring: ring}
}

// pointerImage is the single place the pen pointer's picture comes from:
// the system cursor and the canvas-drawn dot (Linux) both take it from
// here. A custom pointer picture would replace this one function: load
// a PNG into an image.NRGBA, scale it to the dot's size and cache it,
// and everything else (drawing, the system cursor, colours) stays as is.
func (c *Canvas) pointerImage(d penDot) *image.NRGBA { return d.image() }

// image draws d in physical pixels, centred: the solid core in the ink's
// colour with its ring, and (when d.halo > 0) a radial glow fading to
// transparent around it.
func (d penDot) image() *image.NRGBA {
	outer := d.r + 1.5 // the ring adds a pixel around the core
	if d.halo > outer {
		outer = d.halo
	}
	n := int(math.Ceil(float64(outer)))*2 + 1
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	mid := float32(n) / 2
	cov := func(r, dist float32) float32 { return max(0, min(1, r-dist+0.5)) }
	colA := float32(d.col.A) / 255
	ringA := float32(d.ring.A) / 255
	for y := range n {
		for x := range n {
			dist := float32(math.Hypot(float64(float32(x)+0.5-mid), float64(float32(y)+0.5-mid)))
			fill := cov(d.r, dist)
			// the solid part: the core in the ink colour, a ring around it
			af := fill * colA * penDotCoreAlpha
			ar := (cov(d.r+1, dist) - fill) * ringA
			solid := af + ar
			// the glow: peaks at the core's edge, fades to 0 at the halo
			var glow float32
			if d.halo > d.r {
				if t := (dist - d.r) / (d.halo - d.r); t < 1 {
					t = max(0, t)
					glow = penDotGlowPeak * (1 - t) * (1 - t) * colA
				}
			}
			a := solid + glow*(1-solid)
			if a <= 0 {
				continue
			}
			// glow colour under, the solid core's colour over it
			var r, g, b float32
			if solid > 0 {
				mix := func(f, rg uint8) uint8 { return uint8((float32(f)*af + float32(rg)*ar) / solid) }
				sr, sg, sb := float32(mix(d.col.R, d.ring.R)), float32(mix(d.col.G, d.ring.G)), float32(mix(d.col.B, d.ring.B))
				k := solid / a
				r = sr*k + float32(d.col.R)*(1-k)
				g = sg*k + float32(d.col.G)*(1-k)
				b = sb*k + float32(d.col.B)*(1-k)
			} else {
				r, g, b = float32(d.col.R), float32(d.col.G), float32(d.col.B)
			}
			img.SetNRGBA(x, y, color.NRGBA{uint8(min(255, r+0.5)), uint8(min(255, g+0.5)), uint8(min(255, b+0.5)), uint8(min(255, a*255+0.5))})
		}
	}
	return img
}

// systemDot is the dot last handed to the system as its crosshair. It is
// shared because a split view's two canvases share one pointer.
var systemDot struct {
	sync.Mutex
	dot      penDot
	sent, ok bool // ok: the system draws it (macOS, Windows)
}

// syncPointer gives the pen dot to the system, which draws it with no
// lag; it only changes with the ink's colour, so this is nearly always a
// comparison. Only the canvas under the pointer does it, as split view's
// sides may hold different pens. Other tools get the plain crosshair back.
func (c *Canvas) syncPointer(gtx layout.Context) {
	if c.SetPointerImage == nil || !c.hovering {
		return
	}
	d := c.penDot(gtx)
	systemDot.Lock()
	defer systemDot.Unlock()
	if systemDot.sent && systemDot.dot == d {
		return
	}
	var img *image.NRGBA
	if d.r > 0 {
		img = c.pointerImage(d)
	}
	systemDot.dot, systemDot.sent, systemDot.ok = d, true, c.SetPointerImage(img, gtx.Metric.PxPerDp)
}

// systemDrawsDot reports whether the pen dot is the system's crosshair.
func (c *Canvas) systemDrawsDot() bool {
	if c.SetPointerImage == nil {
		return false
	}
	systemDot.Lock()
	defer systemDot.Unlock()
	return systemDot.ok
}

// drawPenDot draws the pen dot where the system can't (Linux, or a
// system whose cursor API doesn't take a picture).
func (c *Canvas) drawPenDot(gtx layout.Context) {
	if !c.hovering || c.cursor() != pointer.CursorNone || c.Tool != Pen && c.Tool != Highlighter {
		return
	}
	d := c.penDot(gtx)
	if d.halo > 0 { // the glow: draw the very picture the system cursor would get
		img := c.pointerImage(d)
		sz := img.Bounds().Size()
		mid := float32(sz.X) / 2
		defer op.Affine(f32.AffineId().Offset(c.pointer.Sub(f32.Pt(mid, mid)))).Push(gtx.Ops).Pop()
		imgOp := paint.NewImageOp(img)
		imgOp.Filter = paint.FilterLinear
		imgOp.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		return
	}
	var path clip.Path
	path.Begin(gtx.Ops)
	circle(&path, c.pointer, d.r)
	paint.FillShape(gtx.Ops, d.col, clip.Outline{Path: path.End()}.Op())
	path.Begin(gtx.Ops)
	circle(&path, c.pointer, d.r+0.5)
	paint.FillShape(gtx.Ops, d.ring, clip.Stroke{Path: path.End(), Width: 1}.Op())
}

// dashSpans cuts a polyline into the visible pieces of a dashed line:
// "on" of line, "off" of gap, repeating along the whole line's arc
// length (not restarting per segment: the lasso's samples are only a
// couple of points apart, so a per-segment phase would make every
// segment solid and no dash would ever show).
func dashSpans(pts []f32.Point, closed bool, on, off float32) [][2]f32.Point {
	if len(pts) < 2 || on <= 0 || off < 0 {
		return nil
	}
	n := len(pts)
	segments := n - 1
	if closed {
		segments = n
	}
	period := on + off
	var out [][2]f32.Point
	var walk float32 // arc length covered so far
	for i := 0; i < segments; i++ {
		a, b := pts[i], pts[(i+1)%n]
		d := hypot(b.Sub(a))
		if d < 1e-3 {
			continue
		}
		u := b.Sub(a).Div(d)
		for s := float32(0); s < d; {
			phase := (walk + s) - period*float32(int((walk+s)/period))
			if phase < on { // inside a dash: draw until the dash ends
				e := min(d, s+on-phase)
				out = append(out, [2]f32.Point{a.Add(u.Mul(s)), a.Add(u.Mul(e))})
				s = e
			} else { // gap: skip to the next dash
				s = min(d, s+period-phase)
			}
		}
		walk += d
	}
	return out
}

// dashedPolyline strokes a polyline (page pt) as a dashed line, closed
// or open, with the given width. Used for the lasso so it stands out
// from what's drawn on the page.
func dashedPolyline(gtx layout.Context, pts []f32.Point, closed bool, w float32) {
	const on, off = float32(10), float32(7) // pt
	for _, sp := range dashSpans(pts, closed, on, off) {
		var path clip.Path
		path.Begin(gtx.Ops)
		path.MoveTo(sp[0])
		path.LineTo(sp[1])
		paint.FillShape(gtx.Ops, Accent, clip.Stroke{Path: path.End(), Width: w}.Op())
	}
}

// dotCenters returns the centres of evenly spaced round dots along a
// polyline (in its own coordinates), for a dotted line: each dot is w wide
// and consecutive centres are w*dotGap apart, measured by arc length so
// the spacing stays even round corners and across tiny sample segments.
func dotCenters(pts []f32.Point, closed bool, w float32) []f32.Point {
	const dotGap = float32(2.2) // centre-to-centre spacing, in dots
	if w <= 0 || len(pts) < 2 {
		return nil
	}
	step := w * dotGap
	n := len(pts)
	segments := n - 1
	if closed {
		segments = n
	}
	var out []f32.Point
	next := step / 2 // first dot half a step in, so ends look symmetric
	walk := float32(0)
	for i := 0; i < segments; i++ {
		a, b := pts[i], pts[(i+1)%n]
		d := hypot(b.Sub(a))
		if d < 1e-3 {
			continue
		}
		u := b.Sub(a).Div(d)
		for next <= walk+d {
			out = append(out, a.Add(u.Mul(next-walk)))
			next += step
		}
		walk += d
	}
	return out
}

// dottedPolyline draws a polyline as a string of round dots (w = dot
// diameter, in the polyline's coordinates). Gio's clip.Stroke has no end
// caps in this fork, so a dash can't have round ends; dots are filled
// ellipses. Used for the lasso and the selection box.
func dottedPolyline(gtx layout.Context, pts []f32.Point, closed bool, w float32) {
	r := w / 2
	for _, c := range dotCenters(pts, closed, w) {
		box := image.Rectangle{
			Min: image.Pt(int(c.X-r), int(c.Y-r)),
			Max: image.Pt(int(c.X+r), int(c.Y+r)),
		}
		paint.FillShape(gtx.Ops, Accent, clip.Ellipse(box).Op(gtx.Ops))
	}
}

// drawOverlay draws live, not-yet-committed content in page coordinates.
func (c *Canvas) drawOverlay(gtx layout.Context, p *document.Page) {
	c.drawLasers(gtx, p)
	c.drawRemote(gtx, p)
	if c.gPage != p && (c.sel == nil || c.sel.page != p) {
		return
	}
	if c.live != nil && c.gPage == p {
		DrawStroke(gtx.Ops, c.live)
	}
	if c.bend != nil && c.gPage == p {
		DrawStroke(gtx.Ops, c.bend.cur)
		if c.bend.label != nil {
			DrawItem(gtx.Ops, carried(c.bend.label, c.bend.old, c.bend.cur))
		}
	}
	if c.ver != nil && c.gPage == p {
		DrawStroke(gtx.Ops, c.ver.cur) // a corner being dragged: the outline follows it
	}
	c.drawTextBoxDrag(gtx.Ops, p)
	c.drawTableDrag(gtx.Ops, p)
	c.drawHot(gtx, p)
	if c.gesture == gLasso && c.gPage == p && (c.SelectBox || c.lassoBox) && len(c.lasso) == 4 {
		var path clip.Path
		path.Begin(gtx.Ops)
		path.MoveTo(c.lasso[0])
		for _, q := range c.lasso[1:] {
			path.LineTo(q)
		}
		path.Close()
		box := path.End()
		fill := Accent
		fill.A = 0x22
		paint.FillShape(gtx.Ops, fill, clip.Outline{Path: box}.Op())
		// Plan 62: back to a dashed lasso (was dotted in plan 20).
		dashedPolyline(gtx, c.lasso, true, 3.4/c.scale)
	} else if c.gesture == gLasso && c.gPage == p && len(c.lasso) > 1 {
		dashedPolyline(gtx, c.lasso, false, 3.4/c.scale)
	}
	if c.sel != nil && c.sel.page == p && c.sel.lifted {
		m, _ := c.sel.transform()
		t := op.Affine(m).Push(gtx.Ops)
		c.sel.draw(gtx.Ops, c)
		t.Pop()
		for _, f := range c.sel.followers {
			n := c.sel.followed(f)
			DrawStroke(gtx.Ops, n)
			if f.label != nil {
				DrawItem(gtx.Ops, carried(f.label, f.old, n))
			}
		}
		c.drawGuides(gtx, p)
	}
}

func (c *Canvas) handleEvents(gtx layout.Context) {
	defer c.refreshLive()
	big := pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  c,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll | pointer.Move | pointer.Leave | pointer.Enter,
			ScrollX: big, ScrollY: big,
		})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		c.pointer = e.Position
		if touchUI && c.touch(gtx, e) {
			if e.Kind != pointer.Move {
				diagLog("touch-ui", e, fmt.Sprintf("gesture=%d pinch=%v", c.gesture, c.touchState().pinching))
			}
			continue
		}
		if !c.zoomEvent(&e) {
			diagLog("zoomwin", e, "")
			continue
		}
		// Plan 78: the floating window (drawn above the canvas) takes the
		// pointer when a press lands on it; everything else still works.
		// Plan 88: a taken event is consumed outright, so a pen, mouse or
		// trackpad press on the window never reaches press() and starts a
		// stroke underneath it.
		if c.TakePipPointer != nil && c.TakePipPointer(e) {
			continue
		}
		c.hover, c.hovering = e.Position, e.Kind != pointer.Leave
		c.refreshHoverPick() // plan 70 §七 B1
		switch e.Kind {
		case pointer.Scroll:
			stats.Active(gtx.Now)
			c.zooming, c.scrolling = false, false
			c.lastManualScroll = gtx.Now // plan 49: the user is scrolling by hand
			c.feedStartClean = false     // plan 67 rev: scrolling voids the clean-start baseline
			diagLog("scroll", e, "")
			if e.Modifiers.Contain(key.ModShortcut) || e.Modifiers.Contain(key.ModCtrl) {
				// Ctrl+wheel is also how Windows precision touchpads report pinch.
				f := float32(math.Exp(float64(-e.Scroll.Y) * 0.01))
				c.zoomAt(e.Position, max(0.85, min(1.18, f)))
			} else {
				d := c.wheel.feed(e.Scroll, e.ScrollPrecise)
				diagWheel(e, d)
				c.pan = c.pan.Add(d)
				c.checkOverscroll(gtx, d.Y)
			}
			c.updateTransform(gtx)
		case pointer.Press:
			stats.Active(gtx.Now)
			diagLog("press", e, "")
			if c.editing != nil {
				c.commitText()
			}
			if c.followLink(e) {
				c.gesture = gNone
				continue
			}
			if c.onPick != nil { // the eyedropper takes this tap, whatever the tool
				c.pick(e.Position)
				c.gesture = gNone
				continue
			}
			// Fingers, the secondary/middle buttons, space and the hand
			// tool pan; the pen/primary button uses the active tool.
			c.zooming, c.scrolling = false, false
			if c.overAddButton(e.Position) && c.OnAddPage != nil {
				c.gesture, c.gPage = gNone, nil
				c.OnAddPage()
				continue
			}
			c.follow = nil
			if !c.SpacePan && c.Tool != Hand && !e.Buttons.Contain(pointer.ButtonSecondary) && !e.Buttons.Contain(pointer.ButtonTertiary) &&
				c.instPress(gtx, e) {
				continue // moving or turning the instrument
			}
			if e.Source == pointer.Touch && !c.fingerWrites() || c.SpacePan || c.Tool == Hand ||
				e.Buttons.Contain(pointer.ButtonSecondary) || e.Buttons.Contain(pointer.ButtonTertiary) {
				c.gesture, c.panLast = gPan, e.Position
				continue
			}
			c.press(gtx, e)
		case pointer.Drag:
			stats.Active(gtx.Now)
			diagLog("drag", e, fmt.Sprintf("gesture=%d", c.gesture))
			if c.gesture == gPan {
				d := e.Position.Sub(c.panLast)
				c.pan = c.pan.Sub(d)
				c.checkOverscroll(gtx, -d.Y)
				c.panLast = e.Position
				c.lastManualScroll = gtx.Now // plan 49: hand panning is scrolling
				c.feedStartClean = false     // plan 67 rev: scrolling voids the clean-start baseline
				c.updateTransform(gtx)
				continue
			}
			c.drag(gtx, e)
		case pointer.Release:
			diagLog("release", e, fmt.Sprintf("gesture=%d", c.gesture))
			if c.gesture == gPan {
				c.gesture = gNone
				continue
			}
			var wrote *document.Stroke
			if c.gesture == gInk {
				wrote = c.live
			}
			c.drag(gtx, e)
			c.release(gtx, e)
			c.zoomRelease(wrote)
		case pointer.Cancel:
			if c.gesture == gInk && c.gPage != nil {
				// Keep what was written so far, as if the pen had lifted
				// where it last was (a Cancel carries no position). The
				// system interrupting a stroke mustn't lose writing; a stray
				// mark is one undo away.
				e.Position = c.toScreen(c.gPage, c.gLast)
				c.release(gtx, e)
			} else {
				c.cancelGesture()
			}
			c.zoomRelease(nil)
		}
	}
}

func sq(v float32) float32 { return v * v }

// ---- laser pointer ----

// defaultLaserColor is the original laser red; used until LaserColor is set.
var defaultLaserColor = color.NRGBA{0xff, 0x30, 0x40, 0xff}

// laserTimings returns the hold and fade durations, falling back to the
// original 500/700ms when the fields are unset.
func (c *Canvas) laserTimings() (hold, fade time.Duration) {
	hold = c.LaserHold
	if hold <= 0 {
		hold = laserHold
	}
	fade = c.LaserFade
	if fade <= 0 {
		fade = laserFade - laserHold
	}
	return hold, fade
}

// ringLife is how long the plan-43 pause ring stays after the pause is
// marked: held at full strength briefly, then faded.
const ringLife = 900 * time.Millisecond

// drawPauseRing shows the ring at a deliberate mid-stroke pause (plan 43):
// for a moment after the pen rests there, the point glows in the accent
// colour, then fades as the pen moves on (or the stroke snaps, which puts
// a real vertex handle there instead). Ring = "this corner is noted".
func (c *Canvas) drawPauseRing(gtx layout.Context) {
	if c.pauseMarkAt.IsZero() || c.pauseRingPage == nil {
		return
	}
	age := gtx.Now.Sub(c.pauseMarkAt)
	if age < 0 || age > ringLife {
		return
	}
	a := float32(1)
	if age > 250*time.Millisecond { // hold briefly, then fade
		a = 1 - float32(age-250*time.Millisecond)/float32(ringLife-250*time.Millisecond)
	}
	at := c.toScreen(c.pauseRingPage, c.pauseMarkPt)
	r := float32(gtx.Dp(9))
	var path clip.Path
	path.Begin(gtx.Ops)
	circle(&path, at, r)
	paint.FillShape(gtx.Ops, color.NRGBA{Accent.R, Accent.G, Accent.B, uint8(40 * a)}, clip.Outline{Path: path.End()}.Op())
	path.Begin(gtx.Ops)
	circle(&path, at, r)
	paint.FillShape(gtx.Ops, color.NRGBA{Accent.R, Accent.G, Accent.B, uint8(255 * a)}, clip.Stroke{Path: path.End(), Width: 2.5}.Op())
}

// laserLook returns the base colour, core width (pt) and glow strength,
// filling in the defaults for zero values.
func (c *Canvas) laserLook() (base color.NRGBA, width, glow float32) {
	base = c.LaserColor
	if base.A == 0 {
		base = defaultLaserColor
	}
	width = c.LaserWidth
	if width <= 0 {
		width = 3
	}
	glow = c.LaserGlow
	if glow <= 0 {
		glow = 1
	}
	return base, width, glow
}

// LaserCoreColor lightens the base toward white so a custom dark colour
// still reads as a bright beam. Exported so the settings panel's preview
// shows exactly what the canvas draws.
func LaserCoreColor(c color.NRGBA) color.NRGBA {
	lift := func(v uint8) uint8 { return uint8(float32(v) + (255-float32(v))*0.35) }
	return color.NRGBA{lift(c.R), lift(c.G), lift(c.B), 0xff}
}

func (c *Canvas) drawLasers(gtx layout.Context, p *document.Page) {
	hold, fade := c.laserTimings()
	base, width, glow := c.laserLook()
	core := LaserCoreColor(base)
	px := 1 / c.scale // one screen pixel in pt: keep the beam the same size at any zoom
	for _, l := range c.lasers {
		if l.page != p || len(l.pts) == 0 {
			continue
		}
		a := float32(1)
		if age := c.now.Sub(l.end); !l.end.IsZero() && age > hold {
			a = 1 - float32(age-hold)/float32(fade)
		}
		if a <= 0 {
			continue
		}
		g := &document.Stroke{Color: color.NRGBA{base.R, base.G, base.B, uint8(90 * a * glow)}, Width: width * 4.7 * px, Points: l.pts}
		k := &document.Stroke{Color: color.NRGBA{core.R, core.G, core.B, uint8(255 * a)}, Width: width * px, Points: l.pts}
		DrawStroke(gtx.Ops, g)
		DrawStroke(gtx.Ops, k)
	}
}

func (c *Canvas) expireLasers(gtx layout.Context) {
	hold, fade := c.laserTimings()
	live := c.lasers[:0]
	for _, l := range c.lasers {
		if l.end.IsZero() || c.now.Sub(l.end) < hold+fade {
			live = append(live, l)
		}
	}
	c.lasers = live
	if len(c.lasers) > 0 {
		gtx.Execute(op.InvalidateCmd{})
	}
}

// overscrollFull is how far past the end you scroll to add a page.
const overscrollFull = 140 // dp

// checkOverscroll accumulates scrolling beyond the end of the last page
// and asks for a new page once it's clearly intentional. A blank last
// page never grows another (no runs of empty pages from a flick).
func (c *Canvas) checkOverscroll(gtx layout.Context, dy float32) {
	margin := marginDp * gtx.Metric.PxPerDp
	maxPan := max(0, c.contentH*c.scale+2*margin-float32(c.view.Y)*0.5)
	if dy < 0 || c.pan.Y < maxPan || c.lastPageBlank() {
		c.overscroll = 0
		return
	}
	if dy == 0 { // sideways wobble, or a drag's first move: keep the progress
		return
	}
	c.overscroll += dy
	c.overAt = c.now
	if c.overscroll > float32(gtx.Dp(overscrollFull)) && c.OnScrollPastEnd != nil {
		c.overscroll = 0
		c.OnScrollPastEnd()
	}
}

func (c *Canvas) lastPageBlank() bool {
	if len(c.Doc.Pages) == 0 {
		return true
	}
	for _, l := range c.Doc.Pages[len(c.Doc.Pages)-1].Layers {
		if len(l.Items) > 0 {
			return false
		}
	}
	return true
}

func (c *Canvas) overAddButton(at f32.Point) bool {
	return c.addRadius > 0 && hypot(at.Sub(c.addCenter)) <= c.addRadius*1.15
}

// drawAddPage draws a big + under the last page. Scrolling on past the
// end fills a ring around it; a full ring (or a click) adds a page.
func (c *Canvas) drawAddPage(gtx layout.Context) {
	c.addRadius = 0
	if len(c.Doc.Pages) == 0 || c.OnAddPage == nil {
		return
	}
	// The ring empties again shortly after scrolling stops.
	if c.overscroll > 0 && c.now.Sub(c.overAt) > 250*time.Millisecond {
		if c.overscroll *= 0.8; c.overscroll < 1 {
			c.overscroll = 0
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	last := len(c.Doc.Pages) - 1
	bottom := c.off.Y + (c.tops[last]+c.Doc.Pages[last].Height)*c.scale
	r := float32(gtx.Dp(30))
	center := f32.Pt(c.off.X+c.contentW*c.scale/2, bottom+float32(gtx.Dp(64))+r)
	if center.Y-r > float32(c.view.Y) || center.Y+r < 0 {
		return
	}
	progress := min(1, c.overscroll/float32(gtx.Dp(overscrollFull)))
	c.addCenter, c.addRadius = center, r
	r *= 1 + 0.2*progress

	hot := c.hovering && c.overAddButton(c.hover)
	bg := onDesk(0x10)
	if hot || progress > 0 {
		bg = color.NRGBA{0x8b, 0x6c, 0xff, 0x40}
	}
	var path clip.Path
	path.Begin(gtx.Ops)
	circle(&path, center, r)
	paint.FillShape(gtx.Ops, bg, clip.Outline{Path: path.End()}.Op())
	path.Begin(gtx.Ops)
	circle(&path, center, r)
	paint.FillShape(gtx.Ops, onDesk(0x30), clip.Stroke{Path: path.End(), Width: float32(gtx.Dp(1.5))}.Op())
	if progress > 0 {
		// Progress ring, clockwise from the top.
		ring := r + float32(gtx.Dp(5))
		path.Begin(gtx.Ops)
		const steps = 64
		end := int(math.Ceil(float64(progress * steps)))
		for k := 0; k <= end; k++ {
			a := float64(min(float32(k)/steps, progress))*2*math.Pi - math.Pi/2
			pt := center.Add(f32.Pt(ring*float32(math.Cos(a)), ring*float32(math.Sin(a))))
			if k == 0 {
				path.MoveTo(pt)
			} else {
				path.LineTo(pt)
			}
		}
		paint.FillShape(gtx.Ops, Accent, clip.Stroke{Path: path.End(), Width: float32(gtx.Dp(3))}.Op())
	}
	// The plus.
	arm, th := r*0.45, float32(gtx.Dp(3))
	plus := onDesk(0xc0)
	if hot || progress > 0 {
		plus = onDesk(0xff)
	}
	for _, rc := range []image.Rectangle{
		image.Rect(int(center.X-arm), int(center.Y-th/2), int(center.X+arm), int(center.Y+th/2)),
		image.Rect(int(center.X-th/2), int(center.Y-arm), int(center.X+th/2), int(center.Y+arm)),
	} {
		paint.FillShape(gtx.Ops, plus, clip.UniformRRect(rc, int(th/2)).Op(gtx.Ops))
	}
	// Label under it.
	label := "Add page"
	switch {
	case progress > 0:
		label = "Keep scrolling to add a page"
	case !c.lastPageBlank():
		label = "Add page · or keep scrolling"
	}
	l := material.Body2(c.Theme, label)
	l.Color = onDesk(0x90)
	l.Alignment = text.Middle
	lg := gtx
	lg.Constraints = layout.Exact(image.Pt(gtx.Dp(300), gtx.Dp(24)))
	t := op.Offset(image.Pt(int(center.X)-gtx.Dp(150), int(center.Y+r)+gtx.Dp(12))).Push(gtx.Ops)
	l.Layout(lg)
	t.Pop()
}

// SetLightDesk sets the desk colour around the pages, and whether it is
// light (the light theme), so the marks drawn on it stay visible.
func SetLightDesk(light bool, desk color.NRGBA) { lightDesk, DeskColor = light, desk }

// onDesk is a mark of alpha a drawn on the desk: white on the dark desk,
// near-black on the light one.
func onDesk(a uint8) color.NRGBA {
	if lightDesk {
		return color.NRGBA{0x20, 0x1e, 0x2c, a}
	}
	return color.NRGBA{0xff, 0xff, 0xff, a}
}

// Pointer is where the pointer is over the pages: the page's index and
// the point on it, in pt (ok false: not over a page).
func (c *Canvas) Pointer() (page int, at f32.Point, ok bool) {
	if !c.hovering {
		return 0, f32.Point{}, false
	}
	p, l, ok := c.pageAt(c.hover)
	if !ok {
		return 0, f32.Point{}, false
	}
	return c.pageIndex(p), l, true
}

// ViewCenter is where the middle of the visible view sits on the current
// page, in page pt (plan 57 minimap marker, user 19 Dec 14:58). The point
// is clamped to the page, so the marker is always on the current page's
// thumbnail even when the view extends beyond it (or onto the desk).
func (c *Canvas) ViewCenter() (page int, at f32.Point, ok bool) {
	if len(c.Doc.Pages) == 0 || c.scale <= 0 {
		return 0, f32.Point{}, false
	}
	i := c.Current()
	p := c.Doc.Pages[i]
	d := c.toDoc(c.center()).Sub(c.pageOrigin(i))
	d.X = max(0, min(p.Width, d.X))
	d.Y = max(0, min(p.Height, d.Y))
	return i, d, true
}

// viewTarget is a reading position saved in the app config (plan 71):
// the page whose centre the view shows, the point on it (page pt) and the
// zoom factor.
type viewTarget struct {
	Page int
	X, Y float32
	Zoom float32
}

// SetPendingView queues a saved reading position (plan 71). It takes
// effect on the first frame the canvas has a measured view (the frame
// right after the document is shown); until then the canvas stays at the
// top exactly as before.
func (c *Canvas) SetPendingView(page int, x, y, zoom float32) {
	c.pendingView = &viewTarget{Page: page, X: x, Y: y, Zoom: zoom}
}

// ViewSnapshot reports the current reading position for saving (plan 71):
// the current page, the view centre on it in page pt, and the zoom factor.
func (c *Canvas) ViewSnapshot() (page int, x, y, zoom float32, ok bool) {
	if len(c.Doc.Pages) == 0 || c.scale <= 0 || c.view.X <= 0 || c.view.Y <= 0 {
		return 0, 0, 0, 0, false
	}
	i, at, ok := c.ViewCenter()
	if !ok {
		return 0, 0, 0, 0, false
	}
	return i, at.X, at.Y, c.Zoom, true
}

// applyPendingView consumes c.pendingView on the first measured frame
// (plan 71): sets the zoom and the pan so the view centre lands on the
// saved point of the saved page. The pan is derived the way zoomAt does
// it: at the target scale s, the screen point that must sit at the view
// centre is (pageOrigin + at) * s + off, with off = ((vw - cw)/2 - pan.X,
// 2*margin - pan.Y). Solving for pan gives the two lines below.
// Anything the user already did this frame (a scroll, a pan) wins: the
// restore is dropped rather than fighting them.
func (c *Canvas) applyPendingView(gtx layout.Context) {
	pv := c.pendingView
	if pv == nil || c.scale <= 0 || c.view.X <= 0 || c.view.Y <= 0 {
		return
	}
	c.pendingView = nil
	if len(c.Doc.Pages) == 0 {
		return
	}
	if c.scrolling || c.zooming || c.pan != (f32.Point{}) {
		return // the user got there first
	}
	page := max(0, min(len(c.Doc.Pages)-1, pv.Page))
	zoom := c.Zoom
	if pv.Zoom >= minZoom && pv.Zoom <= maxZoom {
		zoom = pv.Zoom
	}
	pxPerDp := float32(gtx.Metric.PxPerDp)
	if pxPerDp <= 0 {
		return
	}
	s := zoom * pxPerDp
	margin := marginDp * pxPerDp
	p := c.Doc.Pages[page]
	x := max(0, min(p.Width, pv.X))
	y := max(0, min(p.Height, pv.Y))
	o := c.pageOrigin(page) // page tops come from layoutPages, unchanged by the zoom
	vw, vh := float32(c.view.X), float32(c.view.Y)
	cw := c.contentW * s
	c.Zoom = zoom
	c.pan.X = (vw-cw)/2 - (vw/2 - (o.X+x)*s)
	c.pan.Y = margin*2 - (vh/2 - (o.Y+y)*s)
	c.updateTransform(gtx)
}

// PageToScreen maps a point in page i's item coordinates to the canvas, in px.
func (c *Canvas) PageToScreen(i int, at f32.Point) (f32.Point, bool) {
	if i < 0 || i >= len(c.Doc.Pages) || i >= len(c.tops) {
		return f32.Point{}, false
	}
	return c.off.Add(c.inkOrigin(i).Add(at).Mul(c.scale)), true
}

// PxPerPt is how many px a pt of the page is, at the current zoom.
func (c *Canvas) PxPerPt() float32 { return c.scale }

// PagesChanged lays the pages out again at once, after pages were added,
// removed or resized without the canvas (by someone else, in a live
// session), so nothing looks a page up where it no longer is.
func (c *Canvas) PagesChanged() { c.layoutPages() }
