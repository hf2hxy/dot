package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"dot/internal/document"
)

func TestRenameNotebookDoesNotReplaceExistingEntry(t *testing.T) {
	for _, tc := range []struct {
		scenario, name, collision string
	}{
		{"ordinary rename", "renamed", ""},
		{"case-only rename", "Original", ""},
		{"different-name collision", "occupied", "file"},
		{"case-distinct sibling", "Original", "file"},
		{"case-distinct hard link", "Original", "hard link"},
		{"dangling destination symlink", "occupied", "symlink"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			t.Setenv("AppData", t.TempDir())
			dir := t.TempDir()
			src, dest := filepath.Join(dir, "original.dott"), filepath.Join(dir, tc.name+".dott")
			if err := os.WriteFile(src, []byte("source content"), 0600); err != nil {
				t.Fatal(err)
			}
			if tc.collision != "" {
				if _, err := os.Lstat(dest); err == nil {
					t.Skip("filesystem does not support these distinct names")
				}
				var err error
				switch tc.collision {
				case "file":
					err = os.WriteFile(dest, []byte("other content"), 0600)
				case "hard link":
					err = os.Link(src, dest)
				case "symlink":
					err = os.Symlink("missing.dott", dest)
				}
				if err != nil {
					if tc.collision != "file" {
						t.Skipf("cannot create this test link: %v", err)
					}
					t.Fatal(err)
				}
			}
			a := newKeyApp(t, document.New()).App
			n := &noteInfo{name: "original", path: src}
			a.homeUI.cache = map[string]*noteInfo{src: n}
			a.renameNote(n, tc.name)
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, entry := range entries {
				names = append(names, entry.Name())
			}
			if tc.collision == "" {
				data, err := os.ReadFile(dest)
				if err != nil || string(data) != "source content" || n.path != dest ||
					a.homeUI.cache[dest] != n || !slices.Equal(names, []string{filepath.Base(dest)}) {
					t.Fatalf("rename content/cache/spelling incorrect: %q, %v, %q, %v", data, err, n.path, names)
				}
				return
			}
			source, err := os.ReadFile(src)
			if err != nil || string(source) != "source content" || n.path != src ||
				a.homeUI.cache[src] != n || !strings.Contains(a.toast, "already exists") ||
				len(names) != 2 || !slices.Contains(names, filepath.Base(dest)) {
				t.Fatalf("collision wasn't rejected without changing data or cache: %q, %v, %q, %v, %q",
					source, err, n.path, names, a.toast)
			}
			switch tc.collision {
			case "file":
				if data, err := os.ReadFile(dest); err != nil || string(data) != "other content" {
					t.Fatalf("existing notebook changed: %q, %v", data, err)
				}
			case "hard link":
				s, se := os.Lstat(src)
				d, de := os.Lstat(dest)
				if se != nil || de != nil || !os.SameFile(s, d) {
					t.Fatalf("hard link changed: %v, %v", se, de)
				}
			case "symlink":
				if link, err := os.Readlink(dest); err != nil || link != "missing.dott" {
					t.Fatalf("existing symlink changed: %q, %v", link, err)
				}
			}
		})
	}
}
