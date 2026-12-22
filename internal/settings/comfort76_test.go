package settings

import "testing"

// Plan 76: comfort colour/strength defaults and clamping.
func TestComfortDefaults76(t *testing.T) {
	s := Default()
	if s.ComfortColorName() != ComfortWarmGrey {
		t.Fatalf("default colour %q, want %q", s.ComfortColorName(), ComfortWarmGrey)
	}
	if s.ComfortStrengthFrac() != ComfortDefaultStrength {
		t.Fatalf("default strength %v, want %v", s.ComfortStrengthFrac(), ComfortDefaultStrength)
	}
	// Unset / out-of-range values fall back.
	if (Settings{}).ComfortColorName() != ComfortWarmGrey || (Settings{}).ComfortStrengthFrac() != ComfortDefaultStrength {
		t.Fatal("zero settings should fall back to the defaults")
	}
	if (Settings{ComfortStrength: 5}).ComfortStrengthFrac() != ComfortDefaultStrength || (Settings{ComfortStrength: -1}).ComfortStrengthFrac() != ComfortDefaultStrength {
		t.Fatal("out-of-range strength should fall back to the default")
	}
	if (Settings{ComfortColor: "pink"}).ComfortColorName() != ComfortWarmGrey {
		t.Fatal("an unknown colour name should fall back to warm grey")
	}
	if (Settings{ComfortColor: ComfortCream}).ComfortColorName() != ComfortCream {
		t.Fatal("cream should stick")
	}
	if (Settings{ComfortStrength: 0.8}).ComfortStrengthFrac() != 0.8 {
		t.Fatal("an in-range strength should stick")
	}
	if ComfortColorRGBA(ComfortWarmGrey) == ComfortColorRGBA(ComfortCream) {
		t.Fatal("the two veil colours should differ")
	}
}
