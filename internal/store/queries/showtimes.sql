-- name: InsertShowtime :one
INSERT INTO showtimes (id, theater_id, movie_id, run_id, ticketing_date, expired, has_matinee_msg, showtime_hash_code, showtime_type, film_format, film_format_header, observed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: CountShowtimesByRunID :one
SELECT COUNT(*) FROM showtimes WHERE run_id = ?;

-- name: ListShowtimesByRunID :many
SELECT id, theater_id, movie_id, run_id, ticketing_date, expired, has_matinee_msg, showtime_hash_code, showtime_type, film_format, film_format_header, observed_at, created_at
FROM showtimes WHERE run_id = ? ORDER BY ticketing_date;
