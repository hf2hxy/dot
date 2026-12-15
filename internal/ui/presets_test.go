package ui

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/export"
	"dot/internal/settings"
)

// Every preset is compared with the copy kept in testdata/presets, so a
// changed design is noticed. After changing one on purpose:
//
//	UPDATE_PRESETS=1 go test ./internal/ui -run TestPresetSnapshots
//
// UI_SNAP=/dir also writes each as drawn (and print-friendly) to PNG, PDF
// and .xopp, to look at.
func TestPresetSnapshots(t *testing.T) {
	for _, tpl := range newPresets() {
		t.Run(tpl.name, func(t *testing.T) {
			d := tpl.build()
			file := filepath.Join("testdata", "presets", strings.ReplaceAll(strings.ToLower(tpl.name), " ", "-")+".xopp")
			if os.Getenv("UPDATE_PRESETS") != "" {
				var buf bytes.Buffer
				if err := document.Save(&buf, d); err != nil {
					t.Fatal(err)
				}
				os.MkdirAll(filepath.Dir(file), 0o755)
				if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := document.OpenFile(file)
			if err != nil {
				t.Fatal(err)
			}
			samePage(t, d.Pages[0], want.Pages[0])
			if dir := os.Getenv("UI_SNAP"); dir != "" {
				snapPage(t, filepath.Join(dir, tpl.name), d.Pages[0])
				snapPage(t, filepath.Join(dir, tpl.name+" print"), export.PrintFriendly(d.Pages[0]))
			}
		})
	}
}

// samePage compares got with want, allowing for rounding that differs
// between processors.
func samePage(t *testing.T, got, want *document.Page) {
	t.Helper()
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 0.05 }
	if !near(got.Width, want.Width) || !near(got.Height, want.Height) || got.Preset() != want.Preset() ||
		got.Background.Color != want.Background.Color || got.Background.Style != want.Background.Style {
		t.Fatalf("page or paper changed")
	}
	a, b := got.Layers[0].Items, want.Layers[0].Items
	if len(a) != len(b) {
		t.Fatalf("%d items, want %d", len(a), len(b))
	}
	for i := range a {
		switch g := a[i].(type) {
		case *document.Stroke:
			w, ok := b[i].(*document.Stroke)
			if !ok || g.Color != w.Color || g.Fill != w.Fill || !near(g.Width, w.Width) || len(g.Points) != len(w.Points) {
				t.Fatalf("stroke %d changed", i)
			}
			for j, p := range g.Points {
				if !near(p.X, w.Points[j].X) || !near(p.Y, w.Points[j].Y) {
					t.Fatalf("stroke %d: point %d at %v, want %v", i, j, p, w.Points[j])
				}
			}
		case *document.RawElement:
			w, ok := b[i].(*document.RawElement)
			if !ok || g.Text() != w.Text() || g.Attr("font") != w.Attr("font") || g.Color() != w.Color() ||
				!near(g.Float("size"), w.Float("size")) || !near(g.Float("x"), w.Float("x")) || !near(g.Float("y"), w.Float("y")) {
				t.Fatalf("text %d (%q) changed", i, g.Text())
			}
		}
	}
}

func snapPage(t *testing.T, name string, p *document.Page) {
	t.Helper()
	d := &document.Document{Pages: []*document.Page{p}}
	for ext, write := range map[string]func(f *os.File) error{
		".png":  func(f *os.File) error { return export.PNG(f, p, 1.2) },
		".pdf":  func(f *os.File) error { return export.FinalPDF(f, d) },
		".xopp": func(f *os.File) error { return document.Save(f, d) },
	} {
		f, err := os.Create(name + ext)
		if err != nil {
			t.Fatal(err)
		}
		if err := write(f); err != nil {
			t.Log(err)
		}
		f.Close()
	}
}

// The rules every preset keeps, at any page size it may be applied to.
func TestPresetRules(t *testing.T) {
	for _, ps := range presets {
		for _, sz := range [][2]float32{{595, 842}, {842, 595}, {420, 595}, {1224, 792}, {28, 28}} {
			p := ps.page(sz[0], sz[1])
			if p.Preset() != ps.name || len(p.TopLayer().Items) != 0 {
				t.Fatalf("%s: preset %q, %d items on the ink layer", ps.name, p.Preset(), len(p.TopLayer().Items))
			}
			for _, it := range p.Layers[0].Items {
				if !document.IsLocked(it) {
					t.Fatalf("%s: an item isn't locked", ps.name)
				}
				switch it := it.(type) {
				case *document.Stroke:
					for _, pt := range it.Points {
						if math.IsNaN(float64(pt.X + pt.Y)) {
							t.Fatalf("%s at %v: bad point", ps.name, sz)
						}
					}
				case *document.RawElement:
					if fam, _, _ := canvas.ParseFont(it.Attr("font")); it.Name != "text" || !canvas.IsHandwriting(fam) {
						t.Fatalf("%s: %s in %q isn't text in a bundled font", ps.name, it.Name, it.Attr("font"))
					}
				}
			}
		}
	}
}

func presetApp(t *testing.T) *App {
	t.Helper()
	a := exportTestApp(1)
	a.exportUI.on = false
	a.cfg = settings.Default()
	a.penPicker, a.paperPicker, a.fillPicker = newColorPicker(), newColorPicker(), newColorPicker()
	a.setDocument(document.New(), "")
	return a
}

func TestPresetPen(t *testing.T) {
	a := presetApp(t)
	for _, tpl := range newPresets() {
		a.cv.PenColor = penPalette[0]
		a.setDocument(tpl.build(), "")
		light := document.IsDark(a.doc.Pages[0].Background.Color) && tpl.name != "Pinboard"
		if got := !document.IsDark(a.cv.PenColor); got != light {
			t.Errorf("%s: light pen = %v", tpl.name, got)
		}
	}
	// Pinboard's cards are what's written on, however the page is turned.
	for _, ps := range presets {
		if ps.name == "Pinboard" && (ps.page(595, 842).DarkGround() || ps.page(842, 595).DarkGround()) {
			t.Error("Pinboard counts as dark to write on")
		}
	}
}

func presetNamed(name string) preset {
	for _, ps := range presets {
		if ps.name == name {
			return ps
		}
	}
	panic(name)
}

func TestApplyPreset(t *testing.T) {
	a := presetApp(t)
	p := a.doc.Pages[0]
	inkStroke := &document.Stroke{Tool: document.ToolPen, Width: 1, Points: []f32.Point{{X: 10, Y: 10}, {X: 50, Y: 50}}}
	p.TopLayer().Items = []document.Item{inkStroke}
	before := p.Format()

	a.applyPreset(presetNamed("Legal pad"))
	legal := len(p.Layers[0].Items)
	a.applyPreset(presetNamed("Midnight"))
	if p.Preset() != "Midnight" || len(p.Layers) != 2 || p.TopLayer().Items[0] != document.Item(inkStroke) || document.IsDark(a.cv.PenColor) {
		t.Fatalf("Midnight: preset %q, %d layers", p.Preset(), len(p.Layers))
	}
	if n := a.newPageLikeCurrent(); n.Preset() != "Midnight" || len(n.TopLayer().Items) != 0 {
		t.Fatal("a new page didn't copy the preset")
	}
	a.undo()
	if !document.IsDark(a.cv.PenColor) {
		t.Fatal("undo to light paper left a light pen")
	}
	a.redo()
	if document.IsDark(a.cv.PenColor) {
		t.Fatal("redo to dark paper left a dark pen")
	}
	a.undo()
	if p.Preset() != "Legal pad" || len(p.Layers[0].Items) != legal {
		t.Fatal("undo didn't bring Legal pad back")
	}

	// An unlocked decoration is the user's: it outlives the preset.
	p.Layers[0].Items[0] = document.WithLock(p.Layers[0].Items[0], false)
	a.setPaperStyle(document.StyleGraph)
	if p.Preset() != "" || p.Background.Color != document.White || p.Background.Style != document.StyleGraph || len(p.Layers) != 2 || len(p.Layers[0].Items) != 1 {
		t.Fatalf("plain paper: preset %q, %d layers", p.Preset(), len(p.Layers))
	}
	for a.hist.CanUndo() {
		a.hist.Undo(a.doc)
	}
	if len(p.Layers) != 1 || p.Background.Color != before.Background.Color || p.Background.Style != before.Background.Style {
		t.Fatal("undoing everything didn't restore the page")
	}

	// A PDF page keeps its paper.
	p.Background.Type = "pdf"
	a.applyPreset(presetNamed("Terracotta"))
	if p.Preset() != "" || a.hist.CanUndo() {
		t.Fatal("a PDF page took a preset")
	}
}

// Highlighter shows on a card that's part of the paper.
func TestHighlightOverPreset(t *testing.T) {
	p := presetNamed("Pinboard").page(842, 595)
	hl := &document.Stroke{Tool: document.ToolHighlighter, Points: []f32.Point{{X: 1, Y: 1}, {X: 2, Y: 2}}}
	p.TopLayer().Items = []document.Item{hl}
	under, over := p.SplitHighlights(nil)
	if len(over) != 0 || under[len(under)-1] != document.Item(hl) {
		t.Fatal("the preset hides the highlighter")
	}
}

func TestPrintFriendly(t *testing.T) {
	a := presetApp(t)
	a.exportPDF()
	a.doc.Pages = []*document.Page{presetNamed("Chalkboard").page(842, 595).Page, presetNamed("Pinboard").page(842, 595).Page}
	white := &document.Stroke{Tool: document.ToolPen, Color: document.White, Width: 2, Points: []f32.Point{{X: 100, Y: 200}, {X: 200, Y: 200}}}
	black := &document.Stroke{Tool: document.ToolPen, Color: penPalette[0], Width: 2, Points: white.Points}
	a.doc.Pages[0].TopLayer().Items = []document.Item{white}
	a.doc.Pages[1].TopLayer().Items = []document.Item{black}
	key := a.exportKey([]int{0, 1})
	a.exportUI.print.Value = true
	if a.exportKey([]int{0, 1}) == key {
		t.Error("the toggle doesn't rebuild the PDF")
	}
	d := a.exportJob([]int{0, 1}, "").document()
	for i, p := range d.Pages {
		if p.Background.Color != document.White {
			t.Errorf("page %d: paper %v", i, p.Background.Color)
		}
		if c := p.TopLayer().Items[0].(*document.Stroke).Color; !document.IsDark(c) {
			t.Errorf("page %d: ink %v on white", i, c)
		}
		if len(p.Layers[0].Items) != len(a.doc.Pages[i].Layers[0].Items) {
			t.Errorf("page %d lost lines", i)
		}
		for _, it := range p.Layers[0].Items {
			if s, ok := it.(*document.Stroke); ok && s.FillArea() > 0.05*p.Width*p.Height {
				t.Errorf("page %d: a big fill is left", i)
			}
		}
	}
	if white.Color != document.White || !document.IsDark(a.doc.Pages[0].Background.Color) {
		t.Error("the notebook itself changed")
	}
	// Light papers keep their colour.
	legal := presetNamed("Legal pad")
	if export.PrintFriendly(legal.page(595, 842).Page).Background.Color != legal.paper {
		t.Error("light paper was whitened")
	}
}

// The previews' memory is given back on leaving Home and Page setup.
func TestPreviewsFreed(t *testing.T) {
	a := presetApp(t)
	freed := make(chan struct{}, 2)
	for _, list := range []*[]*template{&a.templates, &a.presets} {
		*list = newPresets()
		tpl := (*list)[0]
		tpl.page = tpl.build().Pages[0]
		th := a.templateThumb(tpl, 60, 80)
		for !th.done.Load() {
			time.Sleep(5 * time.Millisecond)
		}
		runtime.AddCleanup(th, func(c chan struct{}) { c <- struct{}{} }, freed)
	}
	a.homeShown, a.home, a.showSetup = true, false, false
	a.pageChanges() // into a notebook, Page setup closed
	if a.templates != nil || a.presets != nil {
		t.Fatal("previews kept")
	}
	for i := range 2 {
		runtime.GC()
		select {
		case <-freed:
		case <-time.After(5 * time.Second):
			t.Fatalf("only %d of 2 previews were freed", i)
		}
	}
}

// UI_SNAP=/dir go test ./internal/ui -run PresetUISnapshot
// draws Home's templates and Page setup in both themes.
func TestPresetUISnapshot(t *testing.T) {
	dir := os.Getenv("UI_SNAP")
	if dir == "" {
		t.Skip("UI_SNAP not set")
	}
	defer applyTheme(false, nil)
	a := presetApp(t)
	a.applyPreset(presetNamed("Botanical"))
	a.setupList.Axis = layout.Vertical
	for name, light := range map[string]bool{"dark": false, "light": true} {
		applyTheme(light, a.th)
		for _, v := range []struct {
			name string
			w, h int
			dp   float32
			draw func(gtx C)
		}{
			{"home", 2400, 1100, 2, func(gtx C) { a.homeGallery(gtx) }},
			{"home-narrow", 900, 900, 1.25, func(gtx C) { a.homeGallery(gtx) }},
			{"setup", 640, 1800, 2, func(gtx C) { a.setupPanel(gtx) }},
		} {
			win, err := headless.NewWindow(v.w, v.h)
			if err != nil {
				t.Skip(err)
			}
			img := image.NewRGBA(image.Rect(0, 0, v.w, v.h))
			for range 2 { // the previews arrive in between
				var ops op.Ops
				gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: v.dp, PxPerSp: v.dp}, Now: time.Now(),
					Constraints: layout.Constraints{Max: image.Pt(v.w, v.h)}}
				paint.Fill(gtx.Ops, cSurface)
				v.draw(gtx)
				win.Frame(&ops)
				time.Sleep(1500 * time.Millisecond)
			}
			win.Screenshot(img)
			win.Release()
			f, _ := os.Create(filepath.Join(dir, "ui-"+v.name+"-"+name+".png"))
			png.Encode(f, img)
			f.Close()
		}
	}
}
