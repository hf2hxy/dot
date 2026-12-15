//go:build (windows || linux) && !android

package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// releaseFile is what the release holds for this system: the program, or
// on Linux the archive with it in.
func releaseFile(t *testing.T, prog []byte) []byte {
	if !strings.HasSuffix(assetName(), ".tar.gz") {
		return prog
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	dir := strings.TrimSuffix(assetName(), ".tar.gz")
	for _, f := range []struct {
		name string
		data []byte
	}{{dir + "/install.sh", []byte("#!/bin/sh\n")}, {dir + "/dot", prog}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write(f.data)
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestDownloadSwapsTheProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Keep tests out of the user's real %LocalAppData%\dot\update.
		t.Setenv("LocalAppData", t.TempDir())
	}
	newProg := bytes.Repeat([]byte("new dot "), 300_000) // over the 1 MB sanity check
	file := releaseFile(t, newProg)
	sum := sha256.Sum256(file)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(file) }))
	defer srv.Close()

	dir := t.TempDir()
	exe := filepath.Join(dir, exeName)
	os.WriteFile(exe, []byte("old dot"), 0o755)
	installed.Lock()
	installed.path, installed.relaunch = exe, false
	installed.Unlock()
	t.Cleanup(func() { installed.path = "" })
	if runtime.GOOS == "windows" {
		t.Cleanup(func() { os.RemoveAll(stageDir(exe)) })
	}

	// A damaged download changes nothing.
	bad := Release{Version: "9.9.9", Assets: []Asset{{Name: assetName(), URL: srv.URL, Digest: "sha256:" + strings.Repeat("0", 64)}}}
	if err := Download(context.Background(), bad, nil); err == nil {
		t.Fatal("a download with the wrong checksum was installed")
	}
	if b, _ := os.ReadFile(exe); string(b) != "old dot" {
		t.Fatal("the program changed after a failed download")
	}

	rel := Release{Version: "9.9.9", Assets: []Asset{{Name: assetName(), URL: srv.URL, Digest: "sha256:" + hex.EncodeToString(sum[:])}}}
	var got int64
	if err := Download(context.Background(), rel, func(done, total int64) { got = done }); err != nil {
		t.Fatal(err)
	}
	if got != int64(len(file)) {
		t.Errorf("progress ended at %d of %d", got, len(file))
	}
	if b, _ := os.ReadFile(exe); !bytes.Equal(b, newProg) {
		t.Fatal("the new program isn't in place")
	}
	if b, _ := os.ReadFile(filepath.Join(stageDir(exe), "old-"+exeName)); string(b) != "old dot" {
		t.Fatal("the old program wasn't kept aside")
	}
	if runtime.GOOS == "windows" {
		if _, err := os.Stat(legacyStageDir(exe)); !os.IsNotExist(err) {
			t.Fatal(".dot-update should not be created next to dot.exe when LocalAppData shares the volume")
		}
	}
	if v, ok := Staged(); !ok || v != "9.9.9" {
		t.Fatalf("Staged() = %q, %v", v, ok)
	}
	if err := RestartWhenQuit(); err != nil {
		t.Fatal(err)
	}

	// The next start clears the old program away.
	ApplyStaged()
	if _, err := os.Stat(stageDir(exe)); !os.IsNotExist(err) {
		t.Fatal("the old program is still there after the next start")
	}
}

func TestApplyStagedCleansLegacyAndPartialStage(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, exeName)
	os.WriteFile(exe, []byte("new dot"), 0o755)
	if runtime.GOOS == "windows" {
		t.Setenv("LocalAppData", dir)
	}
	installed.Lock()
	installed.path, installed.relaunch = exe, false
	installed.Unlock()
	t.Cleanup(func() { installed.path = "" })

	// Simulate an older version that left .dot-update next to dot.exe
	// with only old-dot.exe remaining (version already removed).
	legacy := legacyStageDir(exe)
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "old-"+exeName), []byte("old dot"), 0o755); err != nil {
		t.Fatal(err)
	}

	ApplyStaged()
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("legacy .dot-update was not cleaned up by ApplyStaged")
	}
}

func TestStageDirWindowsVolumes(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows volume logic only")
	}
	exe := `C:\Users\Test\Desktop\dot.exe`
	t.Setenv("LocalAppData", `C:\Users\Test\AppData\Local`)
	if got := stageDir(exe); got != `C:\Users\Test\AppData\Local\dot\update` {
		t.Fatalf("same-volume stageDir = %q", got)
	}
	t.Setenv("LocalAppData", `Z:\AppData\Local`)
	if got := stageDir(exe); got != legacyStageDir(exe) {
		t.Fatalf("cross-volume stageDir = %q, want %q", got, legacyStageDir(exe))
	}
}

func TestInstallerNames(t *testing.T) {
	for name, want := range map[string]bool{
		"dot.exe": true, "dot (1).exe": true, "dot-arm64.exe": true, "dot-linux-amd64.tar.gz": true,
		"dot-linux-arm64 (2).tar.gz": true, "dot-macos-intel-1.dmg": true,
		"dotty.exe": false, "dot-linux-amd64": false, "notes.dot.exe": false,
	} {
		if installerName.MatchString(name) != want {
			t.Errorf("%q: matched %v", name, !want)
		}
	}
}
