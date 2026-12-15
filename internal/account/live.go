package account

import (
	"context"
	"net/http"
	"time"
)

// waitClient is for requests the server holds until something happens
// (live sessions' inbox, up to 25 s).
var waitClient = &http.Client{Timeout: 45 * time.Second}

// Call does a request to dot!'s server as the signed-in person, with
// body sent and the answer decoded into out (either may be nil).
// ErrSignedOut: no one is signed in, or the sign-in ended.
func Call(ctx context.Context, method, path string, body, out any) error {
	s, ok := Current()
	if !ok {
		return ErrSignedOut
	}
	_, _, err := call(ctx, method, path, s.Token, body, out, "")
	return err
}

// CallWait is Call for a request the server may hold for a while.
func CallWait(ctx context.Context, method, path string, body, out any) error {
	s, ok := Current()
	if !ok {
		return ErrSignedOut
	}
	_, _, err := callWith(ctx, waitClient, method, path, s.Token, body, out)
	return err
}
