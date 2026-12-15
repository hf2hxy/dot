// Command dot-web-server is dot's online backend: Google sign-in, the
// Analytics (dashboard) data each user's app uploads, and the
// leaderboard. Notebooks never leave the user's computer.
//
// Settings, from the environment:
//
//	DATABASE_URL          Neon (Postgres) connection string        required
//	GOOGLE_CLIENT_IDS     OAuth client IDs whose ID tokens count,   required
//	                      comma-separated; the first is the desktop app's
//	GOOGLE_CLIENT_SECRET  that client's secret, for code sign-in    optional
//	SESSION_DAYS          how long an unused sign-in lasts (90)     optional
//	PORT                  port to listen on (8080; Render sets it)  optional
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

type config struct {
	databaseURL  string
	clientIDs    []string
	clientSecret string
	sessionTTL   time.Duration
	port         string
}

func loadConfig() (config, error) {
	c := config{
		databaseURL:  os.Getenv("DATABASE_URL"),
		clientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		sessionTTL:   90 * 24 * time.Hour,
		port:         os.Getenv("PORT"),
	}
	for _, id := range strings.Split(os.Getenv("GOOGLE_CLIENT_IDS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			c.clientIDs = append(c.clientIDs, id)
		}
	}
	if v := os.Getenv("SESSION_DAYS"); v != "" {
		d, err := strconv.Atoi(v)
		if err != nil || d < 1 {
			return c, errors.New("SESSION_DAYS must be a whole number of days")
		}
		c.sessionTTL = time.Duration(d) * 24 * time.Hour
	}
	if c.port == "" {
		c.port = "8080"
	}
	switch {
	case c.databaseURL == "":
		return c, errors.New("DATABASE_URL is not set")
	case len(c.clientIDs) == 0:
		return c, errors.New("GOOGLE_CLIENT_IDS is not set")
	}
	return c, nil
}

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	if os.Getenv("DOT_DEV") == "1" {
		runDev()
		return
	}
	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second) // a sleeping Neon database takes a moment to wake
	store, err := OpenStore(startCtx, cfg.databaseURL)
	cancel()
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer store.Close()

	go tidySessions(ctx, store)

	srv := &Server{store: store, google: NewGoogle(cfg.clientIDs, cfg.clientSecret), sessionTTL: cfg.sessionTTL, now: time.Now}
	httpSrv := &http.Server{
		Addr:              ":" + cfg.port,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		log.Printf("listening on :%s", cfg.port)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	log.Print("shutting down")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

// tidySessions deletes expired sessions once a day.
func tidySessions(ctx context.Context, store *Store) {
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		if n, err := store.DeleteExpiredSessions(ctx); err != nil && ctx.Err() == nil {
			log.Printf("tidy sessions: %v", err)
		} else if n > 0 {
			log.Printf("removed %d expired sessions", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
