//go:build !windows

package canvas

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"syscall"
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
	"dot/internal/ink"
	inp "dot/internal/input"
)

// Performance checks behind the README's numbers:
//
//	go test ./internal/canvas -run '^$' -bench . -benchmem
//	PERF=1 go test ./internal/canvas -run PerfWriting -v -timeout 30m

// perfStyles are the pen kinds measured: the stroke flags each one sets.
var perfStyles = []struct {
	name  string
	style ink.Style
	line  string // LineStyle
}{
	{"normal", ink.Fountain, ""},
	{"rainbow", ink.Rainbow, ""},
	{"glitter", ink.Glitter, ""},
	{"dashed", ink.Fountain, "dash"},
	{"dotted", ink.Fountain, "dot"},
}

// handwriting is the pen path of one written loop, i samples in.
func handwriting(at f32.Point, i int) f32.Point {
	a := float64(i) / 6
	return at.Add(f32.Pt(float32(30*math.Cos(a))+float32(i)/2, float32(25*math.Sin(a))))
}

// perfStroke is a finished 40-sample stroke, as the pen engine makes it.
func perfStroke(at f32.Point, style ink.Style, line string) *document.Stroke {
	e := ink.Engine{Cfg: ink.DefaultConfig(), Style: style, Base: 2}
	t := time.Second
	e.Begin(handwriting(at, 0), 0.5, true, t)
	for i := 1; i < 40; i++ {
		t += 8 * time.Millisecond
		e.Add(handwriting(at, i), 0.5, 0.3, t)
	}
	pts, ws := e.Finish(handwriting(at, 40))
	return &document.Stroke{Tool: document.ToolPen, Color: color.NRGBA{51, 102, 255, 255}, Width: 2, Style: line,
		Rainbow: style == ink.Rainbow, Glitter: style == ink.Glitter, Points: pts, Widths: ws}
}

// One pen sample while writing (smoothing, pressure shaping), with the
// live preview of the stroke so far rebuilt once a frame: every 4th sample
// at 240 samples a second.
func BenchmarkPenSample(b *testing.B) {
	e := ink.Engine{Cfg: ink.DefaultConfig(), Style: ink.Fountain, Base: 2}
	t := time.Second
	for i := 0; i < b.N; i++ {
		if i%400 == 0 { // a new stroke every 400 samples
			e.Begin(handwriting(f32.Pt(100, 100), 0), 0.5, true, t)
		}
		t += 4 * time.Millisecond
		pt := handwriting(f32.Pt(100, 100), i%400)
		e.Add(pt, 0.5, 0.3, t)
		if i%4 == 3 {
			e.Live(pt)
		}
	}
}

// Recording 100 strokes of each pen kind into a page's drawing (done once
// per change; frames replay the recording).
func BenchmarkDraw100Strokes(b *testing.B) {
	for _, st := range perfStyles {
		var items []document.Item
		for k := range 100 {
			items = append(items, perfStroke(f32.Pt(float32(60+k%10*70), float32(60+k/10*70)), st.style, st.line))
		}
		b.Run(st.name, func(b *testing.B) {
			c := &Canvas{}
			for i := 0; i < b.N; i++ {
				c.recordChunk(items, 0)
			}
		})
	}
}

func cpuTime() time.Duration {
	var ru syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

// TestPerfWriting writes 120 strokes of each pen kind through a real canvas,
// input router and GPU (headless), and reports the frame time as ink piles
// up, plus the CPU used per second of writing when the pen delivers one
// sample per frame (60/s) or every sample (240/s).
func TestPerfWriting(t *testing.T) {
	if os.Getenv("PERF") == "" {
		t.Skip("PERF not set")
	}
	const W, H = 1000, 1250
	win, err := headless.NewWindow(W, H)
	if err != nil {
		t.Skip(err)
	}
	defer win.Release()
	for _, st := range perfStyles {
		for _, perFrame := range []int{1, 4} {
			doc := document.New()
			c := New(doc, &document.History{}, inp.NewProvider(), material.NewTheme())
			c.PenStyle, c.LineStyle = st.style, st.line
			var r input.Router
			now := time.Now()
			frame := func(evs ...pointer.Event) time.Duration {
				for _, e := range evs {
					r.Queue(e)
				}
				now = now.Add(time.Second / 60)
				t0 := time.Now()
				var ops op.Ops
				gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: now,
					Constraints: layout.Exact(image.Pt(W, H)), Source: r.Source()}
				c.Layout(gtx)
				r.Frame(&ops)
				win.Frame(&ops)
				return time.Since(t0)
			}
			frame()
			var at time.Duration
			ev := func(k pointer.Kind, p f32.Point) pointer.Event {
				at += time.Second / 60 / time.Duration(perFrame)
				return pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: at}
			}
			report := ""
			var frames int
			var spent time.Duration
			cpu0 := cpuTime()
			for s := range 120 {
				origin := f32.Pt(float32(100+s%10*80), float32(150+s/10%14*70))
				var sum time.Duration
				n := 0
				sum += frame(ev(pointer.Press, handwriting(origin, 0)))
				n++
				for i := 1; i < 40; i += perFrame {
					var evs []pointer.Event
					for j := i; j < min(i+perFrame, 40); j++ {
						evs = append(evs, ev(pointer.Move, handwriting(origin, j)))
					}
					sum += frame(evs...)
					n++
				}
				sum += frame(ev(pointer.Release, handwriting(origin, 40)))
				n++
				frames += n
				spent += sum
				if s == 0 || s == 59 || s == 119 {
					report += fmt.Sprintf("  %d strokes: %.1f ms/frame", s+1, float64(sum.Microseconds())/float64(n)/1000)
				}
			}
			cpu := cpuTime() - cpu0
			// Writing at 60 frames a second: CPU time over the time written.
			pct := 100 * cpu.Seconds() / (float64(frames) / 60)
			fmt.Printf("%-8s %3d samples/s %s   CPU %.0f %% of a core\n", st.name, 60*perFrame, report, pct)
		}
	}
}
