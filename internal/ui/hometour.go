package ui

import (
	"image"
	"strings"

	"dot/internal/settings"
)

// Home's first-run tour: what Home is for, and where notebooks are kept.
// It asks for the notebook folder (Choose folder… opens Finder /
// Explorer; Skip keeps the default). The notebook tour still comes the
// first time a notebook opens.

var homeTour = []tourStep{
	{title: "Welcome to xynote", body: "This is Home: every notebook you make shows up here. A quick look around, and then pick where your notebooks live."},
	{title: "Where should your notebooks live?", folder: true,
		body:   "xynote saves each notebook as a file in one folder. Pick a folder in iCloud Drive or Dropbox to have them on all your computers, or skip to keep this one. You can change it any time here.",
		target: func(a *App) image.Rectangle { return a.homeRect("folder") }},
	{title: "Start a notebook", body: "New notebook opens a fresh page. The end of the button picks the file: .dott keeps everything in one, .xopp also opens in Xournal++.",
		target: func(a *App) image.Rectangle { return a.homeRect("new") }},
	{title: "Annotate a PDF", body: "Write on lecture slides or papers, then press {find} to find text in them. Open… brings in any .dott or .xopp file.",
		target: func(a *App) image.Rectangle { return a.homeRect("pdf") }},
	{title: "Templates", body: "Colourful papers, Cornell notes, daily and weekly planners, to-do lists, meeting notes, or an unlimited whiteboard. One click starts a notebook.",
		target: func(a *App) image.Rectangle { return a.homeRect("templates") }},
	{title: "Find your notebooks", body: "Search them by name ({find}). Hover a notebook to rename it or move it to the Trash.",
		target: func(a *App) image.Rectangle { return a.homeRect("search") }},
	{title: "Keyboard shortcuts", body: "Every shortcut in one place, and you can change any of them. From a notebook, {home} brings you back here.",
		target: func(a *App) image.Rectangle { return a.homeRect("keys") }},
	{title: "You're set", body: "Pick a template or New notebook to begin. Your first notebook comes with a short tour of the writing tools."},
}

// tourText fills in the current keys: {find}, {home}.
func tourText(s string) string {
	return strings.NewReplacer("{find}", keyLabel(actFind), "{home}", keyLabel(actHome)).Replace(s)
}

// startHomeTour shows Home's tour on the first launch. People who already
// use dot! (they finished the notebook tour) aren't shown it.
func (a *App) startHomeTour() {
	if a.cfg.HomeTourDone || a.cfg.TourDone || a.tourUI.on || a.isPane {
		return
	}
	if s := settings.Load(); s.HomeTourDone || s.TourDone { // another window got there first
		a.cfg.HomeTourDone, a.cfg.TourDone = s.HomeTourDone, s.TourDone
		return
	}
	a.tourUI = tourState{on: true, home: true, steps: homeTour}
	a.showMenu, a.showHelp = false, false
}

// homeRect is where a Home control was last drawn, for the tour's
// spotlight.
func (a *App) homeRect(which string) image.Rectangle {
	g := a.homeUI.geo
	switch which {
	case "new":
		return g["new"] // with its .dott / .xopp end
	case "keys":
		if r := g["icons"]; !r.Empty() { // the second of four
			w := r.Dx() / 4
			return image.Rect(r.Min.X+w, r.Min.Y, r.Min.X+2*w, r.Max.Y)
		}
	case "pdf":
		return g["pdf"].Union(g["open"])
	}
	return g[which]
}
