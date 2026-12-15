package marks

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func fresh(t *testing.T) {
	t.Helper()
	home := t.TempDir() // never the real marks
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, home)
	}
	if err := Load(); err != nil {
		t.Fatal(err)
	}
}

func TestMarks(t *testing.T) {
	fresh(t)
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ok(Pin("/n/a.dott", true))
	ok(AddTags("/n/a.dott", "#Exam, unit-2 exam"))
	ok(Rename("/n/a.dott", "/n/b.dott"))
	ok(Load()) // as another window would see it
	m := Of("/n/b.dott")
	if !m.Pinned || !slices.Equal(m.Tags, []string{"exam", "unit-2"}) {
		t.Fatalf("got %+v", m)
	}
	if !Of("/n/a.dott").empty() {
		t.Error("the old path kept its mark")
	}
	ok(RemoveTag("/n/b.dott", "EXAM"))
	ok(RemoveTag("/n/b.dott", "unit-2"))
	ok(Pin("/n/b.dott", false))
	if len(all) != 0 {
		t.Errorf("empty marks kept: %v", all)
	}
	ok(AddTags("/n/c.dott", "a b c d e f g h i j k"))
	if n := len(Of("/n/c.dott").Tags); n != MaxTags {
		t.Errorf("%d tags", n)
	}
}

// A file that can't be read isn't replaced.
func TestBrokenFile(t *testing.T) {
	fresh(t)
	p, _ := file()
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("{oops"), 0o644)
	if Pin("/n/a.dott", true) == nil {
		t.Error("no error")
	}
	if b, _ := os.ReadFile(p); string(b) != "{oops" {
		t.Error("overwritten")
	}
}

func TestMatch(t *testing.T) {
	m := Mark{Tags: []string{"exam", "or"}}
	known := func(tag string) bool { return tag == "or" || tag == "organic" }
	for q, want := range map[string]bool{
		"simplex": true, "simplex method": true, "method simplex": true, "exam": true, "exa": true,
		"#exam": true, "#ex": true, "simplex #exam": true, "#exam #or": true, "#": true,
		"#simplex": false, "#organic": false, "exam physics": false, "#or": true,
	} {
		if got := Match("Simplex Method", m, q, known); got != want {
			t.Errorf("%q: %v", q, got)
		}
	}
	if Match("x", Mark{Tags: []string{"organic"}}, "#or", known) {
		t.Error("#or found #organic, though #or is a tag itself")
	}
}
