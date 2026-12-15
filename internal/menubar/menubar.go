// Package menubar is the app's menus: File, Edit, View… On a Mac they go in
// the system's menu bar (Native); elsewhere the app draws them itself.
package menubar

// Item is a line of a menu. The zero Item is a separator.
type Item struct {
	ID    string // given to run when it's chosen
	Label string
	Key   rune // its shortcut, 0 for none (see the Key constants)
	Mods  Mods
	Keys  string // the shortcut, written out
	Off   bool   // can't be chosen now
	On    bool   // ticked
	Sub   []Item // a submenu
}

type Menu struct {
	Title string
	Items []Item
}

// Mods are a shortcut's modifier keys.
type Mods int

const (
	Cmd Mods = 1 << iota
	Shift
	Alt
	Ctrl
)

// Keys that aren't letters, as a Mac names them.
const (
	KeyUp        = 0xf700
	KeyDown      = 0xf701
	KeyLeft      = 0xf702
	KeyRight     = 0xf703
	KeyDelete    = 0xf728
	KeyHome      = 0xf729
	KeyEnd       = 0xf72b
	KeyBackspace = 0x08
)

// IDs of what a Mac does by itself.
const (
	About      = "native:about"
	Hide       = "native:hide"
	HideOthers = "native:hideOthers"
	ShowAll    = "native:showAll"
	Quit       = "native:quit"
	Close      = "native:close"
	Minimise   = "native:minimise"
	Zoom       = "native:zoom"
	FullScreen = "native:fullScreen"
	Front      = "native:front"
)
