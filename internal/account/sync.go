package account

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"dot/internal/profile"
	"dot/internal/stats"
)

// Keeping the account's dashboard data in step with the server, cheaply
// (the free server sleeps when idle, so dot rarely wakes it): there is
// no polling. While dot is open, a check 5 minutes after it starts, then
// one every 2 hours; each sends only if the stats changed since the last
// send, which is remembered on disk, so a restart with nothing new sends
// nothing. Also one on quit, again only if they changed; and when the
// user signs in or presses Refresh on the Leaderboard. A failed send is
// retried sooner (1, 2, 4 … 30 minutes); the next one simply succeeds
// when the network is back.

const (
	syncFirst  = 5 * time.Minute
	syncEvery  = 2 * time.Hour
	maxBackoff = 30 * time.Minute
)

var syncer struct {
	sync.Mutex
	started  bool
	kick     chan struct{}
	sent     [32]byte // hash of the stats last in step with the server
	fails    int
	lastOK   time.Time
	lastErr  error
	inFlight sync.Mutex // one exchange with the server at a time
}

// OnSignedOut, if set, is called (on any goroutine) when the server no
// longer accepts the sign-in and dot has gone back to the guest.
var OnSignedOut func()

// Start begins background syncing (once per run).
func Start() {
	syncer.Lock()
	defer syncer.Unlock()
	if syncer.started {
		return
	}
	syncer.started = true
	syncer.kick = make(chan struct{}, 1)
	syncer.sent = loadSent()
	go syncLoop() // nothing is sent at startup: the first check is syncFirst away
}

// syncedPath keeps the fingerprint of the stats last in step with the
// server, and whose they were.
func syncedPath() string {
	dir, err := profile.Dir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "synced.json")
}

type syncedFile struct {
	Account string `json:"account"`
	Hash    string `json:"hash"`
}

// loadSent is the fingerprint last sent for the signed-in account, or
// zero (so the first check sends).
func loadSent() (h [32]byte) {
	s, ok := Current()
	raw, err := os.ReadFile(syncedPath())
	if !ok || err != nil {
		return h
	}
	var f syncedFile
	if json.Unmarshal(raw, &f) != nil || f.Account != s.User.ID {
		return h
	}
	if b, err := hex.DecodeString(f.Hash); err == nil && len(b) == len(h) {
		copy(h[:], b)
	}
	return h
}

// saveSent remembers h as sent for account.
func saveSent(account string, h [32]byte) {
	p := syncedPath()
	if p == "" {
		return
	}
	raw, _ := json.Marshal(syncedFile{Account: account, Hash: hex.EncodeToString(h[:])})
	os.MkdirAll(filepath.Dir(p), 0o700)
	os.WriteFile(p, raw, 0o600)
}

// SyncNow asks for a sync (sending and fetching) soon, without waiting.
func SyncNow() {
	syncer.Lock()
	k := syncer.kick
	syncer.Unlock()
	if k == nil {
		return
	}
	select {
	case k <- struct{}{}:
	default: // one is already due
	}
}

// resetSync forgets what was last sent, after the account changes.
func resetSync() {
	syncer.Lock()
	syncer.sent, syncer.fails, syncer.lastOK, syncer.lastErr = [32]byte{}, 0, time.Time{}, nil
	syncer.Unlock()
	boards.Lock()
	boards.m, boards.loaded = nil, true
	boards.Unlock()
	os.Remove(boardsPath())
	os.Remove(syncedPath())
}

// Status is when the stats were last in step with the server, and the
// last failure since then (nil if none).
func Status() (lastOK time.Time, err error) {
	syncer.Lock()
	defer syncer.Unlock()
	return syncer.lastOK, syncer.lastErr
}

func syncLoop() {
	t := time.NewTimer(syncFirst)
	for {
		force := false
		select {
		case <-syncer.kick:
			force = true
			if !t.Stop() {
				select {
				case <-t.C:
				default:
				}
			}
		case <-t.C:
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		err := syncOnce(ctx, force)
		cancel()
		wait := syncEvery
		syncer.Lock()
		if err != nil && !errors.Is(err, ErrSignedOut) {
			syncer.fails++
			wait = min(maxBackoff, time.Minute<<min(syncer.fails-1, 5))
		} else {
			syncer.fails = 0
		}
		syncer.Unlock()
		t.Reset(wait)
	}
}

// syncOnce sends the stats if they changed since the last sync (or
// always, if force) and merges the server's copy back in, so progress
// made on another computer comes down too.
func syncOnce(ctx context.Context, force bool) error {
	syncer.inFlight.Lock()
	defer syncer.inFlight.Unlock()
	s, ok := Current()
	if !ok || stats.Account() != s.User.ID {
		return nil
	}
	d := stats.Snapshot()
	h := hashStats(d)
	syncer.Lock()
	same := h == syncer.sent
	syncer.Unlock()
	if same && !force {
		return nil
	}
	level, _, _, xp := stats.Level(d, time.Now())
	merged, err := putStats(ctx, s.Token, d, xp, level)
	if errors.Is(err, ErrSignedOut) {
		signedOutByServer(s)
		return err
	}
	syncer.Lock()
	defer syncer.Unlock()
	if err != nil {
		syncer.lastErr = err
		return err
	}
	if stats.Account() == s.User.ID { // still the same account
		stats.MergeIn(merged)
		syncer.sent = hashStats(stats.Snapshot())
		saveSent(s.User.ID, syncer.sent)
	}
	syncer.lastOK, syncer.lastErr = time.Now(), nil
	return nil
}

// FinalSync sends any unsent stats before dot quits, waiting at most
// timeout (so quitting offline isn't held up).
func FinalSync(timeout time.Duration) {
	if _, ok := Current(); !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	syncOnce(ctx, false)
}

// signedOutByServer goes back to the guest when the server has ended
// the sign-in (it expired, or the account was deleted).
func signedOutByServer(s Session) {
	if now, ok := Current(); !ok || now.Token != s.Token {
		return // already changed
	}
	setSession(Session{})
	stats.UseAccount("")
	resetSync()
	if OnSignedOut != nil {
		OnSignedOut()
	}
}

func hashStats(d stats.Data) [32]byte {
	b, _ := json.Marshal(d) // map keys come out sorted
	return sha256.Sum256(b)
}

// ---- the leaderboard ----

// The last fetched boards are kept in memory and on disk, so the page
// opens at once (offline too) while a fresh one is fetched.
type savedBoard struct {
	Board   Board     `json:"board"`
	ETag    string    `json:"etag"`
	At      time.Time `json:"at"`
	Account string    `json:"account"`
}

var boards struct {
	sync.Mutex
	m      map[string]savedBoard
	loaded bool
}

func boardsPath() string {
	dir, err := profile.Dir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "leaderboard.json")
}

// SavedBoard is the last fetched leaderboard for period ("all" or
// "week") and when it was fetched; ok false if there's none for the
// signed-in account.
func SavedBoard(period string) (b Board, at time.Time, ok bool) {
	s, in := Current()
	boards.Lock()
	defer boards.Unlock()
	if !boards.loaded {
		boards.loaded = true
		if raw, err := os.ReadFile(boardsPath()); err == nil {
			json.Unmarshal(raw, &boards.m)
		}
	}
	sb, found := boards.m[period]
	if !in || !found || sb.Account != s.User.ID {
		return Board{}, time.Time{}, false
	}
	return sb.Board, sb.At, true
}

// FetchBoard sends the latest stats (so the user's own rank is current)
// and fetches the leaderboard for period. Unchanged since the last
// fetch, the server answers with a bare "not modified".
func FetchBoard(ctx context.Context, period string) (Board, error) {
	s, ok := Current()
	if !ok {
		return Board{}, ErrSignedOut
	}
	if err := syncOnce(ctx, false); errors.Is(err, ErrSignedOut) {
		return Board{}, err
	}
	SavedBoard(period) // loads the saved ones
	boards.Lock()
	prev := boards.m[period]
	boards.Unlock()
	etag := ""
	if prev.Account == s.User.ID {
		etag = prev.ETag
	}
	var b Board
	newTag, notModified, err := call(ctx, http.MethodGet, "/leaderboard?period="+url.QueryEscape(period), s.Token, nil, &b, etag)
	if errors.Is(err, ErrSignedOut) {
		signedOutByServer(s)
		return Board{}, err
	}
	if err != nil {
		return Board{}, err
	}
	if notModified {
		b = prev.Board
	}
	if now, ok := Current(); !ok || now.User.ID != s.User.ID {
		return Board{}, errors.New("the account changed")
	}
	boards.Lock()
	if boards.m == nil {
		boards.m = map[string]savedBoard{}
	}
	boards.m[period] = savedBoard{Board: b, ETag: newTag, At: time.Now(), Account: s.User.ID}
	raw, _ := json.Marshal(boards.m)
	boards.Unlock()
	if p := boardsPath(); p != "" {
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, raw, 0o600)
	}
	return b, nil
}
