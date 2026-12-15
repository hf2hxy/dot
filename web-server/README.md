# dot web server

dot's online backend: **Sign in with Google**, the **Analytics (dashboard)
data** each user's app uploads, and the **leaderboard**. Go + Gin, with
Postgres on Neon. **Notebooks never come here**; they stay on the user's
computer.

## What it stores

| Table        | Holds |
|--------------|-------|
| `users`      | Google account id, email, name, picture |
| `sessions`   | sign-ins: only a SHA-256 of each token, with an expiry |
| `user_stats` | the app's `stats.json` (time per day and hour, counts, badges) plus XP, level and totals |
| `user_days`  | seconds per day, for the weekly leaderboard |

The tables are created on start (`schema.sql`, safe to run again).

**Progress is never lost.** An upload is *merged* with what's stored, the
same way the app merges its own two copies: every number keeps its larger
value and every badge its earliest date. Sending the same data twice
changes nothing, and two computers' data combine. The merged result is
sent back so the app can take in progress made elsewhere.

## API

Signed-in requests send `Authorization: Bearer <token>`. Errors are
`{"error": "..."}`.

| Method & path | |
|---|---|
| `GET /healthz` | liveness (no database) |
| `GET /readyz` | checks the database |
| `POST /auth/google` | `{"id_token": "..."}`, **or** `{"code", "code_verifier", "redirect_uri"}` from the app's loopback sign-in (needs `GOOGLE_CLIENT_SECRET`). Returns `{"token", "expires_at", "user"}` |
| `POST /auth/signout` | ends this session |
| `GET /me` | `{"user": {...}}` |
| `DELETE /me` | deletes the account and all its data |
| `GET /me/stats` | the stored dashboard data and totals (404 before the first upload) |
| `PUT /me/stats` | `{"data": <stats.json>, "xp": n, "level": n}`. Merges and returns the result |
| `GET /leaderboard?period=all\|week&limit=50` | `{"period", "entries": [{rank, name, avatar_url, xp, level, week_seconds, is_me}], "me", "players"}`. `all` ranks by XP; `week` by time written in the last 7 days. Ties share a rank. Sends an `ETag`; repeat it in `If-None-Match` to get `304 Not Modified` when nothing changed |

Sessions last 90 days from last use (`SESSION_DAYS`).

## Settings

| Variable | |
|---|---|
| `DATABASE_URL` | Neon connection string, e.g. `postgresql://user:pass@ep-xxx-pooler.region.aws.neon.tech/dot?sslmode=require`. The pooled (`-pooler`) one is fine |
| `GOOGLE_CLIENT_IDS` | OAuth client ID(s) whose tokens are accepted, comma-separated; the first is the desktop app's |
| `GOOGLE_CLIENT_SECRET` | that client's secret; only needed for code sign-in |
| `SESSION_DAYS` | optional, default 90 |
| `PORT` | set by Render; 8080 locally |

## Setting up

1. **Neon:** create a project and database; copy the connection string.
2. **Google Cloud console** → APIs & Services:
   - OAuth consent screen: External; scopes `openid`, `email`, `profile`.
   - Credentials → Create OAuth client ID → **Desktop app**. Note the
     client ID and secret.
3. **Render:** New → Web Service from this repo:
   - Root Directory `web-server`, Runtime Go
   - Build `go build -trimpath -ldflags="-s -w" -o bin/server .`
   - Start `./bin/server`, Health check path `/healthz`
   - Environment: `DATABASE_URL`, `GOOGLE_CLIENT_IDS`, `GOOGLE_CLIENT_SECRET`

   (or New → Blueprint with `web-server/render.yaml`).

## Running locally

```sh
cd web-server
DATABASE_URL=postgres://... GOOGLE_CLIENT_IDS=xxx.apps.googleusercontent.com go run .
```

## Tests

```sh
go test ./...                                     # merge rules
TEST_DATABASE_URL=postgres://localhost/dot_test go test ./...   # + the API against a real Postgres (its tables are emptied)
```
