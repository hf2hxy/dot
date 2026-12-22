package ui

import (
	"fmt"
	"image"
	"slices"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/account"
	"dot/internal/canvas"
	"dot/internal/i18n"
	"dot/internal/settings"
	"dot/internal/update"
)

// The Settings page, beside Home's sidebar (or in a panel over the notebook
// it was opened from, see settingsOver). Everything takes effect at
// once and is kept.

var gSettings = iconGlyph(icons.ActionSettings)

type settingsState struct {
	on   bool // the page on Home
	over bool // the panel over a notebook
	list widget.List

	dimmer, close widget.Clickable // the panel's

	dark, light, recent, byName, dott, xopp widget.Clickable
	zhLang, enLang                          widget.Clickable
	saves                                   [len(autosaves)]widget.Clickable
	motion, badges, hint, updates           widget.Bool
	folder, reveal, page                    widget.Clickable
	account, picture                        widget.Clickable
	keys, tour, check, github, reset        widget.Clickable
	accents                                 []widget.Clickable
	sizes, cards                            [3]widget.Clickable
	startHome, startLast                    widget.Clickable
	eraseWhole, erasePrecise                widget.Clickable
	penDot, penCross                        widget.Clickable
	art, labels, askTrash, keepButtons      widget.Bool
	liquid                                  widget.Bool
	eraserBack                              widget.Bool
	backup, clearRecent                     widget.Clickable
	backing                                 bool      // a backup is being made
	library                                 string    // "15 files, 120 MB. "
	resetBy                                 time.Time // until then, a second click resets
	saved                                   penPrefs  // what's on disk

	// A row the search palette asked for: scrolled to and lit up for a moment.
	find   string
	findAt time.Time
	findY  int  // where the row is in the page, from the last frame
	jump   bool // scroll to it once it has been measured
}

// findGlow is how long a row found with the palette stays lit.
const findGlow = 2500 * time.Millisecond

// penPrefs are the writing settings, which the pen panel changes too.
type penPrefs struct {
	sens, smooth        float32
	taper, snap, hlSnap bool
	sketch              bool
	erase               canvas.EraserMode
	dotSize             float32
	dotGlow             bool
	feed                bool    // plan 49: auto paper feed
	zone                float32 // plan 67 rev: the bottom zone share (0–0.5)
}

func (a *App) penPrefs() penPrefs {
	return penPrefs{a.cv.Ink.Sensitivity, a.cv.Ink.Smoothing, a.cv.Ink.Taper, a.cv.SnapShapes, a.cv.HighlightSnap, a.cv.Sketch, a.cv.EraserMode, a.cv.PenDotSize, a.cv.PenDotGlow, a.cv.AutoPaperFeed, a.cv.AutoFeedZone}
}

// autosaves are the choices of how often a notebook is saved, in seconds.
var autosaves = [...]int{10, 20, 60}

// autosaveEvery is how often an open notebook saves itself.
func (a *App) autosaveEvery() time.Duration {
	if a.cfg.AutosaveSecs > 0 {
		return time.Duration(a.cfg.AutosaveSecs) * time.Second
	}
	return 20 * time.Second
}

func (a *App) openSettings() {
	s := &a.settingsUI
	if a.home {
		a.leavePages()
		s.on = true
	} else { // the notebook stays; nothing under the panel keeps the keyboard
		a.cv.FinishText()
		a.dropFind()
		a.showMenu, a.showStyle, a.showHelp = false, false, false
		s.over = true
	}
	s.resetBy, s.saved = time.Time{}, a.penPrefs()
	s.list.Position = layout.Position{}
	a.measureLibrary()
}

// uiSizes are the sizes the interface can be, in % (bigger on a tablet).
var uiSizes = interfaceSizes

// tabletSkips are settings a tablet doesn't have: no folder to show or
// pick, no hover for buttons to hide behind, no pointer, no keyboard.
var tabletSkips = map[string]bool{"Notebook folder": true, "Keep buttons in view": true, "Pen pointer": true,
	"Pen dot glow": true, "Pen dot size": true,
	"Focus mode reminder": true, "Keyboard shortcuts": true}

// dotSizeDp is the pen dot's size in dp; 0 in the settings means the
// default (3 dp).
func dotSizeDp(size float32) float32 {
	if size <= 0 {
		return 3
	}
	return size
}

func (a *App) settingsClicks(gtx C) {
	s := &a.settingsUI
	keep := func() { a.saveSettings() }
	if s.close.Clicked(gtx) || s.dimmer.Clicked(gtx) {
		s.over = false
	}
	if s.dark.Clicked(gtx) && lightTheme || s.light.Clicked(gtx) && !lightTheme {
		a.toggleTheme()
	}
	if s.zhLang.Clicked(gtx) && i18n.Lang != "zh" {
		i18n.Lang = "zh"
		keep()
	}
	if s.enLang.Clicked(gtx) && i18n.Lang == "zh" {
		i18n.Lang = "en"
		keep()
	}
	if s.recent.Clicked(gtx) {
		a.sortNotes(false)
	}
	if s.byName.Clicked(gtx) {
		a.sortNotes(true)
	}
	if s.dott.Clicked(gtx) {
		a.cfg.NewFormat = "dott"
		keep()
	}
	if s.xopp.Clicked(gtx) {
		a.cfg.NewFormat = "xopp"
		keep()
	}
	for i := range s.saves {
		if s.saves[i].Clicked(gtx) {
			a.cfg.AutosaveSecs = autosaves[i]
			keep()
		}
	}
	for i := range s.accents {
		if s.accents[i].Clicked(gtx) {
			accentName = accents[i].name
			applyTheme(lightTheme, a.th)
			keep()
		}
	}
	for i := range s.sizes {
		if s.sizes[i].Clicked(gtx) {
			setUIScale(uiSizes[i])
			keep()
		}
		if s.cards[i].Clicked(gtx) {
			a.cfg.CardSize = i - 1
			keep()
		}
	}
	if s.startHome.Clicked(gtx) {
		a.cfg.OpenLast = false
		keep()
	}
	if s.startLast.Clicked(gtx) {
		a.cfg.OpenLast = true
		keep()
	}
	if s.eraseWhole.Clicked(gtx) {
		a.cv.EraserMode = canvas.EraseStroke
	}
	if s.erasePrecise.Clicked(gtx) {
		a.cv.EraserMode = canvas.ErasePartial
	}
	if s.penDot.Clicked(gtx) {
		a.cv.PenCrosshair = false
		keep()
	}
	if s.penCross.Clicked(gtx) {
		a.cv.PenCrosshair = true
		keep()
	}
	if s.keepButtons.Update(gtx) {
		a.cfg.KeepButtons = s.keepButtons.Value
		keep()
	} else {
		s.keepButtons.Value = a.cfg.KeepButtons
	}
	if s.backup.Clicked(gtx) {
		a.backUp()
	}
	if a.barUI.edit.Clicked(gtx) {
		a.openBarPanel()
	}
	if s.clearRecent.Clicked(gtx) {
		a.cfg.Recent = nil
		keep()
		a.notify("Recent list cleared")
	}
	// A switch that's on means the setting isn't turned off.
	for _, b := range []struct {
		w   *widget.Bool
		off *bool
	}{{&s.motion, &motionOff}, {&s.badges, &a.cfg.NoBadgePops}, {&s.hint, &a.cfg.NoFocusHint}, {&s.updates, &a.cfg.NoUpdateCheck},
		{&s.art, &a.cfg.NoPenArt}, {&s.labels, &a.cfg.NoFileLabels}, {&s.askTrash, &a.cfg.NoTrashAsk}, {&s.liquid, &a.cfg.PlainToolbar},
		{&s.eraserBack, &a.cfg.NoEraserRevert}} {
		if b.w.Update(gtx) {
			*b.off = !b.w.Value
			keep()
		} else {
			b.w.Value = !*b.off
		}
	}
	if now := a.penPrefs(); now != s.saved && !a.sensF.Dragging() && !a.smoothF.Dragging() && !a.penDotSizeF.Dragging() && !a.feedZoneF.Dragging() {
		s.saved = now
		keep()
	}
	if s.folder.Clicked(gtx) {
		a.chooseSaveFolder()
	}
	if s.reveal.Clicked(gtx) {
		a.revealSaveFolder()
	}
	if s.page.Clicked(gtx) {
		a.cfg.DefaultPage = settings.PageTemplate{}
		keep()
		a.notify("New notebooks: back to A4 lined white")
	}
	if s.account.Clicked(gtx) {
		switch _, in := account.Current(); {
		case a.signCancel != nil:
			a.cancelSignIn()
		case in:
			a.signOut()
		default:
			a.startSignIn()
		}
	}
	if s.picture.Clicked(gtx) {
		a.chooseAvatar()
	}
	if s.keys.Clicked(gtx) {
		a.openShortcuts()
	}
	if s.tour.Clicked(gtx) {
		if !a.home {
			a.goHome()
		}
		a.leavePages()
		a.tourUI = tourState{on: true, home: true, steps: homeTour}
	}
	if s.check.Clicked(gtx) {
		if rel, ok := newerRelease(); ok {
			a.getUpdate(rel)
		} else {
			a.notify("Checking for updates…")
			a.checkUpdate(true)
		}
	}
	if s.github.Clicked(gtx) {
		openExternal(RepoURL)
	}
	if s.reset.Clicked(gtx) {
		if gtx.Now.Before(s.resetBy) {
			s.resetBy = time.Time{}
			a.resetSettings()
		} else {
			s.resetBy = gtx.Now.Add(4 * time.Second)
		}
	}
}

// resetSettings puts the preferences back as they came. The notebooks,
// where they're kept, saved pens, shortcuts and the account stay.
func (a *App) resetSettings() {
	old, d := a.cfg, settings.Default()
	d.SaveDir, d.Recent, d.RecentColors, d.PenFavs, d.Keys = old.SaveDir, old.Recent, old.RecentColors, old.PenFavs, old.Keys
	d.TourDone, d.HomeTourDone, d.AccountIntroDone = old.TourDone, old.HomeTourDone, old.AccountIntroDone
	d.SearchIntroDone, d.NotesSeen = old.SearchIntroDone, old.NotesSeen
	a.cfg = d
	a.applySettings()
	a.matchInk(a.doc.Pages[0])
	a.homeUI.byName, motionOff = false, false
	accentName = ""
	setUIScale(0)
	applyTheme(false, a.th)
	a.saveSettings()
	a.settingsUI.saved = a.penPrefs()
	a.notify("Saved: settings are back to their defaults")
}

// sortNotes orders Home's notebooks by name or by when they changed.
func (a *App) sortNotes(byName bool) {
	a.homeUI.byName, a.cfg.SortByName = byName, byName
	a.saveSettings()
}

// setting is one row: what it is, a line about it, and its control.
type setting struct {
	name, about string
	control     layout.Widget
}

func (a *App) settingsView(gtx C) D {
	s := &a.settingsUI
	s.list.Axis = layout.Vertical
	on := func(b *widget.Bool, label string) layout.Widget {
		return func(gtx C) D { return a.onOff(gtx, b, label) }
	}
	pick := func(segs ...segment) layout.Widget { return func(gtx C) D { return segmented(gtx, a, segs) } }
	button := func(c *widget.Clickable, g glyph, label string) layout.Widget {
		return func(gtx C) D { return a.flatButton(gtx, c, g, label, false) }
	}
	slider := func(f *widget.Float, value string) layout.Widget {
		return func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					w := min(gtx.Dp(170), gtx.Constraints.Max.X/2)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					sl := material.Slider(a.th, f)
					sl.Color, sl.FingerSize = cAccent, 22
					return sl.Layout(gtx)
				}),
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Dp(64) // the values line up at the right
					l := material.Body2(a.th, value)
					l.Color, l.TextSize, l.Alignment = cMuted, unit.Sp(12.5), text.End
					return l.Layout(gtx)
				}),
			)
		}
	}
	xopp := a.cfg.NewFormat == "xopp"
	var saves []segment
	for i, sec := range autosaves {
		label := fmt.Sprintf("%d s", sec)
		if sec == 60 {
			label = "1 min"
		}
		saves = append(saves, segment{&s.saves[i], label, a.autosaveEvery() == time.Duration(sec)*time.Second})
	}
	who, whoLabel, whoGlyph := "Sign in to join the leaderboard and keep your progress.", "Sign in", gAccount
	if u, in := account.Current(); in {
		who, whoLabel, whoGlyph = "Signed in as "+displayName(u.User)+".", "Sign out", gSignOut
	}
	if a.signCancel != nil {
		who, whoLabel, whoGlyph = "Signing in…", "Cancel", gClose
	}
	check, checkGlyph := "Check now", gExport
	updateNote := "Nothing is downloaded by itself."
	if update.Disabled {
		check, checkGlyph = "Disabled", gClose
		updateNote = "Updates are turned off in this build."
	} else if rel, ok := newerRelease(); ok {
		check, checkGlyph = updateLabel(rel, "Get "+rel.Version+updateSize(rel)), updateGlyph(rel)
	}
	reset := "Reset"
	if gtx.Now.Before(s.resetBy) {
		reset = "Click again to reset"
		gtx.Execute(op.InvalidateCmd{At: s.resetBy})
	}
	page := func(gtx C) D { return D{} }
	if a.cfg.DefaultPage.W != 0 {
		page = button(&s.page, gUndo, "Reset")
	}

	size := func(c *[3]widget.Clickable, now int) layout.Widget {
		return pick(segment{&c[0], "Small", now == 0}, segment{&c[1], "Normal", now == 1}, segment{&c[2], "Large", now == 2})
	}
	uiSize := max(0, slices.Index(uiSizes[:], uiScale))
	if len(s.accents) == 0 {
		s.accents = make([]widget.Clickable, len(accents))
	}
	colours := func(gtx C) D {
		var ws []layout.Widget
		for i, c := range accents {
			col := c.c
			if c.name == "" { // the theme's own
				col = darkPalette.accent
				if lightTheme {
					col = lightPalette.accent
				}
			}
			ws = append(ws, func(gtx C) D { return a.swatch(gtx, &s.accents[i], col, c.name == accentName) })
		}
		return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return flow(gtx, ws...) }) // a swatch leaves room below
	}
	backup, recents := "Back up…", func(gtx C) D { return D{} }
	if s.backing {
		backup = "Backing up…"
	}
	if len(a.cfg.Recent) > 0 {
		recents = button(&s.clearRecent, gClose, "Clear")
	}

	appearance := group{iconGlyph(icons.ImagePalette), "Appearance", []setting{
		{"Language", "The language of the interface.", pick(segment{&s.zhLang, "中文", i18n.Lang != "en"}, segment{&s.enLang, "English", i18n.Lang == "en"})},
		{"Theme", "", pick(segment{&s.dark, "Dark", !lightTheme}, segment{&s.light, "Light", lightTheme})},
		{"Accent colour", "For buttons and what's chosen.", colours},
		{"Interface size", "Your pages stay the size they are.", size(&s.sizes, uiSize)},
		{"Animations", "Smooth buttons, pages and notifications.", on(&s.motion, "Animations")},
		{"Tool bar opacity", "How see-through the tool bar's capsule is (20–100%).", slider(&a.toolbarOpacityF, fmt.Sprintf("%.0f%%", a.toolbarOpacity()*100))},
		{"Eye comfort colour", "The see-through tint laid over images and PDF pages turned to eye comfort.", pick(segment{&a.comfortWarmB, "Warm grey", a.cfg.ComfortColorName() == settings.ComfortWarmGrey}, segment{&a.comfortCreamB, "Cream", a.cfg.ComfortColorName() == settings.ComfortCream})},
		{"Eye comfort strength", "How strong the eye-comfort tint is (0–100%).", slider(&a.comfortStrengthF, fmt.Sprintf("%.0f%%", a.cfg.ComfortStrengthFrac()*100))},
		{"Background drawing", "The pen behind Home's pages.", on(&s.art, "Background drawing")},
	}}
	notebooks := group{gSetup, "Notebooks", []setting{
		{"Notebook folder", shortPath(a.cfg.Dir()), func(gtx C) D {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(button(&s.reveal, gWindow, "Show")),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(button(&s.folder, iconGlyph(iconsFolder), "Change…")))
		}},
		{"New notebooks are", ".dott keeps everything in one file; .xopp also opens in Xournal++.", pick(segment{&s.dott, ".dott", !xopp}, segment{&s.xopp, ".xopp", xopp})},
		{"First page", a.defaultSummary() + ". Change it in a notebook, in Page setup.", page},
		{"Save every", "An open notebook saves itself while you write.", pick(saves...)},
		{"Ask before the Trash", "When you delete a notebook.", on(&s.askTrash, "Ask before the Trash")},
	}}
	home := group{gHome, "Home", []setting{
		{"Start with", "When xynote opens.", pick(segment{&s.startHome, "Home", !a.cfg.OpenLast}, segment{&s.startLast, "Last notebook", a.cfg.OpenLast})},
		{"Notebook size", "", size(&s.cards, a.cfg.CardSize+1)},
		{"Sort by", "", pick(segment{&s.recent, "Recent", !a.homeUI.byName}, segment{&s.byName, "A–Z", a.homeUI.byName})},
		{"File type labels", "PDF and Xournal++, on the notebooks.", on(&s.labels, "File type labels")},
	}}
	data := group{iconGlyph(iconsSave), "Your data", []setting{
		{"Back up notebooks", s.library + "Saves them all in one .zip file.", button(&s.backup, gExport, backup)},
		{"Recent list", "In a notebook's menu. The notebooks stay.", recents},
	}}
	writing := group{gPen, "Writing", []setting{
		{"Pressure sensitivity", "How much pressing harder thickens the ink.", slider(&a.sensF, sensLabel(a.cv.Ink.Sensitivity))},
		{"Stabiliser", "Steadies shaky lines.", slider(&a.smoothF, fmt.Sprintf("%.0f%%", a.cv.Ink.Smoothing*100))},
		{"Tapered ends", "Strokes start and finish thin.", on(&a.taperB, "Tapered ends")},
		{"Draw and hold for shapes", "Hold the pen still and a rough shape becomes a clean one.", on(&a.snapB, "Draw and hold for shapes")},
		{"Auto paper feed", "When writing nears the bottom, the view scrolls up one line (adding a page at the end of a notebook).", on(&a.autoFeedB, "Auto paper feed")},
		{"Auto feed zone", "How much of the screen's bottom can hold ink before the page scrolls (0–50%).", slider(&a.feedZoneF, fmt.Sprintf("%.0f%%", a.cv.AutoFeedZone*100))},
		{"Straight highlights", "The highlighter follows the line of words.", on(&a.hlSnapB, "Straight highlights")},
		{"Hand-drawn shapes", "New shapes look sketched.", on(&a.sketchB, "Hand-drawn shapes")},
		{"Eraser removes", "", pick(segment{&s.eraseWhole, "Whole strokes", a.cv.EraserMode == canvas.EraseStroke}, segment{&s.erasePrecise, "Only what it touches", a.cv.EraserMode == canvas.ErasePartial})},
		{"Eraser switches back", "After an erasing stroke, back to the tool before it.", on(&s.eraserBack, "Eraser switches back")},
		{"Pen pointer", "What the pen and highlighter show.", pick(segment{&s.penDot, "Dot", !a.cv.PenCrosshair}, segment{&s.penCross, "System cursor", a.cv.PenCrosshair})},
		{"Pen dot glow", "A soft see-through glow around the pen dot, in the pen's colour.", on(&a.penDotGlowB, "Pen dot glow")},
		{"Pen dot size", "How big the dot is, in density-independent pixels.", slider(&a.penDotSizeF, fmt.Sprintf("%.1f dp", dotSizeDp(a.cv.PenDotSize)))},
		{"Keep buttons in view", "Undo, pages and the rest don't hide in the corners.", on(&s.keepButtons, "Keep buttons in view")},
		{"Liquid tool bar", "The tool bar melts into a circle while you write, and flows back out when you need it. Off: the normal tool bar.", on(&s.liquid, "Liquid tool bar")},
		{"Customise tool bar", "Put the tools in your order, and hide the ones you don't use.", button(&a.barUI.edit, gSetup, "Customise…")},
	}}
	notify := group{iconGlyph(icons.SocialNotifications), "Notifications", []setting{
		{"Badges and levels", "A card when you earn one. Focus mode always hides them.", on(&s.badges, "Badges and levels")},
		{"Focus mode reminder", "Shown when a notebook opens.", on(&s.hint, "Focus mode reminder")},
	}}
	you := group{gAccount, "Account", []setting{
		{"Account", who, button(&s.account, whoGlyph, whoLabel)},
		{"Profile picture", "", button(&s.picture, iconGlyph(icons.ImageCameraAlt), "Change…")},
	}}
	about := group{gInfo, "About", []setting{
		{"xynote " + update.Version, "", button(&s.check, checkGlyph, check)},
		{"Check for updates daily", updateNote, on(&s.updates, "Check for updates daily")},
		{"Keyboard shortcuts", "See and change every key.", button(&s.keys, gKeyboard, "Open")},
		{"Tour of Home", "", button(&s.tour, gHelp, "Take it")},
		{"xynote on GitHub", "", button(&s.github, githubGlyph, "Open")},
		{"Reset settings", "Your notebooks, saved pens and shortcuts stay.", button(&s.reset, gUndo, reset)},
	}}

	// Two columns about as long as each other, or one if it's narrow.
	column := func(groups ...group) layout.Widget {
		return func(gtx C) D {
			var ch []layout.FlexChild
			y := 0 // how far down the column each group starts
			for _, g := range groups {
				if touchUI {
					g.rows = slices.DeleteFunc(slices.Clone(g.rows), func(r setting) bool { return tabletSkips[r.name] })
				}
				ch = append(ch, layout.Rigid(func(gtx C) D {
					d := a.settingsGroup(gtx, g, y)
					y += d.Size.Y
					return d
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
		}
	}
	all := func(gtx C) D {
		w, gap := gtx.Constraints.Max.X, gtx.Dp(24)
		if w < gtx.Dp(860) {
			return column(appearance, home, notebooks, writing, notify, data, you, about)(gtx)
		}
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, (w-gap)/2
		left := column(appearance, home, notebooks, you)(gtx)
		defer offset(gtx, (w+gap)/2, 0).Pop()
		right := column(writing, notify, data, about)(gtx)
		return D{Size: image.Pt(w, max(left.Size.Y, right.Size.Y))}
	}
	if s.jump { // after this frame has measured where the row is
		first := 1 // under the title
		if s.over && !a.home {
			first = 0
		}
		defer func() {
			s.jump = false
			s.list.Position = layout.Position{First: first, Offset: max(0, s.findY-gtx.Dp(60))}
			gtx.Execute(op.InvalidateCmd{})
		}()
	}
	if s.over && !a.home { // the title stays, with the ✕
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.Y = 0
				return layout.Inset{Left: pagePad(gtx), Right: 16}.Layout(gtx, func(gtx C) D {
					return a.pageTitle(gtx, "Settings", "Changes are saved as you make them", func(gtx C) D {
						return a.iconBtn(gtx, &s.close, gClose, false, "Close  Esc")
					})
				})
			}),
			layout.Flexed(1, func(gtx C) D { return a.pageList(gtx, &s.list, []layout.Widget{all}) }),
		)
	}
	return a.pageList(gtx, &s.list, []layout.Widget{
		func(gtx C) D { return a.pageTitle(gtx, "Settings", "Changes are saved as you make them", nil) },
		all,
	})
}

// group is some settings under a heading.
type group struct {
	icon glyph
	name string
	rows []setting
}

// top is how far down its column the group starts, to find a row by.
func (a *App) settingsGroup(gtx C, g group, top int) D {
	w := gtx.Constraints.Max.X
	ss := &a.settingsUI
	glow := ss.find != "" && gtx.Now.Before(ss.findAt.Add(findGlow))
	if glow {
		gtx.Execute(op.InvalidateCmd{At: ss.findAt.Add(findGlow)})
	}
	y := top // the rows' top, once the heading is laid out
	ch := []layout.FlexChild{layout.Rigid(func(gtx C) D {
		d := layout.Inset{Left: 2, Bottom: 10}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					sz := gtx.Dp(16)
					g.icon(gtx, sz, cAccent)
					return D{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(func(gtx C) D {
					l := material.Body2(a.th, i18n.T(g.name))
					l.Color, l.TextSize, l.Font.Weight = cText, unit.Sp(14), font.SemiBold
					return l.Layout(gtx)
				}),
			)
		})
		y += d.Size.Y
		return d
	})}
	ch = append(ch, layout.Rigid(func(gtx C) D {
		m := recordWidget(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = w
			var list []layout.FlexChild
			ry := 0 // how far down the card
			for i, r := range g.rows {
				if i > 0 {
					list = append(list, layout.Rigid(func(gtx C) D {
						in := gtx.Dp(16)
						paint.FillShape(gtx.Ops, cardLine, clip.Rect{Min: image.Pt(in, 0), Max: image.Pt(w-in, max(1, gtx.Dp(1)))}.Op())
						ry += max(1, gtx.Dp(1))
						return D{Size: image.Pt(w, max(1, gtx.Dp(1)))}
					}))
				}
				list = append(list, layout.Rigid(func(gtx C) D {
					if r.name != ss.find {
						d := a.settingRow(gtx, r, w)
						ry += d.Size.Y
						return d
					}
					ss.findY = y + ry
					row := recordWidget(gtx, func(gtx C) D { return a.settingRow(gtx, r, w) })
					if glow { // the row the palette found
						rr := image.Rectangle{Min: image.Pt(gtx.Dp(4), gtx.Dp(3)), Max: image.Pt(w-gtx.Dp(4), row.dims.Size.Y-gtx.Dp(3))}
						paint.FillShape(gtx.Ops, withAlpha(cAccent, 0x2c), clip.UniformRRect(rr, gtx.Dp(9)).Op(gtx.Ops))
					}
					row.call.Add(gtx.Ops)
					ry += row.dims.Size.Y
					return row.dims
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, list...)
		})
		r := image.Rectangle{Max: image.Pt(w, m.dims.Size.Y)}
		rad := gtx.Dp(12)
		paint.FillShape(gtx.Ops, cardBG, clip.UniformRRect(r, rad).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, cardLine, clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: 1}.Op())
		m.call.Add(gtx.Ops)
		return D{Size: r.Max}
	}))
	return layout.Inset{Bottom: 24}.Layout(gtx, func(gtx C) D { return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...) })
}

// settingRow: the words on the left, the control on the right (or under
// them, if there isn't room for both).
func (a *App) settingRow(gtx C, s setting, w int) D {
	pad := gtx.Dp(16)
	words := func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				l := material.Body2(a.th, i18n.T(s.name))
				l.Color, l.TextSize, l.Font.Weight = cText, unit.Sp(13.5), font.Medium
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D {
				if s.about == "" {
					return D{}
				}
				return layout.Inset{Top: 1}.Layout(gtx, func(gtx C) D { return a.text(gtx, i18n.T(s.about), cMuted, 12) })
			}),
		)
	}
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(w-2*pad, gtx.Constraints.Max.Y)}
	ctl := recordWidget(free, s.control)
	wg := free
	beside := w - 2*pad - ctl.dims.Size.X - gtx.Dp(16)
	stacked := beside < gtx.Dp(150)
	if !stacked {
		wg.Constraints.Max.X = beside
	}
	txt := recordWidget(wg, words)
	vpad := gtx.Dp(11)
	t := offset(gtx, pad, vpad)
	defer t.Pop()
	if stacked {
		txt.call.Add(gtx.Ops)
		defer offset(gtx, 0, txt.dims.Size.Y+gtx.Dp(8)).Pop()
		ctl.call.Add(gtx.Ops)
		return D{Size: image.Pt(w, 2*vpad+txt.dims.Size.Y+gtx.Dp(8)+ctl.dims.Size.Y)}
	}
	h := max(txt.dims.Size.Y, ctl.dims.Size.Y, gtx.Dp(34)) // every row as tall
	o := offset(gtx, 0, (h-txt.dims.Size.Y)/2)
	txt.call.Add(gtx.Ops)
	o.Pop()
	o = offset(gtx, w-2*pad-ctl.dims.Size.X, (h-ctl.dims.Size.Y)/2)
	ctl.call.Add(gtx.Ops)
	o.Pop()
	return D{Size: image.Pt(w, h+2*vpad)}
}

// ---- shared by the pages beside the sidebar ----

// leavePages goes back to the notebooks from any other page of Home.
func (a *App) leavePages() {
	a.statsUI.on, a.boardUI.on, a.settingsUI.on, a.homeUI.gallery = false, false, false, false
}

// homePage is which page of Home is showing.
func (a *App) homePage() string {
	switch {
	case a.boardUI.on:
		return "leaderboard"
	case a.statsUI.on:
		return "analytics"
	case a.settingsUI.on:
		return "settings"
	case a.homeUI.gallery:
		return "templates"
	}
	return "notebooks"
}

// pagePad is the space at a page's sides.
func pagePad(gtx C) unit.Dp {
	if gtx.Constraints.Max.X < gtx.Dp(640) {
		return 16
	}
	return 28
}

// scroll is a page's list, with a slim scrollbar over its edge.
func (a *App) scroll(l *widget.List) material.ListStyle {
	s := material.List(a.th, l)
	s.AnchorStrategy = material.Overlay
	s.Indicator.Color, s.Indicator.HoverColor = withAlpha(cText, 0x30), withAlpha(cText, 0x70)
	s.Indicator.MinorWidth, s.Indicator.CornerRadius = 5, 2.5
	return s
}

// pageList scrolls parts down a page.
func (a *App) pageList(gtx C, l *widget.List, parts []layout.Widget) D {
	pad := pagePad(gtx)
	return a.scroll(l).Layout(gtx, len(parts)+1, func(gtx C, i int) D {
		if i == len(parts) {
			return D{Size: image.Pt(0, gtx.Dp(24))}
		}
		return layout.Inset{Left: pad, Right: pad}.Layout(gtx, parts[i])
	})
}

// pageTitle heads a page: its name, a quiet line, and (right may be nil)
// what it can do, on the right or below.
func (a *App) pageTitle(gtx C, name, sub string, right layout.Widget) D {
	return layout.Inset{Top: 16, Bottom: 14}.Layout(gtx, func(gtx C) D {
		words := func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					l := material.Body1(a.th, i18n.T(name))
					l.Font.Weight, l.Color, l.TextSize, l.MaxLines = font.SemiBold, cText, unit.Sp(20), 1
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx C) D {
					if sub == "" {
						return D{}
					}
					return a.text(gtx, i18n.T(sub), cMuted, 12.5)
				}),
			)
		}
		if right == nil {
			return words(gtx)
		}
		if fitsInRow(gtx, gtx.Dp(16), words, right) {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, words), layout.Rigid(right))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(words),
			layout.Rigid(func(gtx C) D { return layout.Inset{Top: 10}.Layout(gtx, right) }),
		)
	})
}

// groupTitle is a quiet heading over a group of things.
func (a *App) groupTitle(gtx C, s string) D {
	return layout.Inset{Top: 4, Bottom: 10}.Layout(gtx, func(gtx C) D {
		l := material.Body2(a.th, i18n.T(s))
		l.Color, l.TextSize, l.Font.Weight = cMuted, unit.Sp(12.5), font.SemiBold
		return l.Layout(gtx)
	})
}
