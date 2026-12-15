package profile

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseArgs(t *testing.T) {
	for _, tc := range []struct {
		in   []string
		name string
		rest []string
	}{
		{nil, "", nil},
		{[]string{"a.pdf"}, "", []string{"a.pdf"}},
		{[]string{"--profile=2", "a.pdf"}, "2", []string{"a.pdf"}},
		{[]string{"a.pdf", "--profile", "work"}, "work", []string{"a.pdf"}},
		{[]string{"--profile=../../x y"}, "xy", nil},
	} {
		name, rest := ParseArgs(tc.in)
		if name != tc.name || !reflect.DeepEqual(rest, tc.rest) {
			t.Errorf("ParseArgs(%q) = %q, %q; want %q, %q", tc.in, name, rest, tc.name, tc.rest)
		}
	}
}

func TestProfilesAndLock(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	defer Set("")

	if got := All(); !reflect.DeepEqual(got, []string{""}) {
		t.Fatalf("All() = %q, want just the usual profile", got)
	}
	if Next() != "2" {
		t.Fatalf("Next() = %q, want 2", Next())
	}
	for _, n := range []string{"10", "2", "work"} {
		d, _ := DirOf(n)
		os.MkdirAll(d, 0o700)
	}
	if got, want := All(), []string{"", "2", "10", "work"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("All() = %q, want %q", got, want)
	}
	if Next() != "3" {
		t.Fatalf("Next() = %q, want 3", Next())
	}

	Set("2")
	if Suffix() != "-p-2" {
		t.Fatalf("Suffix() = %q", Suffix())
	}
	if Running("work") {
		t.Fatal("work isn't running")
	}
	if !Claim() {
		t.Fatal("couldn't claim profile 2")
	}
	Set("") // look at it as another profile would
	if !Running("2") {
		t.Fatal("profile 2 should be running")
	}
}
