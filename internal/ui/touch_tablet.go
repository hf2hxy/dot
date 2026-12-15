//go:build android || tabletpreview

package ui

// A tablet, used with fingers and a pen (Android; or a computer built with
// -tags tabletpreview, to look at the tablet's interface). There's no
// hover, no right-click and usually no keyboard, so:
//   - buttons and text are bigger (the interface size starts at 125%),
//   - the menu bar, keyboard-shortcut hints and folder paths go,
//   - the buttons in a notebook's corners always show (nothing to hover),
//   - a long press opens what a right-click would.
const touchUI = true

// defaultUIScale is the interface size until one is chosen, in %.
const defaultUIScale = 125

// interfaceSizes are the sizes Settings offers, in %.
var interfaceSizes = [3]int{110, 125, 140}
