package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// GoogleProfile is who a verified Google ID token says the user is.
type GoogleProfile struct {
	Subject       string // Google's stable account id
	Email         string
	EmailVerified bool
	Name          string
	Picture       string
}

// Google checks Google ID tokens and, when a client secret is set,
// exchanges sign-in codes for them.
type Google interface {
	// Verify checks an ID token's signature, issuer, expiry and audience.
	Verify(ctx context.Context, idToken string) (GoogleProfile, error)
	// Exchange trades an authorization code (from the app's loopback
	// sign-in, with its PKCE verifier) for an ID token.
	Exchange(ctx context.Context, code, verifier, redirectURI string) (string, error)
}

const googleIssuer = "https://accounts.google.com"

type google struct {
	clientIDs    []string
	clientSecret string
	verifier     *oidc.IDTokenVerifier
}

// NewGoogle accepts ID tokens issued to any of clientIDs. Google's
// signing keys are fetched when first needed and cached.
func NewGoogle(clientIDs []string, clientSecret string) Google {
	keys := oidc.NewRemoteKeySet(context.Background(), "https://www.googleapis.com/oauth2/v3/certs")
	return &google{
		clientIDs:    clientIDs,
		clientSecret: clientSecret,
		// The audience is checked below, against the whole list.
		verifier: oidc.NewVerifier(googleIssuer, keys, &oidc.Config{SkipClientIDCheck: true}),
	}
}

func (g *google) Verify(ctx context.Context, raw string) (GoogleProfile, error) {
	tok, err := g.verifier.Verify(ctx, raw)
	if err != nil {
		return GoogleProfile{}, err
	}
	if !slices.ContainsFunc(tok.Audience, func(a string) bool { return slices.Contains(g.clientIDs, a) }) {
		return GoogleProfile{}, errors.New("token was issued to another app")
	}
	var c struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}
	if err := tok.Claims(&c); err != nil {
		return GoogleProfile{}, err
	}
	return GoogleProfile{Subject: tok.Subject, Email: c.Email, EmailVerified: c.EmailVerified, Name: c.Name, Picture: c.Picture}, nil
}

func (g *google) Exchange(ctx context.Context, code, verifier, redirectURI string) (string, error) {
	if g.clientSecret == "" {
		return "", errors.New("code sign-in is not set up on this server (GOOGLE_CLIENT_SECRET)")
	}
	if !loopback(redirectURI) {
		return "", errors.New("redirect_uri must be a loopback address (http://127.0.0.1:<port>/...)")
	}
	cfg := oauth2.Config{
		ClientID:     g.clientIDs[0], // the desktop app's client
		ClientSecret: g.clientSecret,
		RedirectURL:  redirectURI,
		Endpoint: oauth2.Endpoint{
			AuthURL:   "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL:  "https://oauth2.googleapis.com/token",
			AuthStyle: oauth2.AuthStyleInParams,
		},
	}
	var opts []oauth2.AuthCodeOption
	if verifier != "" {
		opts = append(opts, oauth2.VerifierOption(verifier))
	}
	tok, err := cfg.Exchange(ctx, code, opts...)
	if err != nil {
		return "", fmt.Errorf("google: %w", err)
	}
	id, _ := tok.Extra("id_token").(string)
	if id == "" {
		return "", errors.New("google returned no ID token (is the openid scope requested?)")
	}
	return id, nil
}

// loopback reports whether u is an http address on this computer, where
// a desktop app's sign-in lands.
func loopback(u string) bool {
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "http" {
		return false
	}
	h := p.Hostname()
	return h == "127.0.0.1" || h == "localhost" || h == "::1"
}

// Session tokens are random, sent as "Authorization: Bearer <token>",
// and stored only as their SHA-256.
const tokenPrefix = "dot_"

func newToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = tokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

// bearer is the token in an Authorization header, or "".
func bearer(h string) string {
	const p = "Bearer "
	if len(h) > len(p) && strings.EqualFold(h[:len(p)], p) {
		return strings.TrimSpace(h[len(p):])
	}
	return ""
}
