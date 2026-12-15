//go:build !android

package pdf

import "github.com/tetratelabs/wazero"

// engineFS is nil: go-pdfium's own default, as dot! has always used.
func engineFS() wazero.FSConfig { return nil }

// Compile is for Android (engine_fs_android.go); a computer always compiles.
var Compile bool

// engineRuntimes is wazero's own choice (its compiler on a computer), as
// dot! has always used. See engine_fs_android.go.
func engineRuntimes() []wazero.RuntimeConfig {
	return []wazero.RuntimeConfig{wazero.NewRuntimeConfig()}
}
