package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

// ErrNotFound is returned when there's no such row (or session).
var ErrNotFound = errors.New("not found")

// Store is the Postgres (Neon) database.
type Store struct{ db *pgxpool.Pool }

// OpenStore connects and brings the tables up to date.
func OpenStore(ctx context.Context, url string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("DATABASE_URL: %w", err)
	}
	// No server-side prepared statements, so Neon's pooled connection
	// string (PgBouncer, transaction mode) works as well as the direct one.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	// A small pool: Neon's free compute allows few connections, and idle
	// ones are closed so the database can scale to zero.
	cfg.MaxConns = 8
	cfg.MinConns = 0
	cfg.MaxConnIdleTime = 5 * time.Minute
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if _, err := db.Exec(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close()                         { s.db.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.db.Ping(ctx) }

// User is an account.
type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	AvatarURL string    `json:"avatar_url"`
	CreatedAt time.Time `json:"created_at"`
}

// avatarExpr is a user's picture: the one they chose, served by this
// server (a path; the version changes with the picture), else Google's.
const avatarExpr = `CASE WHEN u.avatar IS NOT NULL THEN '/avatars/' || u.id::text || '?v=' || u.avatar_version ELSE u.avatar_url END`

const userCols = `u.id::text, u.email, u.name, ` + avatarExpr + `, u.created_at`

func scanUser(row pgx.Row, extra ...any) (User, error) {
	var u User
	err := row.Scan(append([]any{&u.ID, &u.Email, &u.Name, &u.AvatarURL, &u.CreatedAt}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

// UpsertGoogleUser creates the user on first sign-in, or refreshes their
// name, email and picture from Google.
func (s *Store) UpsertGoogleUser(ctx context.Context, p GoogleProfile) (User, error) {
	return scanUser(s.db.QueryRow(ctx, `
		INSERT INTO users AS u (google_sub, email, email_verified, name, avatar_url)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (google_sub) DO UPDATE SET
			email = EXCLUDED.email, email_verified = EXCLUDED.email_verified,
			name = EXCLUDED.name, avatar_url = EXCLUDED.avatar_url, last_seen_at = now()
		RETURNING `+userCols,
		p.Subject, p.Email, p.EmailVerified, p.Name, p.Picture))
}

// CreateSession stores a new session (by its token's hash).
func (s *Store) CreateSession(ctx context.Context, userID string, hash []byte, now, expires time.Time) error {
	_, err := s.db.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, created_at, last_used_at, expires_at) VALUES ($1, $2::uuid, $3, $3, $4)`,
		hash, userID, now, expires)
	return err
}

// UserBySession finds the signed-in user as of now. A session in use is
// kept alive: its expiry moves to renewTo, at most once an hour (so
// ordinary requests don't write to the database). Times come from the
// server's clock, the same one that set the expiry.
func (s *Store) UserBySession(ctx context.Context, hash []byte, now, renewTo time.Time) (User, error) {
	var lastUsed time.Time
	u, err := scanUser(s.db.QueryRow(ctx, `
		SELECT `+userCols+`, s.last_used_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > $2`, hash, now), &lastUsed)
	if err != nil {
		return u, err
	}
	if now.Sub(lastUsed) > time.Hour {
		if _, err := s.db.Exec(ctx, `UPDATE sessions SET last_used_at = $2, expires_at = $3 WHERE token_hash = $1`,
			hash, now, renewTo); err != nil {
			return u, err
		}
		if _, err := s.db.Exec(ctx, `UPDATE users SET last_seen_at = $2 WHERE id = $1::uuid`, u.ID, now); err != nil {
			return u, err
		}
	}
	return u, nil
}

// DeleteSession signs a session out.
func (s *Store) DeleteSession(ctx context.Context, hash []byte) error {
	_, err := s.db.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hash)
	return err
}

// DeleteExpiredSessions tidies up old sessions.
func (s *Store) DeleteExpiredSessions(ctx context.Context) (int64, error) {
	t, err := s.db.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now()`)
	return t.RowsAffected(), err
}

// DeleteUser removes the account and everything stored about it.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM users WHERE id = $1::uuid`, id)
	return err
}

// Stats is a user's stored dashboard data and totals.
type Stats struct {
	Data          Data      `json:"data"`
	XP            int64     `json:"xp"`
	Level         int       `json:"level"`
	TotalSeconds  int64     `json:"total_seconds"`
	ActiveDays    int       `json:"active_days"`
	LongestStreak int       `json:"longest_streak"`
	Strokes       int64     `json:"strokes"`
	Badges        int       `json:"badges"`
	UpdatedAt     time.Time `json:"updated_at"`
}

const statsCols = `data::text, xp, level, total_seconds, active_days, longest_streak, strokes, badges, updated_at`

func scanStats(row pgx.Row) (Stats, error) {
	var st Stats
	var raw string
	err := row.Scan(&raw, &st.XP, &st.Level, &st.TotalSeconds, &st.ActiveDays, &st.LongestStreak, &st.Strokes, &st.Badges, &st.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, ErrNotFound
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal([]byte(raw), &st.Data); err != nil {
		return st, fmt.Errorf("stored stats: %w", err)
	}
	st.Data.init()
	return st, nil
}

// GetStats is the user's stored dashboard data (ErrNotFound before the
// first upload).
func (s *Store) GetStats(ctx context.Context, userID string) (Stats, error) {
	return scanStats(s.db.QueryRow(ctx, `SELECT `+statsCols+` FROM user_stats WHERE user_id = $1::uuid`, userID))
}

// SaveStats merges an upload into what's stored (see Merge) and returns
// the result. xp and level are the app's own figures for its data; the
// stored ones only ever go up.
func (s *Store) SaveStats(ctx context.Context, userID string, in Data, xp int64, level int) (Stats, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Stats{}, err
	}
	defer tx.Rollback(ctx)

	old, err := scanStats(tx.QueryRow(ctx, `SELECT `+statsCols+` FROM user_stats WHERE user_id = $1::uuid FOR UPDATE`, userID))
	if errors.Is(err, ErrNotFound) {
		old.Data.init()
	} else if err != nil {
		return Stats{}, err
	}
	merged := Data{Version: old.Data.Version, Since: old.Data.Since, Hours: old.Data.Hours}
	merged.init()
	Merge(&merged, old.Data)
	Merge(&merged, in)

	raw, err := json.Marshal(merged)
	if err != nil {
		return Stats{}, err
	}
	t := merged.Totals()
	st, err := scanStats(tx.QueryRow(ctx, `
		INSERT INTO user_stats AS s (user_id, data, xp, level, total_seconds, active_days, longest_streak, strokes, badges, updated_at)
		VALUES ($1::uuid, $2::jsonb, $3, $4, $5, $6, $7, $8, $9, now())
		ON CONFLICT (user_id) DO UPDATE SET
			data = EXCLUDED.data,
			xp = GREATEST(s.xp, EXCLUDED.xp), level = GREATEST(s.level, EXCLUDED.level),
			total_seconds = EXCLUDED.total_seconds, active_days = EXCLUDED.active_days,
			longest_streak = EXCLUDED.longest_streak, strokes = EXCLUDED.strokes,
			badges = EXCLUDED.badges, updated_at = now()
		RETURNING `+statsCols,
		userID, string(raw), max(0, xp), max(1, level), t.TotalSeconds, t.ActiveDays, t.LongestStreak, t.Strokes, t.Badges))
	if err != nil {
		return Stats{}, err
	}

	// Only the days that changed go to the per-day table.
	var days []string
	var secs []int64
	for k, v := range merged.Days {
		if v != old.Data.Days[k] {
			days, secs = append(days, k), append(secs, v)
		}
	}
	if len(days) > 0 {
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_days (user_id, day, seconds)
			SELECT $1::uuid, d, s FROM unnest($2::text[]::date[], $3::bigint[]) AS t(d, s)
			ON CONFLICT (user_id, day) DO UPDATE SET seconds = GREATEST(user_days.seconds, EXCLUDED.seconds)`,
			userID, days, secs); err != nil {
			return Stats{}, err
		}
	}
	return st, tx.Commit(ctx)
}

// Entry is one row of a leaderboard.
type Entry struct {
	Rank        int    `json:"rank"`
	Name        string `json:"name"`
	AvatarURL   string `json:"avatar_url"`
	XP          int64  `json:"xp"`
	Level       int    `json:"level"`
	WeekSeconds int64  `json:"week_seconds,omitempty"`
	IsMe        bool   `json:"is_me"`
}

// Board is a leaderboard: the top entries, and the signed-in user's own
// place (nil until they have uploaded stats, or for the week, been active).
type Board struct {
	Period  string  `json:"period"`
	Entries []Entry `json:"entries"`
	Me      *Entry  `json:"me"`
	Players int     `json:"players"`
}

// Leaderboard ranks everyone by XP (period "all"), or by time spent
// writing on the days from weekStart on (period "week"). Equal scores
// share a rank.
func (s *Store) Leaderboard(ctx context.Context, period string, limit int, meID string, weekStart time.Time) (Board, error) {
	b := Board{Period: period, Entries: []Entry{}}
	var rows pgx.Rows
	var err error
	if period == "week" {
		rows, err = s.db.Query(ctx, `
			SELECT u.id::text, u.name, `+avatarExpr+`, COALESCE(st.xp, 0), COALESCE(st.level, 1), w.secs
			FROM (SELECT user_id, SUM(seconds)::bigint AS secs FROM user_days WHERE day >= $1::date GROUP BY user_id) w
			JOIN users u ON u.id = w.user_id
			LEFT JOIN user_stats st ON st.user_id = w.user_id
			WHERE w.secs > 0
			ORDER BY w.secs DESC, u.created_at
			LIMIT $2`, weekStart.Format(dateLayout), limit)
	} else {
		rows, err = s.db.Query(ctx, `
			SELECT u.id::text, u.name, `+avatarExpr+`, st.xp, st.level, 0::bigint
			FROM user_stats st JOIN users u ON u.id = st.user_id
			ORDER BY st.xp DESC, u.created_at
			LIMIT $1`, limit)
	}
	if err != nil {
		return b, err
	}
	score := func(e Entry) int64 {
		if period == "week" {
			return e.WeekSeconds
		}
		return e.XP
	}
	for rows.Next() {
		var id string
		var e Entry
		if err := rows.Scan(&id, &e.Name, &e.AvatarURL, &e.XP, &e.Level, &e.WeekSeconds); err != nil {
			rows.Close()
			return b, err
		}
		e.Rank = len(b.Entries) + 1
		if n := len(b.Entries); n > 0 && score(b.Entries[n-1]) == score(e) {
			e.Rank = b.Entries[n-1].Rank // a tie
		}
		e.IsMe = id == meID
		e.Name = displayName(e.Name)
		b.Entries = append(b.Entries, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return b, err
	}

	// The user's own rank: one more than the number of players ahead.
	if period == "week" {
		err = s.db.QueryRow(ctx, `SELECT count(DISTINCT user_id) FROM user_days WHERE day >= $1::date AND seconds > 0`,
			weekStart.Format(dateLayout)).Scan(&b.Players)
	} else {
		err = s.db.QueryRow(ctx, `SELECT count(*) FROM user_stats`).Scan(&b.Players)
	}
	if err != nil || meID == "" {
		return b, err
	}
	var me Entry
	if period == "week" {
		err = s.db.QueryRow(ctx, `
			WITH w AS (SELECT user_id, SUM(seconds)::bigint AS secs FROM user_days WHERE day >= $1::date GROUP BY user_id),
			     mine AS (SELECT COALESCE((SELECT secs FROM w WHERE user_id = $2::uuid), 0) AS secs)
			SELECT u.name, `+avatarExpr+`, COALESCE(st.xp, 0), COALESCE(st.level, 1), mine.secs,
			       1 + (SELECT count(*) FROM w WHERE w.secs > mine.secs)
			FROM users u CROSS JOIN mine LEFT JOIN user_stats st ON st.user_id = u.id
			WHERE u.id = $2::uuid`, weekStart.Format(dateLayout), meID).
			Scan(&me.Name, &me.AvatarURL, &me.XP, &me.Level, &me.WeekSeconds, &me.Rank)
		if err == nil && me.WeekSeconds == 0 {
			return b, nil // not on this week's board yet
		}
	} else {
		err = s.db.QueryRow(ctx, `
			SELECT u.name, `+avatarExpr+`, st.xp, st.level, 1 + (SELECT count(*) FROM user_stats o WHERE o.xp > st.xp)
			FROM user_stats st JOIN users u ON u.id = st.user_id
			WHERE st.user_id = $1::uuid`, meID).
			Scan(&me.Name, &me.AvatarURL, &me.XP, &me.Level, &me.Rank)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return b, nil
	}
	if err != nil {
		return b, err
	}
	me.IsMe, me.Name = true, displayName(me.Name)
	b.Me = &me
	return b, nil
}

func displayName(n string) string {
	if n == "" {
		return "dot user"
	}
	return n
}

// SetAvatar makes pic (a small PNG or JPEG) the user's picture; nil goes
// back to their Google picture. It returns the user as now shown.
func (s *Store) SetAvatar(ctx context.Context, userID string, pic []byte) (User, error) {
	return scanUser(s.db.QueryRow(ctx, `
		UPDATE users AS u SET avatar = $2, avatar_version = avatar_version + 1
		WHERE id = $1::uuid
		RETURNING `+userCols, userID, pic))
}

// Avatar is a user's chosen picture (ErrNotFound if they have none).
func (s *Store) Avatar(ctx context.Context, userID string) ([]byte, error) {
	var pic []byte
	err := s.db.QueryRow(ctx, `SELECT avatar FROM users WHERE id = $1::uuid AND avatar IS NOT NULL`, userID).Scan(&pic)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return pic, err
}

// GetUser is one user, as shown.
func (s *Store) GetUser(ctx context.Context, userID string) (User, error) {
	return scanUser(s.db.QueryRow(ctx, `SELECT `+userCols+` FROM users u WHERE u.id = $1::uuid`, userID))
}
