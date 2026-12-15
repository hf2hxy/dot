package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"dot/internal/stats"
)

// Monthly recaps and the year in review: a picture of how a month (or a
// year) went, made by itself once it's over and kept in the notebook
// folder's Recaps folder, ready to share. They can also be seen, and
// saved again, from Analytics.

// The recap is a fixed card, 540 × 675 dp (1080 × 1350 px: a phone-sized
// portrait), always in the dark look so every recap matches.
const recapW, recapH = 540, 675

var (
	rcBG    = rgb(0x121318)
	rcCard  = rgb(0x1b1c22)
	rcLine  = rgb(0x2a2b33)
	rcText  = rgb(0xf1f0f6)
	rcMuted = rgb(0x9c9bab)
)

func rcHeat(sec int64) color.NRGBA {
	if sec <= 0 {
		return rcLine
	}
	return heatShade(sec, heatDarkStops)
}

func rcLabel(gtx C, th *material.Theme, s string, col color.NRGBA, size float32, w font.Weight) D {
	l := material.Body1(th, s)
	l.Color, l.TextSize, l.Font.Weight, l.MaxLines = col, unit.Sp(size), w, 1
	return l.Layout(gtx)
}

// recapFile names a recap's picture in the Recaps folder.
func recapFile(r stats.Recap) string {
	if r.Year {
		return r.Key + " Year in review.png"
	}
	return r.Key + " " + r.From.Format("January") + " recap.png"
}

// drawRecap draws recap r as the card (in dp, from 0,0).
func drawRecap(gtx C, th *material.Theme, r stats.Recap) D {
	w, h := gtx.Dp(recapW), gtx.Dp(recapH)
	gtx.Constraints = layout.Exact(image.Pt(w, h))
	all := image.Rect(0, 0, w, h)
	defer clip.UniformRRect(all, gtx.Dp(28)).Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, rcBG, clip.Rect(all).Op())
	// Light from the top-left (violet) and the top-right (pink).
	paint.LinearGradientOp{Stop1: f32.Pt(0, 0), Color1: withAlpha(hueViolet, 0x55), Stop2: f32.Pt(float32(w)*0.35, float32(h)*0.45), Color2: withAlpha(hueViolet, 0)}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	paint.LinearGradientOp{Stop1: f32.Pt(float32(w), 0), Color1: withAlpha(huePink, 0x40), Stop2: f32.Pt(float32(w)*0.6, float32(h)*0.4), Color2: withAlpha(huePink, 0)}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)

	kind, accent := "MONTHLY RECAP", hueViolet
	if r.Year {
		kind, accent = "YEAR IN REVIEW", huePink
	}
	tile := func(label, value, sub string, c color.NRGBA) layout.Widget {
		return func(gtx C) D {
			m := recordWidget(gtx, func(gtx C) D {
				return layout.UniformInset(14).Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return rcLabel(gtx, th, label, c, 11.5, font.Bold) }),
						layout.Rigid(func(gtx C) D {
							return layout.Inset{Top: 4}.Layout(gtx, func(gtx C) D { return rcLabel(gtx, th, value, rcText, 19, font.Bold) })
						}),
						layout.Rigid(func(gtx C) D { return rcLabel(gtx, th, sub, rcMuted, 11.5, font.Normal) }),
					)
				})
			})
			rr := image.Rectangle{Max: m.dims.Size}
			paint.FillShape(gtx.Ops, rcCard, clip.UniformRRect(rr, gtx.Dp(14)).Op(gtx.Ops))
			paint.FillShape(gtx.Ops, withAlpha(c, 0x40), clip.Stroke{Path: clip.UniformRRect(rr, gtx.Dp(14)).Path(gtx.Ops), Width: 1}.Op())
			m.call.Add(gtx.Ops)
			return m.dims
		}
	}
	pair := func(a, b layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx C) D {
				half := (gtx.Constraints.Max.X - gtx.Dp(10)) / 2
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx C) D { gtx.Constraints = layout.Exact(image.Pt(half, gtx.Dp(84))); return a(gtx) }),
					layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gtx.Dp(10), 0)} }),
					layout.Rigid(func(gtx C) D { gtx.Constraints = layout.Exact(image.Pt(half, gtx.Dp(84))); return b(gtx) }),
				)
			})
		})
	}
	best, bestSub := "—", "no writing yet"
	if r.Best > 0 {
		best, bestSub = fmtDur(r.Best), r.BestDay.Format("Mon 2 Jan")
	}
	pen, penSub := "—", "no pens yet"
	if r.Pen != "" {
		pen, penSub = r.Pen, stats.Commas(r.PenStrokes)+" strokes"
	}

	return layout.UniformInset(30).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			// dot! and what this is.
			layout.Rigid(func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						was := lightTheme // the recap is always dark: the white mark
						lightTheme = false
						defer func() { lightTheme = was }()
						return logoMark(gtx, gtx.Dp(22))
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D { return rcLabel(gtx, th, "xynote", rcText, 15, font.Bold) })
					}),
					layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
					layout.Rigid(func(gtx C) D { return rcLabel(gtx, th, kind, accent, 11.5, font.Bold) }),
				)
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 18}.Layout(gtx, func(gtx C) D { return rcLabel(gtx, th, r.Title, rcText, 34, font.Bold) })
			}),
			// The big number.
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 10, Bottom: 18}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return rcLabel(gtx, th, fmtDur(r.Total), lighten(hueViolet), 30, font.Bold) }),
						layout.Rigid(func(gtx C) D {
							return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D { return rcLabel(gtx, th, "of writing", rcMuted, 14, font.Normal) })
						}),
					)
				})
			}),
			pair(tile("ACTIVE DAYS", fmt.Sprintf("%d of %d", r.ActiveDays, r.Days), "days with writing", hueBlue),
				tile("LONGEST STREAK", fmt.Sprintf("%d %s", r.Streak, plural2(r.Streak, "day", "days")), "in a row", hueOrange)),
			pair(tile("BUSIEST DAY", best, bestSub, hueTeal),
				tile("FAVOURITE PEN", pen, penSub, huePink)),
			// The month as a calendar, or the year as bars.
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 6, Bottom: 16}.Layout(gtx, func(gtx C) D {
					if r.Year {
						return recapBars(gtx, th, r)
					}
					return recapCalendar(gtx, th, r)
				})
			}),
			layout.Flexed(1, func(gtx C) D { return D{Size: gtx.Constraints.Min} }),
			// Badges earned in it.
			layout.Rigid(func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						msg := fmt.Sprintf("%d %s earned", len(r.Badges), plural2(len(r.Badges), "badge", "badges"))
						return rcLabel(gtx, th, msg, rcText, 13.5, font.SemiBold)
					}),
					layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gtx.Dp(12), 0)} }),
					layout.Rigid(func(gtx C) D {
						var ch []layout.FlexChild
						for i, b := range r.Badges {
							if i == 7 {
								break
							}
							ch = append(ch, layout.Rigid(func(gtx C) D {
								return layout.Inset{Right: 6}.Layout(gtx, func(gtx C) D { return medal(gtx, b, gtx.Dp(30), true) })
							}))
						}
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
					}),
				)
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: 16}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							return rcLabel(gtx, th, fmt.Sprintf("Level %d · %s", r.Level, stats.LevelName(r.Level)), lighten(huePink), 12.5, font.SemiBold)
						}),
						layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
						layout.Rigid(func(gtx C) D { return rcLabel(gtx, th, "made with xynote", rcMuted, 11.5, font.Normal) }),
					)
				})
			}),
		)
	})
}

// recapCalendar is the month as a grid: a column per weekday.
func recapCalendar(gtx C, th *material.Theme, r stats.Recap) D {
	gap := gtx.Dp(6)
	cell := min((gtx.Constraints.Max.X-6*gap)/7, gtx.Dp(30))
	x0 := (gtx.Constraints.Max.X - (7*cell + 6*gap)) / 2 // centred
	rows := 0
	lead := int(r.From.Weekday()+6) % 7 // Monday first
	for day := r.From; !day.After(r.To); day = day.AddDate(0, 0, 1) {
		i := lead + day.Day() - 1
		row, col := i/7, i%7
		rows = max(rows, row+1)
		rr := image.Rectangle{Min: image.Pt(x0+col*(cell+gap), gtx.Dp(20)+row*(cell+gap))}
		rr.Max = rr.Min.Add(image.Pt(cell, cell))
		paint.FillShape(gtx.Ops, rcHeat(r.Daily[day.Format("2006-01-02")]), clip.UniformRRect(rr, gtx.Dp(5)).Op(gtx.Ops))
	}
	for i, n := range []string{"M", "T", "W", "T", "F", "S", "S"} {
		t := offset(gtx, x0+i*(cell+gap)+cell/2-gtx.Dp(4), 0)
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(24), gtx.Dp(20))}
		rcLabel(g, th, n, rcMuted, 10.5, font.Normal)
		t.Pop()
	}
	return D{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(20)+rows*(cell+gap)-gap)}
}

// recapBars is the year as twelve bars, one per month.
func recapBars(gtx C, th *material.Theme, r stats.Recap) D {
	var top int64
	for _, v := range r.Months {
		top = max(top, v)
	}
	gap := gtx.Dp(8)
	bw := (gtx.Constraints.Max.X - 11*gap) / 12
	hMax := gtx.Dp(120)
	for m, v := range r.Months {
		x := m * (bw + gap)
		bh := 0
		if top > 0 {
			bh = max(gtx.Dp(6), int(float64(hMax)*float64(v)/float64(top)))
		}
		track := image.Rect(x, 0, x+bw, hMax)
		paint.FillShape(gtx.Ops, rcLine, clip.UniformRRect(track, gtx.Dp(6)).Op(gtx.Ops))
		if v > 0 {
			bar := image.Rect(x, hMax-bh, x+bw, hMax)
			gradient(gtx, bar, hueViolet, huePink, clip.UniformRRect(bar, gtx.Dp(6)).Op(gtx.Ops))
		}
		t := offset(gtx, x+bw/2-gtx.Dp(4), hMax+gtx.Dp(6))
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(24), gtx.Dp(20))}
		rcLabel(g, th, time.Month(m + 1).String()[:1], rcMuted, 10.5, font.Normal)
		t.Pop()
	}
	return D{Size: image.Pt(gtx.Constraints.Max.X, hMax+gtx.Dp(22))}
}

// recapPNG draws recap r into a 1080 × 1350 picture, with the same GPU
// renderer as the screen. It runs on the UI goroutine (icons and the
// text shaper aren't safe to share with another).
func (a *App) recapPNG(r stats.Recap) ([]byte, error) {
	const px = 2
	w, h := recapW*px, recapH*px
	win, err := headless.NewWindow(w, h)
	if err != nil {
		return nil, err
	}
	defer win.Release()
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: px, PxPerSp: px}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(w, h))}
	paint.Fill(gtx.Ops, rcBG) // the rounded corners sit on the card's own colour
	drawRecap(gtx, a.th, r)
	if err := win.Frame(&ops); err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := win.Screenshot(img); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	err = png.Encode(&buf, img)
	return buf.Bytes(), err
}

// recapDir is where recaps are kept: Recaps in the notebook folder.
func (a *App) recapDir() string { return filepath.Join(a.cfg.Dir(), "Recaps") }

// checkRecaps makes the recap of a month (or year) that has ended, one
// at a time, a minute apart, and says so with a slide-in card.
func (a *App) checkRecaps(gtx C) {
	if a.recapCheck.IsZero() {
		a.recapCheck = gtx.Now.Add(-50 * time.Second) // first look a few seconds after start
		return
	}
	if gtx.Now.Sub(a.recapCheck) < time.Minute {
		return
	}
	a.recapCheck = gtx.Now
	d := stats.Snapshot()
	due := stats.DueRecaps(d, gtx.Now)
	if len(due) == 0 {
		return
	}
	r := stats.RecapFor(d, due[0], gtx.Now.Location())
	data, err := a.recapPNG(r)
	if err != nil {
		return // try again later
	}
	dir := a.recapDir()
	if os.MkdirAll(dir, 0o755) != nil || writeAtomic(filepath.Join(dir, recapFile(r)), data) != nil {
		return
	}
	stats.RecapMade(r.Key)
	name := r.Title + " recap"
	if r.Year {
		name = r.Title + " · Year in review"
	}
	if len(a.pops) == 0 {
		a.popAt = gtx.Now
	}
	a.pops = append(a.pops, stats.Badge{ID: "recap", Kind: "recap", Name: name, Desc: "Saved in Recaps · see it in Analytics"})
}
