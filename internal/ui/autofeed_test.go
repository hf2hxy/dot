package ui

import (
	"testing"
)

// Plan 49: the Auto paper feed switch in Settings was shown but never copied
// to cv.AutoPaperFeed — handleClicks never read autoFeedB, so flipping the
// switch did nothing and the feature never ran from the UI. The fix mirrors
// the pen toggles (snapB etc.): handleClicks reads the switch and writes the
// canvas setting; the value round-trips through the saved settings.
// Plan 67: the 25% AutoFeedZone slider was removed; the row scan is fixed.
func TestAutoFeedSettingsRoundTrip(t *testing.T) {
	k := newPaletteApp(t)
	k.home = false
	// Collect → apply round-trip, the same path the settings file takes.
	k.cv.AutoPaperFeed = true
	s := k.collectSettings()
	if !s.AutoPaperFeed {
		t.Fatalf("collectSettings: feed=%v, want true", s.AutoPaperFeed)
	}
	k2 := newPaletteApp(t)
	k2.cfg = s
	k2.applySettings()
	if !k2.cv.AutoPaperFeed {
		t.Fatal("applySettings lost AutoPaperFeed")
	}
}
