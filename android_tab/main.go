// Command android_tab is dot! for Android tablets: the same app as on the
// desktop (Home, notebooks, the canvas, PDFs, analytics, sign-in), built
// with gogio into an .apk. See build.sh and README.md.
//
// It differs from cmd/dot only where Android does:
//   - Everything dot! keeps (settings, stats, notebooks) lives in the app's
//     private storage, so HOME and the XDG folders point there before
//     anything is read.
//   - There is one window, full screen; Android closes the app, not us.
//
// On a computer, "go run ./android_tab" opens the same app in a window the
// size of a landscape tablet, with storage of its own (so it never touches
// the desktop dot!'s notebooks and settings): a quick look at the tablet
// app. The Android-only parts (the pen's pressure, two-finger pinch) need a
// real tablet or the emulator.
//
// The Android-only behaviour in the shared code (the pen's pressure and
// tilt, two-finger pinch, opening links, no self-updating) is chosen by
// build tags (_android.go files), so desktop builds are unchanged.
package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"

	"gioui.org/app"
	"gioui.org/unit"

	"dot/internal/pdf"
	"dot/internal/profile"
	"dot/internal/ui"
	"dot/internal/update"
)

func main() {
	useAppStorage()
	pdf.Compile = true   // PDFs open and draw at a computer's speed (internal/pdf/engine_fs_android.go)
	update.ApplyStaged() // an installed update's APK goes
	profile.Set("")
	profile.Claim()
	go func() {
		w := new(app.Window)
		w.Option(app.Title("dot!"))
		if runtime.GOOS != "android" { // a preview on a computer: a landscape tablet's size
			w.Option(app.Title("dot! · tablet preview"), app.Size(unit.Dp(1280), unit.Dp(800)))
		}
		if err := ui.Run(w, "", ui.Options{}); err != nil {
			log.Print(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

// useAppStorage points the folders dot! reads from (the config folder,
// ~/Documents for notebooks, the Trash, temporary files) into the app's
// private storage: Android gives an app no home folder of its own.
func useAppStorage() {
	dir, err := app.DataDir()
	if err != nil {
		log.Fatal(err)
	}
	if runtime.GOOS != "android" { // a preview on a computer: kept apart from the desktop app
		dir = filepath.Join(dir, "dot-tablet-preview")
	}
	for env, sub := range map[string]string{
		"HOME":            "home",
		"XDG_CONFIG_HOME": "config",
		"XDG_DATA_HOME":   "data",
		"XDG_CACHE_HOME":  "cache",
		"TMPDIR":          "tmp",
	} {
		p := filepath.Join(dir, sub)
		os.MkdirAll(p, 0o700)
		os.Setenv(env, p)
	}
	os.MkdirAll(filepath.Join(dir, "home", "Documents"), 0o700)
}
