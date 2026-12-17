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
