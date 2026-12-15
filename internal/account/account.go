// Package account is dot's optional online account: Sign in with Google,
// the account's dashboard (Analytics) data kept in step with dot's web
// server, and the leaderboard. Notebooks are never sent anywhere.
//
// Signing in is optional and dot works fully offline without it.
package account

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dot/internal/profile"
)

// ServerURL is dot's web server and ClientID the Google OAuth client
// (type "Desktop app") the app signs in with. A client ID isn't secret;
// the client secret stays on the server. Builds can set both with
// -ldflags "-X dot/internal/account.ServerURL=... -X dot/internal/account.ClientID=...",
// and DOT_SERVER_URL / DOT_GOOGLE_CLIENT_ID override them when testing.
var (
	ServerURL = "https://dot-unww.onrender.com"
	ClientID  = "212225844669-h3q9umkb4jlbken52b9fm3n1suceuluh.apps.googleusercontent.com"
)

func serverURL() string {
	if v := os.Getenv("DOT_SERVER_URL"); v != "" {
		return strings.TrimRight(v, "/")
	}
	return strings.TrimRight(ServerURL, "/")
}

func clientID() string {
	if v := os.Getenv("DOT_GOOGLE_CLIENT_ID"); v != "" {
		return v
	}
	return ClientID
}

// Available reports whether this build can sign in at all.
func Available() bool { return clientID() != "" && serverURL() != "" }

// User is the signed-in Google account.
type User struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
}

// Session is a sign-in: the server's token and who it is for.
type Session struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	User      User      `json:"user"`
}

var cur struct {
	sync.Mutex
	s      Session
	loaded bool
}

// sessionPath is where the sign-in is kept: in dot's own data folder
// (each profile's own, see package profile), readable only by this user.
func sessionPath() string { return sessionPathOf(profile.Name()) }

func sessionPathOf(name string) string {
	dir, err := profile.DirOf(name)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "account.json")
}

// UserIn is who is signed in to another profile (ok false: no one).
func UserIn(name string) (User, bool) {
	var s Session
	b, err := os.ReadFile(sessionPathOf(name))
	if err != nil || json.Unmarshal(b, &s) != nil || s.Token == "" {
		return User{}, false
	}
	return s.User, true
}

// ErrInOtherWindow is SignIn's answer when the chosen account is already
// signed in to another profile: two copies of dot would then write the
// same stats.
type ErrInOtherWindow struct{ Email, Profile string }

func (e ErrInOtherWindow) Error() string {
	return e.Email + " is already signed in to " + profile.Label(e.Profile) + ". Choose another account here"
}

// otherProfileWith is the other profile signed in as user id, if any.
func otherProfileWith(id string) (string, bool) {
	me := profile.Name()
	for _, p := range profile.All() {
		if p == me {
			continue
		}
		if u, ok := UserIn(p); ok && u.ID == id {
			return p, true
		}
	}
	return "", false
}

// Current is who is signed in (ok false: no one).
func Current() (Session, bool) {
	if s, ok := devSession(); ok {
		return s, true
	}
	cur.Lock()
	defer cur.Unlock()
	if !cur.loaded {
		cur.loaded = true
		if b, err := os.ReadFile(sessionPath()); err == nil {
			json.Unmarshal(b, &cur.s)
		}
	}
	return cur.s, cur.s.Token != ""
}

// setSession records a sign-in ("" token: signed out) on disk.
func setSession(s Session) error {
	cur.Lock()
	cur.s, cur.loaded = s, true
	cur.Unlock()
	p := sessionPath()
	if p == "" {
		return errors.New("no data folder")
	}
	if s.Token == "" {
		err := os.Remove(p)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		return err
	}
	b, err := json.MarshalIndent(s, "", "\t")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// devSession is a pretend sign-in for trying live sessions on one
// computer, against a web server started in dev mode (DOT_DEV=1): with
// DOT_DEV_USER=ann and DOT_SERVER_URL pointing at a local server, this
// copy of dot! is "ann@dev.local". It only works against a dev server,
// which takes the name as the token; dot!'s real server doesn't.
func devSession() (Session, bool) {
	name := strings.ToLower(strings.TrimSpace(os.Getenv("DOT_DEV_USER")))
	if name == "" || os.Getenv("DOT_SERVER_URL") == "" {
		return Session{}, false
	}
	return Session{Token: "dev:" + name, ExpiresAt: time.Now().Add(24 * time.Hour), User: User{
		ID: "dev-" + name, Email: name + "@dev.local", Name: strings.ToUpper(name[:1]) + name[1:] + " (test)",
	}}, true
}
