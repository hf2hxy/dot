# dot! for Android phones

dot! on a phone: the same notebooks, pens, PDFs, Analytics and badges, laid
out for a small touch screen. It's its own app (`app.dot.mobile`,
`dot-android-mobile.apk`), separate from the tablet app in `android_tab/`.

## Kept apart from the desktop

Nothing under `internal/ui` or `internal/update` is changed for the phone:

- `ui/` is a **copy of `internal/ui`** with the phone's layout added
  (`ui/phone.go`, and the places that call it). The desktop and tablet apps
  never compile it. A feature added to `internal/ui` later reaches the
  phone only when it's copied in here too.
- `update/` is a copy of `internal/update` whose Android updater fetches
  `dot-android-mobile.apk` (the tablet's is `dot-android-tab.apk`).
- The rest (`internal/canvas`, `internal/stats`, `internal/account`, …) is
  shared as it is.

## The phone's layout

Below 600 dp wide, or 480 dp tall (Material's *compact* window):

| | |
|---|---|
| **Notebook** | The tools in a bar at the **bottom**, in reach of a thumb, swiping sideways when they don't all fit. One slim row at the top: menu, undo, redo, and the eye. With the eye on, the page's actions run down the right edge (across the top row on its side), and the page and zoom buttons share one pill above the tools. |
| **Home** | A **bottom navigation bar**: Notebooks, Templates, Analytics, Leaderboard, **More**. More opens the whole sidebar as a drawer (new notebook, Annotate PDF, Open, Back to…, Settings, update, account, theme, GitHub), so nothing is lost. A round **+** makes a notebook. Notebooks two to a row. |
| **Size** | The interface at 125%, so buttons are about 50 dp: above Android's 48 dp minimum for a finger. |
| **Touch** | Everything the tablet has: pen pressure, finger writing until a pen is used, pinch, two- and three-finger taps for undo and redo, palm rejection, long press for a notebook's menu. |

On a wider screen (a tablet) it lays out like the tablet app.

## Build

```sh
./android_mobile/build.sh            # → android_mobile/build/dot-android-mobile.apk (arm64)
adb install -r android_mobile/build/dot-android-mobile.apk
```

The same needs and release key as `android_tab/` (see its README); it uses
the tablet's gogio.

## See it on a computer

```sh
go run ./android_mobile                                          # a phone-sized window
UI_SNAP=/tmp/shots go test ./android_mobile/ui -run PhoneSnapshot # pictures, upright and on its side
```
