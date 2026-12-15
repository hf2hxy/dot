package ui

import (
	"testing"

	"gioui.org/app"
	"gioui.org/io/key"

	"dot/internal/document"
)

// Closing a window, switching windows and closing a split side have
// shortcuts of their own, free to use and changeable.
func TestWindowShortcuts(t *testing.T) {
	for _, act := range []action{actCloseWindow, actNextWindow, actCloseSide} {
		var def binding
		for _, d := range actionDefs {
			if d.id == act {
				def = d.def
			}
		}
		if def.Name == "" {
			t.Fatalf("%s has no shortcut", act)
		}
		if r := reserved(def); r != "" {
			t.Errorf("%s's shortcut %v is kept for %s", act, def, r)
		}
	}
	var l windowSet
	w1, w2, w3 := new(app.Window), new(app.Window), new(app.Window)
	l.add(w1)
	if l.after(w1) != nil {
		t.Fatal("switched with one window")
	}
	l.add(w2)
	l.add(w3)
	if l.after(w1) != w2 || l.after(w3) != w1 {
		t.Fatal("not in the order they opened")
	}
	l.remove(w2)
	if l.after(w1) != w3 {
		t.Fatal("a closed window is still switched to")
	}
}

// Control-Tab (and Option-Tab, with or without Shift) can be chosen for
// switching windows; recording it sets it.
func TestTabShortcutsCanBeChosen(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, b := range []binding{kb(key.ModCtrl, key.NameTab), kb(key.ModCtrl|key.ModShift, key.NameTab), kb(key.ModAlt|key.ModShift, key.NameTab)} {
		if r := reserved(b); r != "" {
			t.Errorf("%v is kept for %s", b, r)
		}
	}
	for _, b := range []binding{kb(0, key.NameTab), kb(key.ModShift, key.NameTab)} {
		if reserved(b) == "" {
			t.Errorf("%v should stay the system's", b)
		}
	}
	a := newKeyApp(t, document.New()).App
	a.keysUI.recording = actNextWindow
	a.recordKey(key.Event{Name: key.NameTab, Modifiers: key.ModCtrl, State: key.Press})
	if a.keysUI.problem != "" || keyOf(actNextWindow) != kb(key.ModCtrl, key.NameTab) {
		t.Fatalf("Control-Tab wasn't taken: %q, now %v", a.keysUI.problem, keyOf(actNextWindow))
	}
	a.setShortcut(actNextWindow, defaultKey(actNextWindow))
}
