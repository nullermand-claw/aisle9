CREATE TABLE IF NOT EXISTS runs (
    id          TEXT PRIMARY KEY,
    command     TEXT NOT NULL DEFAULT '',
    args        TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'running',
    started_at  DATETIME NOT NULL,
    finished_at DATETIME,
    items_total INTEGER NOT NULL DEFAULT 0,
    items_done  INTEGER NOT NULL DEFAULT 0,
    errors      INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS theaters (
    id          TEXT PRIMARY KEY,
    fandango_id TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    chain_code  TEXT NOT NULL DEFAULT '',
    chain_name  TEXT NOT NULL DEFAULT '',
    address     TEXT NOT NULL DEFAULT '',
    city        TEXT NOT NULL DEFAULT '',
    state       TEXT NOT NULL DEFAULT '',
    zip_code    TEXT NOT NULL DEFAULT '',
    latitude    REAL NOT NULL DEFAULT 0,
    longitude   REAL NOT NULL DEFAULT 0,
    is_open     INTEGER NOT NULL DEFAULT 1,
    url         TEXT NOT NULL DEFAULT '',
    created_at  DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at  DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE IF NOT EXISTS zip_codes (
    zip_code   TEXT PRIMARY KEY,
    city       TEXT NOT NULL DEFAULT '',
    state      TEXT NOT NULL DEFAULT '',
    latitude   REAL NOT NULL DEFAULT 0,
    longitude  REAL NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE IF NOT EXISTS movies (
    id           TEXT PRIMARY KEY,
    fandango_id  TEXT NOT NULL UNIQUE,
    title        TEXT NOT NULL,
    runtime_mins INTEGER,
    release_date TEXT NOT NULL DEFAULT '',
    rating       TEXT NOT NULL DEFAULT '',
    url          TEXT NOT NULL DEFAULT '',
    genres       TEXT NOT NULL DEFAULT '[]',
    has_reserved INTEGER NOT NULL DEFAULT 0,
    created_at   DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at   DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE IF NOT EXISTS showtimes (
    id                 TEXT PRIMARY KEY,
    theater_id         TEXT NOT NULL REFERENCES theaters(id),
    movie_id           TEXT NOT NULL REFERENCES movies(id),
    run_id             TEXT NOT NULL REFERENCES runs(id),
    ticketing_date     TEXT NOT NULL,
    expired            INTEGER NOT NULL DEFAULT 0,
    has_matinee_msg    INTEGER NOT NULL DEFAULT 0,
    showtime_hash_code TEXT NOT NULL,
    showtime_type      TEXT NOT NULL DEFAULT '',
    film_format        TEXT NOT NULL DEFAULT '',
    film_format_header TEXT NOT NULL DEFAULT '',
    etag               TEXT NOT NULL DEFAULT '',
    observed_at        DATETIME NOT NULL,
    created_at         DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX IF NOT EXISTS idx_showtimes_theater_movie ON showtimes(theater_id, movie_id);
CREATE INDEX IF NOT EXISTS idx_showtimes_run ON showtimes(run_id);
CREATE INDEX IF NOT EXISTS idx_showtimes_observed ON showtimes(observed_at);

CREATE TABLE IF NOT EXISTS reservations (
    id                 TEXT PRIMARY KEY,
    theater_id         TEXT NOT NULL REFERENCES theaters(id),
    movie_id           TEXT NOT NULL REFERENCES movies(id),
    showtime_hash_code TEXT NOT NULL,
    ticketing_date     TEXT NOT NULL,
    showtime_type      TEXT NOT NULL DEFAULT '',
    observed_at        DATETIME NOT NULL,
    available          INTEGER NOT NULL,
    occupied           INTEGER NOT NULL,
    price_cents        INTEGER NOT NULL DEFAULT 0,
    etag               TEXT NOT NULL DEFAULT '',
    run_id             TEXT NOT NULL DEFAULT '',
    occupied_seats     TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_reservations_hash ON reservations(showtime_hash_code);
CREATE INDEX IF NOT EXISTS idx_reservations_run ON reservations(run_id);
CREATE INDEX IF NOT EXISTS idx_reservations_observed ON reservations(observed_at);
CREATE INDEX IF NOT EXISTS idx_reservations_theater_movie ON reservations(theater_id, movie_id);

CREATE TABLE IF NOT EXISTS reservations_q (
    id                 TEXT PRIMARY KEY,
    run_id             TEXT NOT NULL REFERENCES runs(id),
    showtime_hash_code TEXT NOT NULL,
    theater_id         TEXT NOT NULL,
    movie_id           TEXT NOT NULL,
    ticketing_date     TEXT NOT NULL,
    showtime_type      TEXT NOT NULL DEFAULT '',
    etag               TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL DEFAULT 'pending',
    created_at         DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at         DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX IF NOT EXISTS idx_reservations_q_run_status ON reservations_q(run_id, status);
