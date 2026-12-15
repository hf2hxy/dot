package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	inp "dot/internal/input"
	"dot/internal/settings"
)

func TestDefaultKeysAreUniqueAndFree(t *testing.T) {
	seen := map[binding][]action{}
	for _, d := range actionDefs {
		if r := reserved(d.def); r != "" {
			t.Errorf("%s's default %s is reserved for %s", d.id, d.def.label(), r)
		}
		for _, o := range seen[d.def] {
			if !scopeOf(o).overlaps(scopeOf(d.id)) {
				continue
			}
			t.Errorf("%s and %s both default to %s", d.id, o, d.def.label())
		}
		seen[d.def] = append(seen[d.def], d.id)
		if b, ok := parseBinding(d.def.String()); !ok || b != d.def {
			t.Errorf("%s: %q doesn't read back (%v)", d.id, d.def.String(), b)
		}
	}
}

func TestBuildKeymapResolvesClashes(t *testing.T) {
	m := buildKeymap(map[string]string{
		"undo":      "Shortcut D",        // Duplicate's default: Duplicate gives way
		"toolPen":   "Q",                 // free
		"redo":      "Shortcut C",        // Copy: reserved, ignored
		"save":      "Shortcut Banana X", // nonsense, ignored
		"focus":     "",                  // removed
		"duplicate": "",                  // removed too
	})
	if m[actUndo] != kb(kSC, "D") || m[actDuplicate].Name != "" {
		t.Errorf("undo %v duplicate %v", m[actUndo], m[actDuplicate])
	}
	if m[actPen] != kb(0, "Q") || m[actRedo] != defaultKey(actRedo) || m[actSave] != defaultKey(actSave) || m[actFocus].Name != "" {
		t.Errorf("pen %v redo %v save %v focus %v", m[actPen], m[actRedo], m[actSave], m[actFocus])
	}
	// Two saved keys the same: the first keeps it.
	m = buildKeymap(map[string]string{"toolPen": "Q", "toolText": "Q"})
	if m[actPen] != kb(0, "Q") || m[actText].Name != "" {
		t.Errorf("pen %v text %v", m[actPen], m[actText])
	}
}

func TestLabels(t *testing.T) {
	if got := kb(kShift, "/").label(); got != "?" {
		t.Errorf("help key shows %q", got)
	}
	l := kb(kSC|kShift, "G").label()
	if l != "⇧⌘G" && l != "Ctrl+Shift+G" {
		t.Errorf("label %q", l)
	}
}

// keyApp is an App in a notebook, wired to a Gio input router so key
// presses go through the same filters as in the real window.
type keyApp struct {
	*App
	r input.Router
}

func newKeyApp(t *testing.T, doc *document.Document) *keyApp {
	t.Helper()
	t.Setenv("HOME", t.TempDir()) // settings and notebooks go here, not to the real ones
	resetKeys()
	t.Cleanup(resetKeys)
	th := material.NewTheme()
	th.Shaper = canvas.Shaper()
	hist := &document.History{}
	in := inp.NewProvider()
	cfg := settings.Default()
	cfg.TourDone = true
	cfg.AccountIntroDone = true // its card would cover Home
	cfg.SearchIntroDone = true  // so would this one
	a := &App{th: th, doc: doc, hist: hist, in: in, cv: canvas.New(doc, hist, in, th),
		cfg: cfg, penPicker: newColorPicker(), paperPicker: newColorPicker(), fillPicker: newColorPicker()}
	k := &keyApp{App: a}
	k.frame() // ask for the keys
	return k
}

func (k *keyApp) frame() {
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
	k.handleKeys(gtx)
	k.r.Frame(&ops)
}

func (k *keyApp) press(mods key.Modifiers, name key.Name) {
	k.r.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press})
	k.frame()
	k.frame()
}

func pdfNotebook(t *testing.T) *document.Document {
	d := document.New()
	d.Pages[0].Background = document.Background{Type: "pdf", PDFPath: "x.pdf"}
	return d
}

func TestShortcutHomeAndFind(t *testing.T) {
	// ⌘F in a PDF notebook: the find bar, not Home.
	k := newKeyApp(t, pdfNotebook(t))
	k.press(kSC, "F")
	if k.home || !k.findUI.on {
		t.Fatalf("⌘F in a PDF: home=%v find bar=%v", k.home, k.findUI.on)
	}
	k.closeFind(layout.Context{Source: k.r.Source(), Ops: new(op.Ops)})

	// ⌘H: Home.
	k.press(kSC, "H")
	if !k.home {
		t.Fatal("⌘H didn't go Home")
	}
	// ⌘F on Home: the notebook search.
	k.press(kSC, "F")
	if !k.homeUI.searchFocus {
		t.Fatal("⌘F on Home didn't focus the search")
	}

	// ⌘F in a plain notebook stays put and says why.
	k = newKeyApp(t, document.New())
	k.press(kSC, "F")
	if k.home || k.findUI.on || !strings.Contains(k.toast, "No PDF") {
		t.Fatalf("⌘F without a PDF: home=%v find=%v toast=%q", k.home, k.findUI.on, k.toast)
	}
}

func TestRemappedKeyActs(t *testing.T) {
	k := newKeyApp(t, document.New())
	setKey(actPen, kb(0, "Q"))
	k.frame() // the new key is asked for from the next frame
	k.cv.SetTool(canvas.Eraser)
	k.press(0, "P")
	if k.cv.Tool == canvas.Pen {
		t.Fatal("the old key still picks the pen")
	}
	k.press(0, "Q")
	if k.cv.Tool != canvas.Pen {
		t.Fatal("the new key doesn't pick the pen")
	}
	// Home moved off ⌘H: ⌘H does nothing, ⌘J goes Home.
	setKey(actHome, kb(kSC, "J"))
	k.frame()
	k.press(kSC, "H")
	if k.home {
		t.Fatal("⌘H still goes Home after moving it")
	}
	k.press(kSC, "J")
	if !k.home {
		t.Fatal("⌘J doesn't go Home")
	}
}

func TestRecordingAKey(t *testing.T) {
	k := newKeyApp(t, document.New())
	s := &k.keysUI
	rec := func(id action, mods key.Modifiers, name key.Name) {
		s.recording = id
		k.recordKey(key.Event{Name: name, Modifiers: mods, State: key.Press})
	}

	// A reserved key is refused, and recording goes on.
	rec(actPen, kSC, "C")
	if s.recording != actPen || !strings.Contains(s.problem, "Copy") || keyOf(actPen) != kb(0, "P") {
		t.Fatalf("⌘C: recording %q problem %q pen %v", s.recording, s.problem, keyOf(actPen))
	}
	// Shift alone is not a key yet.
	k.recordKey(key.Event{Name: key.NameShift, Modifiers: kShift, State: key.Press})
	if s.recording != actPen {
		t.Fatal("Shift alone ended recording")
	}
	// A key another action has: asks, changes nothing yet.
	rec(actPen, 0, "H")
	if s.conflictFor != actPen || s.conflictWith != actHighlighter || keyOf(actPen) != kb(0, "P") {
		t.Fatalf("H: conflict %q/%q pen %v", s.conflictFor, s.conflictWith, keyOf(actPen))
	}
	// Swap: pen gets H, the highlighter gets P.
	s.swap.Click()
	k.showHelp = true
	k.shortcutClicks(layout.Context{Source: k.r.Source(), Ops: new(op.Ops)})
	if keyOf(actPen) != kb(0, "H") || keyOf(actHighlighter) != kb(0, "P") {
		t.Fatalf("after swap: pen %v highlighter %v", keyOf(actPen), keyOf(actHighlighter))
	}
	// It is saved, and loads back the same.
	got := buildKeymap(settings.Load().Keys)
	if got[actPen] != kb(0, "H") || got[actHighlighter] != kb(0, "P") {
		t.Fatalf("saved: pen %v highlighter %v", got[actPen], got[actHighlighter])
	}
	// Esc cancels; ⌫ removes the key.
	rec(actLaser, 0, key.NameEscape)
	if s.recording != "" || keyOf(actLaser) != kb(0, "L") {
		t.Fatal("Esc didn't cancel")
	}
	rec(actLaser, 0, key.NameDeleteBackward)
	if keyOf(actLaser).Name != "" {
		t.Fatal("⌫ didn't remove the key")
	}
	// Reset all.
	s.resetAll.Click()
	k.shortcutClicks(layout.Context{Source: k.r.Source(), Ops: new(op.Ops)})
	if keyOf(actPen) != kb(0, "P") || keyOf(actLaser) != kb(0, "L") || settings.Load().Keys != nil {
		t.Fatal("reset all didn't restore the defaults")
	}
}

func TestHomeTourFirstLaunchOnly(t *testing.T) {
	k := newKeyApp(t, document.New()) // fresh settings in a temporary home
	k.cfg.TourDone = false
	k.home = true
	k.startHomeTour()
	if !k.tourUI.on || !k.tourUI.home {
		t.Fatal("no Home tour on the first launch")
	}
	// Shortcuts wait while it's up; Return steps it on.
	k.press(kSC, "N")
	if !k.home {
		t.Fatal("⌘N left Home during the tour")
	}
	k.press(0, key.NameReturn)
	if k.tourUI.step != 1 || !k.tourUI.steps[1].folder {
		t.Fatalf("Return: step %d", k.tourUI.step)
	}
	// The folder step's Skip (its Next) keeps the folder and goes on.
	dir := k.cfg.Dir()
	k.tourNext()
	if k.tourUI.step != 2 || k.cfg.Dir() != dir {
		t.Fatal("Skip didn't move on, or changed the folder")
	}
	// Esc ends it for good; the notebook tour is still to come.
	k.press(0, key.NameEscape)
	if k.tourUI.on || !settings.Load().HomeTourDone || settings.Load().TourDone {
		t.Fatalf("after Esc: on=%v saved=%+v", k.tourUI.on, settings.Load())
	}
	k.startHomeTour()
	if k.tourUI.on {
		t.Fatal("Home tour came back")
	}

	// Someone who already used dot! (notebook tour done) doesn't get it.
	k = newKeyApp(t, document.New())
	k.cfg.TourDone, k.home = true, true
	k.startHomeTour()
	if k.tourUI.on {
		t.Fatal("Home tour shown to an existing user")
	}
}

// Clicking Home's Keyboard shortcuts button (a real pointer click, in the
// same order as the window draws Home) opens the sheet.
func TestHomeShortcutsButtonOpensSheet(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.home, k.cfg.HomeTourDone = true, true
	frame := func() {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
			Constraints: layout.Exact(image.Pt(1400, 900)), Source: k.r.Source()}
		k.homeClicks(gtx)
		k.homeView(gtx)
		k.shortcutsSheet(gtx)
		k.r.Frame(&ops)
	}
	frame()
	r := k.homeRect("keys")
	if r.Empty() {
		t.Fatal("button not drawn")
	}
	at := f32.Pt(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	k.r.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	frame()
	if !k.showHelp {
		t.Fatal("clicking Keyboard shortcuts on Home didn't open the sheet")
	}
}

func TestThicknessPopupOnBrackets(t *testing.T) {
	k := newKeyApp(t, document.New())
	k.cv.SetTool(canvas.Pen)
	k.cv.PenWidth = 2.0

	k.press(0, "]")
	if k.cv.PenWidth <= 2.0 {
		t.Fatalf("] did not thicken pen: got %v", k.cv.PenWidth)
	}
	if k.widthNotice.until.IsZero() {
		t.Fatal("] did not open the thickness popup")
	}
	if k.toast != "" {
		t.Fatalf("] should not use toast, got %q", k.toast)
	}
	firstFrom := k.widthNotice.from
	firstUntil := k.widthNotice.until

	// Pressing again while visible updates the width and extends the hold
	// without restarting the slide-in animation.
	time.Sleep(5 * time.Millisecond)
	k.press(0, "[")
	if k.widthNotice.from != firstFrom {
		t.Fatalf("repeat press restarted slide-in: from %v -> %v", firstFrom, k.widthNotice.from)
	}
	if !k.widthNotice.until.After(firstUntil) {
		t.Fatalf("repeat press did not extend hold: %v -> %v", firstUntil, k.widthNotice.until)
	}

	// Render the popup across tools and verify it clears after expiry.
	for _, tool := range []canvas.Tool{canvas.Pen, canvas.Highlighter, canvas.Eraser, canvas.Shape} {
		k.cv.SetTool(tool)
		label, val, _, frac := k.widthSummary()
		if label == "" || val == "" || frac < 0 || frac > 1 {
			t.Fatalf("tool %v: bad summary (%q, %q, %v)", tool, label, val, frac)
		}
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: k.widthNotice.from.Add(noticeIn),
			Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
		k.notices(gtx)
	}

	// After the popup fades out, notices clears it and stops asking for frames.
	var ops op.Ops
	after := k.widthNotice.until.Add(noticeOut + time.Millisecond)
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: after,
		Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
	k.notices(gtx)
	if !k.widthNotice.until.IsZero() {
		t.Fatal("thickness popup did not clear after expiry")
	}

	// While typing in a text field, [ and ] must stay text (not trigger the popup).
	var layoutOps op.Ops
	lgtx := layout.Context{Ops: &layoutOps, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(1200, 800)), Source: k.r.Source()}
	k.cv.Layout(lgtx)
	k.runAction(lgtx, actTable)
	if !k.typing(lgtx) {
		t.Fatal("expected typing=true while editing text")
	}
	beforeW := k.cv.PenWidth
	k.press(0, "]")
	if k.cv.PenWidth != beforeW || !k.widthNotice.until.IsZero() {
		t.Fatalf("] fired while typing: width %v->%v notice=%v", beforeW, k.cv.PenWidth, k.widthNotice.until)
	}
}
