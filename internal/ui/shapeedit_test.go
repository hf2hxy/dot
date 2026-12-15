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
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/ink"
	dotinput "dot/internal/input"
	"dot/internal/settings"
)

func shapeApp(t *testing.T) *App {
	th := material.NewTheme()
	th.Shaper = canvas.Shaper()
	doc := document.New()
	box := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2, Shape: "Rectangle",
		Fill: penPalette[3], Points: ink.Build(ink.Rect, f32.Pt(100, 100), f32.Pt(220, 180))}
	doc.Pages[0].TopLayer().Items = []document.Item{box}
	hist := &document.History{}
	in := dotinput.NewProvider()
	a := &App{th: th, doc: doc, hist: hist, in: in, cv: canvas.New(doc, hist, in, th),
		cfg: settings.Default(), penPicker: newColorPicker(), paperPicker: newColorPicker(), fillPicker: newColorPicker()}
	a.styleList.Axis = layout.Vertical
	a.cv.SetTool(canvas.Select)
	a.cv.SelectAll()
	if !a.cv.HasSelection() {
		t.Fatal("nothing selected")
	}
	return a
}

// The Select panel lays out its shape controls, and a width typed in
// the W field (then Return) stretches the shape.
func TestShapePanelEditsWidth(t *testing.T) {
	a := shapeApp(t)
	var r input.Router
	frame := func() {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
			Constraints: layout.Exact(image.Pt(1200, 900)), Source: r.Source()}
		a.editShape(gtx)
		a.stylePanel(gtx)
		r.Frame(&ops)
	}
	frame()
	if got := a.boxUI.w.Text(); got != "120" {
		t.Fatalf("W field shows %q, want 120", got)
	}
	a.boxUI.w.SetText("300")
	a.applyBoxField(&a.boxUI.w, mustBox(t, a))
	frame()
	b := mustBox(t, a)
	if w, h := b.Max.X-b.Min.X, b.Max.Y-b.Min.Y; w < 299.9 || w > 300.1 || h < 79.9 || h > 80.1 {
		t.Fatalf("box %vx%v, want 300x80", w, h)
	}
	if a.boxUI.w.Text() != "300" {
		t.Fatalf("W field shows %q after the change", a.boxUI.w.Text())
	}
}

func mustBox(t *testing.T, a *App) document.Rect {
	b, ok := a.cv.SelectionBox()
	if !ok {
		t.Fatal("no selection")
	}
	return b
}

// UI_SNAP=/out go test ./internal/ui -run ShapePanelSnapshot renders the
// Select panel for a selected shape.
func TestShapePanelSnapshot(t *testing.T) {
	dir := os.Getenv("UI_SNAP")
	if dir == "" {
		t.Skip("UI_SNAP not set")
	}
	a := shapeApp(t)
	w, h := 1300, 1500
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skip(err)
	}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(w, h))}
	a.editShape(gtx)
	ops.Reset()
	at(gtx, layout.N, layout.Inset{Top: 20}, a.stylePanel) // as the app places it
	win.Frame(&ops)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	win.Screenshot(img)
	f, _ := os.Create(filepath.Join(dir, "shape-panel.png"))
	png.Encode(f, img)
	f.Close()
}
