# dot! for Android tablets

The same dot! as on the desktop (Home, notebooks, the canvas, PDFs, templates,
analytics, badges, sign-in and the leaderboard) built as an Android app.
There's no second copy of the app: this folder holds only what's specific to
Android, and the rest comes from the shared code in `internal/`.

## Build

```sh
./android_tab/build.sh                     # → android_tab/build/dot-android-tab.apk (arm64)
ARCH=arm64,amd64 ./android_tab/build.sh    # also for the x86-64 emulator
```

Needs Go, Java 17+ and the Android SDK (`build.sh` builds its own gogio):

```sh
sdkmanager "platform-tools" "platforms;android-34" "build-tools;35.0.0" "ndk;27.2.12479018"
```

Use build-tools 35 or newer: the `d8` in build-tools 34 crashes on classes
compiled by Java 21. The version comes from the latest git tag (or
`VERSION=0.15.2`).

The build also compiles `java/app/dot/Installer.java` into `installer.jar`
(gogio adds jars in the main package's folder to the app) and builds
`gogio/`: gogio v0.10.3 with one addition, the permission to install
packages, which in-app updates need.

## Signing: the release key

Android installs an update only if it's signed with the same key as the
app already installed. So every APK that's released is signed with dot!'s
release key:

- On the Mac that made it: `~/.dot-android/dot-release.jks`, its password
  in `~/.dot-android/keystore-password`. `build.sh` uses it from there.
- For the GitHub workflow: the secrets `DOT_ANDROID_KEYSTORE` (the keystore,
  base64) and `DOT_ANDROID_KEYSTORE_PASS`.

**Keep a backup of both files somewhere safe (a password manager).** If the
key is lost, no later version can update installed copies: people would
have to uninstall dot!, which deletes its notebooks. Without the key,
`build.sh` signs with a throwaway key: fine for trying a build, never for a
release (the workflow refuses to, and checks the key's fingerprint,
`cba6a559…145579`).

Install on a tablet with USB debugging on:

```sh
adb install -r android_tab/build/dot-android-tab.apk
```

## What's different on Android

| | |
|---|---|
| **Pen** | A stylus writes, with its real pressure and tilt (Android sends them with each pen event). Its eraser end erases, whatever the tool. |
| **Fingers** | A finger writes until a pen has been used; from then on a finger moves the page (and flicks glide on). Two fingers pinch to zoom around the point between them; a second finger cancels the stroke the first one began. |
| **Taps** | Two-finger tap: undo. Three-finger tap: redo. |
| **Palm** | While the pen is on the screen, and briefly after, touches are ignored, so a resting hand doesn't pan or write. |
| **Long press** | On a notebook on Home: its menu (rename, pin, tags, duplicate, delete), what right-click does on a desktop. |
| **Storage** | Settings, stats and notebooks are kept in the app's private storage (Android gives an app no home folder). Open a PDF or picture with the system's file picker. |
| **Links** | Open in the browser. "Show in folder" does nothing: Android has no file manager to point at. |
| **Updates** | Update downloads the new APK (its size shown first, the button filling as it downloads), checks it against GitHub's checksum and opens Android's install screen: "Do you want to update this app?". The first time, Android asks to allow "Install unknown apps" for dot!. If the screen is closed, the button says **Install update** to open it again. Notebooks and settings are kept; What's new shows once after the update. |
| **Windows** | One window, full screen. It turns with the tablet (landscape or portrait, following Android's auto-rotate / rotation lock); in portrait Home's sidebar folds to icons. |
| **Size** | Everything but the page is bigger: the interface size starts at 125% (Settings offers 110, 125 and 140%). |
| **No desktop extras** | No menu bar (the ☰ menu has the file actions and **Search everything…**, which reaches every action), no keyboard-shortcut hints, no folder paths or "Show in folder", no settings that need a keyboard, mouse pointer or folders. The buttons in a notebook's corners always show (there's no hover to bring them up). |

## Seeing the tablet interface on a computer

```sh
go run -tags tabletpreview ./android_tab      # the tablet's interface, in a window
UI_SNAP=/tmp/shots go test -tags tabletpreview ./internal/ui -run TabletSnapshot
```

The second writes pictures of Home, Settings, a notebook and the ☰ menu in
landscape (1280 × 800 dp) and portrait (800 × 1280 dp). Some of the desktop
tests fail with `-tags tabletpreview`; they check desktop things (hover, the
keyboard sheet, the folder row) that the tablet leaves out.

## Where the Android code is

Everything outside this folder is chosen by build tags, so the macOS,
Windows and Linux builds don't include it. Every release gets
`dot-android-tab.apk`, built and signed by `.github/workflows/release.yml`.

- `third_party/gioui.org/app/GioView.java`, `os_android.go`,
  `stylus_android.go`: the stylus is reported as a pen, not a finger, with
  its pressure and tilt.
- `internal/input/native_android.go`: reads those for the ink.
- `internal/canvas/touch*.go`: finger and pen gestures (`touchUI` is true
  only on Android).
- `internal/ui/touch_tablet.go` (`touchUI`, the size, `android || tabletpreview`)
  and `touch_other.go`: the tablet interface; `home_menu.go`: long press for
  a notebook's menu.
- `internal/ui/external_android.go`: opens links with an Android intent.
- `internal/update/install_android.go`: downloads the APK and calls
  `app.dot.Installer` (in `java/`) to install it; imports
  `gioui.org/app/permission/installpackages` for the permission.
