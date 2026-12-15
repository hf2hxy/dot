package account

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"dot/internal/stats"
)

// A restart with nothing new sends nothing; a change since the last send
// is sent, even when it was made in an earlier run.
func TestSyncSendsOnlyChangesAcrossRestarts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	inner := fakeServer(t)
	defer inner.Close()
	var puts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/me/stats" && r.Method == "PUT" {
			puts.Add(1)
		}
		req, _ := http.NewRequestWithContext(r.Context(), r.Method, inner.URL+r.URL.Path, r.Body)
		req.Header = r.Header
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		buf := make([]byte, 1<<16)
		for {
			n, err := resp.Body.Read(buf)
			w.Write(buf[:n])
			if err != nil {
				break
			}
		}
	}))
	defer srv.Close()
	t.Setenv("DOT_SERVER_URL", srv.URL)
	t.Setenv("DOT_GOOGLE_CLIENT_ID", "test.apps.googleusercontent.com")
	ctx := context.Background()

	stats.OpenAs(t.TempDir(), "")
	if _, err := SignIn(ctx, browser(t, "S")); err != nil {
		t.Fatal(err)
	}
	stats.Add("stroke", 5)
	restart := func() { syncer.sent = loadSent() } // what Start does
	check := func(want int32, when string) {
		t.Helper()
		before := puts.Load()
		if err := syncOnce(ctx, false); err != nil {
			t.Fatal(err)
		}
		if got := puts.Load() - before; got != want {
			t.Errorf("%s: %d sends, want %d", when, got, want)
		}
	}

	restart()
	check(1, "first run, with progress")
	check(0, "nothing new")
	restart()
	check(0, "after a restart with nothing new")
	stats.Add("stroke", 1)
	restart()
	check(1, "after a restart with a change")

	// Another account doesn't take S's fingerprint.
	if _, err := SignIn(ctx, browser(t, "T")); err != nil {
		t.Fatal(err)
	}
	stats.Add("stroke", 2)
	restart()
	check(1, "a new account's first run")
}
