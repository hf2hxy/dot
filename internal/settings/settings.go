// Package settings persists user preferences as JSON in the OS config
// directory (~/Library/Application Support/dot on macOS,
// %AppData%\dot on Windows). Folders are named "dot" (no "!": it is
// awkward in shells).
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

type Settings struct {
	PenColor         [4]uint8
	PenWidth         float32
	PenStyle         int
	Sensitivity      float32
	Smoothing        float32
	Taper            bool
	SnapShapes       bool
	HighlighterColor [4]uint8
	HighlighterWidth float32
	// HighlightSnap straightens highlights and fits them to the words.
	HighlightSnap bool
	EraserRadius  float32
	EraserMode    int
	ShapeKind     int
	TextSize      float32
	TextFont      string
	TextBold      bool
	TextItalic    bool
	LineStyle     string
	FillColor     [4]uint8
	ShowPages     bool
	// ShowSetup pins the page-setup panel open (plan 57 follow-up, 19 Dec).
	ShowSetup bool `json:",omitempty"`
	// HideScrollDividers turns off the bold A4 divider lines on scroll pages.
	HideScrollDividers bool `json:",omitempty"`
	// Sketch draws new shapes with a hand-drawn look.
	Sketch      bool
	ShapeCorner float32 // corner roundness for new shapes, 0–1
	// Language is the interface language: "zh" (default) or "en".
	Language     string
	Recent       []string
	RecentColors [][4]uint8
	DefaultPage  PageTemplate
	// SaveDir is where untitled notebooks and PDF notes are saved;
	// empty means ~/Documents/dot.
	SaveDir string
	// NewFormat is the file type for new notebooks: "dott" (default) or "xopp".
	NewFormat string
	// NoUpdateCheck turns off asking GitHub, once a day, for a newer dot!.
	NoUpdateCheck bool `json:",omitempty"`
	// NoMotion turns animations off.
	NoMotion bool `json:",omitempty"`
	// NoBadgePops: no card for a new badge or level.
	NoBadgePops bool `json:",omitempty"`
	// NoFocusHint: no reminder of focus mode when a notebook opens.
	NoFocusHint bool `json:",omitempty"`
	// NoEraserRevert: the eraser picked from the tool bar stays the
	// eraser after a stroke instead of switching back to the tool before it.
	NoEraserRevert bool `json:",omitempty"`
	// SortByName lists Home's notebooks A–Z, not newest first.
	SortByName bool `json:",omitempty"`
	// AutosaveSecs is how often an open notebook is saved; 0 is the default.
	AutosaveSecs int `json:",omitempty"`
	// Theme is the app's look: "dark" (the default) or "light".
	Theme string `json:",omitempty"`
	// Accent is the app's main colour by name; "" is the theme's own.
	Accent string `json:",omitempty"`
	// UIScale is how big everything but the page is, in %; 0 is 100.
	UIScale int `json:",omitempty"`
	// NoPenArt: no drawing behind Home's pages.
	NoPenArt bool `json:",omitempty"`
	// CardSize is how big Home's notebooks are: -1 small, 0, 1 large.
	CardSize int `json:",omitempty"`
	// NoFileLabels: no "PDF" or "Xournal++" on them.
	NoFileLabels bool `json:",omitempty"`
	// OpenLast starts in the last notebook, not on Home.
	OpenLast bool `json:",omitempty"`
	// NoTrashAsk moves notebooks to the Trash without asking.
	NoTrashAsk bool `json:",omitempty"`
	// PenCrosshair: the pen and highlighter show the system's crosshair
	// (+), not a dot.
	PenCrosshair bool `json:",omitempty"`
	// PenDotSize is the pen dot's core radius in dp; 0 is the default (3).
	PenDotSize float32 `json:",omitempty"`
	// NoPenDotGlow: no see-through glow around the pen dot.
	NoPenDotGlow bool `json:",omitempty"`
	// PenPointerCustomPath: reserved for a custom pen pointer picture
	// (PNG); not used yet.
	PenPointerCustomPath string `json:",omitempty"`
	// KeepButtons keeps the buttons in a notebook's corners in view.
	KeepButtons bool `json:",omitempty"`
	// AutoPaperFeed scrolls the page up one line when writing nears the
	// bottom (plan 49); off by default.
	AutoPaperFeed bool `json:",omitempty"`
	// AutoFeedZone is the compared bottom share of the screen (0–0.5) in
	// the feed rule (plan 49/67 rev): the writing bout must start with the
	// zone clean and end its 3 s rest with the zone written. No omitempty:
	// 0 (zone off) has to survive a save/load round trip. Note the field
	// kept its pre-67 name, so settings files that still carry it load it
	// straight back.
	AutoFeedZone float32
	// PlainToolbar is the normal tool bar, always open, instead of the
	// liquid one that melts into a circle while you write.
	PlainToolbar bool `json:",omitempty"`
	// ToolbarOpacity is the tool-bar capsule's opacity in % (plan 72, user
	// 20 Dec): 20–100; 0/absent means the default 85.
	ToolbarOpacity int `json:",omitempty"`
	// DockCenter is where the tool bar sits along the top, as a share of
	// the window width (plan 72, user 20 Dec): 0–1, 0/absent means 0.5.
	DockCenter float32 `json:",omitempty"`
	// ScrollInvertY: the wheel / two-finger scroll direction is the reverse of
	// the system's natural scrolling (a drawing tablet's swipe usually is).
	ScrollInvertY bool `json:",omitempty"`
	// ComfortColor and ComfortStrength are the eye-comfort veil laid over
	// images and PDF pages (plan 76): the colour is always "cream"; the
	// strength is 0–1 and doubles as the on/off (0 = off, >0 = on, scaling
	// the veil). A missing key (old settings files) reads as the default
	// 0.35; an explicit 0 in the file is a real "off".
	ComfortColor    string  `json:",omitempty"`
	ComfortStrength float32 `json:",omitempty"`
	// ToolbarOrder is the tool bar's tools in the order chosen, and
	// ToolbarHidden the ones taken off it (ids as in ui.dockIDs).
	ToolbarOrder  []string `json:",omitempty"`
	ToolbarHidden []string `json:",omitempty"`
	// TourDone is set once the first-run tour is finished or skipped.
	TourDone bool
	// HomeTourDone: the same for Home's tour (where notebooks are kept).
	HomeTourDone bool `json:",omitempty"`
	// AccountIntroDone: the card explaining how Google sign-in and your
	// progress work has been read.
	AccountIntroDone bool `json:",omitempty"`
	// SearchIntroDone: the card on Home saying ⌘P (Ctrl+P) searches
	// everything has been seen.
	SearchIntroDone bool `json:",omitempty"`
	// NotesSeen is the version whose "What's new" card was closed, so it
	// shows once after each update.
	NotesSeen string `json:",omitempty"`
	// PenFavs are saved pen setups, one tap (or key 1–8) away.
	PenFavs []PenFav
	// Keys are the keyboard shortcuts changed from the defaults: action
	// name → key ("Shortcut Shift G"; Shortcut is ⌘ on macOS, Ctrl
	// elsewhere), "" for an action whose key was removed.
	Keys map[string]string `json:",omitempty"`
	// Laser pointer look (plan 16). Zero values are the defaults, so old
	// settings files need no migration.
	LaserColor  [4]uint8 `json:",omitempty"`
	LaserWidth  float32  `json:",omitempty"`
	LaserGlow   float32  `json:",omitempty"`
	LaserHoldMS int      `json:",omitempty"`
	LaserFadeMS int      `json:",omitempty"`
	// The style panel's remembered size (dp) and place (offset px, plan 17).
	// Zero values mean the defaults, so old settings files need no migration.
	StylePanelW int `json:",omitempty"`
	StylePanelH int `json:",omitempty"`
	StylePanelX int `json:",omitempty"`
	StylePanelY int `json:",omitempty"`
}

// PenFav is a saved pen: which tool, its type, colour and thickness.
type PenFav struct {
	Highlighter bool
	Style       int
	Color       [4]uint8
	Width       float32
}

// PageTemplate is the page new notebooks start with. Zero means A4 lined white.
type PageTemplate struct {
	W, H  float32
	Style string
	Color [4]uint8
	// Image backgrounds: the picture and how much it is softened.
	ImagePath string
	Soften    float32
	// Infinite: new notebooks start as an unlimited canvas.
	Infinite bool
	// Scroll: new notebooks start as a continuous vertical scroll.
	Scroll bool
}

func Default() Settings {
	return Settings{
		PenColor: [4]uint8{0x10, 0x10, 0x10, 0xff}, PenWidth: 1.41,
		Sensitivity: 0.6, Smoothing: 0.45, Taper: true, SnapShapes: true,
		HighlighterColor: [4]uint8{0xff, 0xe0, 0x00, 0x7f}, HighlighterWidth: 8.5, HighlightSnap: true,
		EraserRadius: 6, ShapeKind: 3, TextSize: 14, ShowPages: false,
		AutoFeedZone:    0.25,
		ComfortStrength: ComfortDefaultStrength,
	}
}

// StickerDir is where the sticker library is kept.
func StickerDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "dot", "stickers"), nil
}

func path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "dot", "settings.json"), nil
}

// Load returns saved settings, or defaults if there are none. Settings
// and notebooks from the app's previous name (ink++) carry over.
func Load() Settings {
	s := Default()
	p, err := path()
	if err != nil {
		return s
	}
	b, err := os.ReadFile(p)
	if err != nil { // first run as dot!: pick up ink++ settings
		b, err = os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(p)), "ink++", "settings.json"))
	}
	if err == nil {
		json.Unmarshal(b, &s)
	}
	if s.SaveDir == "" { // keep using the old notebook folder if it exists
		if home, err := os.UserHomeDir(); err == nil {
			old := filepath.Join(home, "Documents", "ink++")
			if fi, err := os.Stat(old); err == nil && fi.IsDir() {
				s.SaveDir = old
			}
		}
	}
	return s
}

func Save(s Settings) error {
	p, err := path()
	if err != nil {
		return err
	}
	if !s.TourDone || !s.HomeTourDone { // once any window finished a tour, it stays done
		old := Load()
		s.TourDone = s.TourDone || old.TourDone
		s.HomeTourDone = s.HomeTourDone || old.HomeTourDone
	}
	if !s.AccountIntroDone { // likewise, once read in any window
		s.AccountIntroDone = Load().AccountIntroDone
	}
	if !s.SearchIntroDone {
		s.SearchIntroDone = Load().SearchIntroDone
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

// AddRecent moves path to the front of the recent-files list.
func (s *Settings) AddRecent(p string) {
	if p == "" {
		return
	}
	s.Recent = slices.DeleteFunc(s.Recent, func(q string) bool { return q == p })
	s.Recent = append([]string{p}, s.Recent...)
	if len(s.Recent) > 8 {
		s.Recent = s.Recent[:8]
	}
}

// ToolbarOpacityPct is the capsule opacity in % (plan 72): 20–100, 85 when
// unset or out of range.
func (s Settings) ToolbarOpacityPct() int {
	if s.ToolbarOpacity < 20 || s.ToolbarOpacity > 100 {
		return 85
	}
	return s.ToolbarOpacity
}

// DockCenterFrac is where the tool bar sits along the top, 0–1 (plan 72):
// 0.5 when unset or out of range.
func (s Settings) DockCenterFrac() float32 {
	if s.DockCenter <= 0 || s.DockCenter > 1 {
		return 0.5
	}
	return s.DockCenter
}

// ComfortCream is the eye-comfort veil's colour (plan 76): a warm cream
// laid over images and PDF pages. (User, 22 Dec: keep only the warm tone —
// the cold warm-grey choice is gone.)
const ComfortCream = "cream"

// ComfortDefaultStrength is the veil's opacity when unset or out of range.
const ComfortDefaultStrength = 0.35

// ComfortColorName is the veil colour's name; always cream now.
func (s Settings) ComfortColorName() string {
	return ComfortCream
}

// ComfortStrengthFrac is the veil's strength, 0–1. It is the only switch
// for the PDF veil now (user, 22 Dec): 0 means off, above 0 is on and
// scales the veil. Once a file has been saved by this version the value is
// always in [0,1], so 0 stays 0; an out-of-range value falls back to the
// default. Old files have no key and Load's Unmarshal leaves the Default
// value (0.35), so a missing key also means 0.35.
func (s Settings) ComfortStrengthFrac() float32 {
	if s.ComfortStrength < 0 || s.ComfortStrength > 1 {
		return ComfortDefaultStrength
	}
	return s.ComfortStrength
}

// ComfortColorRGBA is the veil's RGB: cream, a warm yellow that reads
// like aged paper.
func ComfortColorRGBA(name string) [3]uint8 {
	return [3]uint8{0xE8, 0xDC, 0xC0}
}

// Dir is the save folder: the one the user chose, else DefaultDir.
func (s Settings) Dir() string {
	if s.SaveDir != "" {
		return s.SaveDir
	}
	return DefaultDir()
}

// DefaultDir is the built-in save folder, ~/Documents/dot.
func DefaultDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return filepath.Join(home, "Documents", "dot")
}
