package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

// Installing an update on a Mac, the way other apps do:
//
//  1. Download downloads this Mac's disk image from the release, checks it
//     against GitHub's SHA-256, and copies dot.app out of it into a
//     hidden folder next to the running app (".dot-update"), with the
//     version written beside it.
//  2. A small helper waits for dot! to quit, by any means, then moves the
//     old app aside, puts the new one in its place and deletes the old one.
//     "Restart to update" also asks it to open the new app afterwards.
//  3. If that never happened (the Mac was shut down first), the next launch
//     does the swap itself and opens the new app.
//
// The download is made by the app, not a browser, so macOS doesn't mark it
// as quarantined and Gatekeeper doesn't stop it; any mark is removed anyway.
// It's only done when the app lives somewhere it can write to, such as
// Applications: not when run from the disk image, or from where macOS has
// moved it to run a quarantined copy ("App Translocation").

const stageName = ".dot-update"

// bundle is the dot.app the running dot! is in, if it can be replaced.
func bundle() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if e, err := filepath.EvalSymlinks(exe); err == nil {
		exe = e
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe))) // …/dot.app/Contents/MacOS/dot
	if !strings.HasSuffix(app, ".app") || filepath.Base(filepath.Dir(exe)) != "MacOS" {
		return "", errors.New("not running from an app")
	}
	if strings.HasPrefix(app, "/Volumes/") || strings.Contains(app, "/AppTranslocation/") {
		return "", errors.New("move xynote to Applications first")
	}
	f, err := os.CreateTemp(filepath.Dir(app), ".dot-write-test-*")
	if err != nil {
		return "", errors.New("can't write next to the app")
	}
	f.Close()
	os.Remove(f.Name())
	return app, nil
}

func stageDir(app string) string { return filepath.Join(filepath.Dir(app), stageName) }

// CanInstall reports whether updates can be installed in place.
func CanInstall() bool {
	_, err := bundle()
	return err == nil
}

// assetFor is the disk image for this Mac's processor.
func assetFor(rel Release) (Asset, bool) {
	want := "dot-macos-apple-silicon.dmg"
	if runtime.GOARCH == "amd64" {
		want = "dot-macos-intel.dmg"
	}
	for _, a := range rel.Assets {
		if a.Name == want {
			return a, true
		}
	}
	return Asset{}, false
}

// Download fetches rel and gets it ready to replace this app when it
// quits; progress is told how far it has got. It then starts the helper
// that does the swap.
func Download(ctx context.Context, rel Release, progress func(done, total int64)) error {
	app, err := bundle()
	if err != nil {
		return err
	}
	a, ok := assetFor(rel)
	if !ok {
		return errors.New("no download for this Mac in " + rel.Version)
	}
	stage := stageDir(app)
	os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return err
	}
	ok = false
	defer func() {
		if !ok {
			os.RemoveAll(stage)
		}
	}()

	dmg := filepath.Join(stage, "dot.dmg")
	if err := fetch(ctx, a, dmg, progress); err != nil {
		return err
	}
	mnt := filepath.Join(stage, "mnt")
	if err := run(ctx, "hdiutil", "attach", "-nobrowse", "-readonly", "-noautoopen", "-mountpoint", mnt, dmg); err != nil {
		return fmt.Errorf("couldn't open the disk image: %w", err)
	}
	newApp := filepath.Join(stage, "dot.app")
	err = run(ctx, "ditto", filepath.Join(mnt, "dot.app"), newApp)
	run(context.Background(), "hdiutil", "detach", "-force", mnt)
	if err != nil {
		return fmt.Errorf("couldn't copy the new app: %w", err)
	}
	os.Remove(dmg)
	os.Remove(mnt)
	if _, err := os.Stat(filepath.Join(newApp, "Contents", "MacOS", "dot")); err != nil {
		return errors.New("the download has no xynote in it")
	}
	run(ctx, "xattr", "-dr", "com.apple.quarantine", newApp) // none expected
	if err := run(ctx, "codesign", "--verify", "--deep", newApp); err != nil {
		return errors.New("the new app's signature doesn't check out")
	}
	// Written last: a stage without it is unfinished and never used.
	if err := os.WriteFile(filepath.Join(stage, "version"), []byte(rel.Version), 0o644); err != nil {
		return err
	}
	if err := startHelper(app, stage); err != nil {
		return err
	}
	ok = true
	return nil
}

func run(ctx context.Context, name string, args ...string) error {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil && len(out) > 0 {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return err
}

// swapScript waits for dot! (pid $1) to quit, then replaces $2 with the
// app staged in $3, and opens it again if "Restart to update" asked to.
// If the new app can't be moved in, the old one is put back. The "lock"
// folder keeps it and ApplyStaged from swapping at the same time.
const swapScript = `pid=$1 app=$2 stage=$3
while kill -0 "$pid" 2>/dev/null; do sleep 0.3; done
[ -f "$stage/version" ] && [ -d "$stage/dot.app" ] || exit 0
mkdir "$stage/lock" 2>/dev/null || exit 0
again=0; [ -f "$stage/restart" ] && again=1
rm -rf "$stage/old.app"
if mv "$app" "$stage/old.app"; then
	if mv "$stage/dot.app" "$app"; then rm -rf "$stage"; else mv "$stage/old.app" "$app"; fi
fi
rmdir "$stage/lock" 2>/dev/null
[ "$again" = 1 ] && open "$app"
exit 0`

// startHelper starts the swap helper, in its own session so it outlives
// the app.
func startHelper(app, stage string) error {
	cmd := exec.Command("/bin/sh", "-c", swapScript, "sh", strconv.Itoa(os.Getpid()), app, stage)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Staged is the version downloaded and waiting for the app to quit.
func Staged() (string, bool) {
	app, err := bundle()
	if err != nil {
		return "", false
	}
	stage := stageDir(app)
	v, err := os.ReadFile(filepath.Join(stage, "version"))
	if err != nil {
		return "", false
	}
	if _, err := os.Stat(filepath.Join(stage, "dot.app")); err != nil {
		return "", false
	}
	return strings.TrimSpace(string(v)), true
}

// RestartWhenQuit asks the helper to open the new version once dot! has
// quit, for "Restart to update"; the caller then quits.
func RestartWhenQuit() error {
	app, err := bundle()
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(stageDir(app), "restart"), nil, 0o644)
}

// ApplyStaged is for the start of the app: a staged update the helper
// didn't get to (the Mac was shut down before it could) is put in place
// now, the new app is opened, and true is returned so this one exits.
// A stage left from an older or the same version is cleared away.
func ApplyStaged() bool {
	v, ok := Staged()
	if !ok {
		return false
	}
	app, _ := bundle()
	stage := stageDir(app)
	if !Newer(v, Version) {
		os.RemoveAll(stage)
		return false
	}
	lock := filepath.Join(stage, "lock")
	if os.Mkdir(lock, 0o755) != nil {
		return false // the helper is swapping right now
	}
	old := filepath.Join(stage, "old.app")
	os.RemoveAll(old)
	if err := os.Rename(app, old); err != nil {
		os.Remove(lock)
		return false
	}
	if err := os.Rename(filepath.Join(stage, "dot.app"), app); err != nil {
		os.Rename(old, app)
		os.Remove(lock)
		return false
	}
	os.RemoveAll(stage)
	return exec.Command("open", "-n", app).Start() == nil
}

// Relaunch does nothing on a Mac: the helper opens the new app.
func Relaunch() {}

// skipClean is a file CleanInstallers must leave: none on a Mac, where
// the app isn't a disk image.
func skipClean() string { return "" }

// DownloadSize is how big rel's download for this Mac is, or 0.
func DownloadSize(rel Release) int64 {
	a, _ := assetFor(rel)
	return a.Size
}

// NeedsRestart: an update downloaded here is used once dot! restarts.
const NeedsRestart = true

// Install is for systems where the user confirms an install (Android).
func Install() error { return errors.ErrUnsupported }
