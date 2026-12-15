//go:build !windows

package pdf

import "io"

// engineOut is nil: go-pdfium's default (the console), as dot! has always
// used. See engine_out_windows.go.
func engineOut() io.Writer { return nil }
