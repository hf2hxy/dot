// Package update finds out whether a newer dot! has been released.
//
// It asks GitHub for the latest release of dot! (a public page: only the
// version number, its link and its downloads are read; nothing about the
// user is sent, and the client names itself just "dot-app"). On a Mac the
// new version can be downloaded and put in place of this one when the app
// quits (see install_darwin.go); elsewhere the app links to the release.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Version is this build's version. Release builds set it with
// -ldflags "-X dot/internal/update.Version=0.7.0" (see scripts/).
var Version = devVersion

// devVersion is the version of a build that didn't set one (go run, tests).
const devVersion = "0.6.0"

// Disabled turns off all update checks, downloads and release-notes fetches.
// xynote is a downstream fork of dot!: its updates are not published to the
// upstream repository below, so asking that repository for a newer version
// would offer to replace this build with upstream dot!. Set to false only
// when updates are wired to a repository that actually ships xynote.
const Disabled = true

// ErrUpdatesDisabled is returned by Latest and NotesFor when Disabled is set.
var ErrUpdatesDisabled = errors.New("updates are disabled in this build")

// Released reports whether this is a release build with updates available.
func Released() bool { return !Disabled && Version != devVersion }

// latestURL is GitHub's "latest release" for dot!.
const latestURL = releasesURL + "/latest"

// releasesURL lists dot!'s releases.
const releasesURL = "https://api.github.com/repos/anikchand461/dot/releases"

// Release is a published version.
type Release struct {
	Version string  // "0.7.0"
	URL     string  // its page, with the downloads
	Assets  []Asset // the files to download
}

// Asset is one downloadable file of a release.
type Asset struct {
	Name   string // "dot-macos-apple-silicon.dmg"
	URL    string // where to download it
	Digest string // "sha256:…", when GitHub gives one
	Size   int64
}

// Latest asks GitHub for the newest release.
func Latest(ctx context.Context) (Release, error) {
	if Disabled {
		return Release{}, ErrUpdatesDisabled
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "dot-app")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub said %s", resp.Status)
	}
	var r struct {
		Tag    string `json:"tag_name"`
		URL    string `json:"html_url"`
		Pre    bool   `json:"prerelease"`
		Draf   bool   `json:"draft"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return Release{}, err
	}
	if r.Pre || r.Draf || r.Tag == "" {
		return Release{}, fmt.Errorf("no release")
	}
	rel := Release{Version: strings.TrimPrefix(r.Tag, "v"), URL: r.URL}
	for _, a := range r.Assets {
		rel.Assets = append(rel.Assets, Asset{Name: a.Name, URL: a.URL, Digest: a.Digest, Size: a.Size})
	}
	return rel, nil
}

// Newer reports whether version a is newer than b ("0.10.0" > "0.9.2").
// Parts that aren't numbers count as 0.
func Newer(a, b string) bool {
	pa, pb := parts(a), parts(b)
	for i := range max(len(pa), len(pb)) {
		x, y := at(pa, i), at(pb, i)
		if x != y {
			return x > y
		}
	}
	return false
}

func parts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 { // "0.7.0-beta"
		v = v[:i]
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, _ := strconv.Atoi(p)
		out = append(out, n)
	}
	return out
}

func at(p []int, i int) int {
	if i < len(p) {
		return p[i]
	}
	return 0
}
