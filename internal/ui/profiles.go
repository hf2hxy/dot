package ui

import (
	"errors"
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"dot/internal/account"
	"dot/internal/profile"
)

// Windows for other accounts: each one is another copy of dot running
// its own profile (see package profile), so it can be signed in to a
// different Google account. They are listed in the avatar menu on Home,
// and "New window for another account" is in the menu too.

// profileBtns are the avatar menu's rows for the other profiles, by name.
type profileBtns struct {
	rows   map[string]*widget.Clickable
	newBtn widget.Clickable
}

func (a *App) profileRow(name string) *widget.Clickable {
	p := &a.homeUI.profiles
	if p.rows == nil {
		p.rows = map[string]*widget.Clickable{}
	}
	c := p.rows[name]
	if c == nil {
		c = new(widget.Clickable)
		p.rows[name] = c
	}
	return c
}

// profileLabel is how another profile is shown: its account's email, or
// "Window 2 · not signed in".
func profileLabel(name string) string {
	if u, ok := account.UserIn(name); ok {
		return u.Email
	}
	return profile.Label(name) + " · not signed in"
}

// profileItems are the avatar menu's rows: the other profiles, then a
// new one.
func (a *App) profileItems() []layout.FlexChild {
	me := profile.Name()
	ch := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { // a line above
			return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx C) D {
				sz := image.Pt(gtx.Constraints.Min.X, max(1, gtx.Dp(1)))
				paint.FillShape(gtx.Ops, cBorder, clip.Rect{Max: sz}.Op())
				return D{Size: sz}
			})
		}),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: 8, Top: 2, Bottom: 2}.Layout(gtx, func(gtx C) D { return a.title(gtx, "OTHER ACCOUNTS") })
		}),
	}
	for _, name := range profile.All() {
		if name == me {
			continue
		}
		name := name
		label := profileLabel(name)
		key := ""
		if profile.Running(name) {
			key = "open"
		}
		ch = append(ch, layout.Rigid(func(gtx C) D { return a.menuRow(gtx, a.profileRow(name), gWindow, label, key) }))
	}
	ch = append(ch, layout.Rigid(func(gtx C) D {
		return a.menuRow(gtx, &a.homeUI.profiles.newBtn, gAdd, "New window for another account", "")
	}))
	return ch
}

// profileClicks handles the rows above.
func (a *App) profileClicks(gtx C) {
	h := &a.homeUI
	for name, c := range h.profiles.rows {
		if c.Clicked(gtx) {
			h.avatarMenu = false
			a.openProfile(name, false)
		}
	}
	if h.profiles.newBtn.Clicked(gtx) {
		h.avatarMenu = false
		a.newProfileWindow()
	}
}

// newProfileWindow starts dot for a new profile, ready to sign in to
// another account.
func (a *App) newProfileWindow() { a.openProfile(profile.Next(), true) }

func (a *App) openProfile(name string, isNew bool) {
	err := profile.Launch(name)
	switch {
	case errors.Is(err, profile.ErrRunning):
		a.notify(profileLabel(name) + " is already open in another xynote window")
	case err != nil:
		a.notify(err.Error())
	case isNew:
		a.notify("Opening a new window: sign in there with another account")
	default:
		a.notify("Opening " + profileLabel(name) + "…")
	}
}

// titleSuffix names the account (or profile) in the window title, so
// windows for different accounts can be told apart: " · you@gmail.com".
func titleSuffix() string {
	if s, in := account.Current(); in && s.User.Email != "" {
		return " · " + s.User.Email
	}
	if n := profile.Name(); n != "" {
		return " · " + profile.Label(n)
	}
	return ""
}
