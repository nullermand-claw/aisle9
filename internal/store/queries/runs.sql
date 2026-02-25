-- name: StartRun :one
INSERT INTO runs (id, command, args, status, started_at)
VALUES (?, ?, ?, 'running', ?)
RETURNING id;

-- name: FinishRun :exec
UPDATE runs SET status = 'completed', finished_at = ?, items_done = ?, errors = ? WHERE id = ?;

-- name: FailRun :exec
UPDATE runs SET status = 'failed', finished_at = ?, items_done = ?, errors = ? WHERE id = ?;

-- name: UpdateRunTotals :exec
UPDATE runs SET items_total = ?, items_done = ?, errors = ? WHERE id = ?;

-- name: GetRun :one
SELECT id, command, args, status, started_at, finished_at, items_total, items_done, errors
FROM runs WHERE id = ?;

-- name: ListRecentRuns :many
SELECT id, command, args, status, started_at, finished_at, items_total, items_done, errors
FROM runs ORDER BY started_at DESC LIMIT 20;

-- name: FindIncompleteRun :one
SELECT id, command, args, status, started_at, finished_at, items_total, items_done, errors
FROM runs
WHERE command = ? AND status = 'running'
ORDER BY started_at DESC
LIMIT 1;
