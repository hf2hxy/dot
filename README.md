<p align="center">
  <img src="docs/public/images/logo.png" alt="dot! logo" width="128" height="128">
</p>

<h1 align="center">dot!</h1>

<p align="center">
  <b>A fast, modern handwriting notebook. Offline, private, and friendly with Xournal++.</b><br>
  Write with a pen, sketch diagrams, annotate PDFs, and keep everything as files you own.
</p>

<p align="center">
  <img alt="macOS" src="https://img.shields.io/badge/macOS-Apple%20Silicon%20%7C%20Intel-8b6cff">
  <img alt="Windows" src="https://img.shields.io/badge/Windows-x64%20%7C%20ARM64-8b6cff">
  <img alt="Linux" src="https://img.shields.io/badge/Linux-x64%20%7C%20ARM64-8b6cff">
  <img alt="Android" src="https://img.shields.io/badge/Android-tablet%20%7C%20phone-8b6cff">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.26-00ADD8">
  <img alt="Offline" src="https://img.shields.io/badge/works-100%25%20offline-2ea043">
  <a href="LICENSE"><img alt="License: Apache 2.0" src="https://img.shields.io/badge/license-Apache%202.0-blue"></a>
</p>

<p align="center">
  <a href="https://www.producthunt.com/posts/dot-22d0e82e-f6ef-4a08-a2f2-3d18724cb9c3?embed=true&utm_source=badge-featured&utm_medium=badge&utm_campaign=badge-dot" target="_blank"><img src="https://api.producthunt.com/widgets/embed-image/v1/featured.svg?post_id=1337431&theme=neutral" alt="dot! on Product Hunt" width="250" height="54"></a>
</p>

<p align="center">
  <a href="https://dot-docs-brown.vercel.app/"><b>🌐 Website</b></a> &nbsp;·&nbsp;
  <a href="#download"><b>⬇️ Download</b></a> &nbsp;·&nbsp;
  <a href="https://youtu.be/0vokrjDxpxQ"><b>▶️ Watch the tour</b></a> &nbsp;·&nbsp;
  <a href="#features">✨ Features</a> &nbsp;·&nbsp;
  <a href="#tech-stack">🧰 Tech stack</a> &nbsp;·&nbsp;
  <a href="#how-its-built">🏗️ Architecture</a> &nbsp;·&nbsp;
  <a href="#dot-vs-xournal">⚖️ vs Xournal++</a> &nbsp;·&nbsp;
  <a href="https://dev.to/anikchand461/my-notes-app-idles-at-0-cpu-34kc">📝 DEV post</a>
</p>

https://github.com/user-attachments/assets/1e147568-762b-472f-91ed-9ac0648cce43

<p align="center"><b>▶️ <a href="https://youtu.be/0vokrjDxpxQ">Watch the full 2½-minute tour on YouTube</a></b>: pens, diagrams, live rooms and more.</p>

<p align="center">
  <img src="docs/public/images/editor.png" alt="dot!: rainbow handwriting, the main menu and page setup" width="860">
</p>

---

## Contents

- [Why dot!?](#why-dot)
- [Features](#features)
- [Download](#download)
- [Using dot!](#using-dot): shortcuts, live rooms, files
- [Tech stack](#tech-stack)
- [How it's built](#how-its-built): architecture, code map
- [Performance and comparisons](#performance-and-comparisons)
- [Build from source](#build-from-source)
- [Roadmap](#roadmap) · [Contributing](#contributing) · [License](#license)

## Why dot!?

I take my notes in **Xournal++**. It's a great, honest, open-source app: it handles a pen well, annotates PDFs, and its `.xopp` files are open. But day to day it felt dated:

- a toolbar full of small icons and menus, where simple things take several clicks;
- no way to fill a shape, bend an arrow, or type inside a box the way Excalidraw and tldraw allow;
- no cropping a pasted screenshot on the page, and no handwriting fonts built in;
- no home page: you find notes through a file dialog or the recent-files menu.

**dot! keeps what makes Xournal++ good** (offline, pen pressure, PDF annotation, open files) **and rebuilds the experience** around a clean full-screen page, a single floating tool dock, and a Home page that shows all your notebooks. It reads and writes Xournal++ files, so you can switch back and forth: nothing is locked in.

## Features

|  |  |
|---|---|
| ✍️ **Ink that feels like a pen** | Real stylus pressure (macOS, Windows, Android) and **nine pen types**: fountain, ballpoint, brush, calligraphy, fineliner, marker, a speed-sensitive *signature* pen, **rainbow** and **glitter**. Adjustable sensitivity, stabiliser and tapered ends; strokes are smoothed into curves *while* you write. **Favourite pens** (keys 1–8), an **eyedropper**, and a **zoom window** for neat small handwriting. |
| 🔷 **Diagrams, Excalidraw-style** | 11 shapes, fills, dashed/dotted lines, bendable arrows with labels, and text typed *inside* boxes. **Connectors stick to boxes** and follow them; grow a flowchart with a box's **+** handles. Snap to guides, group, rotate, lock, change opacity, round corners, or switch on a **hand-drawn look**. Draw a rough shape and hold still: it snaps to a clean one. |
| ♾️ **Unlimited canvas & templates** | Any page can become an **unlimited whiteboard**. Start from **templates**: colourful papers (legal pad, pinboard, botanical, starry night, blueprint, neon…), Cornell notes, planners, to-do lists, meeting notes. |
| 📄 **Annotate any PDF** | Write on slides or papers, and **find text in the PDF** (⌘F). The export keeps the original pages, so text stays selectable, with your ink on top. |
| 🖼️ **Pictures** | Paste a screenshot (⌘V), then resize and crop it on the page. Use any picture as a page background. |
| 🔗 **Links & stickers** | Link any shape, text or picture to a website or another page (⌘K); links stay **clickable in exported PDFs**. Keep anything you draw in a **sticker library**. |
| 📤 **Export** | **PDF** in Original / Balanced / Small quality (with the file size shown first), page numbers, header and date. **PNG** of a page, or **every page as PNGs in one ZIP**. Copy a selection as a picture or save it as **SVG**. |
| 🔤 **Handwriting fonts** | Shantell Sans, Caveat, Kalam, Patrick Hand and Indie Flower, plus Sans/Serif/Mono, embedded in exported PDFs. |
| 🏠 **Home** | All your notebooks as cards with live previews: search, pin, tag, rename, and move to Trash. **⌘H** brings you back from any notebook. |
| 🔎 **Search everything (⌘P)** | One box for notebooks, pages like Analytics, any setting, and any shortcut. Typos are fine: "dark mode" finds Theme. |
| 🪟 **Windows & split view** | Each window has its own notebook, undo and tools (⇧⌘N), and **split view** puts two notebooks side by side, e.g. a PDF and your notes. |
| 📈 **2D & 3D graphs** | **⇧G** (Insert › Graph): type formulas as on paper and a real graph lands on the page as ink you can move, resize and write on. **2D:** `sin(x)`, `x² − 3`, `√x`, `|x|`, lines `x = 2`, curves `(cos t, sin t)`. **3D:** surfaces `sin(x)cos(y)`, planes `x = 1`, curves `(cos t, sin t, t)`, shaded and seen from the angle you **drag it to** in the preview, then inserted as one flat picture of that view. Several in one graph, each in its own colour. Select a graph and choose **Edit graph** to change it. Works offline. |
| 📐 **Ruler, set square & protractor** | The ruler button on the tool bar (or **⇧R / ⇧T / ⇧A**) puts a 15 cm ruler, a 45° set square or a protractor on the page. Drag to move, turn by its knob (clicks to 15° steps); start a stroke near an edge and it follows it, dead straight or exactly round, showing the length or angle as you draw. |
| 📝 **Formatted text** | Text boxes take **bold** and *italic* words, bullet lists and **checklists** you tick with a tap (type `**bold**`, `*italic*`, `- `, `[ ] `, or use the buttons). Drag with the Text tool for a box that wraps. Exports to PDF and SVG as shown. |
| 🗂️ **Tables** | **⇧⌘T** (Insert › Table): a real grid with a header row. Click a cell with the Text tool (or double-click it) and type, **Tab** to the next cell; rows grow to fit and text wraps. Add or remove rows and columns from its bar, drag a border to resize a column or row. |
| 🧰 **Your tool bar** | Settings › **Customise tool bar**: drag the tools into your order and hide the ones you don't use. Choose the **liquid** tool bar (it melts away while you write) or the normal one. |
| 👥 **Live rooms** | Write in one notebook **together, in real time**, each on your own computer. Strokes, shapes and typing show **as they happen**. See [Live rooms](#live-rooms). |
| 📊 **Analytics & badges** | Your writing time, streaks, most-used tools, badges and levels, all kept on your computer. Sign in (optional) to back them up and join the leaderboard. |
| ⌨️ **Shortcuts your way** | Change any shortcut; clashes are caught, with a one-click swap. |
| 🔒 **Offline & private** | No account needed, no cloud, no telemetry. Notebooks are files in a folder you choose, autosaved every 20 s. They leave your computer only when you share them in a live room, directly with the people in it. |

<p align="center">
  <img src="docs/public/images/notes.png" alt="Handwritten notes in dot!: tables, highlights and working" width="860">
</p>

<p align="center">
  <img src="docs/public/images/split.png" alt="Split view: two notebooks side by side" width="860">
</p>

<p align="center">
  <img src="docs/public/images/home.png" alt="Home: all your notebooks, templates and the notebook folder" width="860">
</p>

<p align="center">
  <img src="docs/public/images/pens.png" alt="The pen panel: nine pen types with real nib previews, colours, line styles and feel" width="400">
  &nbsp;
  <img src="docs/public/images/fonts.png" alt="Font dropdown with handwriting fonts" width="300">
</p>

## Download

Get the latest version from the **[website](https://dot-docs-brown.vercel.app/#download)** or the **[Releases page](https://github.com/anikchand461/dot/releases/latest)**:

| System | File |
|---|---|
| macOS · Apple Silicon (M1–M4) | [`dot-macos-apple-silicon.dmg`](https://github.com/anikchand461/dot/releases/latest/download/dot-macos-apple-silicon.dmg) |
| macOS · Intel | [`dot-macos-intel.dmg`](https://github.com/anikchand461/dot/releases/latest/download/dot-macos-intel.dmg) |
| Windows · x64 | [`dot.exe`](https://github.com/anikchand461/dot/releases/latest/download/dot.exe) |
| Windows · ARM64 | [`dot-arm64.exe`](https://github.com/anikchand461/dot/releases/latest/download/dot-arm64.exe) |
| Linux · x64 | [`dot-linux-amd64.tar.gz`](https://github.com/anikchand461/dot/releases/latest/download/dot-linux-amd64.tar.gz) |
| Linux · ARM64 | [`dot-linux-arm64.tar.gz`](https://github.com/anikchand461/dot/releases/latest/download/dot-linux-arm64.tar.gz) |
| Android tablets | [`dot-android-tab.apk`](https://github.com/anikchand461/dot/releases/latest/download/dot-android-tab.apk) (arm64, Android 9+) |
| Android phones | [`dot-android-mobile.apk`](https://github.com/anikchand461/dot/releases/latest/download/dot-android-mobile.apk) (arm64, Android 9+) |

- **macOS 12+:** open the `.dmg` and drag dot! to Applications. The app isn't notarized by Apple yet, so if macOS says it can't be opened, run `xattr -dr com.apple.quarantine /Applications/xynote.app` once.
- **Windows:** run the `.exe`. If SmartScreen appears, click *More info → Run anyway*.
- **Linux** (Ubuntu 22.04, Debian 12 or newer): unpack the tarball and run `./install.sh`. It installs for you only, without root: the `dot` command, an app-menu entry, icons and the `.dott`/`.xopp` file types. Pasting images uses `wl-paste` (Wayland) or `xclip` (X11).
- **Android:** open the `.apk` and allow installing from your browser or file manager when asked.

Once installed, dot! updates itself: click **Update** when a new version is out.

## Using dot!

### Shortcuts

| Key | Action |
|---|---|
| **V P H E S B T L G** | Select · Pen · Highlighter · Eraser · Shapes · Fill · Text · Laser · Pan |
| **A** | Select objects: click one, or drag a box around several |
| **Space** (hold) | Pan with any tool |
| **[ ]** | Thinner / thicker |
| **⌘Z / ⇧⌘Z** | Undo / redo |
| **⌘C ⌘X ⌘V ⌘D** | Copy · cut · paste (ink, images or text) · duplicate |
| **⌘← ⌘↑ ⌘→ ⌘↓** | Add a connected box next to the selected box (flowcharts) |
| **⌘G ⇧⌘G** | Group the selection · ungroup |
| **⌘] ⌘[** | Bring the selection to front · send it to back |
| **⇧⌘L** | Lock the selection in place (unlock from the Select panel) |
| **Z** | Zoom writing window |
| **I** | Eyedropper: pick a colour from the page |
| **⌘K** | Link the selection to a web page or a page of the notebook |
| **1 … 8** | Switch to a favourite pen |
| **⌘S / ⇧⌘S / ⌘O / ⌘N** | Save · save as · open · new notebook |
| **⇧⌘N** | New window |
| **⌘E** | Export (PDF or PNG) |
| **⌘P** | Search everything |
| **⌘ + scroll, pinch** | Zoom; two-finger double-tap = smart zoom |
| **⇧G** | Insert a 2D or 3D graph |
| **⇧⌘T** | Insert a table (Tab moves cell to cell) |
| **⇧R / ⇧T / ⇧A** | Ruler · set square · protractor (again to put it away) |
| **F** | Focus mode |
| **?** | All shortcuts |

On Windows and Linux use **Ctrl** instead of ⌘.

### Tips

- **Draw and hold** at the end of a stroke to snap it into a clean line, rectangle, triangle or circle.
- **Double-click** a shape to type inside it, or an arrow to label it. Drag an arrow's middle dot to bend it.
- **Select a box** and drag one of its **+** handles to another box to connect them; click a **+** for a connected copy.
- Drag the round knob at a selection's bottom-right to **rotate** it.
- **Scroll past the last page** to add a new one.
- **Page setup** (top-right, on hover) sets paper, colours, size and background; **"Use this page as default"** applies it to new notebooks.
- The menu has **Take the tour** to see the guided tour again.

### Live rooms

Write in one notebook with friends, each on their own computer. You need to be signed in (Settings → Account).

1. **Create room** (Home) starts a room in a new notebook. To share one you already have, open it and choose **Start a room** from the people button (top right). You get a **code** like `K7PQ-3MXA`: send it any way you like.
2. Your friend clicks **Join room** and types the code; the notebook opens for them.
3. Everyone writes. Strokes, shapes, moved selections, erasing and typing show **while you do them**, with each person's pointer and name.
4. **Leave** any time: a guest's copy is saved as `Notebook (from Host).dott`. The host can **Leave** (the first to join takes over) or **End for everyone**.

The computers connect **directly** and encrypted (WebRTC). dot!'s server only introduces them, and never sees or stores the notebook. See [How it's built](#how-its-built).

### Files

| Format | What it is |
|---|---|
| **`.dott`** | dot!'s own notebook: one self-contained file (zip) with the notes, background images, the annotated PDF and a preview. The default for new notebooks. |
| **`.xopp`** | The Xournal++ format, read and written compatibly. Choose it on Home if you go back and forth with Xournal++. |
| `.pdf` | Open to annotate; ⌘E exports an annotated PDF. |

Notebooks are saved in your **save folder** (`~/Documents/dot` by default). Change it from the folder button on Home. Older `.ink` files from before the rename still open.

## Tech stack

| | What | Used for |
|:-:|---|---|
| | ***The app*** | |
| <img src="docs/public/images/stack/go.svg" alt="Go" height="28"> | **Go** | the app, the backend and the build tools: one language everywhere |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/images/stack/gio-white.svg"><img src="docs/public/images/stack/gio.svg" alt="Gio" height="26"></picture> | **Gio** | the UI toolkit: everything is drawn on the GPU, no web view (patched copy in `third_party/`) |
| <img src="docs/public/images/stack/webassembly.svg" alt="WebAssembly" height="28"> | **PDFium** on **WebAssembly** | Chrome's PDF engine, compiled to WASM and run inside the app by wazero: no C libraries |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/images/stack/webrtc-white.svg"><img src="docs/public/images/stack/webrtc.svg" alt="WebRTC" height="28"></picture> <img src="docs/public/images/stack/pion.png" alt="Pion" height="28"> | **WebRTC** with **Pion** | live rooms: notebooks go directly from computer to computer |
| | ***Platforms*** | |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/images/stack/apple-white.svg"><img src="docs/public/images/stack/apple.svg" alt="macOS" height="22"></picture> <img src="docs/public/images/stack/windows.svg" alt="Windows" height="22"> <img src="docs/public/images/stack/linux.svg" alt="Linux" height="22"> <img src="docs/public/images/stack/android.svg" alt="Android" height="22"> | **macOS · Windows · Linux · Android** | one native app per platform, built from the same code |
| | ***Backend*** | |
| <img src="docs/public/images/stack/gin.svg" alt="Gin" height="28"> | **Gin** | the HTTP API: sign-in, Analytics backup, leaderboard, live-room introductions |
| <img src="docs/public/images/stack/postgresql.svg" alt="PostgreSQL" height="28"> <img src="docs/public/images/stack/neon.svg" alt="Neon" height="28"> | **PostgreSQL** on **Neon** | the database: accounts and stats, never notebooks |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/images/stack/render-white.svg"><img src="docs/public/images/stack/render.svg" alt="Render" height="28"></picture> | **Render** | hosts the backend |
| | ***Services*** | |
| <img src="docs/public/images/stack/google.svg" alt="Google" height="28"> | **Google** | sign-in (OAuth) and STUN for live rooms |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/images/stack/github-white.svg"><img src="docs/public/images/stack/github.svg" alt="GitHub" height="28"></picture> <img src="docs/public/images/stack/githubactions.svg" alt="GitHub Actions" height="28"> | **GitHub** and **GitHub Actions** | code, issues, releases and in-app updates; CI builds the release files |
| | ***Website*** | |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/images/stack/nextdotjs-white.svg"><img src="docs/public/images/stack/nextdotjs.svg" alt="Next.js" height="22"></picture> <img src="docs/public/images/stack/react.svg" alt="React" height="22"> <img src="docs/public/images/stack/typescript.svg" alt="TypeScript" height="22"> <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/images/stack/vercel-white.svg"><img src="docs/public/images/stack/vercel.svg" alt="Vercel" height="22"></picture> | **Next.js · React · TypeScript**, on **Vercel** | the [website](https://dot-docs-brown.vercel.app/) |

<sub>Logos from <a href="https://simpleicons.org">Simple Icons</a> (CC0), plus the Gio and Pion projects' own. They belong to their owners and are shown only to name the tools dot! is built with.</sub>

## How it's built

dot! is written in **Go** with **[Gio](https://gioui.org)**, an immediate-mode GUI toolkit that draws everything on the GPU. There's no web view and no Electron; each platform gets one native executable.

<p align="center">
  <img src="docs/public/images/hld.png" alt="dot! high-level design: the app on the user's device with its local folders, the Go + Gin backend on Render with Neon Postgres, Google sign-in, GitHub releases, and live rooms where contributors connect directly to the host over WebRTC" width="100%">
</p>

- **Everything important happens on your device.** The app, your notebooks and your stats all live there, and dot! works fully offline.
- **The backend** (Go + Gin on Render, with Neon Postgres) is optional: Google sign-in, Analytics backup, the leaderboard, and introductions for live rooms. It stores numbers only, never notebooks.
- **Live rooms** connect computers directly. Contributors connect to the host, which relays edits; the server only helps them find each other.
- **Updates** come from GitHub Releases, checked against GitHub's SHA-256 before installing.

### Code map

```
cmd/dot/             entry point (one window per notebook)
internal/ink/        stroke engine: pressure curve, pen styles, smoothing, taper, shape recognition
internal/input/      stylus pressure (macOS NSEvent, Windows Ink, Android) and trackpad gestures
internal/document/   notebook model, .xopp / .dott read & write, undo/redo
internal/canvas/     pages, zoom/pan, tools, GPU rendering (chunked, culled, cached page pictures)
internal/export/     vector PDF writer (embedded fonts), annotated-PDF export, PNG
internal/pdf/        PDFium (Chrome's PDF engine) via WebAssembly: no C libraries needed
internal/ui/         Home, tool dock, panels, menus, shortcuts, Analytics (desktop and tablet)
internal/live/       live rooms: WebRTC links (Pion), syncing notebooks by content hash, host hand-over
internal/stats/      writing time, streaks, badges and levels
internal/account/    optional sign-in, stats backup, leaderboard
internal/update/     update check and self-install
internal/plot/       2D and 3D graphs: reads formulas like 3sin(2x), draws axes, grids, curves and shaded surfaces as ink
internal/clipboard/  system clipboard images/text (macOS, Windows, Linux)
internal/trash/      move to Trash / Recycle Bin
android_tab/         the Android tablet app
android_mobile/      the Android phone app (its own phone layout of internal/ui)
web-server/          the backend (Go + Gin, Postgres)
docs/                the website (Next.js)
packaging/linux/     .desktop entry, MIME types, install.sh
```

### Design notes

- **Smooth ink:** the live stroke goes through the same spline smoothing as the final one, so nothing jumps when you lift the pen. Pressure comes from native OS events, matched to Gio's pointer events by timestamp.
- **Fast rendering:** each page's ink is recorded in small chunks (an edit re-records only its chunk, and off-screen chunks aren't drawn). Zoomed far out, pages are drawn from cached pictures. Paper and ruling are drawn as rectangles and thin strips, so the GPU never needs screen-sized scratch textures. PDF pages stay within a memory budget.
- **Never blocks:** saving, opening, exporting and PDF rendering run in the background. Autosave writes a snapshot, so drawing never pauses.
- **Live rooms:** every item is named by a hash of its contents, so computers send only what changed. Pictures and PDFs go once each. A stroke, move or text still in progress rides along with your pointer every 40 ms, so the others see it happen.

## Performance and comparisons

### dot! vs Xournal++

Both apps ran the **same automated workload** on the same Mac (Apple Silicon): a **58-page notebook with 17,464 handwritten strokes**, with continuous drawing, fast scrolling through every page, zooming and erasing, plus idle periods before and after.

| | Xournal++ 1.3 | **dot!** | |
|---|---:|---:|---|
| Open the 17 MB notebook | 3.5 s | **1.1 s** | 3× faster |
| CPU when idle | 3.0 % | **0.0 %** | |
| CPU while scrolling | 75 % | **40 %** | |
| CPU while zooming | 84 % | **65 %** | while zooming *further* (10–800 %) |
| CPU while erasing | 43 % | **17 %** | |
| CPU while drawing | **19 %** | 27 % | dot! smooths every stroke live |
| **Average CPU under load** | 54 % | **37 %** | ~30 % less |
| Memory, idle | **147 MB** | 202 MB | |
| Memory, peak | **335 MB** | 549 MB | |

**In short:** dot! uses noticeably **less CPU**, which matters for battery and heat, and opens large notebooks much faster. Xournal++ uses **less RAM**, because dot! keeps visible pages ready on the GPU so scrolling and zooming stay cheap. Typical frame times in dot! are ~4–7 ms (60–120 fps headroom).

<sub>Method: synthetic mouse input drove both apps; CPU and memory were sampled with <code>ps</code> twice a second. Results vary a little between runs. Measured before the memory fixes below; Windows and Linux haven't been benchmarked yet.</sub>

| Feature | Xournal++ | dot! |
|---|:---:|:---:|
| Pen pressure | ✅ | ✅ (with pressure-curve, stabiliser and taper settings) |
| PDF annotation & export | ✅ | ✅ (original pages kept, text stays selectable) |
| Opens/saves `.xopp` | ✅ | ✅ |
| Self-contained notebook file (images, PDF and preview inside) | – | ✅ `.dott` |
| Filled shapes in any color | Outline color only | ✅ |
| Bendable arrows, text inside shapes | – | ✅ |
| Shape snapping (draw & hold) | ✅ ruler/recognizer | ✅ |
| Handwriting fonts | System fonts only | ✅ 5 bundled |
| Paste screenshots, crop images | Paste & insert | ✅ paste & crop |
| Home page with previews, search, rename, Trash | – | ✅ |
| Picture as page background | Image backgrounds | ✅ with soften & default |
| Connectors that stick to shapes, flowchart + handles | – | ✅ |
| Unlimited canvas | – | ✅ |
| Templates (Cornell, planners, to-do, meeting notes) | Paper styles | ✅ |
| Links to web pages or pages, clickable in PDF | – | ✅ |
| Rotate, group, lock, opacity, front/back | Partial | ✅ |
| Zoom writing window | – | ✅ |
| Split view (two notebooks in one window) | – | ✅ |
| Sticker library, pen favourites, eyedropper | – | ✅ |
| PDF export quality, page numbers, header & date | – | ✅ |
| Export a selection as PNG / SVG | – | ✅ |
| Live collaboration | – | ✅ live rooms |
| Android | – | ✅ tablet & phone |
| Layers panel | ✅ | not yet |
| LaTeX formulas, audio recording, Lua plugins | ✅ | – |

Xournal++ is still the better choice if you rely on layers, LaTeX, audio notes or plugins.

<details>
<summary><b>More measurements</b>: memory, stress test, writing speed</summary>

#### Memory (latest build)

Measured on an Apple M1 with 8 GB, after the memory fixes of 30 November 2026.

| What | Before | **Now** |
|---|---:|---:|
| Scrolling through a 65-page PDF notebook | 1.2 GB, still climbing | **~490 MB, steady** |
| Home with 14 notebooks (after the first launch) | peak 730 MB, then 440 MB | **peak 310 MB, then 233 MB** |
| A second window on Home | +230 MB, reading every notebook again | **+200 MB** (previews are shared) |
| 4 minutes of mixed use: a whiteboard and a PDF in full-screen split view | peaks up to **4.5 GB** | **0.7–1.1 GB**, peak 1.2 GB |

GPU memory for one side of a full-screen split view (2100×2500 px):

| Page on screen | Before | **Now** | Frame time |
|---|---:|---:|---:|
| Whiteboard with 119 rectangles | 228 MB | **72 MB** | 7.7 → 6.4 ms |
| 65-page PDF notebook | 141 MB | **79 MB** | 2.7 → 1.2 ms |
| 34-page notebook with photos | 260 MB | **78 MB** | 10.6 → 7.2 ms |

What changed:
- **PDF pages** share a 128 MB budget instead of keeping the last 10 (a page at full quality is about 30 MB). Pages pushed out keep a small copy, so scrolling back shows them at once while the sharp version renders. Pages you scroll past aren't rendered at all.
- **Pages are drawn as true rectangles**, and lined, grid and dotted paper a line or a row at a time. Two fixes in Gio make zoomed rectangles cheap and free its upload buffer when it's no longer needed (see `third_party/gioui.org/PATCHED.md`).
- **Home's previews** of `.xopp` notebooks are kept on disk and shared by every window.

The drawing looks the same; the only visible change is that a faint grey line along the edge of PDF pages is gone.

#### Stress test (v0.5.0)

An Apple M1 (8 GB) with a deliberately heavy notebook: **50 pages, 20,000 handwritten strokes (2.4 million points) and five 3000×2000 photos**, a 60 MB file.

| Phase | CPU | Memory |
|---|---:|---:|
| Opening (first ~3 s) | ~1 core | peak 532 MB |
| Idle, notebook open | **0.0 %** | **72–132 MB** |
| Typical frame | 1.5–7 ms | |
| First paint of a dense page (once) | ~220 ms | |

| Benchmark (`go test -bench`) | Time |
|---|---:|
| One pen sample while writing | **0.6 µs** |
| Redraw, nothing changed (heavy notebook) | **0.03 ms** |
| Redraw just after a new stroke | **0.9 ms** |
| Dragging a box with 6 stuck arrows (30 boxes, 60 arrows) | **0.04 ms** |
| Full frame including the GPU, dense page | 9.9 ms |
| Record 100 strokes: normal / rainbow / glitter / dashed / dotted | 2.1 / 3.9 / 7.4 / 1.8 / 0.9 ms |

| File task (runs in the background) | Time | Size |
|---|---:|---:|
| Save / open `.xopp` | 1.3 s / 2.0 s | 60 MB |
| Export PDF · Original | 7.3 s | 73 MB |
| Export PDF · Balanced (photos at 150 DPI) | 4.9 s | **18 MB** |
| PNG of a page (3×) | 0.6 s | 1.7 MB |
| Selection → SVG / PNG (100 strokes) | 0.015 s / 0.14 s | |

The heavy notebook's data plus its drawing caches take about **58 MB**; most of the opening peak is decoding the photos.

#### Writing stays smooth

Every pen kind, 120 strokes written in a row through the real canvas and GPU (Apple M1). A frame under 16 ms keeps up with a 60 Hz screen.

| Pen | Frame after 120 strokes | CPU while writing |
|---|---:|---:|
| Normal | 3.5 ms | 12 % |
| Rainbow | 5.6 ms | 11 % |
| Glitter | 8.4 ms | 17 % |
| Dashed | 5.5 ms | 5 % |
| Dotted | 3.6 ms | 6 % |

The pen is read at its full rate (~240 samples a second, instead of one per frame), so fast handwriting stays round. Rainbow, glitter, dashed and dotted ink used to be drawn as hundreds of tiny shapes, so frames slowed as ink piled up; each colour is now one shape per group of strokes, so the cost stays flat.

<sub>Rerun with <code>go test ./internal/canvas -run '^$' -bench .</code> and <code>PERF=1 go test ./internal/canvas -run PerfWriting -v</code>.</sub>

</details>

### dot! and the alternatives

The best-known handwriting and whiteboard apps, paid and free, compared from the makers' own listings and public user reports (November 2026). Prices change, so check before you buy.

✅ yes · ➖ no · 🟡 partly

| App | Windows | Mac | Linux | iPad · Android | Price | Offline, no account | PDF notes | Diagrams | Handwriting → text |
|---|:-:|:-:|:-:|:-:|---|:-:|:-:|:-:|:-:|
| **dot!** | ✅ | ✅ | ✅ | ➖ ✅ | **Free**, no ads, no account | ✅ | ✅ | ✅ Excalidraw-style | ➖ |
| ***Paid, iPad-first*** | | | | | | | | | |
| Goodnotes | ✅ | ✅ | ➖ | ✅ ✅ | Free tier · $11.99/yr · Pro $35.99/yr | 🟡 | ✅ | 🟡 basic | ✅ |
| Notability | ➖ | ✅ | ➖ | ✅ ➖ | Free tier · paid plans | 🟡 | ✅ | 🟡 basic | ✅ paid |
| Noteshelf 3 | ✅ | ✅ | ➖ | ✅ ✅ | Bought per system · ~$15 lifetime on Apple | 🟡 | ✅ | 🟡 basic | ✅ |
| MyScript Notes (Nebo) | 🟡 no new features | ❓ | ➖ | ✅ ✅ | Paid | 🟡 | ✅ | 🟡 recognised | ✅ best |
| Concepts | ✅ | ➖ | ➖ | ✅ ✅ | Free · Pro ~$30/yr | ✅ | 🟡 | ✅ precise | ➖ |
| Drawboard PDF | ✅ | ➖ | ➖ | ➖ | Free basic · Pro subscription | ✅ | ✅ its focus | 🟡 markup | ➖ |
| ***Free, from Microsoft and Apple*** | | | | | | | | | |
| OneNote | ✅ | ✅ | 🟡 web | ✅ ✅ | Free | ➖ account | 🟡 printouts | 🟡 basic | ✅ Windows |
| Microsoft Journal | ✅ | ➖ | ➖ | ➖ | Free · last update Oct 2025 | ✅ | ✅ | ➖ | 🟡 |
| Microsoft Whiteboard | ➖ retired | ➖ | ➖ | ➖ retired | App retired Oct 2026; Teams & web only | ➖ | ➖ | ✅ | ➖ |
| Apple Freeform | ➖ | 🟡 mouse | ➖ | ✅ ➖ | Free | ➖ account | ➖ | ✅ | 🟡 iPad |
| ***Free and open source*** | | | | | | | | | |
| Xournal++ | ✅ | ✅ | ✅ | ➖ | Free | ✅ | ✅ | 🟡 basic | ➖ |
| Rnote | ✅ | 🟡 unofficial | ✅ | ➖ | Free | ✅ | 🟡 import | ✅ | ➖ |
| Saber | ✅ | ✅ | ✅ | ✅ ✅ | Free | ✅ | ✅ | ➖ | ➖ |
| Stylus Labs Write | ✅ | ✅ | ✅ | ✅ ✅ | Free · iOS full $8.99 | ✅ | 🟡 basic | ➖ | ➖ |
| ***Whiteboards*** | | | | | | | | | |
| Excalidraw | 🟡 web | 🟡 web | 🟡 web | 🟡 web | Free · Plus $6–7/month | 🟡 mostly | ➖ | ✅ its focus | ➖ |

| App | Size | Official minimum |
|---|---:|---|
| **dot!** | **24–26 MB** installed (12–14 MB Mac download) | — |
| Xournal++ | ~243 MB installed (Windows) | — |
| Noteshelf 3 | ~416 MB (App Store) | macOS 14 |
| Notability | ~417 MB (App Store) | macOS 14 |
| Goodnotes | ~759 MB (App Store) | Windows: 4 GB RAM, Windows 10; internet recommended |
| Microsoft Journal | — | 4 GB RAM (8 GB recommended), pen-and-touch device |
| OneNote | inside Microsoft 365: 4 GB disk (Windows), 10 GB (Mac) | 4 GB RAM |

<details>
<summary><b>Memory others report</b></summary>

No maker publishes memory figures, so this is what users report. Reports come mostly from people with problems, so they show the worst cases rather than the typical one. dot!'s own numbers are [measured above](#dot-vs-xournal).

| App | What's reported |
|---|---|
| Goodnotes | Several GB of memory with a few documents open, slowdowns over long sessions, and storage far larger than the notes (a 6 GB library taking 27 GB). |
| OneNote | Typically 100–400 MB; much more with large PDF printouts or sync problems, and big local caches on Mac. |
| Notability | High CPU on Mac while it indexes notes, then settling down. |
| Apple Freeform | Boards taking up tens of GB of disk. |
| Rnote | Open reports of memory climbing to 3.5–4 GB when zooming out over big documents, and of large PDF imports running out of memory. |
| Saber | Large notes taking around 30 seconds to open; pauses of 10–60 seconds with PDFs. |
| Excalidraw | Slows down with thousands of shapes in one drawing. |

</details>

**Where dot! leads**
- ✅ **The only free app here** that combines pen pressure, PDF annotation and Excalidraw-style diagrams on Windows, Mac, Linux and Android, offline, with no account.
- ✅ **Opens Xournal++ notebooks as they are**, and saves them back, so switching costs nothing.
- ✅ **15–30× smaller** than the popular paid apps, and **0 % CPU** when you aren't writing.
- ✅ **PDF export keeps the original pages**: selectable text, clickable links, your choice of quality.
- ✅ **Your notes are files you own**, in a folder you choose; no hidden storage that keeps growing.
- ✅ **Live rooms that stay private:** write together in real time, computer to computer; the notebook is never uploaded anywhere.

**Where others lead, for now**
- ➡️ **iPad:** Goodnotes, Notability and Noteshelf live there; dot! runs on computers and Android.
- ➡️ **Sync across devices:** built into Goodnotes, OneNote and Saber. With dot!, keep your notebook folder in iCloud Drive or Dropbox.
- ➡️ **Handwriting search and conversion to text:** MyScript is the best at it; Goodnotes and Notability do it too.
- ➡️ **Layers, LaTeX and audio recording:** in Xournal++, not in dot! yet.

## Build from source

You need [Go 1.26+](https://go.dev/dl/), plus:
- **macOS 12+:** Xcode Command Line Tools (`xcode-select --install`)
- **Linux:** a C compiler and the window-system headers listed at the top of `scripts/build-linux.sh`
- **Windows:** nothing else; it cross-compiles from any OS

Run it straight from the source:

```sh
go run ./cmd/dot                        # opens Home
go run ./cmd/dot ~/notes/lecture.xopp   # opens a notebook (also .dott or .pdf)
go test ./...                           # ink, shapes, file round trips, PDF export, live rooms, UI snapshots
```

Or package it:

| Platform | Command | Result |
|---|---|---|
| macOS · Apple Silicon | `./scripts/package-macos.sh arm64` | `build/macos-apple-silicon/xynote.app` + `.dmg` |
| macOS · Intel | `./scripts/package-macos.sh amd64` | `build/macos-intel/xynote.app` + `.dmg` |
| Windows · x64 / ARM64 | `./scripts/build-windows.sh` | `build/xynote.exe`, `build/xynote-arm64.exe` |
| Linux · x64 / ARM64 (on Linux) | `./scripts/build-linux.sh` | `build/xynote-linux-<arch>.tar.gz` |
| Linux, from macOS/Windows | `./scripts/build-linux-docker.sh` | same, built in Docker |
| Android tablet / phone | `./android_tab/build.sh`, `./android_mobile/build.sh` | `.apk` (see each folder's README) |

## Roadmap

- Layers panel
- Opening a notebook by double-clicking it in Finder while dot! is running
- Lower memory when opening big notebooks: decode photos only when first shown
- Faster glitter ink (keep its sparkles instead of recomputing them)
- Faster PDF export of big notebooks (build pages in parallel)
- Smaller "Small" PDFs for ink-heavy notebooks (simplify strokes)
- Benchmarks on Windows and Linux

## Contributing

Bug reports, fixes and ideas are welcome. See **[CONTRIBUTING.md](CONTRIBUTING.md)** for how to set up, where code lives and what a pull request needs. Found a security problem? Please report it privately: see **[SECURITY.md](SECURITY.md)**.

## License

dot! is open source under the [Apache License 2.0](LICENSE). You can use, change and share it, including commercially, as long as you keep the license and copyright notices (see [NOTICE](NOTICE)) and say what you changed.

Copyright 2026 Anik Chand.

Bundled third-party parts keep their own licenses:
- **Gio** (the UI toolkit, patched under `third_party/gioui.org/`): Unlicense or MIT, see `third_party/gioui.org/LICENSE`.
- **Handwriting fonts** (Shantell Sans, Caveat, Kalam, Patrick Hand, Indie Flower): SIL Open Font License, see `internal/canvas/fonts/`.
- **Go libraries** listed in `go.mod`, including PDFium through go-pdfium: their own licenses.

---

<p align="center"><sub>Made with a pen, a lot of ink, and Go.</sub></p>
