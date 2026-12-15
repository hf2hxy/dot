package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"time"

	"dot/internal/stats"
)

// ErrNotSetUp means this build has no Google client ID or server.
var ErrNotSetUp = errors.New("sign-in isn't set up in this build of dot")

// signInWait is how long the browser has to come back.
const signInWait = 5 * time.Minute

// SignIn signs in with Google in the browser, the way Google asks
// desktop apps to (OAuth with PKCE and a loopback address):
//
//  1. a one-off listener starts on 127.0.0.1 at a free port;
//  2. open shows Google's account chooser in the default browser;
//  3. Google sends the browser back to the listener with a code;
//  4. dot's server trades the code for the user's identity (the client
//     secret stays there) and returns a sign-in for dot.
//
// Then the account's stats come into use (see activate). Cancelling ctx
// stops waiting.
func SignIn(ctx context.Context, open func(url string)) (User, error) {
	if !Available() {
		return User{}, ErrNotSetUp
	}
	verifier, err := randomString(48)
	if err != nil {
		return User{}, err
	}
	state, err := randomString(24)
	if err != nil {
		return User{}, err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return User{}, fmt.Errorf("couldn't wait for the browser: %w", err)
	}
	redirect := fmt.Sprintf("http://127.0.0.1:%d/", ln.Addr().(*net.TCPAddr).Port)

	type result struct {
		code string
		err  error
	}
	got := make(chan result, 1)
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		var res result
		switch {
		case q.Get("state") != state:
			res.err = errors.New("the sign-in reply didn't match; try again")
		case q.Get("error") != "":
			res.err = errors.New("sign-in was cancelled")
			if e := q.Get("error"); e != "access_denied" {
				res.err = fmt.Errorf("Google said %s", e)
			}
		case q.Get("code") == "":
			res.err = errors.New("Google sent no sign-in code")
		default:
			res.code = q.Get("code")
		}
		page(w, res.err)
		select {
		case got <- res:
		default:
		}
	})}
	go srv.Serve(ln)
	defer srv.Close()

	q := url.Values{
		"client_id":             {clientID()},
		"redirect_uri":          {redirect},
		"response_type":         {"code"},
		"scope":                 {"openid email profile"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"state":                 {state},
		"prompt":                {"select_account"}, // always offer the choice of account
	}
	open("https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode())

	wait, cancel := context.WithTimeout(ctx, signInWait)
	defer cancel()
	var res result
	select {
	case res = <-got:
	case <-wait.Done():
		if ctx.Err() != nil {
			return User{}, ctx.Err()
		}
		return User{}, errors.New("sign-in timed out")
	}
	if res.err != nil {
		return User{}, res.err
	}

	var s Session
	cctx, ccancel := context.WithTimeout(ctx, 60*time.Second) // a sleeping server takes a moment to wake
	defer ccancel()
	if _, _, err := call(cctx, http.MethodPost, "/auth/google", "",
		map[string]string{"code": res.code, "code_verifier": verifier, "redirect_uri": redirect}, &s, ""); err != nil {
		return User{}, fmt.Errorf("couldn't finish signing in: %w", err)
	}
	if s.Token == "" {
		return User{}, errors.New("couldn't finish signing in: no session")
	}
	if p, ok := otherProfileWith(s.User.ID); ok {
		go endSession(s.Token) // keep the other window's sign-in as it is
		return User{}, ErrInOtherWindow{Email: s.User.Email, Profile: p}
	}
	if err := activate(s); err != nil {
		return User{}, err
	}
	return s.User, nil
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

// page is what the browser shows after Google sends it back.
func page(w http.ResponseWriter, err error) {
	title, msg := "Signed in to xynote", "You can close this tab and go back to xynote."
	if err != nil {
		title, msg = "Couldn't sign in", html.EscapeString(err.Error())+". You can close this tab and try again from xynote."
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>xynote</title>
<body style="margin:0;height:100vh;display:grid;place-items:center;background:#16171c;color:#ececf1;font:16px -apple-system,Segoe UI,sans-serif">
<div style="text-align:center;padding:24px"><div style="font-size:44px;font-weight:800;color:#8b6cff">xynote</div>
<h1 style="font-size:22px">%s</h1><p style="color:#9a9ba8">%s</p></div></body>`, title, msg)
}
