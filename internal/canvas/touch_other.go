//go:build !android && !tabletpreview

package canvas

// touchUI is off on desktops: their touch screens and pens keep working as
// they always have.
const touchUI = false
