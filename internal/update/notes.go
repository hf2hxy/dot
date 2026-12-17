package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// ErrNoRelease: GitHub has no release for the version asked about.
var ErrNoRelease = errors.New("no such release")

// Notes is what a release says changed, read from its page on GitHub.
type Notes struct {
	Intro    string    // the opening line
	Sections []Section // New, Changed, Fixed …
}

// Section is one heading of the notes and its points.
type Section struct {
	Title  string
	Points []string
}

// NotesFor fetches the notes of version v ("0.15.2") from GitHub.
func NotesFor(ctx context.Context, v string) (Notes, error) {
	if Disabled {
		return Notes{}, ErrUpdatesDisabled
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesURL+"/tags/v"+v, nil)
	if err != nil {
		return Notes{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "dot-app")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Notes{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Notes{}, ErrNoRelease
	}
	if resp.StatusCode != http.StatusOK {
		return Notes{}, fmt.Errorf("GitHub said %s", resp.Status)
	}
	var r struct {
		Body string `json:"body"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return Notes{}, err
	}
	return ParseNotes(r.Body), nil
}

// ParseNotes reads a release's Markdown: the first paragraph is the intro,
// and each "### Heading" with "- point" lines below it is a section. The
// Downloads section, and lines like "Everything from 0.15.0 is here too",
// are left out; links, bold and code marks become plain text.
func ParseNotes(md string) Notes {
	var n Notes
	var cur *Section
	skip := false
	for _, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, "#"):
			title := plain(strings.TrimLeft(line, "# "))
			skip = strings.EqualFold(title, "Downloads")
			cur = nil
			if !skip {
				n.Sections = append(n.Sections, Section{Title: title})
				cur = &n.Sections[len(n.Sections)-1]
			}
		case skip:
		case strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* "):
			if cur != nil {
				cur.Points = append(cur.Points, plain(line[2:]))
			}
		case cur == nil && n.Intro == "" && len(n.Sections) == 0:
			n.Intro = plain(line)
		}
	}
	out := n.Sections[:0]
	for _, s := range n.Sections {
		if len(s.Points) > 0 {
			out = append(out, s)
		}
	}
	n.Sections = out
	return n
}

var (
	mdLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	mdMark = strings.NewReplacer("**", "", "__", "", "`", "")
)

// plain turns a line of Markdown into text: [label](url) is the label, and
// bold and code marks go.
func plain(s string) string {
	s = mdLink.ReplaceAllString(s, "$1")
	s = mdMark.Replace(s)
	// *italic* marks, when a pair is left
	if strings.Count(s, "*") >= 2 {
		s = strings.ReplaceAll(s, "*", "")
	}
	return strings.TrimSpace(s)
}
