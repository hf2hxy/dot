//go:build android

package pdf

import "github.com/tetratelabs/wazero"

// engineFS gives PDFium no files: dot! hands it each PDF's bytes, never a
// path. go-pdfium's default mounts the whole disk ("/"), which Android
// doesn't let an app read, and PDFium then fails to start ("permission
// denied" in fd_prestat_get).
func engineFS() wazero.FSConfig { return wazero.NewFSConfig() }

// Compile, set by the tablet app, compiles PDFium to the device's own
// code, as on a computer: wazero only does that by itself on the systems
// it lists, and Android (Linux underneath) isn't one, so it interprets
// PDFium, many times slower: a PDF took seconds to open and its pages to
// draw. If compiling can't start, it's interpreted as before. The phone
// app leaves it off.
var Compile bool

func engineRuntimes() []wazero.RuntimeConfig {
	if !Compile {
		return []wazero.RuntimeConfig{wazero.NewRuntimeConfig()}
	}
	return []wazero.RuntimeConfig{wazero.NewRuntimeConfigCompiler(), wazero.NewRuntimeConfig()}
}
