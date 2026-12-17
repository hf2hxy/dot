package update

import (
	"context"
	"errors"
	"testing"
)

// TestUpdatesDisabled locks in that a downstream build never asks the
// upstream repository for a release or its notes (plan 24).
func TestUpdatesDisabled(t *testing.T) {
	if !Disabled {
		t.Skip("updates enabled in this build")
	}
	if Released() {
		t.Error("Released must be false when updates are disabled")
	}
	if _, err := Latest(context.Background()); !errors.Is(err, ErrUpdatesDisabled) {
		t.Errorf("Latest: got %v, want ErrUpdatesDisabled", err)
	}
	if _, err := NotesFor(context.Background(), "0.21.0"); !errors.Is(err, ErrUpdatesDisabled) {
		t.Errorf("NotesFor: got %v, want ErrUpdatesDisabled", err)
	}
}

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
