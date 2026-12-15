package ui

import (
	"testing"
)

// ⌘⇧T (Insert › Table) puts a table on the page, typing in it; the
// table's bar buttons change it, through the app's own click handling.
func TestTableActions(t *testing.T) {
	if keyOf(actTable) != kb(kSC|kShift, "T") || scopeOf(actTable) != inNotebook {
		t.Fatal("⌘⇧T should insert a table in a notebook")
	}
	found := false
	for _, m := range menus(menuState{}, false) {
		for _, it := range m.Items {
			found = found || it.ID == "act:"+string(actTable)
		}
	}
	if !found {
		t.Fatal("Table isn't in the menus")
	}
	a, frame, _ := morphApp(t)
	g := gtxFor(a)
	a.runAction(g, actTable)
	if !a.cv.Editing() {
		t.Fatal("a new table should start with typing in its first cell")
	}
	a.cv.FinishText()
	a.cv.SelectAll()
	if ok, _ := a.cv.TableSelected(); !ok {
		t.Fatal("selecting all should select the table")
	}
	a.tblAddCol.Click()
	frame()
	a.tblHeader.Click()
	frame()
	if ok, header := a.cv.TableSelected(); !ok || header {
		t.Fatal("the bar's buttons didn't change the table")
	}
}
