package ui

import (
	"testing"

	"dot/internal/settings"
)

// The account intro shows on the first run of this version, and never
// again once read (in this window or another).
func TestAccountIntroShowsOnce(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DOT_GOOGLE_CLIENT_ID", "test")
	a := shapeApp(t)
	if !a.showAccountIntro() {
		t.Fatal("not shown on the first run")
	}
	a.doneAccountIntro()
	if a.showAccountIntro() {
		t.Fatal("still shown after Got it")
	}
	if !settings.Load().AccountIntroDone {
		t.Fatal("not remembered for the next start")
	}
	b := shapeApp(t) // another window, settings from before
	b.cfg.AccountIntroDone = false
	settings.Save(b.collectSettings())
	if !settings.Load().AccountIntroDone {
		t.Fatal("another window's save brought it back")
	}
}
