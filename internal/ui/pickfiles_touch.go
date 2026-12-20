//go:build android || linux

package ui

import "io"

// pickFiles: the Gio explorer's multi-select works on Android (SAF) and
// Linux (portal), so use it there. The list comes back in the order the
// user picked the files.
func (a *App) pickFiles(exts ...string) ([]io.ReadCloser, error) {
	if touchUI {
		exts = pickerTypes(exts)
	}
	return a.exp.ChooseFiles(exts...)
}
