package settings

import "testing"

// Plan 76: comfort strength defaults/clamping; only the warm tone (cream)
// is kept — the cold warm-grey choice is gone (user, 22 Dec).
func TestComfortDefaults76(t *testing.T) {
	s := Default()
	if s.ComfortColorName() != ComfortCream {
		t.Fatalf("default colour %q, want %q", s.ComfortColorName(), ComfortCream)
	}
	if s.ComfortStrengthFrac() != ComfortDefaultStrength {
		t.Fatalf("default strength %v, want %v", s.ComfortStrengthFrac(), ComfortDefaultStrength)
	}
	// Default() carries the default strength, and an old file without the
	// key unmarshals into that same default. An out-of-range value still
	// falls back to the default.
	if (Settings{}).ComfortColorName() != ComfortCream {
		t.Fatal("zero settings should resolve the colour to cream")
	}
	if (Settings{ComfortStrength: 5}).ComfortStrengthFrac() != ComfortDefaultStrength || (Settings{ComfortStrength: -1}).ComfortStrengthFrac() != ComfortDefaultStrength {
		t.Fatal("out-of-range strength should fall back to the default")
	}
	// 0 is a real value now (user, 22 Dec: the slider is the switch):
	// 0 means no veil, not "unset".
	if (Settings{ComfortStrength: 0}).ComfortStrengthFrac() != 0 {
		t.Fatal("strength 0 should stay 0 (off), not fall back to the default")
	}
	if (Settings{ComfortStrength: 0.01}).ComfortStrengthFrac() != 0.01 {
		t.Fatal("a small non-zero strength should stick")
	}
	// Any old colour name still resolves to cream; there is no grey any more.
	if (Settings{ComfortColor: "warmgrey"}).ComfortColorName() != ComfortCream {
		t.Fatal("an old warm-grey setting should resolve to cream")
	}
	if ComfortColorRGBA("anything") != ComfortColorRGBA(ComfortCream) {
		t.Fatal("the veil is always cream")
	}
	if (Settings{ComfortStrength: 0.8}).ComfortStrengthFrac() != 0.8 {
		t.Fatal("an in-range strength should stick")
	}
}
