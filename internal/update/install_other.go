//go:build !darwin && !windows && !linux

package update

import (
	"context"
	"errors"
)

// Elsewhere the app links to the release page.

func CanInstall() bool { return false }

func Download(ctx context.Context, rel Release, progress func(done, total int64)) error {
	return errors.ErrUnsupported
}

func Staged() (string, bool) { return "", false }

func RestartWhenQuit() error { return errors.ErrUnsupported }

func ApplyStaged() bool { return false }

func Relaunch() {}

func skipClean() string { return "" }

func DownloadSize(rel Release) int64 { return 0 }

// NeedsRestart: an update downloaded here is used once dot! restarts.
const NeedsRestart = true

// Install is for systems where the user confirms an install (Android).
func Install() error { return errors.ErrUnsupported }
