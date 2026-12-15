// Command dot (dot!) is an offline, Xournal++-compatible handwriting and
// note-taking app. Usage: dot [--profile=<name>] [file.xopp | file.pdf ...]
//
// Every window is independent (its own file, undo and tools), like browser
// windows; the app quits when the last window closes.
package main

import (
	"log"
	"os"
	"runtime/debug"
	"strings"
	"sync"

	"gioui.org/app"
	"gioui.org/unit"

	"dot/internal/profile"
	"dot/internal/ui"
	"dot/internal/update"
)

// memoryLimit is a soft cap on the Go heap: past it the garbage collector
// runs sooner instead of letting freed page pictures pile up to twice the
// live memory. Live use is about 250 MB with a large PDF open, so this
// leaves plenty of room; GOMEMLIMIT overrides it.
const memoryLimit = 512 << 20

var windows sync.WaitGroup

func openWindow(path string) {
	windows.Add(1)
	go func() {
		defer windows.Done()
		w := new(app.Window)
		w.Option(app.Title("xynote"), app.Size(unit.Dp(1280), unit.Dp(860)))
		if err := ui.Run(w, path, ui.Options{NewWindow: openWindow}); err != nil {
			log.Print(err)
		}
	}()
}

func main() {
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(memoryLimit)
	}
	startDebugServer()
	// A new version downloaded last time but not yet put in place: do it
	// and open that instead.
	if update.ApplyStaged() {
		os.Exit(0)
	}
	// --profile=<name>: another copy of dot with its own sign-in.
	name, args := profile.ParseArgs(os.Args[1:])
	profile.Set(name)
	profile.Claim()
	var paths []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-psn") { // macOS Finder process serial number
			paths = append(paths, a)
		}
	}
	if len(paths) == 0 {
		paths = []string{""}
	}
	for _, p := range paths { // one window per file given
		openWindow(p)
	}
	go func() {
		windows.Wait()
		update.Relaunch() // "Restart to update" on Windows and Linux
		os.Exit(0)
	}()
	app.Main()
}
