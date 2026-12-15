package ui

import (
	"errors"
	"testing"

	"gioui.org/x/explorer"
)

// A file picker that fails says why on a tablet; cancelling it is never an
// error; a desktop stays as it always was (silent).
func TestPickFailed(t *testing.T) {
	a := &App{}
	if a.pickFailed(explorer.ErrUserDecline) != nil {
		t.Error("cancelling the picker gave a message")
	}
	if got := a.pickFailed(errors.New("no picker")); (got != nil) != touchUI {
		t.Errorf("a failing picker: message %v, want %v (touchUI)", got != nil, touchUI)
	}
}
