-- Applied on every start; each statement is safe to run again.

CREATE TABLE IF NOT EXISTS users (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    google_sub     text NOT NULL UNIQUE,          -- Google's stable account id
    email          text NOT NULL DEFAULT '',
    email_verified boolean NOT NULL DEFAULT false,
    name           text NOT NULL DEFAULT '',
    avatar_url     text NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT now(),
    last_seen_at   timestamptz NOT NULL DEFAULT now()
);

-- Sign-in sessions. Only a SHA-256 of each token is kept, so a copy of
-- the database can't be used to sign in.
CREATE TABLE IF NOT EXISTS sessions (
    token_hash   bytea PRIMARY KEY,
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_user_id ON sessions (user_id);
CREATE INDEX IF NOT EXISTS sessions_expires_at ON sessions (expires_at);

-- The Analytics ("dashboard") data from dot, merged across uploads and
-- devices, plus the totals the leaderboard sorts on. Notebooks are never
-- sent here.
CREATE TABLE IF NOT EXISTS user_stats (
    user_id        uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    data           jsonb NOT NULL,
    xp             bigint NOT NULL DEFAULT 0,
    level          integer NOT NULL DEFAULT 1,
    total_seconds  bigint NOT NULL DEFAULT 0,
    active_days    integer NOT NULL DEFAULT 0,
    longest_streak integer NOT NULL DEFAULT 0,
    strokes        bigint NOT NULL DEFAULT 0,
    badges         integer NOT NULL DEFAULT 0,
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS user_stats_xp ON user_stats (xp DESC);

-- Active seconds per user per day (the user's local date), for the
-- weekly leaderboard.
CREATE TABLE IF NOT EXISTS user_days (
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    day     date NOT NULL,
    seconds bigint NOT NULL,
    PRIMARY KEY (user_id, day)
);
CREATE INDEX IF NOT EXISTS user_days_day ON user_days (day);

-- A profile picture the user chose (replacing their Google one), and a
-- number bumped on each change so its address changes and caches refresh.
ALTER TABLE users ADD COLUMN IF NOT EXISTS avatar bytea;
ALTER TABLE users ADD COLUMN IF NOT EXISTS avatar_version integer NOT NULL DEFAULT 0;
