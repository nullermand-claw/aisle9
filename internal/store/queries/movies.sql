-- name: UpsertMovie :one
INSERT INTO movies (id, fandango_id, title, runtime_mins, release_date, rating, url, genres, has_reserved)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(fandango_id) DO UPDATE SET
  title = excluded.title,
  runtime_mins = CASE WHEN excluded.runtime_mins IS NULL THEN movies.runtime_mins ELSE excluded.runtime_mins END,
  release_date = CASE WHEN excluded.release_date = '' THEN movies.release_date ELSE excluded.release_date END,
  rating = CASE WHEN excluded.rating = '' THEN movies.rating ELSE excluded.rating END,
  url = CASE WHEN excluded.url = '' THEN movies.url ELSE excluded.url END,
  genres = excluded.genres,
  has_reserved = excluded.has_reserved,
  updated_at = strftime('%Y-%m-%dT%H:%M:%fZ','now')
RETURNING id;

-- name: GetMovieByFandangoID :one
SELECT id, fandango_id, title, runtime_mins, release_date, rating, url, genres, has_reserved, created_at, updated_at
FROM movies WHERE fandango_id = ?;

-- name: ListMovies :many
SELECT id, fandango_id, title, runtime_mins, release_date, rating, url, genres, has_reserved, created_at, updated_at
FROM movies ORDER BY title;

-- name: CountMovies :one
SELECT COUNT(*) FROM movies;
