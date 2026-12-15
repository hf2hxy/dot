package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/menubar"
)

func findItem(ms []menubar.Menu, id string) (menubar.Item, bool) {
	for _, m := range ms {
		for _, it := range m.Items {
			if it.ID == id {
				return it, true
			}
			for _, s := range it.Sub {
				if s.ID == id {
					return s, true
				}
			}
		}
	}
	return menubar.Item{}, false
}

func TestMenus(t *testing.T) {
	resetKeys()
	defer resetKeys()
	for _, native := range []bool{true, false} {
		seen := map[string]bool{}
		for _, m := range menus(menuState{recent: []string{"/a.dott"}}, native) {
			for _, it := range m.Items {
				if it.Label != "" && it.ID == "" {
					t.Errorf("%s does nothing", it.Label)
				}
				if it.ID != "" && seen[it.ID] {
					t.Errorf("%s is there twice", it.ID)
				}
				seen[it.ID] = true
			}
		}
	}
	at := func(st menuState, id string) menubar.Item {
		t.Helper()
		it, ok := findItem(menus(st, true), id)
		if !ok {
			t.Fatalf("no %s", id)
		}
		return it
	}
	pen := "act:" + string(actPen)
	if !at(menuState{home: true}, pen).Off || at(menuState{}, pen).Off || !at(menuState{busy: true}, pen).Off {
		t.Error("the pen is for notebooks")
	}
	if !at(menuState{tool: canvas.Pen}, pen).On {
		t.Error("the pen isn't ticked")
	}
	if at(menuState{}, "act:"+string(actGoTemplates)).Off {
		t.Error("Templates should open from a notebook")
	}
	if !at(menuState{}, "copy").Off || at(menuState{sel: true}, "copy").Off || at(menuState{home: true, typing: true}, "copy").Off {
		t.Error("Copy is for a selection or a text field")
	}
	if at(menuState{busy: true}, menubar.Quit).Off {
		t.Error("Quit must always work")
	}
	// Keys people change show.
	setKey(actPen, kb(0, "Q"))
	if it := at(menuState{}, pen); it.Key != 'q' || it.Mods != 0 {
		t.Errorf("the pen's key is %q", it.Key)
	}
}

// The menus we draw (Windows and Linux): click through them.
func TestMenuBar(t *testing.T) {
	defer applyTheme(false, nil)
	k := newKeyApp(t, document.New())
	a := k.App
	a.isPane, a.results = true, make(chan func(), 64)
	a.cfg.Recent = []string{"/x/Physics.dott", "/x/Maths.dott"}
	m := &menuWindow{cmds: make(chan string, 8), wake: func() {}}
	m.state.Store(&menuState{})
	var r input.Router
	var ops op.Ops
	size, dp := image.Pt(1200, 800), float32(1)
	now := time.Now()
	frame := func() {
		ops.Reset()
		now = now.Add(30 * time.Millisecond)
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: dp, PxPerSp: dp}, Now: now, Constraints: layout.Exact(size), Source: r.Source()}
		m.run(gtx, a)
		m.layout(gtx, a, true)
		m.note(gtx, a)
		r.Frame(&ops)
	}
	move := func(x, y float32) {
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(x, y)})
		frame()
		frame()
	}
	click := func(x, y float32) {
		move(x, y)
		r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(x, y)})
		frame()
		frame()
		frame()
	}
	ink := func() int { return len(a.doc.Pages[0].Layers[0].Items) }
	frame()
	frame()
	click(20, 14)
	if m.bar.open != 1 {
		t.Fatalf("menu %d is open", m.bar.open)
	}
	x := float32(0) // Tools, by pointing along the bar
	for x = 20; x < 400 && m.bar.open != 5; x += 4 {
		move(x, 14)
	}
	if m.bar.open != 5 {
		t.Fatal("can't reach Tools")
	}
	a.cv.SetTool(canvas.Pen)
	move(x, 14)
	pick := func(id string) {
		t.Helper()
		for y := float32(32); y < 780; y += 6 {
			move(x+30, y)
			if c := m.bar.items[id]; c != nil && c.Hovered() {
				click(x+30, y)
				return
			}
		}
		t.Fatalf("can't reach %s", id)
	}
	pick("act:" + string(actEraser))
	if a.cv.Tool != canvas.Eraser || m.bar.open != 0 {
		t.Errorf("tool %v, menu %d", a.cv.Tool, m.bar.open)
	}
	// Outside, or Esc, closes it and does nothing else.
	a.cv.SetTool(canvas.Pen)
	click(20, 14)
	click(700, 500)
	if m.bar.open != 0 || ink() != 0 {
		t.Errorf("menu %d, %d strokes", m.bar.open, ink())
	}
	click(20, 14)
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	if m.bar.open != 0 {
		t.Error("Esc didn't close it")
	}
	// Home's pages, from a notebook.
	m.choose("act:" + string(actGoTemplates))
	frame()
	frame()
	if !a.home || !a.homeUI.gallery {
		t.Error("Templates didn't open")
	}
	// Select All and Cut, in the search box.
	a.leavePages()
	a.homeUI.search.SetText("hello")
	a.homeUI.searchFocus = true
	frame()
	frame()
	m.choose("selectAll")
	frame()
	if s := a.homeUI.search.SelectedText(); s != "hello" {
		t.Errorf("selected %q", s)
	}
	m.choose("cut")
	frame()
	if s := a.homeUI.search.Text(); s != "" {
		t.Errorf("after Cut: %q", s)
	}

	if dir := os.Getenv("UI_SNAP"); dir != "" {
		a.home = false
		for _, light := range []bool{false, true} {
			applyTheme(light, a.th)
			size, dp = image.Pt(2400, 1500), 2
			frame()
			m.bar.open = 1
			for range 6 {
				frame()
			}
			win, err := headless.NewWindow(size.X, size.Y)
			if err != nil {
				t.Skip(err)
			}
			win.Frame(&ops)
			img := image.NewRGBA(image.Rectangle{Max: size})
			win.Screenshot(img)
			win.Release()
			f, _ := os.Create(filepath.Join(dir, "menubar-"+themeName(light)+".png"))
			png.Encode(f, img)
			f.Close()
		}
	}
}
