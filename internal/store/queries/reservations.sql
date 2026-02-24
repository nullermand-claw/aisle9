-- name: InsertReservation :one
INSERT INTO reservations (id, theater_id, movie_id, showtime_hash_code, ticketing_date, showtime_type, observed_at, available, occupied, price_cents, etag, run_id, occupied_seats)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: LatestETagByHashCode :one
SELECT etag FROM reservations
WHERE showtime_hash_code = ?
ORDER BY observed_at DESC
LIMIT 1;
