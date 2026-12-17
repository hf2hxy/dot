package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// testServer needs a throwaway Postgres: TEST_DATABASE_URL. Every table
// is emptied first.
func testServer(t *testing.T) (*Server, http.Handler) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	gin.SetMode(gin.TestMode)
	store, err := OpenStore(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, err := store.db.Exec(context.Background(), `TRUNCATE users CASCADE`); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	s := &Server{store: store, sessionTTL: time.Hour * 24, now: func() time.Time { return now }}
	return s, s.Routes()
}

func call(t *testing.T, h http.Handler, method, path, token, body string, out any) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if out != nil && w.Code == http.StatusOK {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
		}
	}
	return w
}

// signIn signs in anonymously with a device id for sub (plan 12: no
// Google any more).
func signIn(t *testing.T, h http.Handler, sub, name string) signInResponse {
	t.Helper()
	dev := sub + "-device-0123456789"
	var r signInResponse
	if w := call(t, h, "POST", "/auth/anon", "", `{"device_id":"`+dev+`","name":"`+name+`"}`, &r); w.Code != 200 {
		t.Fatalf("sign in: %d %s", w.Code, w.Body)
	}
	return r
}

func TestSignInAndSession(t *testing.T) {
	_, h := testServer(t)
	if w := call(t, h, "POST", "/auth/google", "", `{}`, nil); w.Code != 404 {
		t.Fatalf("the Google route should be gone: %d", w.Code)
	}
	a := signIn(t, h, "g-1", "Ada")
	if !strings.HasPrefix(a.Token, tokenPrefix) || a.User.Name != "Ada" {
		t.Fatalf("%+v", a)
	}
	var me struct{ User User }
	if w := call(t, h, "GET", "/me", a.Token, "", &me); w.Code != 200 || me.User.ID != a.User.ID {
		t.Fatalf("me: %d %s", w.Code, w.Body)
	}
	// Signing in again (another computer) is the same account, renamed.
	b := signIn(t, h, "g-1", "Ada L.")
	if b.User.ID != a.User.ID || b.User.Name != "Ada L." || b.Token == a.Token {
		t.Fatalf("second sign-in: %+v", b)
	}
	if w := call(t, h, "GET", "/me", "", "", nil); w.Code != 401 {
		t.Fatalf("no token: %d", w.Code)
	}
	if w := call(t, h, "POST", "/auth/signout", a.Token, "", nil); w.Code != 204 {
		t.Fatalf("sign out: %d", w.Code)
	}
	if w := call(t, h, "GET", "/me", a.Token, "", nil); w.Code != 401 {
		t.Fatalf("after sign out: %d", w.Code)
	}
	if w := call(t, h, "GET", "/me", b.Token, "", nil); w.Code != 200 {
		t.Fatalf("the other computer was signed out too: %d", w.Code)
	}
}

func TestStatsMergeAcrossComputers(t *testing.T) {
	_, h := testServer(t)
	a := signIn(t, h, "g-1", "Ada")
	if w := call(t, h, "GET", "/me/stats", a.Token, "", nil); w.Code != 404 {
		t.Fatalf("before upload: %d", w.Code)
	}
	if w := call(t, h, "PUT", "/me/stats", a.Token, `{"data":{"days":{"2026-03-01":-5}}}`, nil); w.Code != 400 {
		t.Fatalf("bad data accepted: %d", w.Code)
	}
	laptop := `{"xp":120,"level":2,"data":{"version":1,"since":"2026-03-01",
		"days":{"2026-03-01":600,"2026-03-02":300},"counts":{"stroke":40},"badges":{"first":"2026-03-01"}}}`
	desktop := `{"xp":90,"level":1,"data":{"version":1,"since":"2026-02-27",
		"days":{"2026-03-02":500,"2026-03-03":200},"counts":{"stroke":10,"export":2}}}`
	var st Stats
	call(t, h, "PUT", "/me/stats", a.Token, laptop, &st)
	if w := call(t, h, "PUT", "/me/stats", a.Token, desktop, &st); w.Code != 200 {
		t.Fatalf("upload: %d %s", w.Code, w.Body)
	}
	d := st.Data
	if d.Since != "2026-02-27" || d.Days["2026-03-01"] != 600 || d.Days["2026-03-02"] != 500 || d.Days["2026-03-03"] != 200 ||
		d.Counts["stroke"] != 40 || d.Counts["export"] != 2 || d.Badges["first"] != "2026-03-01" {
		t.Fatalf("merged: %+v", d)
	}
	if st.XP != 120 || st.Level != 2 || st.TotalSeconds != 1300 || st.ActiveDays != 3 || st.LongestStreak != 3 || st.Badges != 1 {
		t.Fatalf("totals: %+v", st)
	}
	var got Stats
	call(t, h, "GET", "/me/stats", a.Token, "", &got)
	if got.Data.Days["2026-03-02"] != 500 || got.XP != 120 {
		t.Fatalf("stored: %+v", got)
	}
	// Deleting the account deletes its data.
	if w := call(t, h, "DELETE", "/me", a.Token, "", nil); w.Code != 204 {
		t.Fatalf("delete: %d", w.Code)
	}
	b := signIn(t, h, "g-1", "Ada")
	if w := call(t, h, "GET", "/me/stats", b.Token, "", nil); w.Code != 404 {
		t.Fatalf("stats survived deletion: %d", w.Code)
	}
}

func TestLeaderboard(t *testing.T) {
	_, h := testServer(t)
	up := func(tok, body string) {
		if w := call(t, h, "PUT", "/me/stats", tok, body, nil); w.Code != 200 {
			t.Fatalf("upload: %d %s", w.Code, w.Body)
		}
	}
	ada, bob, cy, dee := signIn(t, h, "a", "Ada"), signIn(t, h, "b", "Bob"), signIn(t, h, "c", "Cy"), signIn(t, h, "d", "")
	// now is 2026-03-10, so this week is 03-04 to 03-10.
	up(ada.Token, `{"xp":500,"level":3,"data":{"days":{"2026-03-09":100,"2026-02-01":9000}}}`)
	up(bob.Token, `{"xp":800,"level":4,"data":{"days":{"2026-03-10":50}}}`)
	up(cy.Token, `{"xp":500,"level":3,"data":{"days":{"2026-03-08":400}}}`)
	_ = dee // signed in, never uploaded

	var all Board
	if w := call(t, h, "GET", "/leaderboard", ada.Token, "", &all); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	ranks := []int{}
	names := []string{}
	for _, e := range all.Entries {
		ranks, names = append(ranks, e.Rank), append(names, e.Name)
	}
	if strings.Join(names, ",") != "Bob,Ada,Cy" || ranks[0] != 1 || ranks[1] != 2 || ranks[2] != 2 || all.Players != 3 {
		t.Fatalf("all-time board: %v %v players %d", names, ranks, all.Players)
	}
	if all.Me == nil || all.Me.Rank != 2 || !all.Me.IsMe || !all.Entries[1].IsMe {
		t.Fatalf("me: %+v", all.Me)
	}
	var week Board
	call(t, h, "GET", "/leaderboard?period=week", bob.Token, "", &week)
	if len(week.Entries) != 3 || week.Entries[0].Name != "Cy" || week.Entries[0].WeekSeconds != 400 ||
		week.Me == nil || week.Me.Rank != 3 || week.Me.WeekSeconds != 50 {
		t.Fatalf("week board: %+v me %+v", week.Entries, week.Me)
	}
	// Someone with no stats has no rank yet; limit and bad periods.
	var none Board
	call(t, h, "GET", "/leaderboard?limit=1", dee.Token, "", &none)
	if none.Me != nil || len(none.Entries) != 1 {
		t.Fatalf("no-stats user: %+v", none)
	}
	if w := call(t, h, "GET", "/leaderboard?period=year", ada.Token, "", nil); w.Code != 400 {
		t.Fatalf("bad period: %d", w.Code)
	}
	// Unchanged → 304 with the ETag.
	w := call(t, h, "GET", "/leaderboard", ada.Token, "", nil)
	req := httptest.NewRequest("GET", "/leaderboard", nil)
	req.Header.Set("Authorization", "Bearer "+ada.Token)
	req.Header.Set("If-None-Match", w.Header().Get("ETag"))
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, req)
	if w2.Code != http.StatusNotModified || w2.Body.Len() != 0 {
		t.Fatalf("etag: %d", w2.Code)
	}
}

func TestAvatar(t *testing.T) {
	_, h := testServer(t)
	a := signIn(t, h, "a", "Ada")
	call(t, h, "PUT", "/me/stats", a.Token, `{"xp":5,"level":1,"data":{"days":{"2026-03-09":100}}}`, nil)
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	var buf bytes.Buffer
	png.Encode(&buf, img)

	if w := call(t, h, "PUT", "/me/avatar", a.Token, "not a picture", nil); w.Code != 400 {
		t.Fatalf("junk accepted: %d", w.Code)
	}
	var got struct{ User User }
	if w := call(t, h, "PUT", "/me/avatar", a.Token, buf.String(), &got); w.Code != 200 {
		t.Fatalf("upload: %d %s", w.Code, w.Body)
	}
	if !strings.HasPrefix(got.User.AvatarURL, "/avatars/"+a.User.ID+"?v=") {
		t.Fatalf("avatar url %q", got.User.AvatarURL)
	}
	w := call(t, h, "GET", got.User.AvatarURL, "", "", nil) // public, no sign-in
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), buf.Bytes()) || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("serve: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	var board Board
	call(t, h, "GET", "/leaderboard", a.Token, "", &board)
	if board.Entries[0].AvatarURL != got.User.AvatarURL || board.Me.AvatarURL != got.User.AvatarURL {
		t.Fatalf("board shows %q", board.Entries[0].AvatarURL)
	}
	var me struct{ User User }
	call(t, h, "DELETE", "/me/avatar", a.Token, "", &me)
	if me.User.AvatarURL != "" { // back to Google's (none in this test)
		t.Fatalf("after removing: %q", me.User.AvatarURL)
	}
	if w := call(t, h, "GET", "/avatars/"+a.User.ID, "", "", nil); w.Code != 404 {
		t.Fatalf("removed picture still served: %d", w.Code)
	}
	if w := call(t, h, "GET", "/avatars/not-a-uuid", "", "", nil); w.Code != 404 {
		t.Fatalf("bad id: %d", w.Code)
	}
}

// Anonymous sign-in (plan 12): a long random device id gets a session,
// no Google involved; the same device id comes back as the same user
// even after a rename, and a short / missing id is refused.
func TestAnonSignIn(t *testing.T) {
	_, h := testServer(t)
	dev := strings.Repeat("a1b2c3d4", 4) // 32 chars
	var a signInResponse
	if w := call(t, h, "POST", "/auth/anon", "", `{"device_id":"`+dev+`","name":"小黄"}`, &a); w.Code != 200 {
		t.Fatalf("anon sign in: %d %s", w.Code, w.Body)
	}
	if a.Token == "" || a.User.Name != "小黄" {
		t.Fatalf("%+v", a)
	}
	var me struct{ User User }
	if w := call(t, h, "GET", "/me", a.Token, "", &me); w.Code != 200 || me.User.ID != a.User.ID {
		t.Fatalf("me: %d %s", w.Code, w.Body)
	}
	// Same device, another name: same user.
	var b signInResponse
	if w := call(t, h, "POST", "/auth/anon", "", `{"device_id":"`+dev+`","name":"改名了"}`, &b); w.Code != 200 || b.User.ID != a.User.ID || b.User.Name != "改名了" {
		t.Fatalf("second anon sign-in: %d %+v", w.Code, b)
	}
	// An empty name becomes "Guest".
	var g signInResponse
	if w := call(t, h, "POST", "/auth/anon", "", `{"device_id":"`+strings.Repeat("z", 20)+`","name":"  "}`, &g); w.Code != 200 || g.User.Name != "Guest" {
		t.Fatalf("guest name: %d %+v", w.Code, g)
	}
	// Too short a device id is refused.
	if w := call(t, h, "POST", "/auth/anon", "", `{"device_id":"short","name":"x"}`, nil); w.Code != 400 {
		t.Fatalf("short device id: %d %s", w.Code, w.Body)
	}
}
