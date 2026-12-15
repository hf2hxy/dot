package account

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"dot/internal/stats"
)

// fakeServer stands in for dot's web server: a code "A" signs in as
// account A, and each account's stats are merged like the real one does
// (larger counts win).
func fakeServer(t *testing.T) *httptest.Server {
	var mu sync.Mutex
	stored := map[string]stats.Data{}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		user := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer tok-")
		switch {
		case r.URL.Path == "/auth/google":
			var req struct{ Code, Code_verifier, Redirect_uri string }
			json.NewDecoder(r.Body).Decode(&req)
			if req.Code_verifier == "" || !strings.HasPrefix(req.Redirect_uri, "http://127.0.0.1:") {
				http.Error(w, `{"error":"bad"}`, 400)
				return
			}
			json.NewEncoder(w).Encode(Session{Token: "tok-" + req.Code, User: User{ID: req.Code, Name: "User " + req.Code}})
		case r.URL.Path == "/me/stats" && r.Method == "PUT":
			var up struct{ Data stats.Data }
			json.NewDecoder(r.Body).Decode(&up)
			d := stored[user]
			if d.Counts == nil {
				d = up.Data
			} else {
				for k, v := range up.Data.Counts {
					d.Counts[k] = max(d.Counts[k], v)
				}
			}
			stored[user] = d
			json.NewEncoder(w).Encode(map[string]any{"data": d})
		case r.URL.Path == "/auth/signout":
			w.WriteHeader(204)
		default:
			http.NotFound(w, r)
		}
	}))
}

// browser signs in as account code: it follows Google's redirect back
// to dot, as Google would after the user picks an account.
func browser(t *testing.T, code string) func(string) {
	return func(auth string) {
		u, _ := url.Parse(auth)
		q := u.Query()
		if q.Get("code_challenge_method") != "S256" || q.Get("prompt") != "select_account" {
			t.Errorf("auth URL: %s", auth)
		}
		go http.Get(q.Get("redirect_uri") + "?code=" + code + "&state=" + url.QueryEscape(q.Get("state")))
	}
}

func count(key string) int64 { return stats.Snapshot().Counts[key] }

func TestAccountsKeepTheirOwnDashboards(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	srv := fakeServer(t)
	defer srv.Close()
	t.Setenv("DOT_SERVER_URL", srv.URL)
	t.Setenv("DOT_GOOGLE_CLIENT_ID", "test.apps.googleusercontent.com")
	notes := t.TempDir()
	ctx := context.Background()

	stats.OpenAs(notes, "")
	stats.Add("stroke", 100) // progress from before ever signing in

	// The first sign-in takes the progress made so far.
	if _, err := SignIn(ctx, browser(t, "A")); err != nil {
		t.Fatal(err)
	}
	if stats.Account() != "A" || count("stroke") != 100 {
		t.Fatalf("A has %d strokes (account %q), want the guest's 100", count("stroke"), stats.Account())
	}
	if err := syncOnce(ctx, true); err != nil {
		t.Fatal(err)
	}
	stats.Add("export", 1)

	// Another Gmail account starts fresh.
	if _, err := SignIn(ctx, browser(t, "B")); err != nil {
		t.Fatal(err)
	}
	if stats.Account() != "B" || count("stroke") != 0 || count("export") != 0 {
		t.Fatalf("B sees A's progress: %d strokes, %d exports", count("stroke"), count("export"))
	}
	stats.Add("stroke", 7)
	syncOnce(ctx, true)

	// Back to A: all of A's progress, none of B's.
	if _, err := SignIn(ctx, browser(t, "A")); err != nil {
		t.Fatal(err)
	}
	if count("stroke") != 100 || count("export") != 1 {
		t.Fatalf("A came back with %d strokes, %d exports; want 100 and 1", count("stroke"), count("export"))
	}

	// On a new computer (no local copy), A's progress comes from the server.
	syncOnce(ctx, true)
	stats.UseAccount("")
	for _, p := range []string{mainPath(t, "A"), filepath.Join(notes, ".dot-stats-A.json")} {
		os.Remove(p)
	}
	stats.UseAccount("A")
	if count("stroke") != 0 {
		t.Fatal("the local copy wasn't removed")
	}
	syncOnce(ctx, true)
	if count("stroke") != 100 || count("export") != 1 {
		t.Fatalf("from the server: %d strokes, %d exports", count("stroke"), count("export"))
	}

	// Signed out: a fresh guest dashboard (the old one went to A).
	SignOut()
	if stats.Account() != "" || count("stroke") != 0 {
		t.Fatalf("after signing out: account %q, %d strokes", stats.Account(), count("stroke"))
	}
	if _, in := Current(); in {
		t.Fatal("still signed in")
	}
}

func mainPath(t *testing.T, account string) string {
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "dot", "stats-"+account+".json")
}

func TestPictureURL(t *testing.T) {
	t.Setenv("DOT_SERVER_URL", "https://example.test/")
	for in, want := range map[string]string{
		"":                 "",
		"/avatars/abc?v=2": "https://example.test/avatars/abc?v=2",
		"https://lh3.googleusercontent.com/a/ACg8ocK=s96-c": "https://lh3.googleusercontent.com/a/ACg8ocK=s320-c",
		"https://lh3.googleusercontent.com/a/ACg8ocK":       "https://lh3.googleusercontent.com/a/ACg8ocK=s320-c",
		"https://example.org/me.png":                        "https://example.org/me.png",
	} {
		if got := PictureURL(in, 320); got != want {
			t.Errorf("PictureURL(%q) = %q, want %q", in, got, want)
		}
	}
}
