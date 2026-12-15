package update

import "testing"

func TestParseNotes(t *testing.T) {
	n := ParseNotes(`dot! 0.15.1 gives the **fit button a one-key shortcut**: press **W**.

### Downloads
- **macOS:** ` + "`dot.dmg`" + `

macOS: the app isn't notarized yet.

### New
- **W fits the page to the width**, see [the docs](https://x.y). Change it in *Settings*
- Second

### Fixed
- A fix

### Empty

Everything from [0.15.0](https://github.com/x) is here too.
`)
	if n.Intro != "dot! 0.15.1 gives the fit button a one-key shortcut: press W." {
		t.Errorf("intro %q", n.Intro)
	}
	if len(n.Sections) != 2 || n.Sections[0].Title != "New" || n.Sections[1].Title != "Fixed" {
		t.Fatalf("sections %+v", n.Sections)
	}
	if got := n.Sections[0].Points[0]; got != "W fits the page to the width, see the docs. Change it in Settings" {
		t.Errorf("point %q", got)
	}
	if len(n.Sections[0].Points) != 2 || n.Sections[1].Points[0] != "A fix" {
		t.Errorf("points %+v", n.Sections)
	}
}
