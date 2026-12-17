package account

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
		case r.URL.Path == "/auth/anon":
			var req struct {
				Device_id, Name string
			}
			json.NewDecoder(r.Body).Decode(&req)
			code := req.Device_id
			json.NewEncoder(w).Encode(Session{Token: "tok-" + code, User: User{ID: code, Name: req.Name}})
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

// signInAs signs in as account code: it writes a device id for code and
// calls SignInAnon (no Google any more, plan 12).
// accID is the account id the fake server gives device "code".
func accID(code string) string { return code + "-device-0123456789" }

func signInAs(t *testing.T, code string) (User, error) {
	t.Helper()
	p := deviceIDPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(accID(code)), 0o600); err != nil {
		t.Fatal(err)
	}
	return SignInAnon(context.Background(), "User "+code)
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
	notes := t.TempDir()
	ctx := context.Background()

	stats.OpenAs(notes, "")
	stats.Add("stroke", 100) // progress from before ever signing in

	// The first sign-in takes the progress made so far.
	if _, err := signInAs(t, "A"); err != nil {
		t.Fatal(err)
	}
	if stats.Account() != accID("A") || count("stroke") != 100 {
		t.Fatalf("A has %d strokes (account %q), want the guest's 100", count("stroke"), stats.Account())
	}
	if err := syncOnce(ctx, true); err != nil {
		t.Fatal(err)
	}
	stats.Add("export", 1)

	// Another Gmail account starts fresh.
	if _, err := signInAs(t, "B"); err != nil {
		t.Fatal(err)
	}
	if stats.Account() != accID("B") || count("stroke") != 0 || count("export") != 0 {
		t.Fatalf("B sees A's progress: %d strokes, %d exports", count("stroke"), count("export"))
	}
	stats.Add("stroke", 7)
	syncOnce(ctx, true)

	// Back to A: all of A's progress, none of B's.
	if _, err := signInAs(t, "A"); err != nil {
		t.Fatal(err)
	}
	if count("stroke") != 100 || count("export") != 1 {
		t.Fatalf("A came back with %d strokes, %d exports; want 100 and 1", count("stroke"), count("export"))
	}

	// On a new computer (no local copy), A's progress comes from the server.
	syncOnce(ctx, true)
	stats.UseAccount("")
	for _, p := range []string{mainPath(t, accID("A")), filepath.Join(notes, ".dot-stats-"+accID("A")+".json")} {
		os.Remove(p)
	}
	stats.UseAccount(accID("A"))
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

// Anonymous sign-in (plan 12): no Google client id needed; the device id
// made on first use is remembered and signs in as the same user next time.
func TestAnonSignInKeepsDeviceID(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	var mu sync.Mutex
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/auth/anon":
			var req struct{ Device_id, Name string }
			json.NewDecoder(r.Body).Decode(&req)
			calls = append(calls, req.Device_id+"|"+req.Name)
			json.NewEncoder(w).Encode(Session{Token: "tok-anon", User: User{ID: "u1", Name: req.Name}})
		case "/auth/signout":
			w.WriteHeader(204)
		default:
			json.NewEncoder(w).Encode(map[string]any{})
		}
	}))
	defer srv.Close()
	t.Setenv("DOT_SERVER_URL", srv.URL)
	stats.OpenAs(t.TempDir(), "")
	ctx := context.Background()
	u, err := SignInAnon(ctx, "小黄")
	if err != nil {
		t.Fatal(err)
	}
	if u.ID != "u1" || u.Name != "小黄" {
		t.Fatalf("anon user %+v", u)
	}
	SignOut()
	if _, err := SignInAnon(ctx, "小黄"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 2 || calls[0] != calls[1] {
		t.Fatalf("device id wasn't stable across sign-ins: %v", calls)
	}
	if id := strings.SplitN(calls[0], "|", 2)[0]; len(id) < 32 {
		t.Fatalf("device id too short: %q", id)
	}
}
