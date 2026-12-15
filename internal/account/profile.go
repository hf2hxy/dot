package account

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Profile pictures: the account's is its Google picture until the user
// chooses another, which is uploaded so other players see it too.

// PictureURL is a full address for a picture address from the server
// (its own pictures come as paths). Google's are asked for at size px.
func PictureURL(u string, px int) string {
	switch {
	case u == "":
		return ""
	case strings.HasPrefix(u, "/"):
		return serverURL() + u
	case strings.Contains(u, "googleusercontent.com"):
		// Google sizes its pictures with a "=s96-c" suffix.
		if i := strings.LastIndex(u, "="); i > strings.LastIndex(u, "/") {
			u = u[:i]
		}
		return fmt.Sprintf("%s=s%d-c", u, px)
	}
	return u
}

// maxPicture caps a downloaded picture.
const maxPicture = 4 << 20

// FetchPicture downloads a picture (Google's, or one from the server).
func FetchPicture(ctx context.Context, url string) ([]byte, error) {
	if url == "" {
		return nil, errors.New("no picture")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "dot-app")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("picture: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPicture+1))
	if err == nil && len(b) > maxPicture {
		err = errors.New("picture too large")
	}
	return b, err
}

// RefreshUser reads the account (its name and picture may have changed,
// on another computer for instance) and keeps it with the sign-in.
func RefreshUser(ctx context.Context) (User, error) {
	s, ok := Current()
	if !ok {
		return User{}, ErrSignedOut
	}
	var out struct{ User User }
	_, _, err := call(ctx, http.MethodGet, "/me", s.Token, nil, &out, "")
	if errors.Is(err, ErrSignedOut) {
		signedOutByServer(s)
	}
	if err != nil {
		return User{}, err
	}
	return out.User, keepUser(s, out.User)
}

// UploadPicture makes jpeg the account's picture, for everyone.
func UploadPicture(ctx context.Context, jpeg []byte) (User, error) {
	return pictureCall(ctx, http.MethodPut, jpeg)
}

// UseGooglePicture goes back to the account's Google picture.
func UseGooglePicture(ctx context.Context) (User, error) {
	return pictureCall(ctx, http.MethodDelete, nil)
}

func pictureCall(ctx context.Context, method string, body []byte) (User, error) {
	s, ok := Current()
	if !ok {
		return User{}, ErrSignedOut
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, serverURL()+"/me/avatar", rd)
	if err != nil {
		return User{}, err
	}
	req.Header.Set("User-Agent", "dot-app")
	req.Header.Set("Authorization", "Bearer "+s.Token)
	if body != nil {
		req.Header.Set("Content-Type", "image/jpeg")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return User{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		signedOutByServer(s)
		return User{}, ErrSignedOut
	}
	var out struct {
		User  User
		Error string
	}
	if err := decodeJSON(resp.Body, &out); err != nil {
		return User{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return User{}, fmt.Errorf("server: %s", out.Error)
	}
	return out.User, keepUser(s, out.User)
}

// keepUser updates the signed-in user's details, if s is still the sign-in.
func keepUser(s Session, u User) error {
	now, ok := Current()
	if !ok || now.Token != s.Token || u.ID != s.User.ID {
		return nil
	}
	now.User = u
	return setSession(now)
}
