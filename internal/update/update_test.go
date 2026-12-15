package update

import "testing"

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.7.0", "0.6.0", true}, {"0.6.0", "0.6.0", false}, {"0.6.0", "0.7.0", false},
		{"0.10.0", "0.9.9", true}, {"1.0", "0.99.99", true}, {"v0.6.1", "0.6.0", true},
		{"0.6.0", "0.6", false}, {"0.7.0-beta", "0.6.9", true},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
