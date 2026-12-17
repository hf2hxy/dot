package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// liveRouter is the live routes, with "Authorization: <id>" standing in
// for a sign-in: ann, bob and cat are signed-in people.
func liveRouter(now func() time.Time) http.Handler {
	gin.SetMode(gin.TestMode)
	s := &Server{now: now, live: newLiveHub(now)}
	people := map[string]User{
		"ann": {ID: "ann", Name: "Ann", Email: "Ann@Example.com"},
		"bob": {ID: "bob", Name: "Bob", Email: "bob@example.com"},
		"cat": {ID: "cat", Name: "Cat", Email: "cat@example.com"},
	}
	r := gin.New()
	a := r.Group("/", func(c *gin.Context) {
		u, ok := people[c.GetHeader("Authorization")]
		if !ok {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Set("user", u)
	})
	s.liveRoutes(a)
	return r
}

type inbox struct {
	Signals []liveSignal `json:"signals"`
}

type roomOut struct {
	Room liveRoom `json:"room"`
}

func liveCall(t *testing.T, h http.Handler, who, method, path, body string, out any) int {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", who)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if out != nil {
		json.Unmarshal(rec.Body.Bytes(), out)
	}
	return rec.Code
}

func TestLiveRoomAndSignal(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	h := liveRouter(func() time.Time { return now })

	var made roomOut
	if code := liveCall(t, h, "ann", "POST", "/live/room", `{"room":"r1","title":"Physics"}`, &made); code != 200 {
		t.Fatalf("open: %d", code)
	}
	code := made.Room.Code
	if cleanCode(code) != code || len(code) != 6 {
		t.Fatalf("code %q, want 6 digits", code)
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			t.Fatalf("code %q isn't all digits", code)
		}
	}
	if c := liveCall(t, h, "bob", "POST", "/live/join", `{"code":"000000"}`, nil); c != 404 {
		t.Errorf("a wrong code: %d", c)
	}
	// Ann waits; Bob joins with the code typed loosely, which wakes her.
	var got inbox
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		liveCall(t, h, "ann", "GET", "/live/inbox?wait=5", "", &got)
	}()
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	var joined roomOut
	// Typed loosely: with a space in the middle, like "48 2913".
	loose := code[:2] + " " + code[2:]
	if c := liveCall(t, h, "bob", "POST", "/live/join", `{"code":"`+loose+`"}`, &joined); c != 200 {
		t.Fatalf("join: %d", c)
	}
	wg.Wait()
	if time.Since(start) > 2*time.Second || len(got.Signals) != 1 || got.Signals[0].Kind != "knock" || got.Signals[0].From.Email != "bob@example.com" {
		t.Fatalf("ann wasn't told bob is coming: %+v", got)
	}
	if joined.Room.Room != "r1" || joined.Room.Title != "Physics" || joined.Room.Host.ID != "ann" {
		t.Errorf("joined %+v", joined)
	}
	// Bob's offer reaches Ann, with who sent it as the server knows.
	liveCall(t, h, "bob", "POST", "/live/signal", `{"to":"ann","room":"r1","kind":"offer","data":"sdp…"}`, nil)
	liveCall(t, h, "ann", "GET", "/live/inbox", "", &got)
	if len(got.Signals) != 1 || got.Signals[0].Data != "sdp…" || got.Signals[0].From.ID != "bob" {
		t.Fatalf("%+v", got)
	}

	// Ann leaves: Bob, who was in, takes the room over; Cat, who wasn't, can't.
	if c := liveCall(t, h, "cat", "POST", "/live/room/r1/host", "", nil); c != 403 {
		t.Errorf("cat took the room: %d", c)
	}
	if c := liveCall(t, h, "bob", "POST", "/live/room/r1/host", "", nil); c != 204 {
		t.Fatalf("bob's claim: %d", c)
	}
	var b inbox
	liveCall(t, h, "bob", "GET", "/live/inbox", "", &b) // drains
	liveCall(t, h, "cat", "POST", "/live/join", `{"code":"`+code+`"}`, &joined)
	liveCall(t, h, "bob", "GET", "/live/inbox", "", &b)
	if joined.Room.Host.ID != "bob" || len(b.Signals) != 1 || b.Signals[0].Kind != "knock" {
		t.Errorf("after the handover: %+v %+v", joined, b)
	}

	// The host ends it: the code stops working.
	liveCall(t, h, "bob", "DELETE", "/live/room/r1", "", nil)
	if c := liveCall(t, h, "cat", "POST", "/live/join", `{"code":"`+code+`"}`, nil); c != 404 {
		t.Errorf("an ended room's code still works: %d", c)
	}
}

func TestLiveRoomGoesWhenHostIsQuiet(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	h := liveRouter(func() time.Time { return now })
	var made roomOut
	liveCall(t, h, "ann", "POST", "/live/room", `{"room":"r1","title":"A"}`, &made)
	now = now.Add(2 * time.Minute)
	liveCall(t, h, "ann", "GET", "/live/inbox", "", nil) // Ann is still here
	now = now.Add(2 * time.Minute)
	if c := liveCall(t, h, "bob", "POST", "/live/join", `{"code":"`+made.Room.Code+`"}`, nil); c != 200 {
		t.Fatalf("the room went while ann was around: %d", c)
	}
	now = now.Add(4 * time.Minute) // Ann is gone
	if c := liveCall(t, h, "cat", "POST", "/live/join", `{"code":"`+made.Room.Code+`"}`, nil); c != 404 {
		t.Errorf("an abandoned room's code still works: %d", c)
	}
}

func TestLiveICE(t *testing.T) {
	t.Setenv("TURN_URLS", "turn:relay.example.com:3478, turns:relay.example.com:5349")
	t.Setenv("TURN_USERNAME", "u")
	t.Setenv("TURN_CREDENTIAL", "p")
	h := liveRouter(time.Now)
	var out struct {
		ICE []iceServer `json:"ice_servers"`
	}
	liveCall(t, h, "ann", "GET", "/live/ice", "", &out)
	if len(out.ICE) != 2 || len(out.ICE[1].URLs) != 2 || out.ICE[1].Credential != "p" {
		t.Errorf("%+v", out)
	}
}

// A room that rested (no one wrote, so its host stopped asking) opens
// again with the same code; someone else can't take a code that's in use.
func TestLiveRoomReopens(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	h := liveRouter(func() time.Time { return now })
	var made roomOut
	liveCall(t, h, "ann", "POST", "/live/room", `{"room":"r1","title":"A"}`, &made)
	code := made.Room.Code
	var other roomOut
	liveCall(t, h, "bob", "POST", "/live/room", `{"room":"r9","title":"B","code":"`+code+`"}`, &other)
	if other.Room.Code == code {
		t.Fatal("bob took ann's code")
	}
	now = now.Add(20 * time.Minute) // resting: gone from the server
	if c := liveCall(t, h, "cat", "POST", "/live/join", `{"code":"`+code+`"}`, nil); c != 404 {
		t.Fatalf("a resting room still answers: %d", c)
	}
	var again roomOut
	liveCall(t, h, "ann", "POST", "/live/room", `{"room":"r1","title":"A","code":"`+code+`"}`, &again)
	if again.Room.Code != code {
		t.Fatalf("reopened as %q, not %q", again.Room.Code, code)
	}
	if c := liveCall(t, h, "cat", "POST", "/live/join", `{"code":"`+code+`"}`, nil); c != 200 {
		t.Errorf("the reopened room's code doesn't work: %d", c)
	}
}

// Room codes are 6 random digits (plan 21): newCode makes them and
// cleanCode accepts them typed loosely, rejecting anything that isn't
// six digits.
func TestRoomCodesAreSixDigits(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		c, err := newCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(c) != 6 {
			t.Fatalf("code %q: %d chars, want 6", c, len(c))
		}
		for _, r := range c {
			if r < '0' || r > '9' {
				t.Fatalf("code %q isn't all digits", c)
			}
		}
		seen[c] = true
	}
	if len(seen) < 190 {
		t.Fatalf("200 codes gave only %d different ones", len(seen))
	}
	for in, want := range map[string]string{
		"482913":    "482913",
		"482 913":   "482913",
		" 48-29-13": "482913",
		"12345":     "",
		"1234567":   "",
		"12a456":    "",
		"":          "",
		"abcdef":    "",
	} {
		if got := cleanCode(in); got != want {
			t.Errorf("cleanCode(%q) = %q, want %q", in, got, want)
		}
	}
}
