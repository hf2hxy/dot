package ui

import (
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"dot/internal/document"
)

// Opening a notebook from Home, or a new one anywhere, animates the editor
// in; staying in the same notebook, starting in one, or motion off doesn't.
func TestEditorComesIn(t *testing.T) {
	defer func(v bool) { motionOff = v }(motionOff)
	motionOff = false
	a := &App{doc: document.New()}
	start := time.Now()
	var ops op.Ops
	at := func(d time.Duration) C {
		ops.Reset()
		return layout.Context{Ops: &ops, Now: start.Add(d)}
	}
	if _, _, ok := a.entering(at(0)); ok {
		t.Fatal("animated dot! starting in a notebook")
	}
	if _, _, ok := a.entering(at(16 * time.Millisecond)); ok {
		t.Fatal("animated a notebook that was already open")
	}

	a.enter.home = true // Home was showing; an existing notebook opens
	a.doc, a.path = document.New(), "/notes/a.dott"
	k, fresh, ok := a.entering(at(time.Second))
	if !ok || fresh || k != 0 {
		t.Fatalf("opening: %v %v %v", k, fresh, ok)
	}
	if k, _, ok = a.entering(at(time.Second + openFor/2)); !ok || k < 0.4 || k > 0.6 {
		t.Fatalf("halfway: %v %v", k, ok)
	}
	if _, _, ok = a.entering(at(time.Second + openFor)); ok {
		t.Fatal("didn't settle")
	}

	a.doc, a.path = document.New(), "" // Ctrl/⌘ N in the editor
	if _, fresh, ok = a.entering(at(2 * time.Second)); !ok || !fresh {
		t.Fatal("a new notebook didn't pop in")
	}
	if s := springOut(0.6); s <= 1 {
		t.Fatalf("the spring doesn't overshoot: %v", s)
	}

	motionOff = true
	a.doc = document.New()
	if _, _, ok = a.entering(at(3 * time.Second)); ok {
		t.Fatal("animated with motion off")
	}
}
