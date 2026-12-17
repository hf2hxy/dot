package account

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	"dot/internal/profile"
	"dot/internal/stats"
)

// ErrNotSetUp means this build has no server configured.
var ErrNotSetUp = errors.New("sign-in isn't set up in this build of dot")

// SignIn creates a local identity if needed and signs in to the server
// anonymously (plan 12: no Google). It keeps the old signature — open is
// unused and kept so callers don't change.
func SignIn(ctx context.Context, open func(url string)) (User, error) {
	return SignInAnon(ctx, "")
}

// activate puts a new sign-in into use:
//
//   - the stats used while signed out (the guest's) are merged into the
//     account, then cleared, so they count once, for this account only;
//   - signing in as a different account than before just switches to
//     that account's stats; the previous account's stay on this
//     computer (and the server) for when it signs in again.
func activate(s Session) error {
	old, wasIn := Current()
	if err := setSession(s); err != nil {
		return fmt.Errorf("couldn't keep the sign-in: %w", err)
	}
	if wasIn && old.Token != s.Token {
		go endSession(old.Token) // the previous sign-in on this computer
	}
	if stats.Account() == "" {
		guest := stats.Snapshot()
		stats.UseAccount(s.User.ID)
		stats.MergeIn(guest)
		stats.ClearGuest()
	} else {
		stats.UseAccount(s.User.ID)
	}
	stats.Flush()
	resetSync()
	SyncNow()
	return nil
}

// SignOut forgets the sign-in on this computer and goes back to the
// guest's stats: fresh, since the guest's were merged into the account.
// The account's own stats stay, for when it signs in again.
func SignOut() {
	s, ok := Current()
	if !ok {
		return
	}
	setSession(Session{})
	stats.UseAccount("")
	resetSync()
	go endSession(s.Token)
}

// endSession tells the server a sign-in is over (best effort).
func endSession(token string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	call(ctx, http.MethodPost, "/auth/signout", token, nil, nil, "")
}

func randomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// deviceIDPath is where the anonymous identity's secret lives: a random
// 256-bit id in the profile folder, next to the sign-in itself.
func deviceIDPath() string {
	dir, err := profile.Dir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "device_id")
}

// deviceID returns the persistent anonymous id, making one on first use.
func deviceID() (string, error) {
	p := deviceIDPath()
	if p == "" {
		return "", errors.New("no profile folder")
	}
	if b, err := os.ReadFile(p); err == nil {
		if id := strings.TrimSpace(string(b)); len(id) >= 16 {
			return id, nil
		}
	}
	id, err := randomString(32) // 256 bits
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(p, []byte(id), 0o600); err != nil {
		return "", err
	}
	return id, nil
}

// SignInAnon signs in without a Google account (plan 12): the app's
// device id is the credential and name is what the others see. An empty
// name becomes "Guest".
func SignInAnon(ctx context.Context, name string) (User, error) {
	if !Available() {
		return User{}, ErrNotSetUp
	}
	dev, err := deviceID()
	if err != nil {
		return User{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = defaultAnonName()
	}
	var s Session
	cctx, ccancel := context.WithTimeout(ctx, 30*time.Second)
	defer ccancel()
	if _, _, err := call(cctx, http.MethodPost, "/auth/anon", "",
		map[string]string{"device_id": dev, "name": name}, &s, ""); err != nil {
		return User{}, fmt.Errorf("couldn't sign in: %w", err)
	}
	if s.Token == "" {
		return User{}, errors.New("couldn't sign in: no session")
	}
	if p, ok := otherProfileWith(s.User.ID); ok {
		go endSession(s.Token)
		return User{}, ErrInOtherWindow{Email: s.User.Email, Profile: p}
	}
	if err := activate(s); err != nil {
		return User{}, err
	}
	return s.User, nil
}

// defaultAnonName is the OS user's name, or "Guest".
func defaultAnonName() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		n := u.Username
		if i := strings.LastIndexAny(n, `\/`); i >= 0 {
			n = n[i+1:]
		}
		if n != "" && n != "root" {
			return n
		}
	}
	return "Guest"
}
