//go:build !darwin && !android && !linux

package ui

import "io"

// pickFiles: no multi-select picker on this platform yet, so pick one file.
func (a *App) pickFiles(exts ...string) ([]io.ReadCloser, error) {
	return a.pickSingleFile(exts...)
}
