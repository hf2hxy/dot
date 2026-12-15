package ui

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/f32"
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
	"dot/internal/stats"
)

// The account (Sign in with Google, in the avatar menu on Home) and the
// Leaderboard page. Signing in is optional; dot works fully offline.

var (
	gTrophy  = iconGlyph(icons.ActionTrendingUp)
	gAccount = iconGlyph(icons.ActionAccountCircle)
	gRefresh = iconGlyph(icons.NavigationRefresh)
	gSignOut = iconGlyph(icons.ActionExitToApp)
)

// ---- signing in and out ----

// startSignIn opens Google's sign-in in the browser and waits for it in
// the background. While waiting, the avatar menu offers Cancel.
func (a *App) startSignIn() {
	if !account.Available() {
		a.notify("Sign-in isn't set up in this build of dot")
		return
	}
	if a.signCancel != nil {
		return // already waiting
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.signCancel = cancel
	a.notify("Continue in your browser…")
	a.async(func() func() {
		u, err := account.SignIn(ctx, openExternal)
		return func() {
			cancel()
			a.signCancel = nil
			switch {
			case errors.Is(err, context.Canceled):
			case err != nil:
				a.notify(err.Error())
			default:
				a.notify("Signed in as " + displayName(u))
				a.accountChanged()
			}
		}
	})
}

func (a *App) cancelSignIn() {
	if a.signCancel != nil {
		a.signCancel()
	}
}

func (a *App) signOut() {
	account.SignOut()
	a.accountChanged()
	a.notify("Signed out")
}

// accountChanged makes everything that shows the stats read them again:
// another account's (or the guest's) are now in use.
func (a *App) accountChanged() {
	a.homeUI.sumAt, a.statsUI.at, a.levelUI.at = time.Time{}, time.Time{}, time.Time{}
	forgetAvatar()  // each account has its own picture
	a.updateTitle() // it names the account
	a.syncPicture()
	b := &a.boardUI
	b.have, b.err, b.board = false, "", account.Board{}
	if b.on {
		a.loadBoard(false)
	}
}

func displayName(u account.User) string {
	switch {
	case u.Name != "":
		return u.Name
	case u.Email != "":
		return u.Email
	}
	return "your Google account"
}

// accountItems are the avatar menu's account rows: just who is signed
// in (signing in and out is the button beside GitHub on Home).
func (a *App) accountItems() []layout.FlexChild {
	s, in := account.Current()
	if !in {
		return nil
	}
	return []layout.FlexChild{layout.Rigid(func(gtx C) D {
		return layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 6}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.text(gtx, displayName(s.User), cText, 13) }),
				layout.Rigid(func(gtx C) D { return a.text(gtx, s.User.Email, cMuted, 12) }),
			)
		})
	})}
}

// accountAction is the sidebar's account row: sign in, sign out, or stop
// signing in.
func (a *App) accountAction() (*widget.Clickable, glyph, string) {
	h := &a.homeUI
	_, in := account.Current()
	switch {
	case a.signCancel != nil:
		return &h.avCancel, gClose, "Cancel sign-in"
	case in:
		return &h.avSignOut, gSignOut, "Sign out"
	}
	return &h.avSignIn, gAccount, "Sign in"
}

// accountClicks handles the avatar menu's account rows.
func (a *App) accountClicks(gtx C) {
	h := &a.homeUI
	if h.avSignIn.Clicked(gtx) {
		h.avatarMenu = false
		a.startSignIn()
	}
	if h.avCancel.Clicked(gtx) {
		h.avatarMenu = false
		a.cancelSignIn()
	}
	if h.avSignOut.Clicked(gtx) {
		h.avatarMenu = false
		a.signOut()
	}
	if h.boardBtn.Clicked(gtx) {
		h.avatarMenu = false
		a.openBoard()
	}
}

// ---- the Leaderboard page ----

type boardState struct {
	on        bool
	list      widget.List
	period    string // "all" or "week"
	board     account.Board
	at        time.Time // when board was fetched
	have      bool
	loading   bool
	err       string
	refreshAt time.Time // the last refresh asked for, to space them out
	inKey     string    // what's shown: when it changes, the rows come in again
	inAt      time.Time // (from then, one after another)

	refreshBtn, signInBtn widget.Clickable
	tabAll, tabWeek       widget.Clickable
}

func (a *App) openBoard() {
	a.leavePages()
	b := &a.boardUI
	b.on = true
	if b.period == "" {
		b.period = "all"
	}
	b.list.Position = layout.Position{}
	a.loadBoard(false)
}

// loadBoard shows the saved board. The server is asked only when the
// user presses Refresh (refresh true, at most one every 5 seconds) or
// there is no saved board yet; the fetch sends the latest stats first,
// so the user's rank is current.
func (a *App) loadBoard(refresh bool) {
	b := &a.boardUI
	if _, in := account.Current(); !in {
		b.have, b.err = false, ""
		return
	}
	if saved, at, ok := account.SavedBoard(b.period); ok {
		b.board, b.at, b.have = saved, at, true
	} else {
		b.have = false
	}
	if !refresh && b.have {
		return // the saved board, with "Updated … ago"; Refresh fetches a new one
	}
	if b.loading || refresh && time.Since(b.refreshAt) < 5*time.Second {
		return
	}
	b.refreshAt, b.loading, b.err = time.Now(), true, ""
	period := b.period
	a.async(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
		defer cancel()
		got, err := account.FetchBoard(ctx, period)
		return func() {
			b.loading = false
			if b.period != period {
				a.loadBoard(false) // the tab changed meanwhile
				return
			}
			switch {
			case errors.Is(err, account.ErrSignedOut):
				a.accountChanged()
				a.notify("Signed out: sign in again to see the leaderboard")
			case err != nil:
				b.err = "Couldn't reach the server"
				if b.have {
					b.err += " · showing the last saved board"
				}
			default:
				b.board, b.at, b.have, b.err = got, time.Now(), true, ""
			}
		}
	})
}

func (a *App) boardClicks(gtx C) {
	b := &a.boardUI
	if b.refreshBtn.Clicked(gtx) {
		if time.Since(b.refreshAt) < 5*time.Second {
			a.notify("Just refreshed")
		} else {
			a.loadBoard(true)
		}
	}
	if b.signInBtn.Clicked(gtx) {
		a.startSignIn()
	}
	for _, t := range []struct {
		c *widget.Clickable
		p string
	}{{&b.tabAll, "all"}, {&b.tabWeek, "week"}} {
		if t.c.Clicked(gtx) && b.period != t.p {
			b.period = t.p
			b.list.Position = layout.Position{}
			a.loadBoard(false)
		}
	}
}

func (a *App) boardView(gtx C) D {
	b := &a.boardUI
	paint.Fill(gtx.Ops, homeBG)
	b.list.Axis = layout.Vertical
	padDp := pagePad(gtx)
	_, in := account.Current()

	rows := []layout.Widget{a.boardHeader}
	switch {
	case !in:
		rows = append(rows, a.boardSignedOut)
	case !b.have && b.loading:
		rows = append(rows, func(gtx C) D { return a.boardNote(gtx, "Loading the leaderboard…") })
	case !b.have:
		rows = append(rows, func(gtx C) D {
			return a.boardNote(gtx, "Couldn't reach the server. Check your connection and press Refresh.")
		})
	case len(b.board.Entries) == 0:
		msg := "No one is on the board yet."
		if b.period == "week" {
			msg = "No one has written this week yet."
		}
		rows = append(rows, func(gtx C) D { return a.boardNote(gtx, msg) })
	default:
		es := b.board.Entries
		meShown := false
		for _, e := range es {
			meShown = meShown || e.IsMe
		}
		rows = append(rows, a.boardPodium) // the top three
		rest := es[min(3, len(es)):]
		for i, e := range rest {
			i, e := i, e
			rows = append(rows, func(gtx C) D { return a.boardRow(gtx, e, i == 0, i == len(rest)-1) })
		}
		if me := b.board.Me; me != nil && !meShown { // the user, further down
			rows = append(rows, func(gtx C) D {
				return layout.Inset{Top: 14}.Layout(gtx, func(gtx C) D { return a.boardRow(gtx, *me, true, true) })
			})
		}
		if b.board.Me == nil {
			rows = append(rows, func(gtx C) D {
				return a.boardNote(gtx, "Write a little and your place will show here.")
			})
		}
	}
	rows = append(rows, func(gtx C) D { return D{Size: image.Pt(0, gtx.Dp(40))} })
	if key := fmt.Sprint(b.period, b.at.UnixNano(), b.have, b.loading, b.err, len(rows)); key != b.inKey {
		b.inKey, b.inAt = key, gtx.Now
	}
	return a.scroll(&b.list).Layout(gtx, len(rows), func(gtx C, i int) D {
		// The header spans the page, like Analytics'; the players are a
		// column at most 820 wide, in the middle.
		defer a.rowIn(gtx, i)()
		full := gtx.Constraints.Max.X
		w := full - 2*gtx.Dp(padDp)
		if i > 0 {
			w = min(w, gtx.Dp(820))
		}
		cg := gtx
		cg.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y)}
		t := op.Offset(image.Pt((full-w)/2, 0)).Push(gtx.Ops)
		d := rows[i](cg)
		t.Pop()
		return D{Size: image.Pt(full, d.Size.Y)}
	})
}

// boardHeader: the title and who's signed in, Refresh, the tabs, and when
// the board was fetched.
func (a *App) boardHeader(gtx C) D {
	b := &a.boardUI
	s, in := account.Current()
	sub := "Sign in to see where you stand"
	if in {
		sub = "Signed in as " + displayName(s.User)
		if b.have && b.board.Me != nil {
			sub += fmt.Sprintf("  ·  you're #%d", b.board.Me.Rank)
		}
		if b.have && b.board.Players > 0 {
			sep := "  ·  "
			if b.board.Me != nil {
				sep = " of "
			}
			sub += sep + fmt.Sprintf("%d %s", b.board.Players, plural2(b.board.Players, "player", "players"))
		}
	}
	if b.loading || b.have && gtx.Now.Sub(b.at) < time.Hour {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(30 * time.Second)}) // keep "Updated …" current
	}
	if !in {
		return a.pageTitle(gtx, "Leaderboard", sub, nil)
	}
	tabs := func(gtx C) D {
		return segmented(gtx, a, []segment{{&b.tabAll, "All time · XP", b.period == "all"}, {&b.tabWeek, "This week · time", b.period == "week"}})
	}
	refresh := func(gtx C) D {
		label := "Refresh"
		if b.loading {
			label = "Refreshing…"
		}
		return a.flatButton(gtx, &b.refreshBtn, gRefresh, label, false)
	}
	status := func(gtx C) D {
		switch {
		case b.err != "":
			return a.text(gtx, b.err, cDanger, 12.5)
		case b.have:
			return a.text(gtx, "Updated "+updatedAgo(gtx.Now, b.at), cMuted, 12.5)
		}
		return D{}
	}
	return a.pageTitle(gtx, "Leaderboard", sub, func(gtx C) D {
		if fitsInRow(gtx, gtx.Dp(10), status, tabs, refresh) {
			gap := layout.Rigid(layout.Spacer{Width: 10}.Layout)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(status), gap, layout.Rigid(tabs), gap, layout.Rigid(refresh))
		}
		return flowGap(gtx, 8, tabs, refresh, status)
	})
}

// boardSignedOut invites signing in.
func (a *App) boardSignedOut(gtx C) D {
	b := &a.boardUI
	return layout.Inset{Top: 30}.Layout(gtx, func(gtx C) D {
		return layout.Center.Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return a.text(gtx, "Sign in with Google to join the leaderboard.", cText, 16)
				}),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Top: 6, Bottom: 16}.Layout(gtx, func(gtx C) D {
						return a.text(gtx, "Only your Analytics numbers are shared. Your notebooks never leave this computer.", cMuted, 13)
					})
				}),
				layout.Rigid(func(gtx C) D {
					if a.signCancel != nil {
						return a.text(gtx, "Waiting for the browser…", cMuted, 13)
					}
					return a.gradientButton(gtx, &b.signInBtn, gAccount, "Sign in with Google", hueViolet, huePink)
				}),
			)
		})
	})
}

func (a *App) boardNote(gtx C, msg string) D {
	return layout.Inset{Top: 24, Bottom: 8}.Layout(gtx, func(gtx C) D {
		return layout.Center.Layout(gtx, func(gtx C) D { return a.text(gtx, msg, cMuted, 14) })
	})
}

// The podium's colours: gold for the winner, then blue and green.
var (
	podiumGold  = color.NRGBA{0xf5, 0xb8, 0x2e, 0xff}
	podiumBlue  = color.NRGBA{0x1e, 0x9b, 0xf0, 0xff}
	podiumGreen = color.NRGBA{0x22, 0xc5, 0x5e, 0xff}
)

// score is what a player is ranked by on the board shown.
func (a *App) score(e account.Entry) string {
	if a.boardUI.period == "week" {
		return minutesText(e.WeekSeconds)
	}
	return stats.Commas(e.XP) + " XP"
}

// boardPodium shows the top three large: the winner in the middle,
// raised, with a crown; second on the left, third on the right.
func (a *App) boardPodium(gtx C) D {
	es := a.boardUI.board.Entries
	w := gtx.Constraints.Max.X
	sideW := w * 31 / 100
	midW := w - 2*sideW
	dp := gtx.Dp
	total := dp(305)
	type slot struct {
		e         account.Entry
		x, w      int
		av, avTop int
		col       color.NRGBA
		mid       bool
	}
	var slots []slot
	if len(es) > 1 {
		slots = append(slots, slot{es[1], 0, sideW, dp(86), dp(78), podiumBlue, false})
	}
	if len(es) > 2 {
		slots = append(slots, slot{es[2], sideW + midW, sideW, dp(86), dp(78), podiumGreen, false})
	}
	slots = append(slots, slot{es[0], sideW, midW, dp(112), dp(40), podiumGold, true}) // drawn last, in front

	// The stands: the sides' behind, the winner's taller one in front.
	for _, sl := range slots {
		top := sl.avTop + sl.av/2
		r := image.Rect(sl.x, top, sl.x+sl.w, total)
		if sl.mid {
			r.Min.Y -= dp(14)
			rr := clip.RRect{Rect: r, NW: dp(56), NE: dp(56), SE: dp(18), SW: dp(18)}
			paint.FillShape(gtx.Ops, cardBG, rr.Op(gtx.Ops))
			paint.FillShape(gtx.Ops, withAlpha(hueViolet, 0x1c), rr.Op(gtx.Ops))
			continue
		}
		in := image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y)
		if sl.x == 0 {
			in.Max.X += dp(20) // tucked under the middle stand
		} else {
			in.Min.X -= dp(20)
		}
		paint.FillShape(gtx.Ops, withAlpha(cardBG, 0xd8), clip.UniformRRect(in, dp(18)).Op(gtx.Ops))
	}

	for _, sl := range slots {
		e := sl.e
		cx := sl.x + sl.w/2
		// The picture in a coloured ring, with the rank on a small diamond.
		ring := image.Rect(cx-sl.av/2, sl.avTop, cx+sl.av/2, sl.avTop+sl.av)
		paint.FillShape(gtx.Ops, sl.col, clip.Ellipse(ring).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, homeBG, clip.Ellipse(ring.Inset(dp(4))).Op(gtx.Ops))
		pic := ring.Inset(dp(6))
		t := op.Offset(pic.Min).Push(gtx.Ops)
		a.playerDot(gtx, e, pic.Dx())
		t.Pop()
		a.rankDiamond(gtx, image.Pt(cx, ring.Max.Y), dp(26), sl.col, e.Rank)
		if sl.mid {
			crown(gtx, image.Pt(cx, sl.avTop-dp(4)), dp(46), podiumGold)
		}
		// Name, score and level, centred under the picture.
		y := ring.Max.Y + dp(24)
		name := e.Name
		if e.IsMe {
			name += " (you)"
		}
		y += a.centredText(gtx, name, cText, 16, font.SemiBold, sl.x+dp(8), sl.w-dp(16), y) + dp(4)
		size := float32(22)
		if sl.mid {
			size = 26
		}
		y += a.centredText(gtx, a.score(e), sl.col, size, font.Bold, sl.x+dp(8), sl.w-dp(16), y) + dp(2)
		a.centredText(gtx, fmt.Sprintf("Level %d · %s", e.Level, stats.LevelName(e.Level)), cMuted, 12.5, font.Normal, sl.x+dp(8), sl.w-dp(16), y)
	}
	return D{Size: image.Pt(w, total+dp(22))}
}

// centredText draws one line centred in the band x..x+w at y and
// returns its height.
func (a *App) centredText(gtx C, s string, col color.NRGBA, size float32, weight font.Weight, x, w, y int) int {
	l := material.Body1(a.th, s)
	l.Color, l.TextSize, l.Font.Weight, l.Alignment, l.MaxLines = col, unit.Sp(size), weight, text.Middle, 1
	cg := gtx
	cg.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Dp(60))}
	t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	d := l.Layout(cg)
	t.Pop()
	return d.Size.Y
}

// rankDiamond is a small turned square, centred at c, with the rank.
func (a *App) rankDiamond(gtx C, c image.Point, sz int, col color.NRGBA, rank int) {
	h := float32(sz) / 2
	var p clip.Path
	p.Begin(gtx.Ops)
	cf := f32.Pt(float32(c.X), float32(c.Y))
	p.MoveTo(cf.Add(f32.Pt(0, -h)))
	p.LineTo(cf.Add(f32.Pt(h, 0)))
	p.LineTo(cf.Add(f32.Pt(0, h)))
	p.LineTo(cf.Add(f32.Pt(-h, 0)))
	p.Close()
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: p.End()}.Op())
	a.centredText(gtx, fmt.Sprint(rank), cWhite, 11, font.Bold, c.X-sz/2, sz, c.Y-gtx.Dp(8))
}

// crown draws a small crown of width w, its base centred at base.
func crown(gtx C, base image.Point, w int, col color.NRGBA) {
	fw := float32(w)
	h := fw * 0.62
	x0, y0 := float32(base.X)-fw/2, float32(base.Y)
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(x0+fw*0.08, y0))
	p.LineTo(f32.Pt(x0, y0-h*0.78))        // left point
	p.LineTo(f32.Pt(x0+fw*0.3, y0-h*0.42)) // dip
	p.LineTo(f32.Pt(x0+fw*0.5, y0-h))      // middle point
	p.LineTo(f32.Pt(x0+fw*0.7, y0-h*0.42)) // dip
	p.LineTo(f32.Pt(x0+fw, y0-h*0.78))     // right point
	p.LineTo(f32.Pt(x0+fw*0.92, y0))
	p.Close()
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: p.End()}.Op())
	// Jewels on the points.
	for _, q := range []f32.Point{{X: x0, Y: y0 - h*0.78}, {X: x0 + fw*0.5, Y: y0 - h}, {X: x0 + fw, Y: y0 - h*0.78}} {
		r := fw * 0.09
		paint.FillShape(gtx.Ops, col, clip.Ellipse{Min: image.Pt(int(q.X-r), int(q.Y-r)), Max: image.Pt(int(q.X+r), int(q.Y+r))}.Op(gtx.Ops))
	}
}

// boardRow is one player below the podium: rank, picture, name and
// level, score. Rows join into one panel (first and last are rounded),
// with a line between them.
func (a *App) boardRow(gtx C, e account.Entry, first, last bool) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 14, Bottom: 14, Left: 20, Right: 22}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Dp(40)
				l := material.Body1(a.th, fmt.Sprint(e.Rank))
				l.Font.Weight, l.Color, l.TextSize = font.Bold, cMuted, unit.Sp(15)
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D { return a.playerDot(gtx, e, gtx.Dp(46)) }),
			layout.Rigid(func(gtx C) D { return D{Size: image.Pt(gtx.Dp(16), 0)} }),
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						name := e.Name
						if e.IsMe {
							name += "  (you)"
						}
						l := material.Body1(a.th, name)
						l.Font.Weight, l.Color, l.TextSize, l.MaxLines = font.SemiBold, cText, unit.Sp(15.5), 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D {
						return a.text(gtx, fmt.Sprintf("Level %d · %s", e.Level, stats.LevelName(e.Level)), cMuted, 12.5)
					}),
				)
			}),
			layout.Rigid(func(gtx C) D {
				l := material.Body1(a.th, a.score(e))
				l.Font.Weight, l.Color, l.TextSize = font.Bold, cText, unit.Sp(16)
				return l.Layout(gtx)
			}),
		)
	})
	call := m.Stop()
	r := image.Rectangle{Max: dims.Size}
	rad := gtx.Dp(22)
	rr := clip.RRect{Rect: r}
	if first {
		rr.NW, rr.NE = rad, rad
	}
	if last {
		rr.SW, rr.SE = rad, rad
	}
	paint.FillShape(gtx.Ops, cardBG, rr.Op(gtx.Ops))
	if e.IsMe {
		paint.FillShape(gtx.Ops, withAlpha(hueViolet, 0x2c), rr.Op(gtx.Ops))
		if g := a.meGlow(gtx); g > 0 { // your row lights up once the rows are in
			paint.FillShape(gtx.Ops, withAlpha(cAccent, uint8(0x50*g)), rr.Op(gtx.Ops))
			paint.FillShape(gtx.Ops, withAlpha(cAccent, uint8(0xe0*g)), clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(2))}.Op())
		}
	}
	if !first { // a line between rows
		ln := image.Rect(gtx.Dp(20), 0, r.Max.X-gtx.Dp(20), max(1, gtx.Dp(1)))
		paint.FillShape(gtx.Ops, withAlpha(cMuted, 0x30), clip.Rect(ln).Op())
	}
	call.Add(gtx.Ops)
	return dims
}

// playerDot is a player's picture: the user's own (as on Home), others'
// from the server, and their initials until it has loaded.
func (a *App) playerDot(gtx C, e account.Entry, sz int) D {
	r := image.Rectangle{Max: image.Pt(sz, sz)}
	if e.IsMe {
		if img, size, ok := avatarImage(); ok {
			circlePicture(gtx, img, size, r)
			return D{Size: r.Max}
		}
	} else if img, size, ok := a.playerPicture(e.AvatarURL); ok {
		circlePicture(gtx, img, size, r)
		return D{Size: r.Max}
	}
	return initialsDot(gtx, a, e.Name, sz)
}

// initialsDot is a coloured circle with a name's initials (the colour
// comes from the name, so each player keeps theirs).
func initialsDot(gtx C, a *App, name string, sz int) D {
	h := fnv.New32a()
	h.Write([]byte(name))
	hues := []color.NRGBA{hueViolet, huePink, {0x3b, 0x82, 0xf6, 0xff}, {0x10, 0xb9, 0x81, 0xff}, {0xf5, 0x9e, 0x0b, 0xff}, {0x06, 0xb6, 0xd4, 0xff}}
	col := hues[h.Sum32()%uint32(len(hues))]
	r := image.Rectangle{Max: image.Pt(sz, sz)}
	paint.FillShape(gtx.Ops, col, clip.Ellipse(r).Op(gtx.Ops))
	ini := initials(name)
	gtx.Constraints = layout.Exact(r.Max)
	layout.Center.Layout(gtx, func(gtx C) D {
		l := material.Body1(a.th, ini)
		l.Font.Weight, l.Color, l.TextSize = font.Bold, cWhite, unit.Sp(float32(sz)/gtx.Metric.PxPerSp*0.38)
		return l.Layout(gtx)
	})
	return D{Size: r.Max}
}

func initials(name string) string {
	var out []rune
	for _, w := range strings.Fields(name) {
		for _, r := range w {
			out = append(out, r)
			break
		}
		if len(out) == 2 {
			break
		}
	}
	if len(out) == 0 {
		return "?"
	}
	return strings.ToUpper(string(out))
}

func minutesText(sec int64) string {
	m := sec / 60
	if m < 60 {
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%dh %02dm", m/60, m%60)
}

// updatedAgo says how long ago t was: "just now", "5 min ago", "3 h ago".
func updatedAgo(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
	return t.Format("2 Jan")
}

// ---- the rows coming in ----

const (
	rowInFor   = 300 * time.Millisecond
	rowInDelay = 45 * time.Millisecond
	meGlowAt   = 650 * time.Millisecond
	meGlowFor  = 1100 * time.Millisecond
)

// rowIn slides row i up into place and fades it in, a little after the
// one above it; the func returned ends it.
func (a *App) rowIn(gtx C, i int) func() {
	if i == 0 || motionOff { // the header stays put
		return func() {}
	}
	el := gtx.Now.Sub(a.boardUI.inAt) - time.Duration(min(i, 12))*rowInDelay
	if el >= rowInFor {
		return func() {}
	}
	gtx.Execute(op.InvalidateCmd{})
	e := float32(ease(float64(max(0, el)) / float64(rowInFor)))
	o := paint.PushOpacity(gtx.Ops, e)
	t := op.Offset(image.Pt(0, int(float32(gtx.Dp(18))*(1-e)))).Push(gtx.Ops)
	return func() { t.Pop(); o.Pop() }
}

// meGlow is how much the user's own row glows: once, after the rows are in.
func (a *App) meGlow(gtx C) float32 {
	el := gtx.Now.Sub(a.boardUI.inAt) - meGlowAt
	if motionOff || el < 0 {
		if el < 0 && !motionOff {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(-el)})
		}
		return 0
	}
	if el >= meGlowFor {
		return 0
	}
	gtx.Execute(op.InvalidateCmd{})
	k := float64(el) / float64(meGlowFor)
	return float32(math.Sin(k * math.Pi)) // up and back down
}
