//go:build darwin && cgo

package ui

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#include <stdint.h>
#include <stdlib.h>

int dot_pick_files(uintptr_t view, char *exts, uintptr_t token);
*/
import "C"

import (
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"
)

// pickFiles opens macOS's native NSOpenPanel with multiple selection: the
// Gio explorer's multi-select is not implemented on macOS, and the
// unlimited canvas needs several pictures chosen in one go (plan 53).
// The chosen paths come back one per line (empty when cancelled); a file
// that can't be opened is skipped.
func (a *App) pickFiles(exts ...string) ([]io.ReadCloser, error) {
	var view uintptr
	if a.in != nil {
		view = a.in.View()
	}
	tok := atomic.AddUintptr(&pickToken, 1)
	ch := make(chan string, 1)
	pickMu.Lock()
	pickWait[tok] = ch
	pickMu.Unlock()
	c := C.CString(strings.Join(exts, ","))
	defer C.free(unsafe.Pointer(c))
	if C.dot_pick_files(C.uintptr_t(view), c, C.uintptr_t(tok)) == 0 {
		pickMu.Lock()
		delete(pickWait, tok)
		pickMu.Unlock()
		return nil, nil
	}
	got := <-ch
	pickMu.Lock()
	delete(pickWait, tok)
	pickMu.Unlock()
	var out []io.ReadCloser
	for _, p := range strings.Split(got, "\n") {
		if p == "" {
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		out = append(out, f)
	}
	return out, nil
}

var (
	pickToken uintptr
	pickMu    sync.Mutex
	pickWait  = map[uintptr]chan string{}
)

// dotPickFilesDone is what the Objective-C picker calls (on the main
// thread, pickfiles_darwin.m): hand the newline-separated paths back to
// the goroutine waiting for them.
//
//export dotPickFilesDone
func dotPickFilesDone(token C.uintptr_t, paths *C.char) {
	s := ""
	if paths != nil {
		s = C.GoString(paths)
		C.free(unsafe.Pointer(paths))
	}
	pickMu.Lock()
	ch := pickWait[uintptr(token)]
	pickMu.Unlock()
	if ch != nil {
		ch <- s
	}
}
