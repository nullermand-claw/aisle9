-- name: InsertQueueItem :exec
INSERT INTO reservations_q (id, run_id, showtime_hash_code, theater_id, movie_id, ticketing_date, showtime_type, etag, status)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'pending');

-- name: ListPendingQueueItems :many
SELECT id, run_id, showtime_hash_code, theater_id, movie_id, ticketing_date, showtime_type, etag, status
FROM reservations_q
WHERE run_id = ? AND status = 'pending'
ORDER BY created_at;

-- name: UpdateQueueItemStatus :exec
UPDATE reservations_q SET status = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id = ?;

-- name: ResetWorkingToPending :exec
UPDATE reservations_q SET status = 'pending', updated_at = strftime('%Y-%m-%dT%H:%M:%fZ','now')
WHERE run_id = ? AND status = 'working';
