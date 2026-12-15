//go:build darwin && cgo

package menubar

// #include <stdint.h>
import "C"

// What the Mac's menus call.

//export dotMenuFill
func dotMenuFill(menu C.uintptr_t, title *C.char) { fill(uintptr(menu), C.GoString(title)) }

//export dotMenuChosen
func dotMenuChosen(id *C.char) { runFn(C.GoString(id)) }
