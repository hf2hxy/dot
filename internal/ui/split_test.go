package ui

import (
	"testing"

	"gioui.org/app"
	"gioui.org/widget/material"

	"dot/internal/canvas"
	"dot/internal/document"
	"dot/internal/input"
	"dot/internal/settings"
)

func splitSide(th *material.Theme) *App {
	doc, hist, in := document.New(), &document.History{}, input.NewProvider()
	return &App{th: th, doc: doc, hist: hist, in: in, cv: canvas.New(doc, hist, in, th),
		w: new(app.Window), cfg: settings.Default(), results: make(chan func(), 8),
		penPicker: newColorPicker(), paperPicker: newColorPicker(), fillPicker: newColorPicker()}
}

// takeOver is what the window loop does with a.promote each event.
func takeOver(a *App) *App {
	if a.promote == nil {
		return a
	}
	next := a.promote
	a.promote = nil
	return next
}

func TestSwapSidesTwice(t *testing.T) {
	th := material.NewTheme()
	left, right := splitSide(th), splitSide(th)
	left.pane, right.isPane = right, true
	left.splitFrac, left.paneActive = 0.3, true // the right side has the keyboard

	left.swapSides()
	w := takeOver(left)
	if w != right || w.isPane || w.pane != left || !left.isPane || left.pane != nil {
		t.Fatal("after a swap the right notebook should own the window with the left one as its pane")
	}
	if w.splitFrac != 0.7 || w.paneActive {
		t.Fatalf("width %.2f, paneActive %v: each side should keep its width and the keyboard", w.splitFrac, w.paneActive)
	}

	w.swapSides()
	if w = takeOver(w); w != left || left.pane != right || left.isPane || !right.isPane {
		t.Fatal("swapping back should restore the original sides")
	}
	if takeOver(w) != left {
		t.Fatal("a stale promote handed the window back again")
	}
}
