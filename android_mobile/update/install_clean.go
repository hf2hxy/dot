package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"dot/internal/trash"
)

// What every system's installer shares: downloading a release file and
// checking it, and clearing old downloads away.

// fetch downloads a to path, checking its SHA-256 when GitHub gave one.
func fetch(ctx context.Context, a Asset, path string, progress func(done, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "dot-app")
	resp, err := (&http.Client{Timeout: 15 * time.Minute}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub said %s", resp.Status)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	total := resp.ContentLength
	if total <= 0 {
		total = a.Size
	}
	h := sha256.New()
	var done int64
	buf := make([]byte, 256<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				return err
			}
			h.Write(buf[:n])
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if want, ok := strings.CutPrefix(a.Digest, "sha256:"); ok && !strings.EqualFold(want, hex.EncodeToString(h.Sum(nil))) {
		return errors.New("the download is damaged (checksum doesn't match)")
	}
	return f.Close()
}

// installerName matches the names a browser gives dot!'s downloads, with
// the "(1)" or "-2" it adds to a second copy: the Mac disk images, the
// Windows programs and the Linux archives.
var installerName = regexp.MustCompile(`^dot(-macos-(apple-silicon|intel)|-arm64|-linux-(amd64|arm64))?( ?\(\d+\)|-\d+)?\.(dmg|exe|tar\.gz)$`)

// CleanInstallers moves the dot! downloads left in Downloads (disk images,
// programs, archives) to the Trash, once an update has made them unneeded.
// A file only goes if it is byte for byte one of dot!'s released files (its
// SHA-256 matches one GitHub lists), so nothing else with a similar name is
// touched; nor is the running dot! itself, if it was started from there.
// It returns how many went.
func CleanInstallers(ctx context.Context) (int, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return 0, err
	}
	dir := filepath.Join(home, "Downloads")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	var found []string
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if e.Type().IsRegular() && installerName.MatchString(e.Name()) && !samePath(p, skipClean()) {
			found = append(found, p)
		}
	}
	if len(found) == 0 {
		return 0, nil
	}
	known, err := releasedDigests(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range found {
		sum, err := fileSHA256(p)
		if err == nil && known[sum] && trash.Move(p) == nil {
			n++
		}
	}
	return n, nil
}

// releasedDigests is the SHA-256 of every file in dot!'s releases.
func releasedDigests(ctx context.Context) (map[string]bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesURL+"?per_page=100", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "dot-app")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub said %s", resp.Status)
	}
	var rels []struct {
		Assets []struct {
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(bufio.NewReader(resp.Body)).Decode(&rels); err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, r := range rels {
		for _, a := range r.Assets {
			if d, ok := strings.CutPrefix(a.Digest, "sha256:"); ok {
				known[strings.ToLower(d)] = true
			}
		}
	}
	return known, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func samePath(a, b string) bool {
	if b == "" {
		return false
	}
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ia, ib)
}
