package ui

import "testing"

func TestPageRefParsing(t *testing.T) {
	for in, want := range map[string]string{"12": "12", "#3": "3", "page 4": "4", "p.5": "5", "Page7": "7"} {
		m := pageRef.FindStringSubmatch(in)
		if m == nil || m[1] != want {
			t.Fatalf("%q -> %v, want %s", in, m, want)
		}
	}
	for _, in := range []string{"example.com", "12abc", "https://x.org/1"} {
		if pageRef.MatchString(in) {
			t.Fatalf("%q read as a page", in)
		}
	}
}
