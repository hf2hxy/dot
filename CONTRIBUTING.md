# Contributing to dot!

Thanks for helping. Bug reports, fixes and new features are all welcome.
This page says how to get set up and what a pull request needs to be
merged quickly.

## Before you start

- **Found a bug?** Open an issue with what you did, what you expected, and
  what happened. Say which system (macOS, Windows, Linux, Android tablet or
  phone) and which dot! version. A screenshot or a small notebook that
  shows it helps a lot.
- **Want to add or change something people will see** (a colour, a layout,
  an animation, a shortcut)? Open an issue first so we can agree on it.
  Changes to how dot! looks are easier to talk about before the code exists.
- **Found a security problem?** Don't open an issue. See
  [SECURITY.md](SECURITY.md).

## Setting up

You need [Go 1.26+](https://go.dev/dl/), plus:

- **macOS:** Xcode Command Line Tools (`xcode-select --install`)
- **Linux:** a C compiler and the window-system headers listed at the top of
  `scripts/build-linux.sh`
- **Windows:** nothing else

Then:

```sh
go run ./cmd/dot          # run the app
go test ./...             # run all the tests
go vet ./...              # check for common mistakes
```

The [README](README.md#build-it-yourself) has the packaging scripts
(`.dmg`, `.exe`, Linux tarball) and a map of the code under
[How it's built](README.md#how-its-built).

Other parts have their own READMEs:

- `android_tab/` and `android_mobile/`: the Android tablet and phone apps
- `web-server/`: the backend (sign-in, Analytics sync, leaderboard, live
  rooms); it needs a Postgres database
- `docs/`: the website (Next.js): `npm install`, then `npm run dev`

## Where things go

- **Desktop and tablet** share `internal/ui`.
- **The phone** has its own copy of the interface in `android_mobile/ui`.
  If you change `internal/ui` (a dialog, Analytics, the Home screen) and it
  should reach phones too, make the same change there.
- **The tablet is touch-first.** Anything you add to it must work well with
  a finger and a stylus: big enough targets, no hover-only controls.
- Everything else (`internal/canvas`, `internal/document`, `internal/live`,
  …) is shared by every platform, so a change there affects all of them.

## Pull requests

A pull request is ready when:

1. **It builds.** `go build ./...` passes. Please check this before opening
   it: `main` must always compile.
2. **The tests pass.** Run `go test ./...` and `go vet ./...`. If you change
   a function's signature, update every caller, including the copies in
   `android_mobile/`.
3. **It's tested.** New behaviour comes with a test. Bug fixes come with a
   test that fails without the fix.
4. **It does one thing.** Several small pull requests are easier to review
   than one large one that mixes features, fixes and CI changes.
5. **It's formatted.** Run `gofmt -w` on the files you changed.
6. **You've tried it.** For anything visible, run the app and use it, and
   add a screenshot or short recording to the pull request.

Things to keep in mind:

- **Never lose someone's writing.** Ink, notebooks and Analytics data must
  survive crashes, interruptions and updates. When in doubt, keep the data.
- **Notebooks stay on the user's computer.** Nothing about a notebook's
  content may be sent to dot!'s server or anywhere else (live rooms go
  directly between computers).
- **Respect "motion off".** New animations must turn off when the user
  turns motion off in Settings.
- **CI runners:** GitHub retires old runner images. Use ones that are still
  offered (for example `macos-15`, `macos-15-intel`, `ubuntu-22.04`).

## Commit messages

Write the first line as a short summary of what changes for the user
("Export every page as PNG in a ZIP"), then a blank line, then a few lines
on why and how if it isn't obvious.

## License

By contributing, you agree that your work is released under the project's
[Apache License 2.0](LICENSE).
