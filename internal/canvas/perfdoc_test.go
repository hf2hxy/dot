//go:build !windows

package canvas

import (
	"fmt"
	"image"
	"os"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/document"
	inp "dot/internal/input"
)

// TestPerfNotebook uses each tool on a real notebook, and reports the time a
// frame takes and the CPU used at 60 frames a second:
//
//	NOTEBOOK=copy.dott go test ./internal/canvas -run PerfNotebook -v -cpuprofile cpu.out
func TestPerfNotebook(t *testing.T) {
	path := os.Getenv("NOTEBOOK")
	if path == "" {
		t.Skip("NOTEBOOK not set")
	}
	const W, H = 2400, 1400
	win, err := headless.NewWindow(W, H)
	if err != nil {
		t.Skip(err)
	}
	defer win.Release()
	for _, zoom := range []float32{0.4, 1, 2.5} {
		for _, tool := range []struct {
			name string
			t    Tool
		}{{"still", Pen}, {"hover", Pen}, {"pen", Pen}, {"highlighter", Highlighter}, {"eraser", Eraser}, {"partial", Eraser}, {"select", Select}, {"shape", Shape}, {"laser", Laser}} {
			doc, err := document.OpenFile(path)
			if err != nil {
				t.Fatal(err)
			}
			c := New(doc, &document.History{}, inp.NewProvider(), material.NewTheme())
			c.Tool, c.Zoom = tool.t, zoom
			if tool.name == "partial" {
				c.EraserMode = ErasePartial
			}
			var r input.Router
			now := time.Now()
			var at time.Duration
			frame := func(evs ...pointer.Event) {
				for _, e := range evs {
					r.Queue(e)
				}
				now = now.Add(time.Second / 60)
				var ops op.Ops
				c.Layout(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: now,
					Constraints: layout.Exact(image.Pt(W, H)), Source: r.Source()})
				r.Frame(&ops)
				win.Frame(&ops)
			}
			ev := func(k pointer.Kind, p f32.Point) pointer.Event {
				at += time.Second / 60
				e := pointer.Event{Kind: k, Source: pointer.Mouse, Position: p, Time: at}
				if tool.name != "hover" {
					e.Buttons = pointer.ButtonPrimary
				}
				return e
			}
			for range 5 {
				frame()
			}
			cpu0, t0, n := cpuTime(), time.Now(), 0
			var worst time.Duration
			do := func(evs ...pointer.Event) {
				s := time.Now()
				frame(evs...)
				worst = max(worst, time.Since(s))
				n++
			}
			for s := range 6 {
				o := f32.Pt(float32(800+s*110), float32(400+s*90))
				switch tool.name {
				case "still":
					for range 42 {
						do()
					}
				case "hover":
					for i := range 42 {
						do(ev(pointer.Move, handwriting(o, i)))
					}
				default:
					do(ev(pointer.Press, o))
					for i := range 40 {
						do(ev(pointer.Move, handwriting(o, i)))
					}
					do(ev(pointer.Release, handwriting(o, 40)))
				}
			}
			cpu := cpuTime() - cpu0
			fmt.Printf("zoom %.1f %-12s %5.1f ms/frame, worst %4.0f   CPU %4.0f%% at 60/s\n", zoom, tool.name,
				time.Since(t0).Seconds()*1000/float64(n), worst.Seconds()*1000, 100*cpu.Seconds()/(float64(n)/60))
		}
	}
}
