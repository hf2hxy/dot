// Package ui is dot!'s interface: window loop, floating tool dock,
// style panel, pages panel, page setup, menus and file handling.
package ui

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"gioui.org/io/system"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/explorer"

	"dot/internal/account"
	"dot/internal/canvas"
	"dot/internal/clipboard"
	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/i18n"
	"dot/internal/ink"
	"dot/internal/input"
	"dot/internal/pdf"
	"dot/internal/settings"
	"dot/internal/stats"
)

var debugKeys = os.Getenv("DOT_DEBUG") != ""

var (
	penPalette = []color.NRGBA{
		{0x10, 0x10, 0x10, 0xff}, {0xff, 0xff, 0xff, 0xff}, {0x8a, 0x8d, 0x96, 0xff}, {0xe5, 0x39, 0x35, 0xff},
		{0xff, 0x8c, 0x00, 0xff}, {0xff, 0xd6, 0x00, 0xff}, {0x00, 0xff, 0x00, 0xff}, {0x2e, 0xa0, 0x43, 0xff},
		{0x00, 0xc0, 0xff, 0xff}, {0x33, 0x66, 0xff, 0xff}, {0x5c, 0x4d, 0xff, 0xff}, {0x9c, 0x27, 0xb0, 0xff},
		{0xff, 0x00, 0xff, 0xff}, {0xff, 0x6e, 0xa7, 0xff}, {0x8d, 0x5b, 0x3a, 0xff}, {0x00, 0x96, 0x88, 0xff},
	}
	hiPalette = []color.NRGBA{
		{0xff, 0xe0, 0x00, 0x7f}, {0x7c, 0xff, 0x4f, 0x7f}, {0xff, 0x6e, 0xc7, 0x7f},
		{0x4f, 0xc3, 0xff, 0x7f}, {0xff, 0xa0, 0x40, 0x7f}, {0xb3, 0x88, 0xff, 0x7f},
	}
	// Laser pointer presets (plan 16): bright red (default), green, yellow,
	// cyan, magenta, white.
	laserPalette = []color.NRGBA{
		{0xff, 0x3b, 0x30, 0xff}, {0x34, 0xc7, 0x59, 0xff}, {0xff, 0xd6, 0x0a, 0xff},
		{0x32, 0xad, 0xe6, 0xff}, {0xff, 0x2d, 0x95, 0xff}, {0xff, 0xff, 0xff, 0xff},
	}
	textSizes = []float32{10, 12, 14, 18, 24, 32}

	// Paper colours: light, tinted and dark.
	paperPresets = [...]struct {
		name string
		c    color.NRGBA
	}{
		{"White", document.White}, {"Ivory", color.NRGBA{0xfb, 0xf8, 0xef, 0xff}},
		{"Cream", color.NRGBA{0xf8, 0xf3, 0xe6, 0xff}}, {"Legal pad", color.NRGBA{0xff, 0xf6, 0xb8, 0xff}},
		{"Mint", color.NRGBA{0xe4, 0xf4, 0xe8, 0xff}}, {"Sky", color.NRGBA{0xe3, 0xef, 0xfb, 0xff}},
		{"Blush", color.NRGBA{0xfb, 0xe8, 0xec, 0xff}}, {"Lavender", color.NRGBA{0xee, 0xe8, 0xfb, 0xff}},
		{"Light grey", color.NRGBA{0xe9, 0xe9, 0xec, 0xff}}, {"Slate", color.NRGBA{0x26, 0x28, 0x2e, 0xff}},
		{"Navy", color.NRGBA{0x14, 0x1f, 0x3a, 0xff}}, {"Forest", color.NRGBA{0x15, 0x2e, 0x24, 0xff}},
		{"Chalkboard", color.NRGBA{0x2f, 0x3d, 0x35, 0xff}}, {"Charcoal", color.NRGBA{0x1b, 0x1b, 0x1e, 0xff}},
		{"Black", document.Black},
	}
)

// paste handles ⌘V / Ctrl+V: whatever was copied most recently wins — an
// image or text from another app, or ink copied inside dot! (shared across
// notes, split panes and windows). Ink always lands at the pointer.
func (a *App) paste() {
	if items, seq, ok := sharedInk.takeNewer(a.copiedInkSeq); ok {
		a.pasteInk(items, seq)
		return
	}
	sysNewer := clipboard.ChangeCount() != a.copyMark
	if !sysNewer {
		if items, seq := sharedInk.get(); len(items) > 0 {
			a.pasteInk(items, seq)
			return
		}
		if a.cv.HasClipboard() {
			a.cv.PasteAt()
			return
		}
	}
	if img := clipboard.Image(); img != nil {
		if err := a.cv.InsertImage(img); err != nil {
			a.notify("Couldn't paste image: " + err.Error())
		} else {
			a.notify("Image pasted · drag corners to resize · Crop in the bar")
		}
		return
	}
	if t := strings.TrimSpace(clipboard.Text()); t != "" {
		a.cv.InsertText(t)
		return
	}
	if items, seq := sharedInk.get(); len(items) > 0 {
		a.pasteInk(items, seq)
		return
	}
	if a.cv.HasClipboard() {
		a.cv.PasteAt()
		return
	}
	a.notify("Nothing to paste")
}

// clipboardImages: this system can take a picture on the clipboard.
var clipboardImages = runtime.GOOS == "darwin" || runtime.GOOS == "linux"

// exportSelection copies the selection as a picture, or saves it as a
// PNG (transparent background, 4× sharp) or SVG (vectors).
func (a *App) exportSelection(how string) {
	items := a.cv.SelectedItems()
	if len(items) == 0 {
		return
	}
	a.selExporting = false
	if how == "svg" {
		data, err := export.ItemsSVG(items)
		if err != nil {
			a.notify("Export failed: " + err.Error())
			return
		}
		a.exportBytes(a.baseName()+" selection.svg", data, "Saved the selection as SVG")
		return
	}
	data, err := export.ItemsPNG(items, 4)
	if err != nil {
		a.notify("Export failed: " + err.Error())
		return
	}
	if how == "copy" {
		if clipboard.SetImage(data) {
			a.notify("Copied as a picture: paste it into slides, docs or chats")
			return
		}
		a.notify("Couldn't copy a picture here, so saving it instead")
	}
	a.exportBytes(a.baseName()+" selection.png", data, "Saved the selection as PNG")
}

// insertPDFPages adds every page of a chosen PDF after the current page,
// ready to write on (one undo step).
func (a *App) insertPDFPages() {
	a.async(func() func() {
		rc, err := a.chooseFile("pdf")
		if err != nil {
			return a.pickFailed(err)
		}
		defer rc.Close()
		path := pickedPath(rc)
		if path == "" { // no file path (Android, a sandboxed picker): keep a copy
			data, err := io.ReadAll(rc)
			if err != nil {
				return func() { a.notify("Couldn't read PDF: " + err.Error()) }
			}
			path, err = a.keepPDF(pickedName(rc, "PDF "+time.Now().Format("2006-01-02 15.04.05")+".pdf"), data)
			if err != nil {
				return func() { a.notify("Couldn't keep PDF: " + err.Error()) }
			}
		}
		sizes, err := pdf.PageSizes(path)
		if err != nil {
			return func() { a.notify("Couldn't open PDF: " + err.Error()) }
		}
		return func() {
			a.insertPages(document.NewPDFDocument(path, sizes).Pages)
			a.notify(fmt.Sprintf("Added %d %s from %s", len(sizes), plural(len(sizes), "page"), filepath.Base(path)))
		}
	})
}

// insertImagePage adds a chosen picture as a new page after the current
// one: the page takes the picture's shape and the picture fills it
// (locked, so writing on it doesn't move it).
func (a *App) insertImagePage() {
	a.async(func() func() {
		rc, err := a.chooseFile("png", "jpg", "jpeg", "gif")
		if err != nil {
			return a.pickFailed(err)
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		if err != nil {
			return func() { a.notify("Couldn't read image: " + err.Error()) }
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width == 0 || cfg.Height == 0 {
			return func() { a.notify("That doesn't look like a picture") }
		}
		return func() {
			w := float32(document.PaperSizes[0].W) // A4 wide, or A4 long side for landscape pictures
			if cfg.Width > cfg.Height {
				w = document.PaperSizes[0].H
			}
			h := w * float32(cfg.Height) / float32(cfg.Width)
			p := document.NewPage(w, h, document.StylePlain, document.White)
			el := &document.RawElement{Name: "image", Inner: base64.StdEncoding.EncodeToString(data)}
			for k, v := range map[string]float32{"left": 0, "top": 0, "right": w, "bottom": h} {
				el.SetAttr(k, document.FormatNum(v))
			}
			p.TopLayer().Items = []document.Item{document.WithLock(el, true)}
			a.insertPages([]*document.Page{p})
			a.notify("Added the picture as a page")
		}
	})
}

// insertPages puts pages after the current page as one undo step, and
// shows the first of them.
func (a *App) insertPages(pages []*document.Page) {
	at := a.cv.Current() + 1
	var batch document.Batch
	for k, p := range pages {
		batch = append(batch, &document.InsertPage{Index: at + k, Page: p})
	}
	a.hist.Do(a.doc, batch)
	stats.Add("page.add", int64(len(pages)))
	a.cv.ScrollToPage(at)
}

// insertImageFile inserts pictures from the file picker. One picture lands
// in the middle of the view as before. On an unlimited canvas, several
// pictures picked at once are laid out top to bottom, edge to edge, as one
// strip (plan 53); on an ordinary page they are inserted one by one in
// the middle of the page, in the order picked.
func (a *App) insertImageFile() {
	a.async(func() func() {
		rcs, err := a.pickImageFiles("png", "jpg", "jpeg", "gif")
		if err != nil {
			return a.pickFailed(err)
		}
		var datas [][]byte
		var firstErr error
		for _, rc := range rcs {
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				firstErr = err
				continue
			}
			datas = append(datas, data)
		}
		if firstErr != nil && len(datas) == 0 {
			return func() { a.notify("Couldn't read image: " + firstErr.Error()) }
		}
		if len(datas) == 0 {
			return nil // cancelled
		}
		return func() {
			a.insertPictures(datas)
		}
	})
}

// insertPictures puts the picked pictures on the current page: one is
// inserted in the middle of the view; several on an unlimited canvas form
// one continuous top-to-bottom strip; several on an ordinary page go one
// by one in the middle of the page.
func (a *App) insertPictures(datas [][]byte) {
	cur := a.doc.Pages[a.cv.Current()]
	unlimited := cur.Infinite && !cur.Scroll
	if unlimited && len(datas) > 1 {
		if err := a.cv.InsertImageColumn(datas); err != nil {
			a.notify("Couldn't insert image: " + err.Error())
		}
		return
	}
	n := 0
	for _, data := range datas {
		if err := a.cv.InsertImage(data); err != nil {
			if n == 0 {
				a.notify("Couldn't insert image: " + err.Error())
			}
			continue
		}
		n++
	}
}

// newFromDefaults starts a notebook with the user's default page
// (Page setup → "Use this page for new notebooks"), or A4 lined white.
func newFromDefaults(s settings.Settings) *document.Document {
	d := document.New()
	if dp := s.DefaultPage; dp.W > 0 && dp.H > 0 {
		d.Pages[0] = document.NewPage(dp.W, dp.H, document.Style(dp.Style),
			color.NRGBA{dp.Color[0], dp.Color[1], dp.Color[2], dp.Color[3]})
		if dp.ImagePath != "" {
			bg := &d.Pages[0].Background
			bg.Type, bg.ImagePath, bg.Soften = "pixmap", dp.ImagePath, dp.Soften
		}
		if dp.Infinite {
			d.Pages[0].Width, d.Pages[0].Height, d.Pages[0].Infinite = document.InfiniteSize, document.InfiniteSize, true
		}
		if dp.Scroll {
			a4 := document.PaperSizes[0]
			d.Pages[0].Width, d.Pages[0].Height, d.Pages[0].Infinite, d.Pages[0].Scroll = a4.W, a4.H, true, true
		}
	}
	return d
}

// addRecent puts c at the front of the recent colours (max 10).
func (a *App) addRecent(c color.NRGBA) {
	c.A = 0xff
	out := []color.NRGBA{c}
	for _, r := range a.recentColors {
		if r != c && len(out) < len(a.recentClicks) {
			out = append(out, r)
		}
	}
	a.recentColors = out
}

// applyToolColor sets the colour for the active tool (highlighters keep
// their transparency); with the select tool it recolours the selection.
func (a *App) applyToolColor(c color.NRGBA, commit bool) {
	cv := a.cv
	switch cv.Tool {
	case canvas.Highlighter:
		c.A = 0x7f
		cv.HighlighterColor = c
	case canvas.Select:
		if commit {
			cv.RecolorSelection(c)
		}
	default:
		c.A = 0xff
		cv.PenColor = c
		if a.shapeSel() && commit { // and the shape just drawn
			cv.RecolorSelection(c)
		}
		if cv.Editing() { // recolour the text being typed
			f, b, i, sz, _ := cv.TextStyle()
			cv.SetTextStyle(f, b, i, sz, c)
		}
	}
	if commit {
		a.addRecent(c)
	}
}

// applyFill sets the fill for new shapes and the Fill tool, keeping the
// chosen opacity; with the Select tool it fills the selected shapes.
func (a *App) applyFill(c color.NRGBA, commit bool) {
	cv := a.cv
	if c != (color.NRGBA{}) {
		alpha := cv.FillColor.A
		if alpha == 0 {
			alpha = 0xff
		}
		c.A = alpha
	}
	if cv.Tool == canvas.Select {
		// Keep the selected shapes' own fill opacity.
		if st, ok := cv.SelectionStyle(); ok && st.Fill.A > 0 && c.A > 0 {
			c.A = st.Fill.A
		}
		if commit {
			cv.RefillSelection(c)
		}
	} else {
		cv.FillColor = c
		if a.shapeSel() && commit { // and the shape just drawn
			cv.RefillSelection(c)
		}
		if cv.Tool != canvas.Shape && cv.Tool != canvas.Fill {
			cv.SetTool(canvas.Fill)
		}
	}
	if commit && c.A > 0 {
		a.addRecent(c)
	}
}

// setPaperColor previews a paper colour live while the wheel is dragged
// and records one undo step when the drag ends.
func (a *App) setPaperColor(c color.NRGBA, commit bool) {
	if a.paperOld == nil {
		a.paperPages = a.scopePages()
		for _, p := range a.paperPages {
			a.paperOld = append(a.paperOld, p.Format())
		}
	}
	for _, p := range a.paperPages {
		p.Background.Color = c
		p.Touch()
	}
	// Keep ink readable on the new paper, live while the colour is dragged
	// too: a white pen on a paper that just turned light goes back to dark
	// (and a dark pen on dark paper to white). Without this the pen stayed
	// white after switching a dark paper back to a light colour.
	a.matchInkColor(c)
	// Plan 55: text being typed (an open text box, not yet a <text> item)
	// follows too, live while the wheel is dragged.
	a.cv.FlipEditingText(document.IsDark(c))
	if !commit {
		return
	}
	// Plan 55: the text already on the paper follows the same rule as the
	// pen — black text turns white on a dark paper, white text turns black on
	// a light paper. One undo step brings back both the paper and the text.
	cmd := &document.SetFormat{Pages: a.paperPages, Old: a.paperOld}
	for _, p := range a.paperPages {
		cmd.New = append(cmd.New, p.Format())
	}
	batch := document.Batch{cmd}
	for _, p := range a.paperPages {
		batch = append(batch, canvas.RecolorPageText(p)...)
	}
	a.hist.Do(a.doc, batch)
	a.paperOld, a.paperPages = nil, nil
}

// matchInkColor keeps the pen readable after the paper colour c was picked.
// Plan 55 (after Saber): in the dark theme the note is shown inverted, so
// the paper looks the opposite of its stored colour — a dark stored paper
// looks light. The pen must contrast with how the paper is shown, i.e. with
// the inverted colour, and only when the pen is on the same side of
// dark/light as the shown paper; a coloured pen (red, yellow, …) is left
// alone. The text being edited follows too.
func (a *App) matchInkColor(c color.NRGBA) {
	dark := document.IsDark(c)
	a.paperDark = dark
	if dark == document.IsDark(a.cv.PenColor) {
		col := penPalette[map[bool]int{true: 1, false: 0}[dark]]
		a.cv.PenColor = col
		a.cv.SetEditingColour(col)
	}
}

type App struct {
	w   *app.Window
	th  *material.Theme
	exp *explorer.Explorer

	doc  *document.Document
	hist *document.History
	in   *input.Provider
	cv   *canvas.Canvas
	cfg  settings.Settings

	// winSize / winDP are the window's size and px per dp, kept each frame
	// for overlays that handle pointer events before the canvas (plan 78).
	winSize image.Point
	winDP   float32

	opts         Options
	id           int64
	path         string
	winTitle     string
	results      chan func()
	toast        string
	toastUntil   time.Time
	widthNotice  widthNotice
	lastAutosave time.Time
	// viewBook holds the saved reading positions per notebook path (plan
	// 71); viewDirty marks changes to write out at the next settings save;
	// viewAt is the last time a position was taken from the canvas (1 s
	// throttle while scrolling).
	viewBook   settings.ViewBook
	viewDirty  bool
	viewAt     time.Time
	saving     bool          // a background save is running
	saveMu     sync.Mutex    // serialises notebook writes
	saveSeq    atomic.Uint64 // newest save sequence; stale saves skip writing
	loading    string        // name of a notebook being opened in the background
	lastFrame  atomic.Int64
	onHome     atomic.Bool                // Home is showing (for the folder watch)
	watch      atomic.Pointer[watchState] // what the folder watch looks at
	watchOnce  sync.Once
	homeShown  bool // Home / Analytics were showing last frame: free them on leaving
	statsShown bool
	boardShown bool
	// paperDark caches the current page's ground darkness (plan 72): updated
	// at matchInk/matchInkColor (the low-frequency spots), read by the
	// favourites' ink mapping so DarkGround() is never called per frame.
	paperDark bool
	copyMark     int64  // system clipboard change count when ink was last copied
	copiedInkSeq uint64 // shared ink clipboard sequence last seen by this App

	showPages, showSetup, showMenu, showStyle, showHelp bool
	pagesPin                                            bool      // pages panel kept open by the user (plan 57)
	setupPin                                            bool      // page-setup panel kept open by its pin (plan 57 follow-up)
	pagesAuto                                           bool      // pages panel opened by the hover zone (plan 57)
	pagesShownAt                                        time.Time // when the hover zone last saw the pointer
	setupShownAt                                        time.Time // when the right hover zone last saw the pointer (plan 61)
	allPages                                            bool
	focus                                               bool // hide everything but the page and dock; badges wait
	focusHint                                           focusHint
	pdfLast                                             pdfShown // what reportPDFs last saw of this side
	pdfSides                                            int      // how many sides it last reported
	home                                                bool     // the Home page (all notebooks) is showing
	homeUI                                              homeState
	statsUI                                             statsState
	boardUI                                             boardState    // the Leaderboard page
	settingsUI                                          settingsState // the Settings page
	moves                                               map[*widget.Clickable]move
	enter                                               enterFX           // the editor coming in (enterfx.go)
	leave                                               leaveFX           // and going (leavefx.go)
	popFX                                               map[any]*popState // dialogs and panels easing in and out (popfx.go)
	savedAt                                             time.Time         // the last save, for the dot that pulses (statusfx.go)
	focusV                                              float32           // how much focus mode's corner buttons show
	focusT, splitAt                                     time.Time         // and when the split view opened
	pageDrag                                            pageDrag          // a page thumbnail being dragged (pagedrag.go)
	panelDrag                                           panelDrag         // the style panel and action bar dragged off their place (paneldrag.go)
	slides                                              map[any]slide
	signCancel                                          context.CancelFunc // set while waiting for a Google sign-in
	pops                                                []stats.Badge      // badges sliding in, oldest first
	useTag                                              struct{}           // sees every click in the window (see watchUse)
	levelUI                                             levelState
	recapCheck                                          time.Time // when due recaps were last looked for
	popAt                                               time.Time // when the first of pops came in
	exportUI                                            exportState
	pngUI                                               pngExportState
	homeLogo                                            widget.Clickable
	pointerAt                                           image.Point          // last pointer position in the window
	hoverSeen                                           map[string]time.Time // corner -> last time the pointer was near
	tourUI                                              tourState

	// Colour picking.
	penPicker, paperPicker         *colorPicker
	showPenPicker, showPaperPicker bool
	recentColors                   []color.NRGBA
	recentClicks                   [10]widget.Clickable
	customPen, customPaper         widget.Clickable
	paperPresetBtns                [len(paperPresets)]widget.Clickable
	paperOld                       []document.PageFormat
	unlimitedBtn                   widget.Clickable
	scrollBtn                      widget.Clickable
	scrollDivCk                    widget.Bool    // "A4 dividers" toggle (scroll pages)
	autoBlanked                    *document.Page // the last page an auto blank was added after
	paperPages                     []*document.Page

	tools [9]widget.Clickable
	// The arrow button is the Select tool too, dragging a box instead of
	// a lasso: arrowSel says it, not the lasso, was picked.
	arrowBtn widget.Clickable
	arrowSel bool
	// What the V-key lasso toggle restores: the tool (and arrow flag) from
	// just before the lasso was entered (plan 14).
	lassoBefore      canvas.Tool
	lassoBeforeArrow bool
	// lassoAuto is set while the lasso was entered by a draw-and-hold snap
	// (plan 33): tapping empty space then goes back to lassoBefore, instead
	// of staying in the lasso.
	lassoAuto bool
	// Styling the selection, and the hand-drawn look for new shapes.
	selW, selRound, selOpacity             widget.Float
	selSketchB, sketchB                    widget.Bool
	selGroup                               widget.Clickable
	selFront, selBack                      widget.Clickable
	boxUI                                  boxEdit      // the selection's size, place and shape
	shapeRound                             widget.Float // corner roundness, Shape tool
	barOpacity                             widget.Float
	dropper, selLock, unlockAll, unlockOne widget.Clickable
	zoomBtn                                widget.Clickable
	linkUI                                 linkState
	graphUI                                graphState   // Insert › Graph (graphdlg.go)
	instBar                                instBarState // the ruler · set square · protractor button (instbar.go)
	barUI                                  barState     // Customise tool bar (custombar.go)
	morph                                  dockMorph    // the tool bar melting into a circle while you write (dockmorph.go)
	findUI                                 findState
	liveUI                                 liveState    // working on the notebook with others
	liveCopy                               bool         // the notebook is someone else's, from a session: not saved by itself
	paletteUI                              paletteState // search everything (⌘P)
	keysUI                                 keysState
	selLink                                widget.Clickable
	favBtns, favDel                        [maxFavs]widget.Clickable
	favAdd                                 widget.Clickable
	favRowW                                int // px, for the tour to find the colour button
	stickerUI                              stickerState
	templates                              []*template
	stickersBtn, selSticker                widget.Clickable
	selExport, selExportBack               widget.Clickable
	selCopyPNG, selPNG, selSVG             widget.Clickable
	selExporting                           bool // the selection bar shows its export choices
	// Split view: pane is a second app on the right of this window; this
	// side (or isPane, the right one) has the keyboard unless keysOff.
	pane                                                             *App
	isPane, keysOff                                                  bool
	paneActive                                                       bool    // the right side was clicked last
	splitFrac                                                        float32 // the left side's share of the width
	splitDrag                                                        bool
	splitHover                                                       bool             // the pointer is over the middle bar
	swapBtn                                                          widget.Clickable // the ⇄ on the middle bar
	splitBtn                                                         widget.Clickable
	closeSide                                                        widget.Clickable    // closes this side of a split view
	wantClose                                                        bool                // close this side (the keyboard)
	shot                                                             sideShot            // what this side drew last (split.go)
	gone                                                             *goneSide           // a closed side breaking apart over this one
	inSplit                                                          bool                // this app is one side of a split view
	promote                                                          *App                // the other side, taking over the window
	lastDock                                                         image.Rectangle     // where the toolbar was last frame
	actionsW                                                         int                 // px width of the top-right buttons
	zoomCtl                                                          [6]widget.Clickable // back, forward, new line, less, more, close
	menuBtn, undoBtn, redoBtn, pagesBtn, setupBtn, helpBtn, styleBtn widget.Clickable
	backdrop                                                         widget.Clickable
	menuItems                                                        [16]widget.Clickable
	menuList                                                         widget.List      // the ☰ menu: scrolls when it is taller than the window
	cornersBtn                                                       widget.Clickable // a tablet's show / hide for the corner buttons
	quickState                                                                        // a tablet's floating pen / shape bar (quickbar.go)
	saveFolderBtn, revealFolderBtn                                   widget.Clickable
	menuSettings                                                     widget.Clickable
	checkUpdBtn, autoUpdBtn, getUpdBtn                               widget.Clickable // updates, in the menu
	selCrop, cropDone, cropCancel                                    widget.Clickable
	selComfort                                                       widget.Clickable // plan 76: image eye-comfort veil
	comfortStrengthF                                                 widget.Float // plan 76: veil strength 0–1 (Page setup)
	panelFont, fmtFont                                               fontDrop
	boldBtn, italicBtn, fmtBold, fmtItalic, fmtSmaller, fmtBigger    widget.Clickable
	fmtList, fmtTask                                                 widget.Clickable // the text's lists
	tblAddRow, tblAddCol, tblDelRow, tblDelCol, tblHeader            widget.Clickable // a selected table's bar
	fmtColors                                                        [6]widget.Clickable
	recent                                                           [8]widget.Clickable
	colors                                                           [16]widget.Clickable
	penStyles                                                        [9]widget.Clickable
	shapeKinds                                                       [11]widget.Clickable
	lineStyles                                                       [4]widget.Clickable
	fillNone, customFill                                             widget.Clickable
	fillColors                                                       [16]widget.Clickable
	fillOpacity                                                      widget.Float
	fillPicker                                                       *colorPicker
	showFillPicker                                                   bool
	laserColors                                                      [6]widget.Clickable
	laserCustom                                                      widget.Clickable
	laserPicker                                                      *colorPicker
	laserWidth                                                       widget.Float
	laserGlow                                                        widget.Float
	laserTrail                                                       [3]widget.Clickable
	laserTrailSet                                                    int // the held trail preset, -1 when none matches
	showLaserPicker                                                  bool
	eraseModes                                                       [2]widget.Clickable
	textSizeBtns                                                     [6]widget.Clickable
	penW, hiW, erW, sensF, smoothF                                   widget.Float
	penDotSizeF                                                      widget.Float
	penDotGlowB                                                      widget.Bool
	taperB, snapB, hlSnapB                                           widget.Bool
	autoFeedB                                                        widget.Bool  // plan 49: auto paper feed switch
	feedZoneF                                                        widget.Float // plan 67 rev: the 0–50% bottom-zone slider
	toolbarOpacityF                                                  widget.Float // plan 72: the tool bar capsule opacity, 0.2–1
	erRevertB                                                        widget.Bool  // plan 69: auto cancel (switch back) after erasing
	selCleanInk                                                      widget.Clickable
	selDelete, selDup, selCopy, selCut                               widget.Clickable
	selFloat                                                         widget.Clickable // plan 78: pin the rectangle as a floating window
	pip                                                              pipWin           // plan 78: the floating window
	selColors                                                        [8]widget.Clickable
	selectAll                                                        widget.Clickable
	zoomIn, zoomOut, fit                                             widget.Clickable
	zoomPct                                                          widget.Clickable
	zoomPctAt                                                        time.Time // the last click on the zoom % (double-click: 400ms)
	pagePrev, pageNext, addPage                                      widget.Clickable
	pageUp, pageDown, pageDup, pageDel                               widget.Clickable
	paperStyles                                                      [5]widget.Clickable
	paperSizes                                                       [5]widget.Clickable
	orient                                                           [2]widget.Clickable
	scope                                                            [2]widget.Clickable
	customApply                                                      widget.Clickable
	closePages, closeSetup, setDefault, resetDefault                 widget.Clickable
	pinPages, pinSetup                                               widget.Clickable
	bgImageBtn, bgRemoveBtn                                          widget.Clickable
	softenF                                                          widget.Float
	softenDragging                                                   bool
	pdfMarginF                                                       widget.Float
	pdfMarginDragging                                                bool
	customW, customH                                                 widget.Editor
	thumbs, setupList, styleList                                     widget.List
	thumbClicks                                                      []widget.Clickable
	thumbAt                                                          []int // plan 50: page-pt pointer tags on each thumbnail
}

// Options connect a window to the rest of the app.
type Options struct {
	// NewWindow opens another dot! window (with path, or empty).
	NewWindow func(path string)
}

var windowSeq atomic.Int64

// Run drives one window until it closes. path may be empty. Each window
// has its own document, undo history and tools.
func Run(w *app.Window, path string, opts Options) error {
	th := material.NewTheme()
	th.Shaper = canvas.Shaper() // includes the text-tool fonts (Sans, Serif, Mono)
	th.Palette = material.Palette{Fg: cText, Bg: cSurface, ContrastBg: cAccent, ContrastFg: cWhite}
	a := newApp(w, th, explorer.NewExplorer(w), input.NewProvider(), opts)
	in := a.in
	menu := newMenuWindow(w.Invalidate)
	liveWindows.add(w)
	defer liveWindows.remove(w)
	// Once per run; the backup goes in the notebook folder. A signed-in
	// account has stats of its own.
	signedIn, _ := account.Current()
	stats.OpenAs(a.cfg.Dir(), signedIn.User.ID)
	account.Start() // background sync every 2 hours, only when signed in and the stats changed
	account.OnSignedOut = func() {
		a.async(func() func() {
			return func() {
				a.accountChanged()
				a.notify("Signed out: please sign in again")
			}
		})
	}
	applyTheme(a.cfg.Theme == "light", th)

	if path != "" {
		// Show the window at once; big notebooks load in the background.
		if _, err := os.Stat(path); os.IsNotExist(err) {
			a.path = path // a new notebook at this path
		} else {
			a.openAsync(path, nil)
		}
	} else if last := a.lastNotebook(); a.id == 1 && a.cfg.OpenLast && last != "" {
		a.openAsync(last, nil) // the first window
	} else {
		a.home = true // start on Home: all your notebooks
		a.scanNotes()
	}

	// The idle watcher keeps this app; after a swap or a closed left side
	// another one has the window, so frames are clocked here.
	idle := a
	go idle.releaseMemoryWhenIdle()
	var frames frameFX // two in turn: the theme cross-fades (themefx.go)
	for {
		if a.promote != nil { // the left side was closed, or the sides swapped
			next := a.promote
			a.promote = nil // or swapping back would hand the window straight back
			a = next
		}
		ev := w.Event()
		a.exp.ListenEvents(ev)
		switch e := ev.(type) {
		case app.ConfigEvent:
			menu.focused(e.Config.Focused)
		case app.DestroyEvent:
			menu.closed()
			canvas.UsePDFs(a.w, nil) // its PDFs' memory can go
			a.saveSettings()
			stats.Flush()
			account.FinalSync(3 * time.Second) // send the last stats, if online
			return e.Err
		case app.ViewEvent:
			in.Attach(e)
		case *app.ClosingEvent:
			stats.Flush()
			// Never lose work: save synchronously on close.
			for _, x := range []*App{a, a.pane} {
				if x != nil && x.liveCopy { // someone else's, from a session: kept as one's own
					path := x.keptPath()
					x.liveCopy = false
					x.saveNow(path)
				} else if x != nil && x.doc.Dirty {
					x.saveNow(x.savePath())
				}
				if x != nil && x.liveUI.s != nil {
					x.liveUI.s.Leave() // the others carry on
				}
			}
		case app.FrameEvent:
			idle.lastFrame.Store(time.Now().UnixNano())
			t0 := time.Now()
			gtx := app.NewContext(frames.next(), e)
			a.drainResults()
			if a.pane != nil {
				a.pane.drainResults()
			}
			m := op.Record(gtx.Ops)
			menu.run(gtx, a)
			menu.layout(scaled(gtx, float32(uiScale)/100), a, menuBarShown(a))
			menu.note(gtx, a)
			call := m.Stop()
			call.Add(gtx.Ops)
			frames.finish(gtx, call)
			t1 := time.Now()
			e.Frame(gtx.Ops)
			if os.Getenv("DOT_DEBUG") != "" {
				fmt.Fprintf(os.Stderr, "frame layout=%v gpu=%v\n", t1.Sub(t0).Round(time.Microsecond), time.Since(t1).Round(time.Microsecond))
			}
		}
	}
}

// lastNotebook is the last one open that's still there.
func (a *App) lastNotebook() string {
	for _, p := range a.cfg.Recent {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	return ""
}

// newApp sets up a window's app: its notebook, canvas and settings. A
// split view's right side is a second one sharing the window.
func newApp(w *app.Window, th *material.Theme, exp *explorer.Explorer, in *input.Provider, opts Options) *App {
	hist := &document.History{Limit: 1000}
	cfg := settings.Load()
	initKeymap(cfg.Keys)
	doc := newFromDefaults(cfg)
	a := &App{
		w: w, th: th, exp: exp, doc: doc, hist: hist, in: in,
		cv:           canvas.New(doc, hist, in, th),
		cfg:          cfg,
		results:      make(chan func(), 8),
		lastAutosave: time.Now(),
		penPicker:    newColorPicker(),
		fillPicker:   newColorPicker(),
		paperPicker:  newColorPicker(),
		laserPicker:  newColorPicker(),
		viewBook:     settings.LoadViews(),
	}
	a.thumbs.Axis, a.setupList.Axis, a.styleList.Axis = layout.Vertical, layout.Vertical, layout.Vertical
	for _, e := range []*widget.Editor{&a.customW, &a.customH} {
		e.SingleLine, e.Filter = true, "0123456789."
	}
	a.customW.SetText("210")
	a.customH.SetText("297")
	a.applySettings()
	motionOff, a.homeUI.byName = cfg.NoMotion, cfg.SortByName
	accentName = cfg.Accent
	setUIScale(cfg.UIScale)
	a.opts, a.id = opts, windowSeq.Add(1)
	in.SetWake(w.Invalidate) // trackpad gestures arrive outside Gio's event loop
	a.cv.Wake = w.Invalidate // PDF pages finish rendering in the background
	a.cv.SetPointerImage = app.SetCrosshairImage
	a.cv.OnScrollPastEnd, a.cv.OnAddPage = a.addPageAtEnd, a.addPageAtEnd
	a.cv.OnUndo, a.cv.OnRedo = a.undo, a.redo
	a.cv.OnSnapped = a.onSnappedToLasso
	a.cv.OnLassoCleared = a.onLassoCleared
	a.cv.OnLassoBlankTap = a.onLassoBlankTap
	a.cv.OnPipRect = a.onPipRect // plan 78: a Shift-dragged rectangle was released
	a.cv.TakePipPointer = a.takePipPointer
	a.cv.OnOpenLink = a.openWebLink
	return a
}

// langOf maps a saved Language setting to i18n.Lang: "en" is English,
// anything else (including the old, empty default) is 中文.
func langOf(s string) string {
	if s == "en" {
		return "en"
	}
	return "zh"
}

func (a *App) applySettings() {
	s, cv := a.cfg, a.cv
	nrgba := func(v [4]uint8) color.NRGBA { return color.NRGBA{v[0], v[1], v[2], v[3]} }
	cv.PenColor, cv.PenWidth, cv.PenStyle = nrgba(s.PenColor), s.PenWidth, ink.Style(s.PenStyle)
	if int(cv.PenStyle) >= len(ink.StyleNames) {
		cv.PenStyle = ink.Fountain
	}
	cv.Ink = ink.Config{Sensitivity: s.Sensitivity, Smoothing: s.Smoothing, Taper: s.Taper}
	cv.SnapShapes, cv.PenCrosshair = s.SnapShapes, s.PenCrosshair
	cv.AutoPaperFeed = s.AutoPaperFeed
	cv.AutoFeedZone = min(max(s.AutoFeedZone, 0), 0.5)
	cv.PenDotSize, cv.PenDotGlow = s.PenDotSize, !s.NoPenDotGlow
	cv.HighlighterColor, cv.HighlighterWidth = nrgba(s.HighlighterColor), s.HighlighterWidth
	cv.HighlightSnap = s.HighlightSnap
	cv.EraserRadius, cv.EraserMode = s.EraserRadius, canvas.EraserMode(s.EraserMode)
	cv.ShapeKind, cv.TextSize = ink.Shape(s.ShapeKind), s.TextSize
	if s.TextFont != "" {
		cv.TextFont = s.TextFont
	}
	cv.TextBold, cv.TextItalic = s.TextBold, s.TextItalic
	cv.LineStyle, cv.FillColor = s.LineStyle, nrgba(s.FillColor)
	// Plan 57: the pages panel auto-hides now; a saved ShowPages=true means
	// the user wants it pinned open.
	a.pagesPin, a.showPages = s.ShowPages, s.ShowPages
	a.setupPin, a.showSetup = s.ShowSetup, s.ShowSetup
	cv.ShowDividers = !s.HideScrollDividers
	cv.EraserRevert = !s.NoEraserRevert
	cv.Sketch, cv.ShapeCorner = s.Sketch, max(0, min(1, s.ShapeCorner))
	// Laser look (plan 16); zero values fall back to the defaults in canvas.
	cv.LaserColor = nrgba(s.LaserColor)
	cv.LaserWidth = s.LaserWidth
	cv.LaserGlow = s.LaserGlow
	cv.LaserHold = time.Duration(s.LaserHoldMS) * time.Millisecond
	cv.LaserFade = time.Duration(s.LaserFadeMS) * time.Millisecond
	// The style panel's remembered size and place (plan 17).
	a.panelDrag.styleW, a.panelDrag.styleH = s.StylePanelW, s.StylePanelH
	a.panelDrag.style = f32.Pt(float32(s.StylePanelX), float32(s.StylePanelY))
	i18n.Lang = langOf(s.Language)
	a.recentColors = a.recentColors[:0]
	for _, c := range s.RecentColors {
		a.recentColors = append(a.recentColors, nrgba(c))
	}
	// Plan 72: toolbar capsule opacity slider and the bar's top position.
	a.toolbarOpacityF.Value = (float32(s.ToolbarOpacityPct()) - 20) / 80
	a.morph.center = s.DockCenterFrac()
	// Plan 76: the eye-comfort veil's colour and strength.
	a.applyComfort()
	a.comfortStrengthF.Value = s.ComfortStrengthFrac()
}

// applyComfort pushes the settings' eye-comfort veil colour and strength
// onto the canvas (plan 76).
func (a *App) applyComfort() {
	cc := settings.ComfortColorRGBA(a.cfg.ComfortColorName())
	a.cv.ComfortColor = color.NRGBA{cc[0], cc[1], cc[2], 0xff}
	a.cv.ComfortStrength = a.cfg.ComfortStrengthFrac()
}

func (a *App) collectSettings() settings.Settings {
	s, cv := a.cfg, a.cv
	s.NoMotion, s.Accent, s.UIScale = motionOff, accentName, uiScale
	s.ToolbarOpacity = a.cfg.ToolbarOpacityPct()
	s.DockCenter = a.centerFrac()
	// Plan 76: the eye-comfort veil (strength only; the colour is always
	// cream — the cold grey choice is gone, user 22 Dec).
	s.ComfortStrength = a.cfg.ComfortStrengthFrac()
	if uiScale == defaultUIScale {
		s.UIScale = 0
	}
	s.Theme = themeName(lightTheme) // app-wide: another window may have changed it
	arr := func(c color.NRGBA) [4]uint8 { return [4]uint8{c.R, c.G, c.B, c.A} }
	s.PenColor, s.PenWidth, s.PenStyle = arr(cv.PenColor), cv.PenWidth, int(cv.PenStyle)
	s.Sensitivity, s.Smoothing, s.Taper, s.SnapShapes = cv.Ink.Sensitivity, cv.Ink.Smoothing, cv.Ink.Taper, cv.SnapShapes
	s.AutoPaperFeed = cv.AutoPaperFeed
	s.AutoFeedZone = min(max(cv.AutoFeedZone, 0), 0.5)
	s.HighlighterColor, s.HighlighterWidth = arr(cv.HighlighterColor), cv.HighlighterWidth
	s.HighlightSnap, s.PenCrosshair = cv.HighlightSnap, cv.PenCrosshair
	s.PenDotSize, s.NoPenDotGlow = cv.PenDotSize, !cv.PenDotGlow
	s.EraserRadius, s.EraserMode = cv.EraserRadius, int(cv.EraserMode)
	s.ShapeKind, s.TextSize, s.ShowPages = int(cv.ShapeKind), cv.TextSize, a.pagesPin
	s.ShowSetup = a.setupPin
	s.HideScrollDividers = !cv.ShowDividers
	s.NoEraserRevert = !cv.EraserRevert
	s.TextFont, s.TextBold, s.TextItalic = cv.TextFont, cv.TextBold, cv.TextItalic
	s.LineStyle, s.FillColor = cv.LineStyle, arr(cv.FillColor)
	s.Sketch, s.ShapeCorner = cv.Sketch, cv.ShapeCorner
	s.LaserColor, s.LaserWidth, s.LaserGlow = arr(cv.LaserColor), cv.LaserWidth, cv.LaserGlow
	s.LaserHoldMS, s.LaserFadeMS = int(cv.LaserHold/time.Millisecond), int(cv.LaserFade/time.Millisecond)
	s.StylePanelW, s.StylePanelH = a.panelDrag.styleW, a.panelDrag.styleH
	s.StylePanelX, s.StylePanelY = int(a.panelDrag.style.X), int(a.panelDrag.style.Y)
	s.Language = i18n.Lang
	s.Keys = keyChanges()
	s.RecentColors = s.RecentColors[:0]
	for _, c := range a.recentColors {
		s.RecentColors = append(s.RecentColors, arr(c))
	}
	return s
}

// saveSettings writes the collected settings and, with the same save, any
// pending reading positions (plan 71).
func (a *App) saveSettings() {
	a.flushViews()
	settings.Save(a.collectSettings())
}

func (a *App) notify(msg string) {
	a.toast, a.toastUntil = i18n.T(msg), time.Now().Add(toastFor)
}

func (a *App) setDocument(d *document.Document, path string) {
	a.recordView() // plan 71: remember where the old notebook was being read
	a.graphUI.on = false
	a.resetExport()
	a.dropFind()
	a.dropPip() // plan 78: the floating window belongs to the old notebook
	a.doc, a.path = d, path
	a.liveCopy = false
	a.autoBlanked = nil
	a.hist = &document.History{Limit: 1000}
	a.cv.History = a.hist
	a.cv.SetDocument(d)
	a.restoreView(path) // plan 71: back to where this notebook was last left
	// Match the ink to the paper, as on dark Xournal++ notebooks.
	a.matchInk(d.Pages[0])
	if path != "" {
		a.cfg.AddRecent(path)
		a.saveSettings()
	}
	a.lastAutosave = time.Now()
}

// recordView takes the canvas's reading position now and, throttled to
// one per second, files it under the open notebook's path (plan 71). A
// notebook with no path yet (untitled, or someone else's live copy) is
// not recorded. The book is written out with the next settings save.
func (a *App) recordView() {
	if a.path == "" || a.liveCopy || a.doc == nil {
		return
	}
	if a.viewBook.ByKey == nil { // apps built without newApp (tests): start an empty book
		a.viewBook.ByKey = map[string]settings.ViewState{}
	}
	page, x, y, zoom, ok := a.cv.ViewSnapshot()
	if !ok {
		return
	}
	a.viewBook.Touch(a.path, settings.ViewState{Page: page, X: x, Y: y, Zoom: zoom})
	a.viewAt = time.Now()
	a.viewDirty = true
}

// tickView records the position at most once a second while the view is
// moving (plan 71). Called each frame from the notebook's layout; the
// dirty flag is flushed by flushViews at the regular settings save.
func (a *App) tickView(now time.Time) {
	if a.path == "" || a.liveCopy {
		return
	}
	if now.Sub(a.viewAt) < time.Second {
		return
	}
	a.recordView()
}

// flushViews writes views.json if positions changed since the last write
// (plan 71). Called with the other settings saves and whenever the app
// leaves the notebook view.
func (a *App) flushViews() {
	if !a.viewDirty {
		return
	}
	a.viewDirty = false
	_ = settings.SaveViews(a.viewBook)
}

// restoreView queues the saved reading position of path on the canvas
// (plan 71): the canvas applies it on its first measured frame. No saved
// position (a new notebook, a renamed file) leaves the canvas at the top.
func (a *App) restoreView(path string) {
	if path == "" || a.liveCopy {
		return
	}
	if v, ok := a.viewBook.ByKey[path]; ok && v.Page >= 0 && v.Zoom > 0 {
		a.cv.SetPendingView(v.Page, v.X, v.Y, v.Zoom)
	}
}

// matchInk switches the pen to a light colour if p is dark to write on,
// or a dark one if it's light.
func (a *App) matchInk(p *document.Page) {
	dark := p.DarkGround()
	a.paperDark = dark // plan 72: cache for the favourites' ink mapping
	if dark == document.IsDark(a.cv.PenColor) {
		a.cv.PenColor = penPalette[map[bool]int{true: 1, false: 0}[dark]]
	}
}

func (a *App) openPath(path string) error {
	if strings.EqualFold(filepath.Ext(path), ".pdf") {
		a.openPDF(path)
		return nil
	}
	d, err := document.OpenFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return err
		}
		return fmt.Errorf("open %s: %w", path, err)
	}
	a.setDocument(d, path)
	a.notify("Opened " + filepath.Base(path))
	return nil
}

// openAsync loads a notebook off the UI thread (large files take a
// moment to parse) and shows it when ready. The open notebook is saved
// in the background first.
func (a *App) openAsync(path string, then func()) {
	if strings.EqualFold(filepath.Ext(path), ".pdf") {
		a.openPDF(path)
		return
	}
	a.recordView() // plan 71: remember the notebook being left
	a.flushViews()
	a.saveBehind()
	a.loading = filepath.Base(path)
	a.async(func() func() {
		d, err := document.OpenFile(path)
		return func() {
			a.loading = ""
			if err != nil {
				a.notify("Couldn't open " + filepath.Base(path) + ": " + err.Error())
				return
			}
			a.setDocument(d, path)
			a.home = false
			a.notify("Opened " + filepath.Base(path))
			if then != nil {
				then()
			}
		}
	})
}

// saveBehind writes the current notebook in the background if it has
// unsaved changes (before switching to another one).
func (a *App) saveBehind() {
	if !a.doc.Dirty || isEmpty(a.doc) || a.liveCopy {
		return
	}
	path, snap := a.savePath(), a.doc.Snapshot()
	seq := a.saveSeq.Add(1)
	a.cfg.AddRecent(path)
	go func() {
		if data, err := encodeDoc(snap, path); err == nil {
			os.MkdirAll(filepath.Dir(path), 0o755)
			a.writeNotebook(path, data, seq)
		}
	}()
}

// releaseMemoryWhenIdle hands freed memory back to the system once the
// window has been idle for a while (after heavy work such as zooming out
// over a long notebook), instead of keeping it reserved.
func (a *App) releaseMemoryWhenIdle() {
	released := true
	for range time.Tick(5 * time.Second) {
		idle := time.Since(time.Unix(0, a.lastFrame.Load()))
		switch {
		case idle < 8*time.Second:
			released = false
		case !released:
			debug.FreeOSMemory()
			released = true
		}
	}
}

// async runs slow work (native dialogs, disk I/O) off the UI goroutine and
// applies its result on the next frame.
// redraw asks for a frame (from any goroutine). Off screen, as in
// snapshot tests, there's no window to ask.
func (a *App) redraw() {
	if a.w != nil {
		a.w.Invalidate()
	}
}

func (a *App) async(work func() func()) {
	go func() {
		a.results <- work()
		a.redraw()
	}()
}

func (a *App) drainResults() {
	for {
		select {
		case f := <-a.results:
			if f != nil {
				f()
			}
		default:
			return
		}
	}
}

func (a *App) updateTitle() {
	if a.isPane || a.w == nil { // the window's title belongs to the left side
		return
	}
	name := a.baseName()
	if a.home {
		name = "Home"
	}
	if t := name + " — xynote" + titleSuffix(); t != a.winTitle {
		a.winTitle = t
		a.w.Option(app.Title(t))
	}
}

// ---- file actions ----

func (a *App) newNotebook() {
	if a.doc.Dirty {
		a.saveNow(a.savePath())
	}
	a.setDocument(newFromDefaults(a.cfg), "")
	stats.Count("notebook.new")
	a.notify("New notebook")
}

func (a *App) doOpen() {
	a.async(func() func() {
		rc, err := a.chooseFile("dott", "ink", "xopp", "xoj", "pdf")
		if err != nil {
			return a.pickFailed(err)
		}
		defer rc.Close()
		name := pickedPath(rc)
		if name == "" && touchUI { // Android: no path, so open a copy kept with the notebooks
			if n := pickedName(rc, ""); n != "" {
				data, err := io.ReadAll(rc)
				if err != nil {
					return func() { a.notify("Couldn't read " + n + ": " + err.Error()) }
				}
				keep := a.keepCopy
				if strings.EqualFold(filepath.Ext(n), ".pdf") {
					keep = a.keepPDF
				}
				if name, err = keep(n, data); err != nil {
					return func() { a.notify("Couldn't keep " + n + ": " + err.Error()) }
				}
			}
		}
		if name != "" {
			if strings.EqualFold(filepath.Ext(name), ".pdf") {
				return func() { a.openPDF(name) }
			}
			d, err := document.OpenFile(name)
			if err != nil {
				return func() { a.notify("Couldn't open: " + err.Error()) }
			}
			return func() {
				if a.doc.Dirty {
					a.saveNow(a.savePath())
				}
				a.setDocument(d, name)
				a.home = false
				a.notify("Opened " + filepath.Base(name))
			}
		}
		d, err := document.Load(rc)
		if err != nil {
			return func() { a.notify("Couldn't open: " + err.Error()) }
		}
		path := ""
		if f, ok := rc.(interface{ Name() string }); ok {
			path = f.Name()
		}
		return func() {
			if a.doc.Dirty {
				a.saveNow(a.savePath())
			}
			d.ResolvePDFs(path)
			a.setDocument(d, path)
			a.notify("Opened " + filepath.Base(path))
		}
	})
}

// chooseBackgroundImage puts a picture behind the page(s). A copy is kept
// in the save folder (.backgrounds) so the notebook never loses it.
func (a *App) chooseBackgroundImage() {
	a.async(func() func() {
		rc, err := a.chooseFile("png", "jpg", "jpeg", "gif")
		if err != nil {
			return a.pickFailed(err)
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		if err != nil {
			return func() { a.notify("Couldn't read image: " + err.Error()) }
		}
		name := "image.png"
		if f, ok := rc.(interface{ Name() string }); ok {
			name = filepath.Base(f.Name())
		}
		dir := filepath.Join(a.cfg.Dir(), ".backgrounds")
		os.MkdirAll(dir, 0o755)
		path := filepath.Join(dir, time.Now().Format("20060102-150405-")+name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return func() { a.notify("Couldn't keep image: " + err.Error()) }
		}
		if _, err := canvas.LoadBackgroundImage(path); err != nil {
			os.Remove(path)
			return func() { a.notify("That image format isn't supported (use PNG, JPEG or GIF)") }
		}
		return func() {
			a.applyFormat(func(f *document.PageFormat) {
				f.Background.Type, f.Background.ImagePath = "pixmap", path
				if f.Background.Soften == 0 {
					f.Background.Soften = 0.2
				}
			})
			a.notify("Background image set · use Soften to make writing easier to read")
		}
	})
}

// chooseSaveFolder lets the user pick where notebooks are saved.
func (a *App) chooseSaveFolder() { a.chooseSaveFolderThen(nil) }

// chooseSaveFolderThen asks for the notebook folder (Finder / Explorer)
// and runs then once one is picked (not if the dialog is cancelled).
func (a *App) chooseSaveFolderThen(then func()) {
	a.async(func() func() {
		dir, err := a.exp.ChooseFolder()
		if err != nil || dir == "" {
			return nil
		}
		return func() {
			if then != nil {
				defer then()
			}
			a.cfg.SaveDir = dir
			a.homeUI.dir = "" // show the new folder from its top
			a.saveSettings()
			stats.SetBackupDir(dir)
			a.notify("New notebooks save to " + shortPath(dir))
			if a.home {
				a.scanNotes() // show the new folder's notebooks
			}
		}
	})
}

// revealSaveFolder opens the save folder in Finder / Explorer.
func (a *App) revealSaveFolder() {
	dir := a.cfg.Dir()
	os.MkdirAll(dir, 0o755)
	openExternal(dir)
}

// openWebLink opens a link from a notebook. Notebooks can come from
// anyone, so only web and email links open (not files or other apps).
func (a *App) openWebLink(link string) {
	l := strings.ToLower(link)
	if strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "mailto:") {
		openExternal(link)
		return
	}
	a.notify("Only web and email links can be opened")
}

// openExternal opens a folder or web link with the system's default app.
func openExternal(target string) {
	if openOnAndroid(target) {
		return
	}
	switch runtime.GOOS {
	case "windows":
		if strings.HasPrefix(target, "http") {
			exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Start()
		} else {
			exec.Command("explorer", target).Start()
		}
	case "darwin":
		exec.Command("open", target).Start()
	default:
		exec.Command("xdg-open", target).Start()
	}
}

// shortPath shows a path with ~ for the home folder.
func shortPath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

func (a *App) newWindow(path string) {
	if a.opts.NewWindow != nil {
		a.opts.NewWindow(path)
	}
}

// choosePDF asks for a PDF to annotate.
func (a *App) choosePDF() {
	a.async(func() func() {
		rc, err := a.chooseFile("pdf")
		if err != nil {
			return a.pickFailed(err)
		}
		defer rc.Close()
		path := pickedPath(rc)
		if path == "" { // no file path (Android, a sandboxed picker): keep a copy
			data, err := io.ReadAll(rc)
			if err != nil {
				return func() { a.notify("Couldn't read PDF: " + err.Error()) }
			}
			path, err = a.keepPDF(pickedName(rc, "PDF "+time.Now().Format("2006-01-02 15.04.05")+".pdf"), data)
			if err != nil {
				return func() { a.notify("Couldn't keep PDF: " + err.Error()) }
			}
		}
		return func() { a.openPDF(path) }
	})
}

// openPDF starts annotating a PDF. Annotations live in a notebook next to
// your other notebooks (in the save folder, <name>.dott or .xopp) that points at the
// PDF; opening the same PDF again resumes it.
func (a *App) openPDF(path string) {
	if touchUI {
		a.openPDFTouch(path)
		return
	}
	if a.doc.Dirty {
		a.saveNow(a.savePath())
	}
	stem := filepath.Join(a.cfg.Dir(), strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	notes := stem + a.newExt()
	for _, ext := range []string{".dott", ".ink", ".xopp"} {
		d, err := document.OpenFile(stem + ext)
		if err != nil || len(d.Pages) == 0 || d.Pages[0].Background.Type != "pdf" {
			continue
		}
		// A .dott holds its own copy of the PDF; match by name or content.
		if p := d.Pages[0].Background.PDFPath; pdfMatches(p, path) {
			a.setDocument(d, stem+ext)
			a.home = false
			a.notify("Continuing your notes on " + filepath.Base(path))
			return
		}
	}
	// Never overwrite an unrelated notebook that happens to share the name.
	for i := 2; ; i++ {
		if _, err := os.Stat(notes); err != nil {
			break
		}
		notes = fmt.Sprintf("%s %d%s", stem, i, a.newExt())
	}
	a.notify("Opening " + filepath.Base(path) + "…")
	a.async(func() func() {
		sizes, err := pdf.PageSizes(path)
		if err != nil {
			return func() { a.notify("Couldn't open PDF: " + err.Error()) }
		}
		keep, err := a.keepPDFCopy(path)
		if err != nil {
			return func() { a.notify("Couldn't keep PDF: " + err.Error()) }
		}
		return func() {
			a.setDocument(document.NewPDFDocument(keep, sizes), notes)
			stats.Count("pdf.open")
			a.home = false
			a.doSave(false, true) // create the notebook in the save folder right away
			a.notify(fmt.Sprintf("%s · %d pages · write anywhere, then %s to export", filepath.Base(path), len(sizes), keyLabel(actExport)))
		}
	})
}

// pdfMatches reports whether a notebook's PDF background is the same PDF as
// path: by name (including dot!'s "-name" copies), or by content when a
// different same-named PDF already occupied .pdfs/.
func pdfMatches(backgroundPath, path string) bool {
	if backgroundPath == path || filepath.Base(backgroundPath) == filepath.Base(path) || strings.HasSuffix(backgroundPath, "-"+filepath.Base(path)) {
		return true
	}
	a, err1 := os.ReadFile(backgroundPath)
	b, err2 := os.ReadFile(path)
	return err1 == nil && err2 == nil && bytes.Equal(a, b)
}

// keepPDFCopy puts a copy of the PDF in the notebook folder's hidden .pdfs/
// directory, so a .xopp's relative link still works when you move the folder.
// A PDF already kept there (e.g. from the Android picker) is reused as-is.
func (a *App) keepPDFCopy(path string) (string, error) {
	pdfsDir := filepath.Join(a.cfg.Dir(), ".pdfs")
	if filepath.Dir(path) == pdfsDir {
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return keepCopyIn(pdfsDir, filepath.Base(path), data)
}

// savePath is where Save writes: the open file, or an autosave location
// in the save folder for untitled notebooks.
func (a *App) savePath() string {
	if a.path != "" {
		return a.path
	}
	// Unique per window, so two untitled windows never share a file.
	// Plan 79: the timestamp leads the name (no "Notebook " prefix).
	return filepath.Join(a.cfg.Dir(), fmt.Sprintf("%s-%d%s", time.Now().Format("2006-01-02 15.04.05"), a.id, a.newExt()))
}

// encodeFor serialises the notebook in the format path's extension asks
// for: .dott (self-contained, with a preview) or .xopp (Xournal++).
func (a *App) encodeFor(path string) ([]byte, error) { return encodeDoc(a.doc, path) }

// encodeDoc serialises d; safe to run on a background goroutine with a
// Snapshot.
func encodeDoc(d *document.Document, path string) ([]byte, error) {
	var buf bytes.Buffer
	if !document.IsDott(path) {
		err := document.SaveAt(&buf, d, path)
		return buf.Bytes(), err
	}
	var preview []byte
	if img, err := export.Thumbnail(d.Pages[0], 300, 420); err == nil {
		var pb bytes.Buffer
		if png.Encode(&pb, img) == nil {
			preview = pb.Bytes()
		}
	}
	err := document.SaveDott(&buf, d, preview)
	return buf.Bytes(), err
}

// newExt is the file type for new notebooks: ".dott" or ".xopp".
func (a *App) newExt() string {
	if a.cfg.NewFormat == "xopp" {
		return ".xopp"
	}
	return ".dott"
}

// saveNow saves synchronously (used on close and before switching files).
func (a *App) saveNow(path string) {
	if a.liveCopy { // someone else's, from a session: kept as one's own copy
		path = a.keptPath()
		a.liveCopy = false
	}
	seq := a.saveSeq.Add(1)
	data, err := a.encodeFor(path)
	if err == nil {
		os.MkdirAll(filepath.Dir(path), 0o755)
		err = a.writeNotebook(path, data, seq)
	}
	a.saved(path, err, "")
}

func (a *App) doSave(as bool, quiet bool) {
	a.lastAutosave = time.Now()
	if a.liveCopy && !as {
		if quiet {
			return
		}
		as = true // someone else's notebook: where to keep a copy?
	}
	if !as {
		if a.saving {
			return // one save at a time; the next autosave catches up
		}
		path := a.savePath()
		snap := a.doc.Snapshot() // cheap; encoding happens off the UI thread
		seq := a.saveSeq.Add(1)
		a.saving = true
		msg := "Saved"
		if quiet {
			msg = ""
		}
		if a.path == "" {
			msg = "Saved to " + shortPath(a.cfg.Dir())
		}
		doc := a.doc
		a.async(func() func() {
			data, err := encodeDoc(snap, path)
			if err == nil {
				os.MkdirAll(filepath.Dir(path), 0o755)
				err = a.writeNotebook(path, data, seq)
			}
			return func() {
				a.saving = false
				if a.doc != doc || a.saveSeq.Load() != seq { // switched notebooks or superseded by a newer save
					return
				}
				a.savedUpTo(path, err, msg, snap.Edits)
			}
		})
		return
	}
	// Save as: prepare both formats; the chosen file name's extension
	// decides which one is written.
	ext := filepath.Ext(a.path)
	if ext == "" || strings.EqualFold(ext, ".ink") {
		ext = a.newExt()
	}
	inkData, err1 := a.encodeFor("x.dott")
	xoppData, err2 := a.encodeFor("x.xopp")
	if err1 != nil || err2 != nil {
		a.notify("Save failed")
		return
	}
	a.async(func() func() {
		wc, err := a.exp.CreateFile(a.baseName() + ext)
		if err != nil {
			return a.pickFailed(err)
		}
		data := xoppData
		if f, ok := wc.(interface{ Name() string }); ok && document.IsDott(f.Name()) || !ok && ext == ".dott" {
			data = inkData
		}
		_, err = io.Copy(wc, bytes.NewReader(data))
		if cerr := wc.Close(); err == nil {
			err = cerr
		}
		p := pickedPath(wc)
		if p == "" {
			if _, ok := wc.(interface{ Name() string }); ok { // Android: saved where the user chose; this notebook stays where it was
				return func() {
					if err != nil {
						a.notify("Save failed: " + err.Error())
					} else {
						a.notify("Saved a copy · " + pickedName(wc, ""))
					}
				}
			}
			p = a.path
		}
		return func() { a.saved(p, err, "Saved") }
	})
}

func (a *App) saved(path string, err error, msg string) {
	a.savedUpTo(path, err, msg, a.doc.Edits)
}

// savedUpTo marks the notebook saved, unless it was edited after the
// snapshot that was written (then it stays dirty for the next autosave).
func (a *App) savedUpTo(path string, err error, msg string, edits uint64) {
	if err != nil {
		a.notify("Save failed: " + err.Error())
		return
	}
	a.path = path
	a.liveCopy = false // saved as one's own now
	a.doc.Dirty = a.doc.Edits != edits
	a.cfg.AddRecent(path)
	a.savedAt = time.Now() // the dot by the menu pulses
	if msg != "" {
		a.notify(msg + " · " + filepath.Base(path))
	}
}

func (a *App) baseName() string {
	if a.path == "" && a.liveCopy && a.liveUI.title != "" {
		return a.liveUI.title
	}
	if a.path == "" {
		return "Untitled"
	}
	return strings.TrimSuffix(filepath.Base(a.path), filepath.Ext(a.path))
}

func (a *App) exportPNG() {
	a.openPNGExport()
}

func (a *App) exportBytes(name string, data []byte, msg string) {
	a.async(func() func() {
		wc, err := a.exp.CreateFile(name)
		if err != nil {
			return a.pickFailed(err)
		}
		_, err = wc.Write(data)
		if cerr := wc.Close(); err == nil {
			err = cerr
		}
		return func() {
			if err != nil {
				a.notify("Export failed: " + err.Error())
			} else {
				stats.Count("export")
				a.notify(msg)
			}
		}
	})
}

func (a *App) writeNotebook(path string, data []byte, seq uint64) error {
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	if a.saveSeq.Load() != seq {
		return nil
	}
	return writeAtomic(path, data)
}

// writeAtomic writes via a unique temp file + rename so a crash or
// concurrent save never leaves a half-written notebook.
func writeAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Chmod(0o644); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// ---- page actions ----

// collapseToCurrentPage deletes every page but the current one, as one
// undoable batch (plan 46: an unlimited canvas / long scroll is one page).
// It returns the batch; the caller applies it with a Hist.Do together with
// its own command.
func (a *App) collapseToCurrentPage() document.Batch {
	cur := a.cv.Current()
	var b document.Batch
	for i := len(a.doc.Pages) - 1; i >= 0; i-- { // highest first: indices stay valid
		if i != cur {
			b = append(b, &document.DeletePage{Index: i})
		}
	}
	return b
}

// pageHasInk reports whether page p has any visible item on it (hidden
// layers and paper decorations don't count). Plan 52: a page with ink may
// not be swapped between an unlimited canvas and a finite page.
func pageHasInk(p *document.Page) bool {
	_, ok := p.ContentBounds()
	return ok
}

// docHasInk reports whether any page of the notebook has ink on it.
func (a *App) docHasInk() bool {
	for _, p := range a.doc.Pages {
		if pageHasInk(p) {
			return true
		}
	}
	return false
}

// refuseLayoutSwitch is the gate for the two lossy layout switches (plan
// 52): a page with ink can't become an unlimited canvas, and an unlimited
// page with ink can't become a finite paper size. It notifies and returns
// true when the switch must be refused.
func (a *App) refuseLayoutSwitch(toUnlimited bool) bool {
	cur := a.doc.Pages[a.cv.Current()]
	blocked := false
	if toUnlimited {
		blocked = a.docHasInk()
	} else {
		blocked = cur.Infinite && pageHasInk(cur)
	}
	if blocked {
		a.notify("Cannot switch layouts: the page has content")
	}
	return blocked
}

func (a *App) scopePages() []*document.Page {
	if a.allPages {
		return a.doc.Pages
	}
	return []*document.Page{a.doc.Pages[a.cv.Current()]}
}

func (a *App) applyFormat(mut func(f *document.PageFormat)) {
	a.applyFormatOn(a.scopePages(), mut)
}

func (a *App) applyFormatOn(pages []*document.Page, mut func(f *document.PageFormat)) {
	cmd := &document.SetFormat{}
	var moves document.Batch
	for _, p := range pages {
		old := p.Format()
		nf := old
		mut(&nf)
		// Picking a paper size for an unlimited page turns it into a finite
		// page fitted around what's drawn on it. Plan 52: only when the page
		// is empty — setSize / custom size already refuse a page with ink.
		if old.Infinite && nf.Infinite && (nf.W != old.W || nf.H != old.H) && !pageHasInk(p) {
			nf.Infinite = false
			nf.Scroll = false
			if b, ok := p.ContentBounds(); ok {
				moves = append(moves, shiftItems(p, f32.Pt(36, 36).Sub(b.Min))...)
			}
		}
		cmd.Pages, cmd.Old, cmd.New = append(cmd.Pages, p), append(cmd.Old, old), append(cmd.New, nf)
	}
	a.hist.Do(a.doc, append(document.Batch{cmd}, moves...))
}

// applyPDFMargin widens the Note margin on every PDF page of the document
// in one undo step (plan 85): the margin belongs to the whole imported PDF,
// not just the page currently shown, so it ignores the This page/All pages
// scope switch. Non-PDF pages are left untouched.
func (a *App) applyPDFMargin(v float32) {
	var pdfs []*document.Page
	for _, p := range a.doc.Pages {
		if p.Background.Type == "pdf" {
			pdfs = append(pdfs, p)
		}
	}
	if len(pdfs) == 0 {
		return
	}
	a.applyFormatOn(pdfs, func(f *document.PageFormat) {
		if f.Background.Type == "pdf" {
			pdfW := f.W / (1 + f.Background.PDFMargin)
			f.Background.PDFMargin = v
			f.W = pdfW * (1 + v)
		}
	})
}

// makeUnlimited turns the current page into an unlimited canvas, with
// what's on it in the middle, and shows that spot. An unlimited canvas is
// one page only (plan 46): every other page of the notebook is dropped in
// the same undoable step.
func (a *App) makeUnlimited() {
	cur := a.doc.Pages[a.cv.Current()]
	if cur.Infinite && !cur.Scroll {
		return // already an unlimited canvas
	}
	if a.refuseLayoutSwitch(true) { // plan 52: a page with ink stays as it is
		return
	}
	if cur.Background.Type == "pdf" { // a PDF page keeps its size
		a.notify("PDF pages keep their size")
		return
	}
	cmd := &document.SetFormat{}
	var moves document.Batch
	old := cur.Format()
	nf := old
	const s = document.InfiniteSize
	nf.W, nf.H, nf.Infinite, nf.Scroll = s, s, true, false
	moves = append(moves, shiftItems(cur, f32.Pt((s-old.W)/2, (s-old.H)/2))...)
	cmd.Pages, cmd.Old, cmd.New = append(cmd.Pages, cur), append(cmd.Old, old), append(cmd.New, nf)
	deletes := a.collapseToCurrentPage()
	a.hist.Do(a.doc, append(append(document.Batch{cmd}, deletes...), moves...))
	if p := a.doc.Pages[0]; p.Infinite {
		a.cv.CentreOn(p, f32.Pt(p.Width/2, p.Height/2-200))
	}
}

// scrollPaper is the default paper colour of a scroll page: the warm
// Cream that is easy on the eyes, the same swatch as the paper palette.
var scrollPaper = color.NRGBA{0xf8, 0xf3, 0xe6, 0xff}

// makeScroll turns the pages in scope into continuous vertical scrolls
// ("long scroll"): a fixed A4 width, growing downwards only, with a bold
// A4 divider line every A4 height. The paper colour becomes the warm
// Cream when it was plain white. Content stays where it is.
func (a *App) makeScroll() {
	cur := a.doc.Pages[a.cv.Current()]
	if cur.Scroll {
		return // already a long scroll
	}
	if a.refuseLayoutSwitch(true) { // plan 52: same gate as makeUnlimited
		return
	}
	if cur.Background.Type == "pdf" { // a PDF page keeps its size
		a.notify("PDF pages keep their size")
		return
	}
	cmd := &document.SetFormat{}
	old := cur.Format()
	nf := old
	a4 := document.PaperSizes[0]
	nf.W = a4.W // the sheet's width is fixed at A4
	if nf.H < a4.H || !old.Infinite {
		nf.H = a4.H
	}
	nf.Infinite, nf.Scroll = true, true
	if nf.Background.Type == "solid" {
		if nf.Background.Color == document.White {
			nf.Background.Color = scrollPaper
		}
		if nf.Background.Style == document.StylePlain {
			nf.Background.Style = document.StyleRuled
		}
	}
	cmd.Pages, cmd.Old, cmd.New = append(cmd.Pages, cur), append(cmd.Old, old), append(cmd.New, nf)
	deletes := a.collapseToCurrentPage() // plan 46: a long scroll is one page
	a.hist.Do(a.doc, append(document.Batch{cmd}, deletes...))
	if p := a.doc.Pages[0]; p.Scroll {
		a.cv.CentreOn(p, f32.Pt(p.Width/2, 250))
	}
}

// shiftItems moves everything on p by d (one Splice per item).
func shiftItems(p *document.Page, d f32.Point) document.Batch {
	var b document.Batch
	m := f32.AffineId().Offset(d)
	for _, l := range p.Layers {
		for _, it := range l.Items {
			b = append(b, &document.Splice{Page: p, Layer: l, Old: it, New: []document.Item{document.Transformed(it, m, 1)}})
		}
	}
	return b
}

func (a *App) setSize(w, h float32) {
	if a.refuseLayoutSwitch(false) { // plan 52: an unlimited canvas with ink keeps its size
		return
	}
	a.applyFormat(func(f *document.PageFormat) {
		if f.W > f.H { // keep landscape pages landscape
			f.W, f.H = max(w, h), min(w, h)
		} else {
			f.W, f.H = min(w, h), max(w, h)
		}
	})
}

func (a *App) insertPage(p *document.Page) {
	i := a.cv.Current() + 1
	a.hist.Do(a.doc, &document.InsertPage{Index: i, Page: p})
	stats.Count("page.add")
	a.cv.ScrollToPage(i)
}

func (a *App) newPageLikeCurrent() *document.Page {
	cur := a.doc.Pages[a.cv.Current()]
	p := document.NewPage(cur.Width, cur.Height, cur.Background.StyleOr(document.StylePlain), cur.Background.Color)
	if cur.Scroll { // a fresh scroll page: A4 width, starting one A4 tall
		a4 := document.PaperSizes[0]
		p.Width, p.Height, p.Infinite, p.Scroll = a4.W, a4.H, true, true
	} else if cur.Infinite { // a fresh unlimited canvas, not one as grown as this
		p.Width, p.Height, p.Infinite = document.InfiniteSize, document.InfiniteSize, true
	}
	return p
}

// newPageLike returns a blank page of the same kind as last (the page at
// the end of the document), for the silent auto-append.
func newPageLike(last *document.Page) *document.Page {
	p := document.NewPage(last.Width, last.Height, last.Background.StyleOr(document.StylePlain), last.Background.Color)
	if last.Scroll {
		a4 := document.PaperSizes[0]
		p.Width, p.Height, p.Infinite, p.Scroll = a4.W, a4.H, true, true
	} else if last.Infinite {
		p.Width, p.Height, p.Infinite = document.InfiniteSize, document.InfiniteSize, true
	}
	if last.Background.Type == "pixmap" {
		p.Background = last.Background
	}
	return p
}

// onDark reports whether the current page is dark to write on.
func (a *App) onDark() bool {
	return a.doc.Pages[min(a.cv.Current(), len(a.doc.Pages)-1)].DarkGround()
}

func (a *App) undo() {
	a.cv.ClearSelection()
	dark, before := a.onDark(), a.cv.ItemsNow()
	if !a.hist.Undo(a.doc) {
		a.notify("Nothing to undo")
	} else {
		a.cv.FlashChanges(before) // light up what it changed
	}
	if a.onDark() != dark { // the paper changed: so does the pen
		a.matchInk(a.doc.Pages[min(a.cv.Current(), len(a.doc.Pages)-1)])
	}
}

func (a *App) redo() {
	a.cv.ClearSelection()
	dark, before := a.onDark(), a.cv.ItemsNow()
	if !a.hist.Redo(a.doc) {
		a.notify("Nothing to redo")
	} else {
		a.cv.FlashChanges(before) // light up what it changed
	}
	if a.onDark() != dark { // the paper changed: so does the pen
		a.matchInk(a.doc.Pages[min(a.cv.Current(), len(a.doc.Pages)-1)])
	}
}

// ---- frame ----

func (a *App) layout(gtx C) {
	canvas.NoMotion = motionOff // Settings can change it any time
	plainDock = a.cfg.PlainToolbar
	a.winSize, a.winDP = gtx.Constraints.Max, float32(gtx.Metric.PxPerDp)
	a.pageChanges()
	// Each window has its own material theme: keep it on the app's theme.
	a.th.Palette.Fg, a.th.Palette.Bg = cText, cSurface
	a.handleKeys(gtx)
	a.handleClicks(gtx)
	a.liveFrame(gtx) // others' edits in, ours out
	a.ensureTrailingBlank()
	a.updateTitle()
	a.tickView(gtx.Now) // plan 71: keep the reading position fresh (1 s throttle)

	// Autosave: notebooks are never more than ~20 s behind (someone
	// else's, from a live session, only once saved as one's own).
	if a.doc.Dirty && !a.liveCopy {
		if due := a.lastAutosave.Add(a.autosaveEvery()); gtx.Now.After(due) {
			a.doSave(false, true)
		} else {
			gtx.Execute(op.InvalidateCmd{At: due})
		}
	}

	// Notices come in over everything (writing too).
	a.queueBadges(gtx.Now)
	a.checkRecaps(gtx)
	a.maybeCheckUpdate(gtx)
	defer a.notices(gtx)
	defer a.watchUse(gtx)
	if a.home {
		if a.enter.seen && !a.enter.home && a.loading == "" { // just left the notebook
			a.captureEditor(gtx)
		}
		switch { // the page beside the sidebar
		case a.boardUI.on:
			a.boardClicks(gtx)
		case a.statsUI.on:
			a.statsClicks(gtx)
		case a.settingsUI.on:
			a.settingsClicks(gtx)
		}
		a.homeClicks(gtx)
		a.liveHomeClicks(gtx) // Create room, Join room
		a.handleClicks(gtx)   // menu items
		a.updateTitle()
		a.homeView(gtx)
		a.joinDialog(gtx)
		a.leaving(gtx) // the notebook shrinking back into Home
		a.startHomeTour()
		if a.tourUI.on && a.tourUI.home {
			drainBlocker(gtx)
			block(gtx, image.Rectangle{Max: gtx.Constraints.Max}, 0) // only the tour card takes clicks
			a.tour(gtx)
		}
		a.shortcutsSheet(gtx)
		a.barPanel(gtx)
		a.palette(gtx)
		a.enter.home, a.enter.seen = true, true
		return
	}
	if a.loading != "" {
		paint.Fill(gtx.Ops, canvas.DeskColor)
		at(gtx, layout.Center, layout.Inset{}, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return spinner(gtx, gtx.Dp(34), cAccent) }),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 14}.Layout(gtx, func(gtx C) D { return a.text(gtx, "Opening "+a.loading+"…", cMuted, 15) })
				}),
			)
		})
		return
	}
	if k, fresh, ok := a.entering(gtx); ok {
		defer a.enterCover(gtx, k)
		paint.Fill(gtx.Ops, canvas.DeskColor)
		defer op.Affine(enterTransform(gtx, k, fresh)).Push(gtx.Ops).Pop()
	}
	a.startTour()
	if a.settingsUI.over {
		a.settingsClicks(gtx)
	}
	// The page gets the whole window; every control floats on top.
	drainBlocker(gtx)
	a.trackPointer(gtx)
	paint.Fill(gtx.Ops, canvas.DeskColor)
	a.canvasArea(gtx)
	// A pass-through layer over everything sees where the pointer is
	// (to reveal corner controls) without taking clicks from anything.
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.pointerAt)
	area.Pop()
	pass.Pop()
	{
		full := gtx.Constraints.Max // the menu unfolds from the ☰ button
		a.pop(gtx, &a.showMenu, popOpen(&a.showMenu), popFrom(f32.Pt(float32(gtx.Dp(30)), float32(full.Y-gtx.Dp(40)))), a.menu)
	}
	a.settingsOver(gtx)
	a.shortcutsSheet(gtx)
	if a.tourUI.on && !a.tourUI.home {
		a.tour(gtx)
	}
	a.exportDialog(gtx)
	a.pngExportDialog(gtx)
	a.linkDialog(gtx)
	a.graphDialog(gtx)
	a.barPanel(gtx)
	a.palette(gtx)
}

func (a *App) trackPointer(gtx C) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &a.pointerAt, Kinds: pointer.Move | pointer.Drag | pointer.Enter | pointer.Leave})
		if !ok {
			return
		}
		if e, ok := ev.(pointer.Event); ok {
			if e.Kind == pointer.Leave {
				a.pointerAt = image.Pt(-1, -1)
			} else {
				a.pointerAt = image.Pt(int(e.Position.X), int(e.Position.Y))
			}
		}
	}
}

// hoverNear reports whether the pointer is in r, or was within the last
// moment (so controls don't flicker as you move onto them).
func (a *App) hoverNear(gtx C, key string, r image.Rectangle) bool {
	if a.hoverSeen == nil {
		a.hoverSeen = map[string]time.Time{}
	}
	if a.pointerAt.In(r) {
		a.hoverSeen[key] = gtx.Now
		return true
	}
	const linger = 700 * time.Millisecond
	if until := a.hoverSeen[key].Add(linger); gtx.Now.Before(until) {
		gtx.Execute(op.InvalidateCmd{At: until})
		return true
	}
	return false
}

// ensureTrailingBlank silently adds a blank page after the last page once
// that page has something on it, so there is always a fresh page waiting
// below. Unlike addPageAtEnd it does not scroll to the new page or show
// a notice: the view and the current page stay exactly where they were.
//
// It adds at most one page per page it saw written (autoBlanked), so
// undoing the auto-added page does not immediately re-add it. A free
// unlimited canvas grows in every direction instead, so it is skipped.
func (a *App) ensureTrailingBlank() {
	if a.home || a.loading != "" || len(a.doc.Pages) == 0 {
		return
	}
	last := a.doc.Pages[len(a.doc.Pages)-1]
	if last == a.autoBlanked { // already put a blank page after this one
		return
	}
	if last.Infinite || last.Scroll { // plan 56: unlimited pages grow instead of trailing blanks
		return
	}
	// A preset paper's decoration (its Paper layer) is not something the
	// writer put on the page: counting it would add a blank page every
	// frame on a preset notebook, each one carrying the same decoration.
	hasUser := false
	for _, l := range last.Layers {
		if l.IsPaper() {
			continue
		}
		if len(l.Items) > 0 {
			hasUser = true
			break
		}
	}
	if !hasUser {
		return
	}
	// A runaway guard: a notebook never needs this many trailing pages,
	// and stopping here keeps any unforeseen loop from growing forever.
	if len(a.doc.Pages) >= maxAutoPages {
		return
	}
	a.autoBlanked = last
	p := newPageLike(last)
	a.hist.Do(a.doc, &document.InsertPage{Index: len(a.doc.Pages), Page: p})
	a.cv.PagesChanged() // pages may be looked up before the canvas lays out again
}

// maxAutoPages is the most pages a notebook may reach through the silent
// trailing-page add before it stops adding more.
const maxAutoPages = 500

// addPageAtEnd adds a page after the last one (the + under it, or
// scrolling past the end). Plan 56: an unlimited canvas can add pages too
// (the plan-46 one-page rule was lifted); a new page there is another
// unlimited canvas (see newPageLike).
func (a *App) addPageAtEnd() {
	p := newPageLike(a.doc.Pages[len(a.doc.Pages)-1])
	i := len(a.doc.Pages)
	a.hist.Do(a.doc, &document.InsertPage{Index: i, Page: p})
	stats.Count("page.add")
	a.cv.ScrollToPage(i)
	a.notify(fmt.Sprintf("Page %d added", i+1))
}

// typing reports whether a text field has focus, so single-letter
// shortcuts must not fire.
func (a *App) typing(gtx C) bool {
	return a.cv.Editing() || a.boxUI.typing(gtx) || gtx.Source.Focused(&a.customW) || gtx.Source.Focused(&a.customH) ||
		gtx.Source.Focused(&a.penPicker.hex) || gtx.Source.Focused(&a.paperPicker.hex) ||
		gtx.Source.Focused(&a.fillPicker.hex) || gtx.Source.Focused(&a.homeUI.search) ||
		gtx.Source.Focused(&a.homeUI.renameEd) || gtx.Source.Focused(&a.homeUI.folderName) || gtx.Source.Focused(&a.homeUI.tagEdit.ed) || gtx.Source.Focused(&a.exportUI.from) ||
		gtx.Source.Focused(&a.exportUI.to) || gtx.Source.Focused(&a.linkUI.field) || a.graphTyping(gtx) ||
		gtx.Source.Focused(&a.exportUI.header) || gtx.Source.Focused(&a.statsUI.confirmEd) ||
		a.findUI.on && gtx.Source.Focused(&a.findUI.field) || a.paletteUI.on || a.searchingShortcuts(gtx) || a.liveTyping(gtx)
}

func (a *App) handleKeys(gtx C) {
	if a.keysOff { // in split view the other side has the keyboard
		return
	}
	if a.keysUI.recording != "" { // the shortcuts sheet is taking the next key
		return
	}
	sc := key.ModShortcut
	var filters []event.Filter
	typing := a.typing(gtx)
	for _, f := range keyFilters(typing) { // the shortcuts people can change
		filters = append(filters, f)
	}
	// Fixed keys (see fixedKeys).
	filters = append(filters,
		key.Filter{Required: sc, Optional: key.ModShift, Name: "="},
		key.Filter{Required: sc, Optional: key.ModShift, Name: "+"},
		key.Filter{Required: sc, Name: "-"},
		key.Filter{Required: sc, Name: "0"},
		key.Filter{Required: sc, Optional: key.ModShift, Name: "G"}, // find: next / previous
		key.Filter{Name: key.NameEscape},
		key.Filter{Name: key.NamePageDown},
		key.Filter{Name: key.NamePageUp},
		key.Filter{Name: key.NameSpace},
	)
	for n := '1'; n <= '8'; n++ {
		filters = append(filters, key.Filter{Name: key.Name(string(n))})
	}
	if a.paletteUI.on { // ↑ ↓ pick a result while its box has the keyboard
		filters = append(filters, key.Filter{Name: key.NameUpArrow}, key.Filter{Name: key.NameDownArrow})
	}
	// Key events go to whoever asks first, and this runs before the text
	// fields lay out: leave editing keys to a focused field.
	if !typing {
		if a.home {
			for _, n := range []key.Name{key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow} {
				filters = append(filters, key.Filter{Name: n})
			}
		}
		filters = append(filters,
			key.Filter{Required: sc, Name: "A"},
			key.Filter{Required: sc, Name: "C"},
			key.Filter{Required: sc, Name: "X"},
			key.Filter{Required: sc, Name: "V"},
			key.Filter{Required: sc, Name: key.NameRightArrow},
			key.Filter{Required: sc, Name: key.NameDownArrow},
			key.Filter{Required: sc, Name: key.NameLeftArrow},
			key.Filter{Required: sc, Name: key.NameUpArrow},
			key.Filter{Name: key.NameReturn}, // Return submits a field
			key.Filter{Name: key.NameEnter},
			key.Filter{Name: key.NameDeleteBackward},
			key.Filter{Name: key.NameDeleteForward},
		)
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok {
			continue
		}
		stats.Active(gtx.Now) // shortcuts are use too
		if debugKeys {
			fmt.Fprintf(os.Stderr, "key %q mods=%v state=%v tool=%d\n", e.Name, e.Modifiers, e.State, a.cv.Tool)
		}
		if e.Name == key.NameSpace {
			a.cv.SpacePan = e.State == key.Press && !a.typing(gtx)
			continue
		}
		if e.State != key.Press {
			continue
		}
		cmd := e.Modifiers.Contain(sc)
		shift := e.Modifiers.Contain(key.ModShift)
		act, _ := actionFor(binding{e.Modifiers & keyMods, e.Name}, a.home)
		// The search palette is modal: it takes every key.
		if a.paletteUI.on {
			a.paletteKey(gtx, e, act)
			continue
		}
		// The export dialog is modal: Return exports, Esc closes.
		if a.exportUI.on && !a.home {
			switch e.Name {
			case key.NameReturn, key.NameEnter:
				a.saveExport()
			case key.NameEscape:
				a.cancelExport()
			}
			continue
		}
		if a.graphUI.on && !a.home {
			if e.Name == key.NameEscape {
				a.graphUI.on = false
			}
			continue
		}
		if a.pngUI.on && !a.home {
			switch e.Name {
			case key.NameReturn, key.NameEnter:
				a.savePNGExport()
			case key.NameEscape:
				a.cancelPNGExport()
			}
			continue
		}
		// The shortcuts sheet: Esc closes it (on Home too).
		if a.showHelp && e.Name == key.NameEscape {
			if s := &a.keysUI.search; s.Text() != "" && a.keysUI.recording == "" {
				s.SetText("") // first Esc clears the search
			} else {
				a.closeShortcuts()
			}
			continue
		}
		// Settings over the notebook: the notebook's keys wait.
		if a.settingsUI.over && !a.home {
			switch {
			case e.Name == key.NameEscape, act == actSettings:
				a.settingsUI.over = false
			case act == actTheme, act == actHelp, act == actSave, act == actPalette:
				a.runAction(gtx, act)
			}
			continue
		}
		// The tour: Return for next, Esc to skip; other keys still work.
		if a.tourUI.on && a.home == a.tourUI.home && !cmd && !a.typing(gtx) {
			switch e.Name {
			case key.NameReturn, key.NameEnter:
				a.tourNext()
				continue
			case key.NameEscape:
				a.endTour()
				continue
			}
		}
		// The find bar: Esc closes it, ⌘G / ⇧⌘G step through the matches.
		if a.findUI.on && !a.home {
			if e.Name == key.NameEscape {
				a.closeFind(gtx)
				continue
			}
			if cmd && e.Name == "G" {
				a.cv.FindNext(map[bool]int{false: 1, true: -1}[shift])
				continue
			}
		}
		// The live panel: Esc closes it.
		if a.liveUI.on && !a.home && e.Name == key.NameEscape {
			a.toggleLive(gtx)
			continue
		}
		// While typing, only shortcuts with ⌘ (Ctrl) act: plain keys are text.
		if act != "" && !cmd && a.typing(gtx) {
			act = ""
		}
		if a.home && a.tourUI.on && a.tourUI.home {
			continue // Home's tour: finish or skip it first
		}
		if a.home { // Home: only app-level shortcuts
			switch {
			case a.homeApp(act), a.homeKey(e):
			case e.Name == key.NameEscape && a.home && a.homePage() == "notebooks" && a.showAccountIntro():
				a.doneAccountIntro()
			case e.Name == key.NameEscape && a.homePage() == "notebooks" && a.showSearchIntro():
				a.doneSearchIntro()
			case e.Name == key.NameEscape && a.homeUI.noteMenu.path != "":
				a.homeUI.noteMenu.path = ""
			case e.Name == key.NameEscape && a.homeUI.tagEdit.path != "":
				a.homeUI.tagEdit = tagEdit{}
			case e.Name == key.NameEscape && a.homeUI.avatarMenu:
				a.homeUI.avatarMenu = false
			case e.Name == key.NameEscape && a.boardUI.on:
				a.boardUI.on = false
			case e.Name == key.NameEscape && a.statsUI.on:
				a.closeStatsLayer()
			case e.Name == key.NameEscape && (a.settingsUI.on || a.homeUI.gallery):
				a.leavePages()
			case e.Name == key.NameEscape && a.homeUI.confirmDelete != nil:
				a.homeUI.confirmDelete = nil
			case e.Name == key.NameEscape && a.homeUI.renaming != nil:
				a.homeUI.renaming = nil
			case e.Name == key.NameEscape && (a.homeUI.search.Text() != "" || gtx.Focused(&a.homeUI.search)):
				a.homeUI.search.SetText("")
				gtx.Execute(key.FocusCmd{})
			case e.Name == key.NameEscape && !(a.path == "" && isEmpty(a.doc)):
				a.leaveHome()
			}
			continue
		}
		if a.cv.Cropping() && (e.Name == key.NameEscape || e.Name == key.NameReturn || e.Name == key.NameEnter) {
			if e.Name == key.NameEscape {
				a.cv.CancelCrop()
			} else {
				a.cv.ApplyCrop()
			}
			continue
		}
		if e.Name == key.NameEscape && a.cv.Editing() {
			a.cv.FinishText()
			continue
		}
		if act != "" {
			a.runAction(gtx, act)
			continue
		}
		if !cmd && a.typing(gtx) {
			continue
		}
		// Fixed keys.
		switch {
		case cmd && e.Name == "A":
			a.cv.SelectAll()
		case cmd && e.Name == "C":
			a.noteCopy(false)
		case cmd && e.Name == "X":
			a.noteCopy(true)
		case cmd && e.Name == "V":
			a.paste()
		case e.Name == key.NameEscape && a.cv.Picking():
			a.cv.CancelPick()
		case !cmd && len(e.Name) == 1 && e.Name[0] >= '1' && e.Name[0] <= '8':
			a.useFav(int(e.Name[0] - '1'))
		case cmd && (e.Name == key.NameRightArrow || e.Name == key.NameDownArrow || e.Name == key.NameLeftArrow || e.Name == key.NameUpArrow):
			// Flowchart: a connected copy of the selected box that way.
			dir := map[key.Name]int{key.NameRightArrow: 0, key.NameDownArrow: 1, key.NameLeftArrow: 2, key.NameUpArrow: 3}[e.Name]
			a.cv.Sprout(dir)
		case cmd && (e.Name == "=" || e.Name == "+"):
			a.cv.ZoomBy(1.2)
		case cmd && e.Name == "-":
			a.cv.ZoomBy(1 / 1.2)
		case cmd && e.Name == "0":
			a.cv.FitWidth()
		case e.Name == key.NameEscape && a.focus:
			a.focus = false
		case e.Name == key.NameEscape:
			if a.instBar.open { // the instruments' row closes first
				a.instBar.open = false
			} else if a.showMenu || a.showHelp || a.showStyle {
				a.showMenu, a.showStyle = false, false
				a.closeShortcuts()
			} else {
				a.cv.ClearSelection()
			}
		case e.Name == key.NameDeleteBackward || e.Name == key.NameDeleteForward:
			a.cv.DeleteSelection()
		case e.Name == key.NamePageDown:
			a.cv.ScrollToPage(a.cv.Current() + 1)
		case e.Name == key.NamePageUp:
			a.cv.ScrollToPage(a.cv.Current() - 1)
		}
	}
}

// runAction does what a changeable shortcut is for, in the notebook.
func (a *App) runAction(gtx C, act action) {
	// V (Select/lasso) goes through pickLasso: a second press in a
	// hand-picked lasso goes back to the tool it came from (user, 21 Dec —
	// mirrors the eraser's press-again cancel), while a snapped lasso stays.
	if act == actSelect {
		a.pickLasso()
		return
	}
	tools := map[action]canvas.Tool{actPen: canvas.Pen, actHighlighter: canvas.Highlighter,
		actEraser: canvas.Eraser, actShapes: canvas.Shape, actFill: canvas.Fill, actText: canvas.Text,
		actLaser: canvas.Laser, actHand: canvas.Hand}
	if t, ok := tools[act]; ok {
		// Laser: the first pick just switches to the tool; a second press
		// (already on the laser) opens its panel — like a second tap on the
		// toolbar button (user, 20 Dec).
		already := t == canvas.Laser && a.cv.Tool == canvas.Laser
		a.cv.SetTool(t)
		a.arrowSel, a.cv.SelectBox = false, false
		a.lassoAuto = false
		if already {
			a.showStyle = !a.showStyle
		} else {
			a.showStyle = t == canvas.Shape || t == canvas.Fill
		}
		return
	}
	switch act {
	case actRuler:
		a.cv.ShowInstrument(canvas.Ruler)
	case actSetSquare:
		a.cv.ShowInstrument(canvas.SetSquare)
	case actProtractor:
		a.cv.ShowInstrument(canvas.Protractor)
	case actGraph:
		a.openGraphDialog(gtx)
	case actTable:
		a.cv.InsertTable(3, 3)
		stats.Count("table")
	case actPalette:
		a.openPalette()
	case actSettings:
		a.openSettings()
	case actHome:
		a.goHome() // saves the notebook first
	case actFind:
		if a.cv.HasPDFText() {
			a.openFind(gtx)
		} else {
			a.notify("No PDF pages to search in this notebook · " + tip("Home", actHome) + " to search notebooks")
		}
	case actRedo, actRedoAlt:
		a.redo()
	case actUndo:
		a.undo()
	case actSave:
		a.doSave(false, false)
	case actSaveAs:
		a.doSave(true, false)
	case actOpen:
		a.doOpen()
	case actNewWindow:
		a.newWindow("")
	case actCloseWindow:
		perform(a.w, system.ActionClose) // it saves as it closes
	case actNextWindow:
		a.nextWindow()
	case actCloseSide:
		a.closeThisSide()
	case actNew:
		a.newNotebook()
	case actExport:
		a.exportPDF()
	case actDuplicate:
		a.cv.DuplicateSelection()
	case actGroup:
		if a.cv.SelectionGrouped() {
			a.cv.Ungroup()
		} else {
			a.cv.Group()
		}
	case actUngroup:
		a.cv.Ungroup()
	case actLink:
		a.openLinkDialog(gtx)
	case actLock:
		a.cv.LockSelection()
	case actFront:
		a.cv.Arrange(true)
	case actBack:
		a.cv.Arrange(false)
	case actZoomWin:
		a.cv.ToggleZoomWindow()
	case actFitWidth:
		a.cv.FitWidth()
	case actEyedropper:
		a.startEyedropper()
	case actFocus:
		a.focus = !a.focus
		a.focusHint.until = time.Time{} // it has been found
		if a.focus {
			if k := keyLabel(actFocus); k != "" {
				a.notify("Focus mode · no badges or pop-ups · press " + k + " or Esc to exit")
			} else {
				a.notify("Focus mode · no badges or pop-ups")
			}
		}
	case actHelp:
		if a.showHelp {
			a.closeShortcuts()
		} else {
			a.openShortcuts()
		}
	case actThinner:
		a.scaleWidth(gtx.Now, 1/1.25)
	case actThicker:
		a.scaleWidth(gtx.Now, 1.25)
	case actArrow:
		a.pickArrow()
	case actAnnotate:
		a.choosePDF()
	case actTheme:
		a.toggleTheme()
	case actNextPen:
		a.cv.SetTool(canvas.Pen)
		a.cv.PenStyle = (a.cv.PenStyle + 1) % ink.Style(len(ink.StyleNames))
		a.notify(styleTitle[a.cv.PenStyle])
	case actFirstPage:
		a.cv.ScrollToPage(0)
	case actLastPage:
		a.cv.ScrollToPage(len(a.doc.Pages) - 1)
	case actInsImage:
		a.insertImageFile()
	case actInsPDF:
		a.insertPDFPages()
	case actInsPicPage:
		a.insertImagePage()
	case actExportPNG:
		a.exportPNG()
	case actSplit:
		if !a.isPane { // the right side has no such button
			a.splitBtn.Click()
		}
	}
	// What a button on the page does.
	if c, ok := map[action]*widget.Clickable{actStyle: &a.styleBtn, actSaveFav: &a.favAdd, actCrop: &a.selCrop,
		actUnlockAll: &a.unlockAll, actAddPage: &a.addPage, actCopyPage: &a.pageDup, actDelPage: &a.pageDel,
		actPageUp: &a.pageUp, actPageDown: &a.pageDown, actMenu: &a.menuBtn, actPages: &a.pagesBtn,
		actSetup: &a.setupBtn, actStickers: &a.stickersBtn}[act]; ok {
		c.Click()
	}
}

func (a *App) scaleWidth(now time.Time, f float32) {
	cv := a.cv
	switch cv.Tool {
	case canvas.Highlighter:
		cv.HighlighterWidth = clamp(cv.HighlighterWidth*f, 2, 40)
	case canvas.Eraser:
		cv.EraserRadius = clamp(cv.EraserRadius*f, 2, 50)
	default:
		cv.PenWidth = clamp(cv.PenWidth*f, 0.2, 12)
	}
	a.showWidthNotice(now)
}

func clamp(v, lo, hi float32) float32 { return max(lo, min(hi, v)) }

// logMap maps slider 0..1 to lo..hi on a log scale (fine control at the
// thin end, where it matters for handwriting).
func logMap(v, lo, hi float32) float32 {
	return lo * float32(math.Pow(float64(hi/lo), float64(v)))
}

func logUnmap(w, lo, hi float32) float32 {
	return float32(math.Log(float64(w/lo)) / math.Log(float64(hi/lo)))
}

// watchUse counts any click or drag anywhere in the window as
// use (choosing pens, menus, panels, Home), not only writing on the page.
// It sees the events on their way to the controls under it and lets them
// pass on.
func (a *App) watchUse(gtx C) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &a.useTag, Kinds: pointer.Press | pointer.Drag})
		if !ok {
			break
		}
		if _, ok := ev.(pointer.Event); ok {
			stats.Active(gtx.Now)
		}
	}
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &a.useTag)
}

// pageChanges frees Home's and Analytics' memory when you leave them, and
// fills Home in again when you come back.
func (a *App) pageChanges() {
	if !a.home && a.statsUI.on { // left Analytics for a notebook directly
		a.statsUI.on = false
	}
	if !a.home && a.boardUI.on {
		a.boardUI.on = false
	}
	if !a.home {
		a.settingsUI.on = false
	} else {
		a.settingsUI.over = false
	}
	a.onHome.Store(a.home && a.homePage() == "notebooks") // the folder watch looks only then
	if a.home != a.homeShown {
		a.homeShown = a.home
		if a.home && a.homeUI.notes == nil && a.homeUI.sig == 0 {
			a.scanNotes()
		} else if !a.home {
			a.dropHome() // into a notebook
		}
	}
	if a.boardUI.on != a.boardShown {
		a.boardShown = a.boardUI.on
		if !a.boardUI.on {
			a.boardUI.board, a.boardUI.have = account.Board{}, false // freed; reloaded from the saved copy
			forgetPlayerPictures()
		}
	}
	if a.statsUI.on != a.statsShown {
		a.statsShown = a.statsUI.on
		if !a.statsUI.on {
			a.dropStats()
		}
	}
}
