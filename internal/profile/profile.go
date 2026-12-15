// Package profile lets several copies of dot run side by side, each
// signed in to its own Google account, the way browser profiles do.
//
// A profile is one running dot (with all its windows) and the sign-in it
// keeps. The first, unnamed one is the usual dot; the others are started
// with --profile=<name> and keep their sign-in, leaderboard and guest
// stats under …/dot/profiles/<name>. Notebooks, settings and the save
// folder are shared by every profile.
package profile

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Flag is the command-line flag that picks the profile.
const Flag = "--profile"

var cur struct {
	sync.Mutex
	name string
	lock *os.File // held while this profile runs
}

// Set picks this run's profile ("" is the usual one). Call it once,
// before anything reads or writes the account.
func Set(name string) {
	cur.Lock()
	cur.name = Clean(name)
	cur.Unlock()
}

// Name is this run's profile ("" for the usual one).
func Name() string {
	cur.Lock()
	defer cur.Unlock()
	return cur.name
}

// Clean keeps a profile name to letters, digits, '-' and '_'.
func Clean(name string) string {
	b := []byte(strings.TrimSpace(name))
	out := b[:0]
	for _, c := range b {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			out = append(out, c)
		}
	}
	if len(out) > 40 {
		out = out[:40]
	}
	return string(out)
}

// ParseArgs takes the profile flag (--profile=x or --profile x) out of
// args and returns the rest.
func ParseArgs(args []string) (name string, rest []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case strings.HasPrefix(a, Flag+"="):
			name = strings.TrimPrefix(a, Flag+"=")
		case a == Flag && i+1 < len(args):
			name = args[i+1]
			i++
		default:
			rest = append(rest, a)
		}
	}
	return Clean(name), rest
}

func root() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "dot"), nil
}

// DirOf is where a profile keeps its own files: …/dot for the usual one,
// …/dot/profiles/<name> for the others.
func DirOf(name string) (string, error) {
	r, err := root()
	if err != nil {
		return "", err
	}
	if name = Clean(name); name == "" {
		return r, nil
	}
	return filepath.Join(r, "profiles", name), nil
}

// Dir is DirOf this run's profile.
func Dir() (string, error) { return DirOf(Name()) }

// Suffix goes in the names of files that would otherwise clash between
// profiles in a shared folder (the guest's stats and picture): "" for
// the usual profile, "-p-<name>" for the others.
func Suffix() string {
	if n := Name(); n != "" {
		return "-p-" + n
	}
	return ""
}

// All lists every profile on this computer, the usual one ("") first,
// then the others in order (2, 3 … 10, then named ones).
func All() []string {
	out := []string{""}
	r, err := root()
	if err != nil {
		return out
	}
	es, _ := os.ReadDir(filepath.Join(r, "profiles"))
	var names []string
	for _, e := range es {
		if e.IsDir() && Clean(e.Name()) == e.Name() && e.Name() != "" {
			names = append(names, e.Name())
		}
	}
	sort.Slice(names, func(i, j int) bool {
		a, aErr := strconv.Atoi(names[i])
		b, bErr := strconv.Atoi(names[j])
		switch {
		case aErr == nil && bErr == nil:
			return a < b
		case aErr == nil:
			return true
		case bErr == nil:
			return false
		}
		return names[i] < names[j]
	})
	return append(out, names...)
}

// Next is a name for a new profile: the smallest number from 2 not in use.
func Next() string {
	have := map[string]bool{}
	for _, n := range All() {
		have[n] = true
	}
	for i := 2; ; i++ {
		if n := strconv.Itoa(i); !have[n] {
			return n
		}
	}
}

// Label is how a profile is shown when it has no account: "Main window"
// or "Window 2".
func Label(name string) string {
	if name == "" {
		return "Main window"
	}
	return "Window " + name
}

func lockPath(name string) (string, error) {
	d, err := DirOf(name)
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "running.lock"), nil
}

// Claim marks this run's profile as running, until the process ends.
// It reports false if another dot already runs it (both still work, but
// the account's files are then shared, as before profiles existed).
func Claim() bool {
	p, err := lockPath(Name())
	if err != nil {
		return false
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return false
	}
	f, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return false
	}
	if !tryLock(f) {
		f.Close()
		return false
	}
	cur.Lock()
	cur.lock = f // kept open: the lock lasts as long as the process
	cur.Unlock()
	return true
}

// Running reports whether some dot runs profile name right now.
func Running(name string) bool {
	if Clean(name) == Name() {
		return true
	}
	p, err := lockPath(name)
	if err != nil {
		return false
	}
	f, err := os.OpenFile(p, os.O_RDWR, 0)
	if err != nil {
		return false // never started, so not running
	}
	defer f.Close()
	if tryLock(f) {
		unlock(f)
		return false
	}
	return true
}

// ErrRunning is Launch's answer when that profile is already open.
var ErrRunning = errors.New("that window is already open")

// Launch starts another dot for profile name (creating it if new).
func Launch(name string) error {
	name = Clean(name)
	if Running(name) {
		return ErrRunning
	}
	d, err := DirOf(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("couldn't find dot: %w", err)
	}
	var args []string
	if name != "" {
		args = []string{Flag + "=" + name}
	}
	cmd := exec.Command(exe, args...)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("couldn't start dot: %w", err)
	}
	go cmd.Wait() // reap it if it quits first; it outlives us otherwise
	return nil
}
