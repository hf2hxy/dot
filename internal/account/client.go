package account

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"dot/internal/stats"
)

// ErrSignedOut means the server no longer accepts the sign-in (it
// expired, or the account was deleted).
var ErrSignedOut = errors.New("signed out")

// Requests are small and quick; a slow network never holds the app up,
// since they all run in the background.
var httpClient = &http.Client{Timeout: 20 * time.Second}

// call does one request to the server. etag, if set, is sent as
// If-None-Match; notModified is then true on a 304.
func call(ctx context.Context, method, path, token string, body, out any, etag string) (newETag string, notModified bool, err error) {
	return callOn(ctx, httpClient, method, path, token, body, out, etag)
}

// callWith is call on another client, without an ETag.
func callWith(ctx context.Context, c *http.Client, method, path, token string, body, out any) (string, bool, error) {
	return callOn(ctx, c, method, path, token, body, out, "")
}

func callOn(ctx context.Context, client *http.Client, method, path, token string, body, out any, etag string) (newETag string, notModified bool, err error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return "", false, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, serverURL()+path, rd)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("User-Agent", "dot-app")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotModified:
		return resp.Header.Get("ETag"), true, nil
	case resp.StatusCode == http.StatusUnauthorized && token != "":
		return "", false, ErrSignedOut
	case resp.StatusCode >= 300:
		var e struct {
			Error string `json:"error"`
		}
		json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return "", false, fmt.Errorf("server: %s", e.Error)
	}
	if out != nil {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out); err != nil {
			return "", false, err
		}
	} else {
		io.Copy(io.Discard, resp.Body)
	}
	return resp.Header.Get("ETag"), false, nil
}

// serverStats is the server's copy of an account's dashboard data.
type serverStats struct {
	Data  stats.Data `json:"data"`
	XP    int64      `json:"xp"`
	Level int        `json:"level"`
}

// putStats sends d and gets back the server's merged copy.
func putStats(ctx context.Context, token string, d stats.Data, xp int64, level int) (stats.Data, error) {
	var out serverStats
	_, _, err := call(ctx, http.MethodPut, "/me/stats", token, map[string]any{"data": d, "xp": xp, "level": level}, &out, "")
	return out.Data, err
}

// Entry is one row of the leaderboard.
type Entry struct {
	Rank        int    `json:"rank"`
	Name        string `json:"name"`
	AvatarURL   string `json:"avatar_url"`
	XP          int64  `json:"xp"`
	Level       int    `json:"level"`
	WeekSeconds int64  `json:"week_seconds"`
	IsMe        bool   `json:"is_me"`
}

// Board is a leaderboard: the top players and the user's own place.
type Board struct {
	Period  string  `json:"period"`
	Entries []Entry `json:"entries"`
	Me      *Entry  `json:"me"`
	Players int     `json:"players"`
}

func decodeJSON(r io.Reader, out any) error {
	return json.NewDecoder(io.LimitReader(r, 1<<20)).Decode(out)
}
