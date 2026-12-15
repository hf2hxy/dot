package ui

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A backup is everything in the notebook folder, in one .zip.

type backupFile struct {
	path string // in the folder
	info fs.FileInfo
}

// backupFiles lists what goes in a backup of dir: every file but hidden ones.
func backupFiles(dir string) (out []backupFile, size int64, err error) {
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != dir && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		out = append(out, backupFile{rel, info})
		size += info.Size()
		return nil
	})
	return out, size, err
}

// writeBackup writes the files to w. Each is read only as far as it went when
// listed, so a backup saved into the folder itself still ends.
func writeBackup(w io.Writer, dir string, files []backupFile) error {
	z := zip.NewWriter(w)
	for _, f := range files {
		h, err := zip.FileInfoHeader(f.info)
		if err != nil {
			return err
		}
		h.Name, h.Method = filepath.ToSlash(f.path), zip.Deflate
		out, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		in, err := os.Open(filepath.Join(dir, f.path))
		if err != nil {
			return err
		}
		_, err = io.Copy(out, io.LimitReader(in, f.info.Size()))
		in.Close()
		if err != nil {
			return err
		}
	}
	return z.Close()
}

// backUp asks where to, and writes a backup there.
func (a *App) backUp() {
	s := &a.settingsUI
	if s.backing {
		return
	}
	if a.doc.Dirty && !isEmpty(a.doc) { // with what's just been written
		a.saveNow(a.savePath())
	}
	s.backing = true
	dir := filepath.Clean(a.cfg.Dir())
	a.async(func() func() {
		msg := ""
		files, _, err := backupFiles(dir)
		if err == nil && len(files) == 0 {
			err = errors.New("there are no notebooks yet")
		}
		if err == nil {
			wc, cerr := a.exp.CreateFile("dot backup " + time.Now().Format("2006-01-02") + ".zip")
			if cerr != nil { // changed their mind
				return func() { s.backing = false }
			}
			err = errors.Join(writeBackup(wc, dir, files), wc.Close())
			msg = fmt.Sprintf("Backed up %d %s", len(files), plural2(len(files), "file", "files"))
		}
		return func() {
			s.backing = false
			if err != nil {
				msg = "Couldn't back up: " + err.Error()
			}
			a.notify(msg)
		}
	})
}

// measureLibrary finds how big a backup would be, for the Settings page.
func (a *App) measureLibrary() {
	if a.results == nil {
		return
	}
	dir := filepath.Clean(a.cfg.Dir())
	a.async(func() func() {
		files, size, err := backupFiles(dir)
		return func() {
			a.settingsUI.library = ""
			if err == nil && len(files) > 0 {
				a.settingsUI.library = fmt.Sprintf("%d %s, %s. ", len(files), plural2(len(files), "file", "files"), bytesLabel(size))
			}
		}
	})
}

func bytesLabel(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.0f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.0f KB", max(1, float64(n)/1e3))
}
