//go:build android

package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/app"
	_ "gioui.org/app/permission/installpackages" // REQUEST_INSTALL_PACKAGES in the manifest
	"git.wow.st/gmp/jni"
)

// Installing an update on Android: Update downloads the release's APK
// (checked against GitHub's SHA-256) into the app's cache, and hands it to
// Android's installer, which asks "Do you want to update this app?". The
// first time, Android also has the user allow "Install unknown apps" for
// dot!. Android replaces the app and keeps its storage (notebooks,
// settings); the APK is deleted the next time dot! starts. An update is
// only accepted when it is signed with the same key as the installed app,
// so every release's APK is signed with dot!'s release key.

const apkAsset = "dot-android-mobile.apk" // the phone app's own APK (the tablet's is dot-android-tab.apk)

// NeedsRestart is false: Android installs the update, after the user says so.
const NeedsRestart = false

func stageDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "dot-update")
}

// CanInstall: an installed app can always ask Android to install its update.
func CanInstall() bool { return true }

// DownloadSize is how big rel's APK is, or 0.
func DownloadSize(rel Release) int64 {
	for _, a := range rel.Assets {
		if a.Name == apkAsset {
			return a.Size
		}
	}
	return 0
}

// Download fetches rel's APK and opens Android's install screen for it.
func Download(ctx context.Context, rel Release, progress func(done, total int64)) error {
	var a Asset
	for _, x := range rel.Assets {
		if x.Name == apkAsset {
			a = x
		}
	}
	if a.URL == "" {
		return errors.New("no Android app in " + rel.Version)
	}
	stage := stageDir()
	os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return err
	}
	apk := filepath.Join(stage, "dot.apk")
	if err := fetch(ctx, a, apk, progress); err != nil {
		os.RemoveAll(stage)
		return err
	}
	if err := os.WriteFile(filepath.Join(stage, "version"), []byte(rel.Version), 0o600); err != nil {
		return err
	}
	return Install()
}

// Install opens Android's install screen for the downloaded update (again,
// if the user closed it).
func Install() error {
	apk := filepath.Join(stageDir(), "dot.apk")
	if _, err := os.Stat(apk); err != nil {
		return errors.New("the update isn't downloaded")
	}
	return jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		ctx := jni.Object(app.AppContext())
		cls, err := jni.LoadClass(env, jni.ClassLoaderFor(env, ctx), "app.dot.Installer")
		if err != nil {
			return err
		}
		m := jni.GetStaticMethodID(env, cls, "install", "(Landroid/content/Context;Ljava/lang/String;)V")
		return jni.CallStaticVoidMethod(env, cls, m, jni.Value(ctx), jni.Value(jni.JavaString(env, apk)))
	})
}

// Staged is the version downloaded, waiting for the user to install it.
func Staged() (string, bool) {
	v, err := os.ReadFile(filepath.Join(stageDir(), "version"))
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(v)), true
}

// RestartWhenQuit isn't used on Android: Install is.
func RestartWhenQuit() error { return errors.ErrUnsupported }

// ApplyStaged clears a downloaded APK once it's installed (this run is that
// version, or newer) or out of date.
func ApplyStaged() bool {
	if v, ok := Staged(); !ok || !Newer(v, Version) {
		os.RemoveAll(stageDir())
	}
	return false
}

func Relaunch() {}

func skipClean() string { return "" }
