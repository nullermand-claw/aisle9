# Reservations Runbook

Operational guide for the automated agent running `aisle9 reservations`.

## Quick Start

```bash
./aisle9 reservations -c config.yaml --workers 2 -v
```

Always start with **2 workers**. Scale up gradually using `ctl` commands only after confirming stability.

## Runtime Control

While a run is active, use `./aisle9 ctl <command>` from another terminal:

| Command | Example | Notes |
|---------|---------|-------|
| `status` | `./aisle9 ctl status` | JSON with progress, errors, throughput |
| `set-workers N` | `./aisle9 ctl set-workers 4` | Scale workers up or down |
| `set-delay MIN MAX` | `./aisle9 ctl set-delay 500 1000` | Delay range in ms between requests |
| `set-timeout N` | `./aisle9 ctl set-timeout 60` | HTTP timeout in seconds |
| `stop` | `./aisle9 ctl stop` | Graceful drain (finish current items) |
| `stop-now` | `./aisle9 ctl stop-now` | Immediate cancel |

The control socket is at `db/ctl.sock`.

## Scaling Procedure

**This is critical. Fandango uses Cloudflare. Aggressive scraping leads to 48-hour IP bans.**

1. Start with **2 workers**, delay **1000-3000ms** (the defaults)
2. Monitor for **60 seconds** — check `ctl status` for errors
3. If zero Cloudflare errors (no 403s or 429s), scale to **3 workers**
4. Wait **60 seconds**, check again
5. Continue adding **1 worker at a time** with 60s observation windows
6. Safe ceiling observed: **6 workers** with 1000-3000ms delays

### Observed Throughput by Worker Count

| Workers | Items/sec | Notes |
|---------|-----------|-------|
| 2 | ~0.77 | Conservative starting point |
| 3 | ~0.74 | Marginal improvement (delay-bound) |
| 4 | ~1.11 | Noticeable improvement |
| 5 | ~1.31 | Good throughput |
| 6 | ~1.54 | Highest tested safely |

At 6 workers with default delays, a 685-item queue completes in ~10 minutes.

## Error Types

### HTTP 404 (Expected)
Stale showtime hash codes from past days. These are harmless — the showtime no longer exists on Fandango. Typical rate: **15-17%** of items. These will decrease if stale showtimes are pruned from the database.

### Cloudflare Blocks (403/429)
**If you see ANY 403 or 429 responses, immediately:**
1. `./aisle9 ctl set-workers 1`
2. `./aisle9 ctl set-delay 3000 5000`
3. Wait 5 minutes before resuming
4. If blocks continue, `./aisle9 ctl stop` and wait at least 30 minutes

A ban lasts **48 hours**. There is no recovery shortcut.

### SQLITE_BUSY (Should Not Occur)
All DB writes are serialized (single connection, batch mark-working upfront). If these appear, something is wrong with the write pattern — investigate before continuing.

## ETag Optimization

The client uses HTTP HEAD requests to cheaply check if a seatmap has changed before doing a full GET. This only applies when a prior ETag exists (i.e., not the first run for a given showtime). When the ETag is unchanged, the previous reservation observation is copied forward with a new `run_id` and `observed_at` timestamp to maintain a continuous timeseries.

## Resuming Interrupted Runs

If a run is interrupted (Ctrl-C, `ctl stop`, crash):

```bash
./aisle9 reservations --resume -c config.yaml --workers 2 -v
```

This finds the most recent incomplete run and re-queues any unfinished items.

## Config Defaults

```yaml
reservations:
  base_url: "https://www.fandango.com"
  delay_min_ms: 1000
  delay_max_ms: 3000
  timeout_sec: 30
  workers: 1
```

Override workers at the CLI (`--workers N`) rather than in config, so the default stays conservative.

## Logs

Log files are written to the configured `log_dir` (default: `logs/`) as JSONL:
```
logs/reservations-<run-id>.jsonl
```

Key log messages to monitor:
- `"msg":"fetch_seatmap_failed"` — check the `err` field for error type
- `"msg":"http_response"` with `"status":403` or `"status":429` — Cloudflare block
- `"msg":"collect_complete"` — final summary with written/skipped/errors counts
- `"msg":"run_complete"` — successful finish with total elapsed time

## Single Showtime Mode

To test or debug a specific showtime:

```bash
./aisle9 reservations --showtime <hash_code> -c config.yaml -v
```

The hash code is the `v2-...` string from the showtimes table, **not** the database row UUID.
