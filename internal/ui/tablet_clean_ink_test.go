//go:build tabletpreview

package ui

import (
	"image"
	"testing"
	"time"

	"dot/internal/canvas"
	"dot/internal/document"
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestCleanInkSelectionAction(t *testing.T) {
	for _, size := range []image.Point{image.Pt(1280, 800), image.Pt(440, 800)} {
		t.Run(size.String(), func(t *testing.T) {
			d := document.New()
			p := d.Pages[0]
			middle := f32.Pt(300, 420)
			s := &document.Stroke{Tool: document.ToolPen, Color: document.Black, Width: 2}
			for i := range 13 {
				s.Points = append(s.Points, middle.Add(f32.Pt(float32(i-6)*2, float32(i%2)*.55)))
				s.Widths = append(s.Widths, 2)
			}
			p.TopLayer().Items = []document.Item{s}
			a := newKeyApp(t, d).App
			a.cv.SetTool(canvas.Select)
			a.cv.CentreOn(p, middle)
			var r input.Router
			frame := func() {
				var ops op.Ops
				gtx := layout.Context{Source: r.Source(), Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(), Constraints: layout.Exact(size)}
				a.handleClicks(gtx)
				a.canvasArea(gtx)
				r.Frame(&ops)
			}
			frame()
			a.cv.CentreOn(p, middle)
			frame()
			see := func() image.Rectangle {
				for _, n := range r.AppendSemantics(nil) {
					if n.Desc.Description == "Clean ink" && n.Desc.Gestures&input.ClickGesture != 0 {
						return n.Desc.Bounds
					}
				}
				return image.Rectangle{}
			}
			if !see().Empty() {
				t.Fatal("toolbar showed cleanup without a selection")
			}
			stamp := time.Second
			event := func(k pointer.Kind, offX, offY float32) {
				stamp += 20 * time.Millisecond
				buttons := pointer.ButtonPrimary
				if k == pointer.Release {
					buttons = 0
				}
				r.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, PointerID: 5, Buttons: buttons,
					Time: stamp, Position: f32.Pt(float32(size.X/2)+offX, float32(size.Y/2)+offY)})
				frame()
			}
			event(pointer.Press, -60, -40)
			event(pointer.Move, 60, -40)
			event(pointer.Move, 60, 40)
			event(pointer.Move, -60, 40)
			event(pointer.Release, -60, -40)
			frame()
			b := see()
			if b.Empty() || !(b.In(image.Rectangle{Max: size})) {
				t.Fatalf("cleanup isn't reachable at width %d: %v; selection=%v", size.X, b, a.cv.HasSelection())
			}
			at := f32.Pt(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
			for _, kind := range []pointer.Kind{pointer.Press, pointer.Release} {
				stamp += 20 * time.Millisecond
				r.Queue(pointer.Event{Kind: kind, Time: stamp, Source: pointer.Touch, PointerID: 8, Position: at})
				frame()
			}
			frame()
			if !d.Dirty || p.TopLayer().Items[0] == s || d.Edits != 1 {
				t.Fatalf("tapping Clean ink did not clean exactly once: %v", a.toast)
			}
			a.undo()
			frame()
			if p.TopLayer().Items[0] != s || a.hist.CanUndo() || !see().Empty() {
				t.Fatal("Undo didn't return original ink and dismiss selection controls")
			}
		})
	}
}
