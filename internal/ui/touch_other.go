//go:build !android && !tabletpreview

package ui

// touchUI is off on desktops.
const touchUI = false

// defaultUIScale is the interface size until one is chosen, in %.
const defaultUIScale = 100

// interfaceSizes are the sizes Settings offers, in %.
var interfaceSizes = [3]int{90, 100, 115}
