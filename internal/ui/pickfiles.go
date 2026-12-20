package ui

import "io"

// pickImageFiles lets the user choose one or more pictures at once (plan
// 53: the unlimited canvas lays several chosen pictures out top to bottom).
// exts are like "png", "jpg". The platform hooks (pickfiles_darwin.go,
// pickfiles_touch.go) implement pickFiles; other builds read a single file
// through the Gio explorer below. A cancelled dialog returns no files and
// no error. The result is also the seat tests stub to feed pictures in.
func (a *App) pickImageFiles(exts ...string) ([]io.ReadCloser, error) {
	return a.pickFiles(exts...)
}

// pickSingleFile is the fallback: the Gio explorer picks one file.
func (a *App) pickSingleFile(exts ...string) ([]io.ReadCloser, error) {
	rc, err := a.chooseFile(exts...)
	if err != nil || rc == nil {
		return nil, err
	}
	return []io.ReadCloser{rc}, nil
}
