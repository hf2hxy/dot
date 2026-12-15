// Command android_mobile is dot! for Android phones: the same app as on
// the desktop and tablets, with a phone's layout (tools in a bar at the
// bottom, a bottom navigation bar on Home), built with gogio into its own
// APK (dot-android-mobile.apk). See build.sh and README.md.
//
// It's kept apart from the desktop and tablet apps: its interface is its
// own copy of internal/ui (android_mobile/ui), and its updater looks for
// the phone's APK (android_mobile/update). Nothing under internal/ui or
// internal/update is changed for it.
//
// On a computer, "go run ./android_mobile" opens it in a phone-sized
// window with storage of its own: a quick look at the phone app.
package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"

	"gioui.org/app"
	"gioui.org/unit"

	"dot/android_mobile/ui"
	"dot/android_mobile/update"
	"dot/internal/profile"
)

func main() {
	useAppStorage()
	update.ApplyStaged() // an installed update's APK goes
	profile.Set("")
	profile.Claim()
	go func() {
		w := new(app.Window)
		w.Option(app.Title("dot!"))
		if runtime.GOOS != "android" { // a preview on a computer: a phone's size
			w.Option(app.Title("dot! · phone preview"), app.Size(unit.Dp(412), unit.Dp(915)))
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
		dir = filepath.Join(dir, "dot-mobile-preview")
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
