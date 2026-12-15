package ui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/i18n"
	"dot/internal/live"
)

// Live rooms: working on a notebook together (package live does the
// work). Whoever opens a room hosts: the notebook stays theirs, on their
// computer, and goes straight to the others'. They give friends the
// room's code (WhatsApp, mail…); friends choose Join room on Home and type
// it. dot! only talks to its server while in a room. A guest's copy is
// saved as their own when they leave or the room ends.

var (
	gLive   = iconGlyph(icons.SocialGroupAdd)
	gPeople = iconGlyph(icons.SocialPeople)
	gLeave  = iconGlyph(icons.ActionExitToApp)
)

// sentence makes an error read as one: a capital and a full stop.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// liveICE is how computers find each other (tests replace it).
var liveICE = live.ICE

type liveState struct {
	s     *live.Session
	tr    *live.Tracker
	doc   *document.Document // the notebook the session is about
	title string             // a guest's: the host's notebook's name
	host  string             // a guest's: the host's first name
	dir   string             // a guest's: where the received files are

	on                          bool // the panel is open
	btn, close, start, end, own widget.Clickable
	leave                       widget.Clickable // host: leave, the others carry on
	signIn, copy, join          widget.Clickable
	code                        widget.Editor // a room's code, to join
	list                        widget.List
	err                         string
	busy                        string // "" or what's being done: "Starting the room…"

	// Home: Create room, Join room, and the dialog to type a code in.
	create, joinRoom, joinGo, joinNo widget.Clickable
	dialog                           bool

	cursorAt   time.Time // when the pointer was last sent
	cursorPage int
	cursorPt   f32.Point
	cursorOn   bool
	inkSent    canvas.PreviewMark // what's being done here, as last sent
	inkSeen    map[string]inkSeen // what the others are doing, by person

	// Who this is and the way to dot!'s server: the signed-in person and
	// the server, unless a test says otherwise.
	who func() (live.Person, bool)
	via func(live.Person) live.Signaler
}

func (a *App) liveMe() (live.Person, bool) {
	if a.liveUI.who != nil {
		return a.liveUI.who()
	}
	return live.Me()
}

func (a *App) liveVia(me live.Person) live.Signaler {
	if a.liveUI.via != nil {
		return a.liveUI.via(me)
	}
	return live.Server{}
}

// liveGuest: this notebook is someone else's, from a session.
func (a *App) liveGuest() bool { return a.liveCopy }

// liveOn: a session is going, hosted or joined.
func (a *App) liveOn() bool {
	if a.liveUI.s == nil {
		return false
	}
	st, _ := a.liveUI.s.State()
	return st != live.Ended
}

func (a *App) toggleLive(gtx C) {
	s := &a.liveUI
	s.on = !s.on
	if !s.on {
		if gtx.Source.Focused(&s.code) {
			gtx.Execute(key.FocusCmd{})
		}
		return
	}
	a.showSetup, a.stickerUI.on, a.showMenu, a.showHelp = false, false, false, false
	a.dropFind()
	a.cv.FinishText()
	s.err = ""
	s.code.SingleLine, s.code.Submit = true, true
}

// liveFrame runs each frame: edits go out, others' edits come in, and
// the session's news is told.
func (a *App) liveFrame(gtx C) {
	s := &a.liveUI
	sess := s.s
	if sess == nil {
		return
	}
	if s.doc != nil && a.doc != s.doc { // another notebook opened: the others carry on
		sess.Leave()
		s.s, s.tr, s.doc = nil, nil, nil
		a.notify("You left the live session; the others carry on")
		return
	}
	for _, n := range sess.Notes() {
		a.notify(n)
	}
	in := sess.Take()
	st, _ := sess.State()
	rejoin := false // back with a new host, after the host left
	for _, m := range in {
		rejoin = rejoin || m.T == "snapshot" && s.tr != nil
	}
	var pending []live.Msg // what this computer did while the host changed
	switch {
	case rejoin:
		pending = append(sess.Recent(), s.tr.Changes()...)
	case s.tr != nil && st != live.Moving: // (while moving, edits wait)
		sess.Send(s.tr.Changes()...) // first, so they aren't mistaken for the others'
	}
	for _, m := range in {
		if m.T == "snapshot" {
			a.openLiveCopy(m, pending)
			continue
		}
		if s.tr != nil && s.tr.Apply(m) && (m.T == "pages" || m.T == "head") {
			a.cv.PagesChanged()
		}
	}
	if sess.Hosting() && s.tr != nil {
		if ids := sess.Waiting(); len(ids) > 0 {
			sess.Send(s.tr.Changes()...)
			hashes, snap, title := s.tr.Hashes(), a.doc.Snapshot(), a.baseName()
			s.tr.Assets.Share(a.doc)
			go func() { // a notebook with PDFs takes a moment to pack
				var buf bytes.Buffer
				document.SaveDott(&buf, snap, nil)
				sess.Admit(ids, live.Msg{T: "snapshot", Data: buf.Bytes(), Hashes: hashes, Title: title})
			}()
		}
	}
	a.cv.Others = a.othersWork
	a.sendCursor(gtx)
	if st, why := sess.State(); st == live.Ended {
		s.s, s.tr, s.doc = nil, nil, nil
		if a.liveGuest() {
			a.guestDone(sentence(why))
		} else if why != "" {
			a.notify(sentence(why))
		}
	}
}

// guestDone is the end of a guest's session: their copy is saved on
// their computer, as their own.
func (a *App) guestDone(why string) {
	why = strings.TrimSuffix(why, ".")
	if why != "" {
		why += ". "
	}
	path := a.keptPath()
	a.liveCopy = false
	a.saveNow(path)
	a.notify(why + "Your copy is saved: " + filepath.Base(path))
}

// keptPath is where a guest's copy is saved: "Physics (from Ann).dott" in
// their notebooks folder, numbered if that's taken.
func (a *App) keptPath() string {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, a.liveUI.title)
	if name == "" {
		name = "Shared notebook"
	}
	if h := a.liveUI.host; h != "" {
		name += " (from " + h + ")"
	}
	dir := a.cfg.Dir()
	path := filepath.Join(dir, name+".dott")
	for i := 2; ; i++ {
		if _, err := os.Stat(path); err != nil {
			return path
		}
		path = filepath.Join(dir, fmt.Sprintf("%s %d.dott", name, i))
	}
}

// openLiveCopy opens the notebook a host sent. pending are edits made
// here while the host changed: they're made again on the new host's copy,
// and sent.
func (a *App) openLiveCopy(m live.Msg, pending []live.Msg) {
	s := &a.liveUI
	back := s.tr != nil
	dir := filepath.Join(os.TempDir(), "dot-live", s.s.Room, live.NewID())
	d, err := document.LoadDott(m.Data, filepath.Join(dir, "live.dott"))
	if err != nil {
		a.notify("Couldn't open " + s.s.Host().First() + "'s notebook: " + err.Error())
		s.s.End()
		s.s = nil
		return
	}
	if back {
		// The same notebook, from the new host: stay on the same page, and
		// keep it where it's saved, if it was saved as one's own.
		page, path, copy := a.cv.Current(), a.path, a.liveCopy
		assets := live.NewAssets(dir)
		assets.Share(d)
		a.setDocument(d, path)
		a.liveCopy, a.home = copy, false
		s.doc, s.dir = d, dir
		s.tr = live.NewTrackerFrom(d, assets, m.Hashes)
		for _, p := range pending {
			s.tr.Apply(p)
		}
		s.s.Send(pending...)
		a.cv.PagesChanged()
		a.cv.ScrollToPage(min(page, len(d.Pages)-1))
		return
	}
	if a.doc.Dirty && !isEmpty(a.doc) && !a.liveCopy {
		a.saveNow(a.savePath()) // the notebook that was open is kept
	}
	assets := live.NewAssets(dir)
	assets.Share(d)
	a.setDocument(d, "")
	a.liveCopy, a.home = true, false
	s.doc, s.title, s.host, s.dir = d, m.Title, s.s.Host().First(), dir
	if s.title == "" {
		s.title = s.s.Title
	}
	s.tr = live.NewTrackerFrom(d, assets, m.Hashes)
	a.notify("You're in " + s.host + "'s notebook, live")
}

// sendCursor tells the others where the pointer is, now and then.
func (a *App) sendCursor(gtx C) {
	s := &a.liveUI
	if s.tr == nil || a.home {
		return
	}
	i, pt, ok := a.cv.Pointer()
	mark := a.cv.PreviewMark()
	if !ok && !s.cursorOn && mark == s.inkSent {
		return
	}
	if ok == s.cursorOn && i == s.cursorPage && pt == s.cursorPt && mark == s.inkSent {
		return
	}
	// Something finished goes at once, so it isn't seen twice; the rest
	// at most every 40 ms while something's being done, 60 ms otherwise.
	busy := mark != (canvas.PreviewMark{})
	every := 60 * time.Millisecond
	if busy {
		every = 40 * time.Millisecond
	}
	if done := !busy && s.inkSent != (canvas.PreviewMark{}); !done {
		if wait := s.cursorAt.Add(every); gtx.Now.Before(wait) {
			gtx.Execute(op.InvalidateCmd{At: wait})
			return
		}
	}
	s.cursorAt, s.cursorPage, s.cursorPt, s.cursorOn, s.inkSent = gtx.Now, i, pt, ok, mark
	m := live.Msg{T: "cursor", Off: !ok}
	if ok && i < len(a.doc.Pages) {
		m.Page, m.X, m.Y = a.doc.Pages[i].ID, pt.X, pt.Y
	}
	if busy {
		if p, show, hide := a.cv.Preview(); p != nil && p.ID != "" {
			size := 0
			for _, it := range show {
				x := document.EncodeItem(it)
				size += len(x)
				m.Ink = append(m.Ink, x)
			}
			for _, it := range hide {
				m.Hide = append(m.Hide, s.tr.Hash(it))
			}
			m.InkPage = p.ID
			if size > previewBytes { // too big to send while it moves: it comes when done
				m.Ink, m.Hide, m.InkPage = nil, nil, ""
			}
		}
	}
	s.s.Send(m)
}

// previewBytes is the most a preview of something being done may take.
const previewBytes = 512 << 10

// inkSeen is what someone is doing, read once from what they sent.
type inkSeen struct {
	ink, hide []string
	page      string
	p         *document.Page
	work      canvas.Remote
}

// othersWork is what the others are doing right now, page by page, for
// the canvas to show as it happens.
func (a *App) othersWork() map[*document.Page]canvas.Remote {
	s := &a.liveUI
	if s.s == nil || s.tr == nil {
		return nil
	}
	var out map[*document.Page]canvas.Remote
	for id, m := range s.s.Cursors() {
		if m.InkPage == "" {
			delete(s.inkSeen, id)
			continue
		}
		seen, ok := s.inkSeen[id]
		if !ok || seen.page != m.InkPage || !slices.Equal(seen.ink, m.Ink) || !slices.Equal(seen.hide, m.Hide) || !slices.Contains(a.doc.Pages, seen.p) {
			seen = inkSeen{ink: m.Ink, hide: m.Hide, page: m.InkPage}
			for _, p := range a.doc.Pages {
				if p.ID == m.InkPage {
					seen.p = p
				}
			}
			if seen.p == nil {
				continue
			}
			for _, x := range m.Ink {
				if it, err := document.DecodeItem(x); err == nil {
					seen.work.Show = append(seen.work.Show, it)
				}
			}
			seen.work.Hide = s.tr.Find(seen.p, m.Hide)
			if s.inkSeen == nil {
				s.inkSeen = map[string]inkSeen{}
			}
			s.inkSeen[id] = seen
		}
		if out == nil {
			out = map[*document.Page]canvas.Remote{}
		}
		r := out[seen.p]
		r.Show = append(r.Show, seen.work.Show...)
		r.Hide = append(r.Hide, seen.work.Hide...)
		out[seen.p] = r
	}
	return out
}

// slowStart is said while a room opens: dot!'s server sleeps when no one
// is in a room, and takes a while to wake.
const slowStart = "Waking xynote's server… the first time can take up to a minute."

// startRoom opens a room for the notebook that's open, hosted here.
func (a *App) startRoom() {
	s := &a.liveUI
	me, ok := a.liveMe()
	if !ok {
		s.err = "Sign in with Google first, so the others know it's you."
		return
	}
	if s.busy != "" || a.liveOn() {
		return
	}
	s.busy, s.err, s.on = "Starting the room…", "", true
	title, doc := a.baseName(), a.doc
	a.async(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second) // the server may be asleep
		defer cancel()
		sess, err := live.Open(ctx, me, title, a.liveVia(me), liveICE(ctx))
		return func() {
			s.busy = ""
			if err != nil {
				s.err = "Couldn't start the room: " + sentence(err.Error())
				return
			}
			if a.doc != doc { // another notebook meanwhile
				sess.End()
				return
			}
			sess.SetWake(a.redraw)
			s.s, s.doc, s.on = sess, doc, true
			s.tr = live.NewTracker(doc, live.NewAssets(filepath.Join(os.TempDir(), "dot-live", sess.Room)))
			a.notify("Room open · code " + sess.Code())
		}
	})
}

// joinRoom joins the room with code: its host's computer then sends the
// notebook.
func (a *App) joinRoom(code string) {
	s := &a.liveUI
	me, ok := a.liveMe()
	if !ok {
		s.err = "Sign in with Google first, so the others know it's you."
		return
	}
	code = strings.TrimSpace(code)
	if code == "" {
		s.err = "Type the room's code."
		return
	}
	if a.liveOn() {
		s.err = "Leave this room first."
		return
	}
	if s.busy != "" {
		return
	}
	s.busy, s.err = "Joining…", ""
	a.async(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		ice := liveICE(ctx)
		sess, err := live.JoinCode(ctx, me, code, a.liveVia(me), ice)
		return func() {
			s.busy = ""
			if err != nil {
				s.err = sentence(err.Error())
				return
			}
			sess.SetWake(a.redraw)
			s.s, s.doc, s.dialog = sess, nil, false // the notebook comes when connected
			s.code.SetText("")
			a.notify("Connecting to " + sess.Host().First() + "…")
		}
	})
}

// endLive leaves the session: the host ends it for everyone (forAll),
// or leaves it to the others. A guest's copy is saved as their own.
func (a *App) endLive(forAll bool) {
	s := &a.liveUI
	if s.s == nil {
		return
	}
	host := s.s.Hosting()
	if forAll {
		s.s.End()
	} else {
		s.s.Leave()
	}
	s.s, s.tr, s.doc = nil, nil, nil
	switch {
	case a.liveCopy:
		a.guestDone("You left")
	case host && forAll:
		a.notify("Room ended")
	case host:
		a.notify("You left; the others carry on")
	}
}

func (a *App) liveClicks(gtx C) {
	s := &a.liveUI
	if s.btn.Clicked(gtx) {
		a.toggleLive(gtx)
	}
	if !s.on {
		return
	}
	if a.showSetup || a.stickerUI.on || a.findUI.on || a.settingsUI.over {
		s.on = false
		return
	}
	if s.close.Clicked(gtx) {
		a.toggleLive(gtx)
	}
	if a.codeSubmitted(gtx) || s.join.Clicked(gtx) {
		a.joinRoom(s.code.Text())
	}
	if s.start.Clicked(gtx) {
		a.startRoom()
	}
	if s.copy.Clicked(gtx) && s.s != nil {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s.s.Code()))})
		a.notify("Code copied · send it to your friends")
	}
	if s.end.Clicked(gtx) {
		a.endLive(true)
	}
	if s.leave.Clicked(gtx) {
		a.endLive(false)
	}
	if s.own.Clicked(gtx) {
		a.doSave(true, false)
	}
	if s.signIn.Clicked(gtx) {
		s.on = false
		a.openSettings()
	}
}

// codeSubmitted: Return was pressed in the code field.
func (a *App) codeSubmitted(gtx C) bool {
	s := &a.liveUI
	s.code.SingleLine, s.code.Submit = true, true
	done := false
	for {
		ev, ok := s.code.Update(gtx)
		if !ok {
			return done
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			done = true
		}
	}
}

// liveTyping: a code field has the keyboard.
func (a *App) liveTyping(gtx C) bool {
	return (a.liveUI.on || a.liveUI.dialog) && gtx.Source.Focused(&a.liveUI.code)
}

// liveButton is the people button among the top-right ones: it shows
// how many are here while a session is on.
func (a *App) liveButton(gtx C) D {
	n := 0
	if a.liveOn() {
		for _, p := range a.liveUI.s.People() {
			if p.State == "here" {
				n++
			}
		}
	}
	tip := "Live room: work on this notebook together"
	g := gLive
	if n > 0 {
		tip, g = fmt.Sprintf("Live · %d here", n), gPeople
	}
	d := a.iconBtn(gtx, &a.liveUI.btn, g, a.liveUI.on || n > 0, tip)
	if n > 1 { // a count in the corner
		r := image.Rect(d.Size.X-gtx.Dp(15), 0, d.Size.X, gtx.Dp(15))
		paint.FillShape(gtx.Ops, cDanger, clip.Ellipse(r).Op(gtx.Ops))
		t := offset(gtx, r.Min.X, r.Min.Y)
		gc := gtx
		gc.Constraints = layout.Exact(r.Size())
		layout.Center.Layout(gc, func(gtx C) D { return a.text(gtx, fmt.Sprint(n), cWhite, 9.5) })
		t.Pop()
	}
	return d
}

// livePanel is who's here, inviting, and ending.
func (a *App) livePanel(gtx C) D {
	s := &a.liveUI
	gtx = floating(gtx, min(unit.Dp(340), unit.Dp(float32(gtx.Constraints.Max.X)/gtx.Metric.PxPerDp)))
	s.list.Axis = layout.Vertical
	gap := func(h unit.Dp) layout.Widget { return layout.Spacer{Height: h}.Layout }
	words := func(t string, col color.NRGBA) layout.Widget {
		return func(gtx C) D { return a.text(gtx, t, col, 12.5) }
	}
	var parts []layout.Widget
	_, signedIn := a.liveMe()
	on := a.liveOn()
	state := ""
	if on {
		state, _ = s.s.State()
	}
	switch {
	case !signedIn:
		parts = append(parts,
			words("Open a room for this notebook, and friends you give its code to can work on it with you, at the same time.", cMuted), gap(12),
			words("Sign in with Google first, so they know it's you.", cText), gap(12),
			func(gtx C) D { return a.flatButton(gtx, &s.signIn, gAccount, "Sign in…", true) })
	case s.busy != "":
		parts = append(parts, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return spinner(gtx, gtx.Dp(18), cAccent) }),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D { return a.text(gtx, s.busy, cText, 13.5) })
				}))
		}, gap(10), words(slowStart, cMuted))
	case on && (state == live.Connecting || state == live.Moving):
		parts = append(parts, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return spinner(gtx, gtx.Dp(18), cAccent) }),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D {
						return a.text(gtx, map[bool]string{true: "Reconnecting to ", false: "Connecting to "}[state == live.Moving]+s.s.Host().First()+"…", cText, 13.5)
					})
				}))
		}, gap(10), words("Their computer sends the notebook straight to yours.", cMuted), gap(14),
			func(gtx C) D { return a.flatButton(gtx, &s.end, gClose, "Cancel", false) })
	case on:
		parts = append(parts, a.codeCard(gtx), gap(14))
		if s.s.Hosting() && s.s.Resting() {
			parts = append(parts, words("Resting: no one has written for 10 minutes, so xynote's server isn't being asked anything. You carry on as usual; new people can join again as soon as anyone writes.", cMuted), gap(12))
		}
		parts = append(parts, a.peopleList(s.s.People())...)
		parts = append(parts, gap(8), rule, gap(12))
		if s.s.Hosting() {
			parts = append(parts,
				words("If you leave or close xynote, the others carry on: whoever joined first hosts.", cMuted), gap(10),
				func(gtx C) D {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &s.leave, gLeave, "Leave", false) }),
						layout.Rigid(layout.Spacer{Width: 8}.Layout),
						layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &s.end, gClose, "End for everyone", false) }))
				})
		} else {
			parts = append(parts, words("Your copy is saved to your notebooks when you leave or the room ends, and you can save it any time.", cMuted), gap(10),
				func(gtx C) D {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &s.own, gExport, "Save a copy…", false) }),
						layout.Rigid(layout.Spacer{Width: 8}.Layout),
						layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &s.end, gLeave, "Leave", false) }))
				})
		}
	default:
		parts = append(parts,
			words("Open a room for this notebook: you get a code to send your friends (WhatsApp, mail, anything). Everyone sees each other's writing as it happens.", cMuted), gap(10),
			func(gtx C) D { return a.flatButton(gtx, &s.start, gLive, "Start a room", true) },
			gap(18), rule, gap(14),
			func(gtx C) D { return a.text(gtx, "Join a friend's room", cText, 13.5) }, gap(8),
			func(gtx C) D { return a.wideFieldLive(gtx, &s.code, "Their code, like K7PQ-3MXA") }, gap(8),
			func(gtx C) D { return a.flatButton(gtx, &s.join, gPeople, "Join", false) },
			gap(16), words("The notebook goes straight between your computers, encrypted. xynote's server only connects you, and stores nothing.", cMuted))
	}
	if s.err != "" {
		parts = append(parts, gap(10), words(s.err, cDanger))
	}
	title := "LIVE ROOM"
	if on && state == live.Live {
		title = "LIVE"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: 6, Left: 14, Right: 6, Bottom: 2}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						if !on || state != live.Live {
							return D{}
						}
						sz := gtx.Dp(8) // a red "on air" dot
						t := offset(gtx, 0, gtx.Dp(1))
						paint.FillShape(gtx.Ops, cDanger, clip.Ellipse(image.Rect(0, 0, sz, sz)).Op(gtx.Ops))
						t.Pop()
						return D{Size: image.Pt(sz+gtx.Dp(8), sz)}
					}),
					layout.Flexed(1, func(gtx C) D { return a.title(gtx, title) }),
					layout.Rigid(func(gtx C) D { return a.iconBtn(gtx, &s.close, gClose, false, "Close  Esc") }),
				)
			})
		}),
		layout.Rigid(rule),
		layout.Flexed(1, func(gtx C) D {
			return material.List(a.th, &s.list).Layout(gtx, len(parts), func(gtx C, i int) D {
				return layout.Inset{Left: 16, Right: 16, Top: map[bool]unit.Dp{true: 14}[i == 0]}.Layout(gtx, parts[i])
			})
		}),
	)
}

// peopleList is everyone in the session, each with their colour.
func (a *App) peopleList(people []live.Person) []layout.Widget {
	var out []layout.Widget
	me, _ := a.liveMe()
	for _, p := range people {
		out = append(out, func(gtx C) D {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return personDot(gtx, a, p, 30) }),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Flexed(1, func(gtx C) D {
						name := p.Name
						if name == "" {
							name = p.Email
						}
						if p.ID != "" && p.ID == me.ID {
							name += " (you)"
						}
						sub := map[string]string{"invited": "Invited", "joining": "Joining…", "here": "Here", "left": "Left"}[p.State]
						if p.Host {
							sub = "Host · " + sub
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								l := material.Body2(a.th, name)
								l.Color, l.TextSize, l.Font.Weight, l.MaxLines = cText, unit.Sp(13.5), font.Medium, 1
								return l.Layout(gtx)
							}),
							layout.Rigid(func(gtx C) D { return a.text(gtx, sub, cMuted, 11.5) }))
					}))
			})
		})
	}
	return out
}

// personDot is someone's initial on their colour (grey until they're
// here).
func personDot(gtx C, a *App, p live.Person, size unit.Dp) D {
	sz := gtx.Dp(size)
	col := cBorder
	if p.State == "here" && p.Color >= 0 {
		col = p.ColorOf()
	}
	paint.FillShape(gtx.Ops, col, clip.Ellipse(image.Rect(0, 0, sz, sz)).Op(gtx.Ops))
	initial := "?"
	if n := []rune(strings.TrimSpace(p.First())); len(n) > 0 {
		initial = strings.ToUpper(string(n[0]))
	}
	gc := gtx
	gc.Constraints = layout.Exact(image.Pt(sz, sz))
	layout.Center.Layout(gc, func(gtx C) D {
		l := material.Body2(a.th, initial)
		l.Color, l.TextSize, l.Font.Weight = cWhite, unit.Sp(float32(size)*0.45), font.Bold
		return l.Layout(gtx)
	})
	return D{Size: image.Pt(sz, sz)}
}

// wideFieldLive is a one-line field as wide as the panel.
func (a *App) wideFieldLive(gtx C, ed *widget.Editor, hint string) D {
	m := recordWidget(gtx, func(gtx C) D {
		return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			e := material.Editor(a.th, ed, hint)
			e.Color, e.HintColor, e.TextSize = cText, cMuted, unit.Sp(13.5)
			return e.Layout(gtx)
		})
	})
	r := image.Rectangle{Max: m.dims.Size}
	paint.FillShape(gtx.Ops, cSurface2, clip.UniformRRect(r, gtx.Dp(8)).Op(gtx.Ops))
	if gtx.Source.Focused(ed) {
		paint.FillShape(gtx.Ops, cAccent, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(8)).Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
	}
	m.call.Add(gtx.Ops)
	return m.dims
}

// liveCursors draws where the others' pointers are, with their names.
func (a *App) liveCursors(gtx C) {
	s := a.liveUI.s
	if s == nil || a.liveUI.tr == nil {
		return
	}
	people := map[string]live.Person{}
	for _, p := range s.People() {
		people[p.ID] = p
	}
	for id, m := range s.Cursors() {
		if m.Off {
			continue
		}
		i := -1
		for j, p := range a.doc.Pages {
			if p.ID == m.Page {
				i = j
				break
			}
		}
		if i < 0 {
			continue
		}
		at, ok := a.cv.PageToScreen(i, f32.Pt(m.X, m.Y))
		if !ok {
			continue
		}
		p := people[id]
		col := p.ColorOf()
		t := op.Offset(image.Pt(int(at.X), int(at.Y))).Push(gtx.Ops)
		// An arrow, like a pointer.
		var path clip.Path
		u := float32(gtx.Dp(1))
		path.Begin(gtx.Ops)
		path.MoveTo(f32.Pt(0, 0))
		path.LineTo(f32.Pt(0, 16*u))
		path.LineTo(f32.Pt(4.5*u, 12*u))
		path.LineTo(f32.Pt(8*u, 19*u))
		path.LineTo(f32.Pt(10.5*u, 18*u))
		path.LineTo(f32.Pt(7*u, 11*u))
		path.LineTo(f32.Pt(12*u, 11*u))
		path.Close()
		spec := path.End()
		paint.FillShape(gtx.Ops, cWhite, clip.Stroke{Path: spec, Width: 2.5 * u}.Op())
		paint.FillShape(gtx.Ops, col, clip.Outline{Path: spec}.Op())
		// Their name on a tag of their colour.
		name := p.First()
		if name == "" {
			name = "Someone"
		}
		gc := gtx
		gc.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(160), gtx.Dp(40))}
		lbl := recordWidget(gc, func(gtx C) D {
			return layout.Inset{Top: 2, Bottom: 3, Left: 6, Right: 6}.Layout(gtx, func(gtx C) D {
				return a.text(gtx, name, cWhite, 11)
			})
		})
		lt := offset(gtx, gtx.Dp(10), gtx.Dp(18))
		paint.FillShape(gtx.Ops, col, clip.UniformRRect(image.Rectangle{Max: lbl.dims.Size}, gtx.Dp(5)).Op(gtx.Ops))
		lbl.call.Add(gtx.Ops)
		lt.Pop()
		t.Pop()
	}
}

// codeCard is the room's code, big, with Copy: for the host to give.
func (a *App) codeCard(gtx C) layout.Widget {
	s := &a.liveUI
	code := s.s.Code()
	return func(gtx C) D {
		m := recordWidget(gtx, func(gtx C) D {
			return layout.UniformInset(12).Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return a.text(gtx, "ROOM CODE", cMuted, 11) }),
					layout.Rigid(func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx C) D {
								l := material.H5(a.th, code)
								l.Color, l.Font = cText, font.Font{Typeface: "Go Mono", Weight: font.Bold}
								return l.Layout(gtx)
							}),
							layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &s.copy, gCopy, "Copy", true) }))
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Top: 4}.Layout(gtx, func(gtx C) D {
							return a.text(gtx, "Send it to your friends any way you like. In xynote, they choose Join room on Home and type it.", cMuted, 11.5)
						})
					}))
			})
		})
		r := image.Rectangle{Max: m.dims.Size}
		paint.FillShape(gtx.Ops, withAlpha(cAccent, 0x22), clip.UniformRRect(r, gtx.Dp(10)).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, withAlpha(cAccent, 0x70), clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(10)).Path(gtx.Ops), Width: 1}.Op())
		m.call.Add(gtx.Ops)
		return m.dims
	}
}

// ---- Home: Create room, Join room ----

// liveHomeClicks handles Home's room rows and the Join dialog, before
// they're drawn.
func (a *App) liveHomeClicks(gtx C) {
	s := &a.liveUI
	if s.create.Clicked(gtx) {
		switch {
		case a.liveOn():
			a.leaveHome() // back to the room's notebook
			s.on = true
		default:
			if _, ok := a.liveMe(); !ok {
				a.notify("Sign in with Google first (Settings → Account), so friends know it's you")
				break
			}
			a.newNotebook()
			a.home = false
			a.startRoom()
		}
	}
	if s.joinRoom.Clicked(gtx) {
		if a.liveOn() {
			a.leaveHome()
			s.on = true
		} else {
			s.dialog, s.err = true, ""
			s.code.SingleLine, s.code.Submit = true, true
			gtx.Execute(key.FocusCmd{Tag: &s.code})
		}
	}
	if !s.dialog {
		return
	}
	if s.joinNo.Clicked(gtx) {
		s.dialog = false
		gtx.Execute(key.FocusCmd{})
	}
	if a.codeSubmitted(gtx) || s.joinGo.Clicked(gtx) {
		a.joinRoom(s.code.Text())
	}
	if s.s != nil && s.dialog { // joined: the notebook opens when it comes
		s.dialog = false
	}
}

// joinDialog asks for a room's code.
func (a *App) joinDialog(gtx C) {
	s := &a.liveUI
	a.pop(gtx, &s.dialog, popOpen(&s.dialog), popDialog(gtx), func(gtx C) {
		paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x70}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		block(gtx, image.Rectangle{Max: gtx.Constraints.Max}, 0)
		at(gtx, layout.Center, layout.Inset{}, func(gtx C) D {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(420))
			gtx.Constraints.Min = image.Point{}
			return card(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						l := material.H6(a.th, i18n.T("Join a room"))
						l.Color = cText
						return layout.Inset{Bottom: 6}.Layout(gtx, l.Layout)
					}),
					layout.Rigid(func(gtx C) D {
						return a.text(gtx, "Type the code your friend sent you. Their notebook opens here, and you work on it together, live.", cMuted, 13)
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Top: 12, Bottom: 4}.Layout(gtx, func(gtx C) D { return a.wideFieldLive(gtx, &s.code, "K7PQ-3MXA") })
					}),
					layout.Rigid(func(gtx C) D {
						switch {
						case s.busy != "":
							return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.text(gtx, s.busy+" "+slowStart, cMuted, 12.5) })
						case s.err != "":
							return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D { return a.text(gtx, s.err, cDanger, 12.5) })
						}
						return D{}
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Top: 14}.Layout(gtx, func(gtx C) D {
							return layout.Flex{}.Layout(gtx,
								layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &s.joinGo, gPeople, "Join", true) }),
								layout.Rigid(layout.Spacer{Width: 8}.Layout),
								layout.Rigid(func(gtx C) D { return a.flatButton(gtx, &s.joinNo, gClose, "Cancel", false) }))
						})
					}))
			})
		})
	})
}

// rule is a line across a panel.
func rule(gtx C) D {
	sz := image.Pt(gtx.Constraints.Max.X, max(1, gtx.Dp(1)))
	paint.FillShape(gtx.Ops, cBorder, clip.Rect{Max: sz}.Op())
	return D{Size: sz}
}

// roomLook marks Create room while a room is open (it leads back to it).
func (a *App) roomLook() sideLook {
	if a.liveOn() {
		return sideLook{on: true, tip: "In a room · code " + a.liveUI.s.Code()}
	}
	return sideLook{tip: "Work on a new notebook with friends, live"}
}
