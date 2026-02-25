-- name: InsertShowtime :one
INSERT INTO showtimes (id, theater_id, movie_id, run_id, ticketing_date, expired, has_matinee_msg, showtime_hash_code, showtime_type, film_format, film_format_header, etag, observed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: CountShowtimesByRunID :one
SELECT COUNT(*) FROM showtimes WHERE run_id = ?;

-- name: ListShowtimesByRunID :many
SELECT id, theater_id, movie_id, run_id, ticketing_date, expired, has_matinee_msg, showtime_hash_code, showtime_type, film_format, film_format_header, etag, observed_at, created_at
FROM showtimes WHERE run_id = ? ORDER BY ticketing_date;

-- name: GetShowtimeByHashCode :one
SELECT s.showtime_hash_code, s.theater_id, s.movie_id, s.ticketing_date, s.showtime_type
FROM showtimes s
WHERE s.showtime_hash_code = ?
ORDER BY s.observed_at DESC
LIMIT 1;

-- name: ListDistinctHashCodes :many
SELECT s.showtime_hash_code, s.theater_id, s.movie_id, s.ticketing_date, s.showtime_type
FROM showtimes s
INNER JOIN (
    SELECT showtime_hash_code, MAX(observed_at) AS max_observed
    FROM showtimes
    WHERE expired = 0
      AND ticketing_date > strftime('%Y-%m-%dT%H:%M:%fZ','now')
    GROUP BY showtime_hash_code
) latest ON s.showtime_hash_code = latest.showtime_hash_code
       AND s.observed_at = latest.max_observed
WHERE s.expired = 0
  AND s.ticketing_date > strftime('%Y-%m-%dT%H:%M:%fZ','now')
ORDER BY s.ticketing_date;
