package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// Server holds what the handlers need.
type Server struct {
	store      *Store
	google     Google
	sessionTTL time.Duration
	now        func() time.Time
	live       *liveHub // live rooms and their messages, in memory
}

// maxBody caps request bodies; a year of dashboard data is a few KB.
const maxBody = 1 << 20

// Routes builds the HTTP API.
func (s *Server) Routes() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery(), requestLog(), func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
		c.Next()
	})
	_ = r.SetTrustedProxies(nil)

	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"name": "dot web server", "ok": true, "docs": "https://github.com/anikchand461/dot/tree/main/web-server"})
	})
	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	r.GET("/readyz", s.ready)

	r.POST("/auth/google", s.signIn)
	r.GET("/avatars/:id", s.avatar)

	a := r.Group("/", s.auth)
	a.POST("/auth/signout", s.signOut)
	a.GET("/me", s.me)
	a.PUT("/me/avatar", s.putAvatar)
	a.DELETE("/me/avatar", s.deleteAvatar)
	a.DELETE("/me", s.deleteMe)
	a.GET("/me/stats", s.getStats)
	a.PUT("/me/stats", s.putStats)
	a.GET("/leaderboard", s.leaderboard)

	if s.live == nil {
		s.live = newLiveHub(s.now)
	}
	s.liveRoutes(a)
	return r
}

// fail answers with {"error": msg}; server errors are logged, not shown.
func fail(c *gin.Context, code int, msg string, err error) {
	if code >= 500 && err != nil {
		log.Printf("%s %s: %v", c.Request.Method, c.Request.URL.Path, err)
	}
	c.AbortWithStatusJSON(code, gin.H{"error": msg})
}

func (s *Server) ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		fail(c, http.StatusServiceUnavailable, "database unreachable", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ---- sign-in ----

type signInRequest struct {
	// Either a Google ID token the app already has...
	IDToken string `json:"id_token"`
	// ...or the code from the app's loopback sign-in, exchanged here so
	// the client secret stays on the server.
	Code         string `json:"code"`
	CodeVerifier string `json:"code_verifier"`
	RedirectURI  string `json:"redirect_uri"`
}

type signInResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	User      User      `json:"user"`
}

// signIn: POST /auth/google → a session token for the Google account.
func (s *Server) signIn(c *gin.Context) {
	var req signInRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid JSON", nil)
		return
	}
	ctx := c.Request.Context()
	idToken := req.IDToken
	if idToken == "" {
		if req.Code == "" {
			fail(c, http.StatusBadRequest, "send id_token, or code with code_verifier and redirect_uri", nil)
			return
		}
		var err error
		if idToken, err = s.google.Exchange(ctx, req.Code, req.CodeVerifier, req.RedirectURI); err != nil {
			fail(c, http.StatusUnauthorized, "Google sign-in failed: "+err.Error(), nil)
			return
		}
	}
	prof, err := s.google.Verify(ctx, idToken)
	if err != nil {
		fail(c, http.StatusUnauthorized, "invalid Google ID token: "+err.Error(), nil)
		return
	}
	user, err := s.store.UpsertGoogleUser(ctx, prof)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not save the account", err)
		return
	}
	token, hash, err := newToken()
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not start a session", err)
		return
	}
	now := s.now()
	expires := now.Add(s.sessionTTL)
	if err := s.store.CreateSession(ctx, user.ID, hash, now, expires); err != nil {
		fail(c, http.StatusInternalServerError, "could not start a session", err)
		return
	}
	c.JSON(http.StatusOK, signInResponse{Token: token, ExpiresAt: expires, User: user})
}

// auth requires a valid session; the user goes into the context.
func (s *Server) auth(c *gin.Context) {
	tok := bearer(c.GetHeader("Authorization"))
	if tok == "" {
		fail(c, http.StatusUnauthorized, "sign in first (Authorization: Bearer <token>)", nil)
		return
	}
	now := s.now()
	user, err := s.store.UserBySession(c.Request.Context(), hashToken(tok), now, now.Add(s.sessionTTL))
	if errors.Is(err, ErrNotFound) {
		fail(c, http.StatusUnauthorized, "session expired or signed out", nil)
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not check the session", err)
		return
	}
	c.Set("user", user)
	c.Set("tokenHash", hashToken(tok))
	c.Next()
}

func userOf(c *gin.Context) User { return c.MustGet("user").(User) }

func (s *Server) signOut(c *gin.Context) {
	if err := s.store.DeleteSession(c.Request.Context(), c.MustGet("tokenHash").([]byte)); err != nil {
		fail(c, http.StatusInternalServerError, "could not sign out", err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ---- the account ----

// me answers with the user as stored now (their name and picture may
// have changed since this session began).
func (s *Server) me(c *gin.Context) {
	u, err := s.store.GetUser(c.Request.Context(), userOf(c).ID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not read the account", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": u})
}

// maxAvatar is the largest picture accepted; the app sends ~20 KB.
const maxAvatar = 512 << 10

// putAvatar: PUT /me/avatar with a PNG or JPEG body (square, at most
// 1024 px a side) makes it the user's picture.
func (s *Server) putAvatar(c *gin.Context) {
	pic, err := io.ReadAll(io.LimitReader(c.Request.Body, maxAvatar+1))
	if err != nil || len(pic) == 0 || len(pic) > maxAvatar {
		fail(c, http.StatusBadRequest, "send a PNG or JPEG of at most 512 KB", nil)
		return
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(pic))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width > 1024 || cfg.Height > 1024 || cfg.Width < 16 {
		fail(c, http.StatusBadRequest, "send a PNG or JPEG of 16 to 1024 pixels a side", nil)
		return
	}
	u, err := s.store.SetAvatar(c.Request.Context(), userOf(c).ID, pic)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not save the picture", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": u})
}

// deleteAvatar goes back to the Google picture.
func (s *Server) deleteAvatar(c *gin.Context) {
	u, err := s.store.SetAvatar(c.Request.Context(), userOf(c).ID, nil)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not remove the picture", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": u})
}

// avatar serves a chosen picture. Its address carries a version, so it
// can be cached for good.
func (s *Server) avatar(c *gin.Context) {
	pic, err := s.store.Avatar(c.Request.Context(), c.Param("id"))
	if errors.Is(err, ErrNotFound) || (err != nil && strings.Contains(err.Error(), "uuid")) {
		fail(c, http.StatusNotFound, "no such picture", nil)
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not read the picture", err)
		return
	}
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Data(http.StatusOK, http.DetectContentType(pic), pic)
}

// deleteMe removes the account, its sessions and its stats.
func (s *Server) deleteMe(c *gin.Context) {
	if err := s.store.DeleteUser(c.Request.Context(), userOf(c).ID); err != nil {
		fail(c, http.StatusInternalServerError, "could not delete the account", err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ---- dashboard data ----

// getStats: what's stored, so a new computer can pick up the progress.
// 404 before the first upload.
func (s *Server) getStats(c *gin.Context) {
	st, err := s.store.GetStats(c.Request.Context(), userOf(c).ID)
	if errors.Is(err, ErrNotFound) {
		fail(c, http.StatusNotFound, "no stats uploaded yet", nil)
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not read stats", err)
		return
	}
	c.JSON(http.StatusOK, st)
}

type statsUpload struct {
	Data  *Data `json:"data"`
	XP    int64 `json:"xp"`
	Level int   `json:"level"`
}

// putStats merges the app's dashboard data into what's stored and
// returns the merged result, which the app merges back into its own
// copy, so progress made on another computer comes down too.
func (s *Server) putStats(c *gin.Context) {
	var up statsUpload
	if err := c.ShouldBindJSON(&up); err != nil || up.Data == nil {
		fail(c, http.StatusBadRequest, `send {"data": <stats.json>, "xp": n, "level": n}`, nil)
		return
	}
	if err := up.Data.Validate(); err != nil {
		fail(c, http.StatusBadRequest, "invalid stats: "+err.Error(), nil)
		return
	}
	st, err := s.store.SaveStats(c.Request.Context(), userOf(c).ID, *up.Data, up.XP, up.Level)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not save stats", err)
		return
	}
	c.JSON(http.StatusOK, st)
}

// ---- leaderboard ----

// leaderboard: GET /leaderboard?period=all|week&limit=50. Answers 304
// when it hasn't changed since the ETag the app sends back.
func (s *Server) leaderboard(c *gin.Context) {
	period := c.DefaultQuery("period", "all")
	if period != "all" && period != "week" {
		fail(c, http.StatusBadRequest, "period is all or week", nil)
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil || limit < 1 || limit > 100 {
		fail(c, http.StatusBadRequest, "limit is 1 to 100", nil)
		return
	}
	// The last 7 days, today included (UTC; a day either side of the
	// user's own date makes little difference to a week).
	weekStart := s.now().UTC().AddDate(0, 0, -6)
	b, err := s.store.Leaderboard(c.Request.Context(), period, limit, userOf(c).ID, weekStart)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not load the leaderboard", err)
		return
	}
	body, err := json.Marshal(b)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not load the leaderboard", err)
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:12]) + `"`
	c.Header("ETag", etag)
	c.Header("Cache-Control", "private, no-cache")
	if c.GetHeader("If-None-Match") == etag {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", body)
}

// requestLog logs one line per request, leaving out health checks.
func requestLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		if p := c.Request.URL.Path; p == "/healthz" {
			return
		}
		log.Printf("%s %s %d %s", c.Request.Method, c.Request.URL.Path, c.Writer.Status(), time.Since(start).Round(time.Millisecond))
	}
}
