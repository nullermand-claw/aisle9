# Showtimes Scraper Design

## Overview

Aisle9 is a CLI tool for collecting movie showtime data from Fandango to build reservation timeseries. This initial version implements a `showtimes` command that parses the `/napi/theaterswithshowtimes` API response and stores theaters, movies, and showtimes in SQLite.

**Constraint:** Fandango sits behind Cloudflare and aggressively blocks IPs. Live API calls are currently blocked. The tool accepts local JSON files as input via `--file` flag.

## Architecture

**Approach:** Monolithic scrape-and-store with worker/writer pattern.

One `showtimes` command that fetches (or loads from file) the theaterswithshowtimes response, parses it into domain models, and writes to SQLite via a single-writer goroutine. The worker/writer pattern is established from the start to support future seat map fetching (multiple concurrent workers).

```
showtimes cmd (--file or HTTP)
    │
    ▼
  Fetch → raw JSON
    │
    ▼
  Parse → flatten hierarchy → domain models
    │          apply edge case handling
    ▼
  Writer goroutine → SQLite (single transaction)
```

## Tech Stack

- Go 1.24+ with Cobra CLI
- SQLite via modernc.org/sqlite (pure Go, no CGO)
- sqlc for type-safe SQL generation
- gRPC (skeleton for future dashboard)
- Bubbletea/Lipgloss (future TUI)
- slog for structured logging

## Project Structure

```
aisle9/
├── cmd/
│   ├── root.go              # Root cobra command, global flags
│   └── showtimes.go         # 'showtimes' subcommand
├── internal/
│   ├── fandango/
│   │   ├── client.go        # HTTP client (rate limiting, User-Agent, ETag)
│   │   ├── showtimes.go     # Response types + parsing
│   │   └── showtimes_test.go
│   ├── model/
│   │   └── model.go         # Domain types
│   ├── store/
│   │   ├── schema.sql       # DDL
│   │   ├── queries/         # sqlc query files
│   │   │   ├── theaters.sql
│   │   │   ├── movies.sql
│   │   │   ├── showtimes.sql
│   │   │   └── runs.sql
│   │   └── db/              # sqlc generated output
│   ├── config/
│   │   └── config.go        # YAML config loading
│   ├── dashpb/              # gRPC protobuf (skeleton)
│   │   └── dash.proto
│   └── worker/
│       └── worker.go        # Worker/writer infrastructure
├── tools/
│   └── testserver/          # Each tool in its own subdirectory
├── main.go
├── go.mod
├── Makefile
├── config.yaml
├── sqlc.yaml
└── CLAUDE.md
```

## Database Schema

All tables use UUIDv7 primary keys.

### theaters

| Column | Type | Notes |
|--------|------|-------|
| id | TEXT PK | UUIDv7 |
| fandango_id | TEXT UNIQUE NOT NULL | e.g. "AADAF" |
| name | TEXT NOT NULL | |
| chain_code | TEXT | e.g. "AFC" |
| chain_name | TEXT | e.g. "Angelika Film Center" |
| address | TEXT | Full address string |
| city | TEXT | |
| state | TEXT | |
| zip_code | TEXT | |
| latitude | REAL | |
| longitude | REAL | |
| is_open | INTEGER | 1=open, 0=closed |
| url | TEXT | Fandango theater URL |
| created_at | DATETIME | Auto-set |
| updated_at | DATETIME | Auto-set, updated on upsert |

Dedup: `INSERT ON CONFLICT(fandango_id) DO UPDATE`

### movies

| Column | Type | Notes |
|--------|------|-------|
| id | TEXT PK | UUIDv7 |
| fandango_id | TEXT UNIQUE NOT NULL | Numeric string |
| title | TEXT NOT NULL | |
| runtime_mins | INTEGER | Nullable (some movies missing) |
| release_date | TEXT | YYYY-MM-DD |
| rating | TEXT | Normalized (PG13 → PG-13) |
| url | TEXT | |
| genres | TEXT | JSON array as text |
| has_reserved | INTEGER | 0 or 1 |
| created_at | DATETIME | Auto-set |
| updated_at | DATETIME | Auto-set, updated on upsert |

Dedup: `INSERT ON CONFLICT(fandango_id) DO UPDATE`

### showtimes

| Column | Type | Notes |
|--------|------|-------|
| id | TEXT PK | UUIDv7 |
| theater_id | TEXT FK → theaters | |
| movie_id | TEXT FK → movies | |
| run_id | TEXT FK → runs | |
| ticketing_date | TEXT NOT NULL | ISO datetime from API |
| expired | INTEGER | 0 or 1 |
| has_matinee_msg | INTEGER | 0 or 1 |
| showtime_hash_code | TEXT NOT NULL | Used for future seat map lookups |
| showtime_type | TEXT | "available", "pastshowtime", "disabled", "soldout" |
| film_format | TEXT | "Standard", "IMAX", etc. |
| film_format_header | TEXT | From amenityGroup |
| observed_at | DATETIME NOT NULL | When this record was collected |
| created_at | DATETIME | Auto-set |

**Append-only.** Each scrape run creates new showtime rows. The `run_id` links observations to their collection run.

### runs

| Column | Type | Notes |
|--------|------|-------|
| id | TEXT PK | UUIDv7 |
| command | TEXT NOT NULL | e.g. "showtimes" |
| args | TEXT | JSON of command args |
| status | TEXT | "running", "completed", "failed" |
| started_at | DATETIME NOT NULL | |
| finished_at | DATETIME | |
| items_total | INTEGER | |
| items_done | INTEGER | |
| errors | INTEGER | |

## Fandango Response Parsing

### Response Structure

```
ShowtimesResponse
└── theaters[]
    ├── Theater metadata (name, chain, geo, address...)
    └── movies[]
        ├── Movie metadata (title, runtime, rating, genres...)
        └── variants[]
            └── amenityGroups[]
                ├── hasReservedSeating, filmFormatHeader
                └── showtimes[]
                    └── Showtime metadata (date, hashCode, type, format...)
```

### Edge Case Handling

1. **Empty movies array:** Skip theaters with `hasShowtimes: true` but no movies. Still insert the theater record.
2. **Closed theaters:** If `isTemporarilyClosed: true`, store the theater (with `is_open=0`) but skip its showtimes.
3. **Rating normalization:** `PG13` → `PG-13`, etc.
4. **Missing runtime:** Store as NULL, don't error.
5. **Genre inconsistencies:** Store as-is (no normalization), they're display-only.

## Configuration

```yaml
database: db/aisle9.db
log_dir: logs

showtimes:
  base_url: https://www.fandango.com
  zip_code: "10022"
  date: ""           # defaults to today
  limit: 10000
  delay_min_ms: 500
  delay_max_ms: 1000
```

CLI flags `--file`, `--date`, `--zip` override config values.

## gRPC Skeleton

```protobuf
service Dashboard {
  rpc GetRunStatus(RunStatusRequest) returns (RunStatusResponse);
}
```

Defined but not started by the `showtimes` command. Establishes the pattern for future TUI dashboard.

## Future Extensions (Not In Scope)

- Seat map fetching (`/napi/seatMap/{hashCode}`) — will add reservations tracking
- Multiple zip codes — currently hardcoded to 10022
- TUI dashboard — Bubbletea UI connecting via gRPC
- Movie tracking — separate logic to detect new movies
- Live Fandango API calls — blocked by Cloudflare, using local JSON
