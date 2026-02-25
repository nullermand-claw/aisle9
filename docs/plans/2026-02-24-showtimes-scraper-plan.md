# Showtimes Scraper Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Build a Go CLI that parses Fandango's theaterswithshowtimes API response and stores theaters, movies, and showtimes in SQLite.

**Architecture:** Single `showtimes` Cobra subcommand that reads from a local JSON file (or future HTTP), parses the nested Fandango response, flattens it into domain models, and writes to SQLite via a worker/writer goroutine pattern. sqlc generates type-safe queries. UUIDv7 primary keys throughout.

**Tech Stack:** Go 1.24, Cobra, sqlc, modernc.org/sqlite (pure Go), google/uuid, gRPC (skeleton), slog

**Design Doc:** `docs/plans/2026-02-24-showtimes-scraper-design.md`

**Reference project:** `/home/nano-claw/aisle9-backup/` — use for reference ONLY, do not replicate logic.

---

### Task 1: Project Scaffolding

**Files:**
- Create: `go.mod`
- Create: `main.go`
- Create: `Makefile`
- Create: `sqlc.yaml`
- Create: `config.yaml`
- Create: `CLAUDE.md`

**Step 1: Initialize go module**

Run: `go mod init github.com/nano-claw/aisle9`

**Step 2: Create main.go**

```go
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/nano-claw/aisle9/cmd"
	"github.com/spf13/cobra"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	root := cmd.NewRoot(version)

	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

**Step 3: Create cmd/root.go**

```go
package cmd

import "github.com/spf13/cobra"

func NewRoot(version string) *cobra.Command {
	root := &cobra.Command{
		Use:   "aisle9",
		Short: "Track movie showtime data over time",
	}

	root.PersistentFlags().StringP("config", "c", "config.yaml", "config file path")

	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version",
		Run:   func(cmd *cobra.Command, args []string) { cmd.Println(version) },
	})

	return root
}
```

**Step 4: Create Makefile**

```makefile
BINARY := aisle9
DB     := db/aisle9.db

.PHONY: build test clean sqlc proto

build:
	go build -o $(BINARY) .

test:
	go test ./...

clean:
	rm -f $(BINARY)

sqlc:
	sqlc generate

proto:
	protoc --go_out=paths=source_relative:. --go-grpc_out=paths=source_relative:. internal/dashpb/dashboard.proto
```

**Step 5: Create sqlc.yaml**

```yaml
version: "2"
sql:
  - engine: "sqlite"
    schema: "internal/store/schema.sql"
    queries: "internal/store/queries"
    gen:
      go:
        package: "db"
        out: "internal/store/db"
        emit_pointers_for_null_types: true
```

**Step 6: Create config.yaml**

```yaml
database: db/aisle9.db
log_dir: logs

showtimes:
  base_url: https://www.fandango.com
  zip_code: "10022"
  date: ""
  limit: 10000
  delay_min_ms: 500
  delay_max_ms: 1000
```

**Step 7: Create CLAUDE.md**

```markdown
# CLAUDE.md

This file provides guidance to Claude Code when working with code in this repository.

## Project Overview

Aisle9 is a Go CLI that collects movie showtime data from Fandango to build reservation timeseries. Data is stored in SQLite.

## Commands

```bash
# Build
go build -o aisle9 .

# Test
go test ./...
go test ./internal/fandango/ -v

# Run
./aisle9 showtimes -c config.yaml --file data.json
./aisle9 showtimes -c config.yaml --file data.json --date 2026-02-28

# Code generation
make sqlc    # regenerate sqlc queries
make proto   # regenerate gRPC protobuf
```

## Architecture

Go 1.24 CLI using Cobra. Internal packages:

- **`internal/fandango/`** — Fandango API response types and parsing
- **`internal/model/`** — Domain types: Theater, Movie, Showtime, Run
- **`internal/config/`** — YAML config loading with defaults
- **`internal/store/`** — SQLite store (pure-Go driver, WAL mode). Uses sqlc-generated queries.
- **`internal/dashpb/`** — gRPC protobuf (skeleton)
- **`cmd/`** — Cobra subcommands

## Conventions

- Use sqlc for SQL query generation
- No CGO dependencies (use modernc.org/sqlite)
- UUIDv7 for all primary keys
- Tools go in `tools/` directory, each in its own subdirectory
- Do NOT include "Co-Authored-By: Claude" lines in git commit messages
```

**Step 8: Install dependencies and verify build**

Run: `go get github.com/spf13/cobra@latest github.com/google/uuid@latest modernc.org/sqlite@latest gopkg.in/yaml.v3@latest`
Run: `go build ./...`
Expected: Build succeeds with no errors

**Step 9: Commit**

```bash
git init
git add go.mod go.sum main.go cmd/root.go Makefile sqlc.yaml config.yaml CLAUDE.md docs/
git commit -m "feat: project scaffolding with cobra CLI skeleton"
```

---

### Task 2: Test Fixture + Domain Models

**Files:**
- Create: `internal/fandango/testdata/showtimes_response.json`
- Create: `internal/model/model.go`

**Step 1: Create test fixture**

Create `internal/fandango/testdata/showtimes_response.json` — a minimal but realistic fixture with:
- 3 theaters (one open with movies, one open with zero movies, one temporarily closed with movies)
- 3 movies (one with missing runtime, one with "PG13" rating, one normal)
- Multiple variants/amenityGroups/showtimes including expired, available, disabled types
- Reserved and non-reserved seating

The fixture must match the real Fandango JSON structure from `data_10022.md`. Key fields per theater: `name`, `chainCode`, `chainName`, `address1`, `city`, `state`, `geo.latitude`, `geo.longitude`, `hasShowtimes`, `isOpen` (derived from `isTemporarilyClosed`), `slug`, `fandangoId`, `movies[]`. Key fields per movie: `id`, `title`, `runtime`, `releaseDate`, `rating`, `movieUrl`, `genres`, `variants[].amenityGroups[].hasReservedSeating`, `variants[].amenityGroups[].filmFormatHeader`, `variants[].amenityGroups[].showtimes[]`. Key fields per showtime: `date`, `expired` (note: this is NOT a field — expiry is derived from `type == "pastshowtime"`), `hasMatineeMessage`, `showtimeHashCode`, `type`, `filmFormat`.

```json
{
  "theaters": [
    {
      "name": "Cinema 123 by Angelika",
      "chainCode": "AFC",
      "chainName": "Angelika Film Center",
      "address1": "1001 Third Ave.",
      "city": "New York",
      "state": "NY",
      "geo": {"latitude": 40.7617, "longitude": -73.9667},
      "hasShowtimes": true,
      "isTemporarilyClosed": false,
      "slug": "cinema-123-by-angelika-new-york-ny-10022",
      "fandangoId": "AADAF",
      "movies": [
        {
          "id": 239629,
          "title": "GOAT",
          "runtime": "120",
          "releaseDate": "2026-02-28",
          "rating": "PG13",
          "movieUrl": "/goat-2026-239629/movie-overview",
          "genres": ["Action", "Drama"],
          "variants": [
            {
              "amenityGroups": [
                {
                  "hasReservedSeating": true,
                  "filmFormatHeader": "Standard",
                  "showtimes": [
                    {
                      "date": "2026-02-28T14:00",
                      "hasMatineeMessage": true,
                      "showtimeHashCode": "abc123hash",
                      "type": "available",
                      "filmFormat": "Standard"
                    },
                    {
                      "date": "2026-02-28T10:00",
                      "hasMatineeMessage": false,
                      "showtimeHashCode": "def456hash",
                      "type": "pastshowtime",
                      "filmFormat": "Standard"
                    }
                  ]
                }
              ]
            },
            {
              "amenityGroups": [
                {
                  "hasReservedSeating": true,
                  "filmFormatHeader": "IMAX",
                  "showtimes": [
                    {
                      "date": "2026-02-28T19:00",
                      "hasMatineeMessage": false,
                      "showtimeHashCode": "ghi789hash",
                      "type": "available",
                      "filmFormat": "IMAX"
                    }
                  ]
                }
              ]
            }
          ]
        },
        {
          "id": 243795,
          "title": "Oscar Nominated Shorts",
          "runtime": "",
          "releaseDate": "2026-02-14",
          "rating": "NR",
          "movieUrl": "/oscar-nominated-shorts-2026-243795/movie-overview",
          "genres": ["Documentary"],
          "variants": [
            {
              "amenityGroups": [
                {
                  "hasReservedSeating": false,
                  "filmFormatHeader": "Standard",
                  "showtimes": [
                    {
                      "date": "2026-02-28T16:00",
                      "hasMatineeMessage": false,
                      "showtimeHashCode": "jkl012hash",
                      "type": "available",
                      "filmFormat": "Standard"
                    }
                  ]
                }
              ]
            }
          ]
        }
      ]
    },
    {
      "name": "The Screening Room",
      "chainCode": "",
      "chainName": "",
      "address1": "100 Main St",
      "city": "Brooklyn",
      "state": "NY",
      "geo": {"latitude": 40.6892, "longitude": -73.9857},
      "hasShowtimes": true,
      "isTemporarilyClosed": false,
      "slug": "the-screening-room-brooklyn-ny",
      "fandangoId": "BBXYZ",
      "movies": []
    },
    {
      "name": "AMC Painters Crossing 9",
      "chainCode": "AMC",
      "chainName": "AMC Theatres",
      "address1": "500 Painters Crossing",
      "city": "Chadds Ford",
      "state": "PA",
      "geo": {"latitude": 39.8726, "longitude": -75.5915},
      "hasShowtimes": true,
      "isTemporarilyClosed": true,
      "slug": "amc-painters-crossing-9-chadds-ford-pa",
      "fandangoId": "AANJP",
      "movies": [
        {
          "id": 241479,
          "title": "Avatar: Fire and Ash",
          "runtime": "165",
          "releaseDate": "2026-03-15",
          "rating": "PG-13",
          "movieUrl": "/avatar-fire-and-ash-2026-241479/movie-overview",
          "genres": ["Action", "Adventure", "Sci-Fi"],
          "variants": [
            {
              "amenityGroups": [
                {
                  "hasReservedSeating": true,
                  "filmFormatHeader": "Standard",
                  "showtimes": [
                    {
                      "date": "2026-02-28T20:00",
                      "hasMatineeMessage": false,
                      "showtimeHashCode": "mno345hash",
                      "type": "disabled",
                      "filmFormat": "Standard"
                    }
                  ]
                }
              ]
            }
          ]
        }
      ]
    }
  ]
}
```

**Step 2: Create domain models**

Create `internal/model/model.go`:

```go
package model

import "time"

type Theater struct {
	ID         string
	FandangoID string
	Name       string
	ChainCode  string
	ChainName  string
	Address    string
	City       string
	State      string
	ZipCode    string
	Latitude   float64
	Longitude  float64
	IsOpen     bool
	URL        string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type Movie struct {
	ID          string
	FandangoID  string
	Title       string
	RuntimeMins *int
	ReleaseDate string
	Rating      string
	URL         string
	Genres      string // JSON array as text
	HasReserved bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Showtime struct {
	ID               string
	TheaterID        string
	MovieID          string
	RunID            string
	TicketingDate    string
	Expired          bool
	HasMatineeMsg    bool
	ShowtimeHashCode string
	ShowtimeType     string
	FilmFormat       string
	FilmFormatHeader string
	ObservedAt       time.Time
	CreatedAt        time.Time
}

type Run struct {
	ID         string
	Command    string
	Args       string
	Status     string // running, completed, failed
	StartedAt  time.Time
	FinishedAt *time.Time
	ItemsTotal int
	ItemsDone  int
	Errors     int
}
```

**Step 3: Verify it compiles**

Run: `go build ./internal/model/`
Expected: Compiles with no errors

**Step 4: Commit**

```bash
git add internal/model/model.go internal/fandango/testdata/showtimes_response.json
git commit -m "feat: add domain models and test fixture"
```

---

### Task 3: Fandango Response Types + Parsing

**Files:**
- Create: `internal/fandango/showtimes.go`
- Create: `internal/fandango/showtimes_test.go`

**Step 1: Write the failing test**

Create `internal/fandango/showtimes_test.go`:

```go
package fandango

import (
	"os"
	"testing"
)

func loadFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/showtimes_response.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParseShowtimesResponse(t *testing.T) {
	data := loadFixture(t)
	resp, err := ParseShowtimesResponse(data)
	if err != nil {
		t.Fatalf("ParseShowtimesResponse: %v", err)
	}
	if len(resp.Theaters) != 3 {
		t.Fatalf("expected 3 theaters, got %d", len(resp.Theaters))
	}
}

func TestExtractTheaters(t *testing.T) {
	data := loadFixture(t)
	resp, err := ParseShowtimesResponse(data)
	if err != nil {
		t.Fatal(err)
	}

	theaters := ExtractTheaters(resp)
	if len(theaters) != 3 {
		t.Fatalf("expected 3 theaters, got %d", len(theaters))
	}

	// First theater: open, has movies
	th := theaters[0]
	if th.Name != "Cinema 123 by Angelika" {
		t.Errorf("theater[0].Name = %q", th.Name)
	}
	if th.FandangoID != "AADAF" {
		t.Errorf("theater[0].FandangoID = %q", th.FandangoID)
	}
	if th.ChainCode != "AFC" {
		t.Errorf("theater[0].ChainCode = %q", th.ChainCode)
	}
	if !th.IsOpen {
		t.Error("theater[0] should be open")
	}
	if th.Latitude != 40.7617 {
		t.Errorf("theater[0].Latitude = %f", th.Latitude)
	}

	// Third theater: temporarily closed
	if theaters[2].IsOpen {
		t.Error("theater[2] should be closed (isTemporarilyClosed)")
	}
}

func TestExtractMovies(t *testing.T) {
	data := loadFixture(t)
	resp, err := ParseShowtimesResponse(data)
	if err != nil {
		t.Fatal(err)
	}

	movies := ExtractMovies(resp)
	// Should have 3 unique movies across all theaters
	if len(movies) != 3 {
		t.Fatalf("expected 3 movies, got %d", len(movies))
	}

	// Find GOAT movie and check rating normalization
	var goat *ExtractedMovie
	var shorts *ExtractedMovie
	for i := range movies {
		if movies[i].Title == "GOAT" {
			goat = &movies[i]
		}
		if movies[i].Title == "Oscar Nominated Shorts" {
			shorts = &movies[i]
		}
	}

	if goat == nil {
		t.Fatal("GOAT movie not found")
	}
	if goat.Rating != "PG-13" {
		t.Errorf("GOAT rating not normalized: got %q, want %q", goat.Rating, "PG-13")
	}
	if goat.RuntimeMins == nil || *goat.RuntimeMins != 120 {
		t.Errorf("GOAT runtime: got %v", goat.RuntimeMins)
	}

	if shorts == nil {
		t.Fatal("Oscar Nominated Shorts not found")
	}
	if shorts.RuntimeMins != nil {
		t.Errorf("Shorts should have nil runtime, got %d", *shorts.RuntimeMins)
	}
}

func TestExtractShowtimes(t *testing.T) {
	data := loadFixture(t)
	resp, err := ParseShowtimesResponse(data)
	if err != nil {
		t.Fatal(err)
	}

	showtimes := ExtractShowtimes(resp)
	// Theater 1 (AADAF): 3 showtimes from GOAT (2 standard + 1 IMAX) + 1 from Shorts (non-reserved, should be included)
	// Theater 2 (BBXYZ): 0 movies, 0 showtimes
	// Theater 3 (AANJP): closed, showtimes should be SKIPPED
	// Total: 4 showtimes
	if len(showtimes) != 4 {
		t.Fatalf("expected 4 showtimes, got %d", len(showtimes))
	}

	// Check that no showtimes come from the closed theater
	for _, st := range showtimes {
		if st.TheaterFandangoID == "AANJP" {
			t.Error("should not extract showtimes from closed theater AANJP")
		}
	}

	// Check expired detection
	var foundExpired bool
	for _, st := range showtimes {
		if st.ShowtimeHashCode == "def456hash" {
			foundExpired = true
			if !st.Expired {
				t.Error("showtime def456hash should be expired (type=pastshowtime)")
			}
		}
	}
	if !foundExpired {
		t.Error("expired showtime def456hash not found")
	}

	// Check film format header propagation
	var foundIMAX bool
	for _, st := range showtimes {
		if st.ShowtimeHashCode == "ghi789hash" {
			foundIMAX = true
			if st.FilmFormatHeader != "IMAX" {
				t.Errorf("IMAX showtime header = %q", st.FilmFormatHeader)
			}
		}
	}
	if !foundIMAX {
		t.Error("IMAX showtime ghi789hash not found")
	}
}

func TestNormalizeRating(t *testing.T) {
	tests := []struct {
		input, want string
	}{
		{"PG13", "PG-13"},
		{"PG-13", "PG-13"},
		{"R", "R"},
		{"NR", "NR"},
		{"G", "G"},
		{"PG", "PG"},
		{"NC17", "NC-17"},
		{"", ""},
	}
	for _, tt := range tests {
		got := NormalizeRating(tt.input)
		if got != tt.want {
			t.Errorf("NormalizeRating(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/fandango/ -v`
Expected: FAIL — functions don't exist yet

**Step 3: Write the implementation**

Create `internal/fandango/showtimes.go`:

```go
package fandango

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// --- Fandango API response types ---

type ShowtimesResponse struct {
	Theaters []APITheater `json:"theaters"`
}

type APITheater struct {
	Name                string     `json:"name"`
	ChainCode           string     `json:"chainCode"`
	ChainName           string     `json:"chainName"`
	Address1            string     `json:"address1"`
	City                string     `json:"city"`
	State               string     `json:"state"`
	Geo                 GeoPoint   `json:"geo"`
	HasShowtimes        bool       `json:"hasShowtimes"`
	IsTemporarilyClosed bool       `json:"isTemporarilyClosed"`
	Slug                string     `json:"slug"`
	FandangoID          string     `json:"fandangoId"`
	Movies              []APIMovie `json:"movies"`
}

type GeoPoint struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type APIMovie struct {
	ID          int          `json:"id"`
	Title       string       `json:"title"`
	Runtime     string       `json:"runtime"`
	ReleaseDate string       `json:"releaseDate"`
	Rating      string       `json:"rating"`
	MovieURL    string       `json:"movieUrl"`
	Genres      []string     `json:"genres"`
	Variants    []APIVariant `json:"variants"`
}

type APIVariant struct {
	AmenityGroups []APIAmenityGroup `json:"amenityGroups"`
}

type APIAmenityGroup struct {
	HasReservedSeating bool          `json:"hasReservedSeating"`
	FilmFormatHeader   string        `json:"filmFormatHeader"`
	Showtimes          []APIShowtime `json:"showtimes"`
}

type APIShowtime struct {
	Date             string `json:"date"`
	HasMatineeMsg    bool   `json:"hasMatineeMessage"`
	ShowtimeHashCode string `json:"showtimeHashCode"`
	Type             string `json:"type"`
	FilmFormat       string `json:"filmFormat"`
}

// --- Extracted domain types (flat, ready for DB insertion) ---

type ExtractedTheater struct {
	FandangoID string
	Name       string
	ChainCode  string
	ChainName  string
	Address    string
	City       string
	State      string
	Latitude   float64
	Longitude  float64
	IsOpen     bool
	URL        string
}

type ExtractedMovie struct {
	FandangoID  string
	Title       string
	RuntimeMins *int
	ReleaseDate string
	Rating      string
	URL         string
	Genres      string // JSON array as text
	HasReserved bool
}

type ExtractedShowtime struct {
	TheaterFandangoID string
	MovieFandangoID   string
	TicketingDate     string
	Expired           bool
	HasMatineeMsg     bool
	ShowtimeHashCode  string
	ShowtimeType      string
	FilmFormat        string
	FilmFormatHeader  string
}

// ParseShowtimesResponse unmarshals raw JSON into the API response struct.
func ParseShowtimesResponse(data []byte) (*ShowtimesResponse, error) {
	var resp ShowtimesResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parsing showtimes response: %w", err)
	}
	return &resp, nil
}

// ExtractTheaters returns flat theater records from the API response.
func ExtractTheaters(resp *ShowtimesResponse) []ExtractedTheater {
	theaters := make([]ExtractedTheater, 0, len(resp.Theaters))
	for _, t := range resp.Theaters {
		url := ""
		if t.Slug != "" && t.FandangoID != "" {
			url = "/" + t.Slug + "/" + t.FandangoID + "/theater-page"
		}
		theaters = append(theaters, ExtractedTheater{
			FandangoID: t.FandangoID,
			Name:       strings.TrimSpace(t.Name),
			ChainCode:  t.ChainCode,
			ChainName:  t.ChainName,
			Address:    t.Address1,
			City:       t.City,
			State:      t.State,
			Latitude:   t.Geo.Latitude,
			Longitude:  t.Geo.Longitude,
			IsOpen:     !t.IsTemporarilyClosed,
			URL:        url,
		})
	}
	return theaters
}

// ExtractMovies returns deduplicated flat movie records from the API response.
// Movies may appear in multiple theaters; dedup by fandango ID.
func ExtractMovies(resp *ShowtimesResponse) []ExtractedMovie {
	seen := make(map[string]bool)
	var movies []ExtractedMovie

	for _, t := range resp.Theaters {
		for _, m := range t.Movies {
			fid := strconv.Itoa(m.ID)
			if seen[fid] {
				continue
			}
			seen[fid] = true

			var runtimeMins *int
			if m.Runtime != "" {
				if r, err := strconv.Atoi(m.Runtime); err == nil {
					runtimeMins = &r
				}
			}

			genresJSON, _ := json.Marshal(m.Genres)

			// Check if any amenity group has reserved seating
			hasReserved := false
			for _, v := range m.Variants {
				for _, ag := range v.AmenityGroups {
					if ag.HasReservedSeating {
						hasReserved = true
					}
				}
			}

			movies = append(movies, ExtractedMovie{
				FandangoID:  fid,
				Title:       m.Title,
				RuntimeMins: runtimeMins,
				ReleaseDate: m.ReleaseDate,
				Rating:      NormalizeRating(m.Rating),
				URL:         m.MovieURL,
				Genres:      string(genresJSON),
				HasReserved: hasReserved,
			})
		}
	}
	return movies
}

// ExtractShowtimes returns flat showtime records from the API response.
// Skips showtimes from temporarily closed theaters.
func ExtractShowtimes(resp *ShowtimesResponse) []ExtractedShowtime {
	var showtimes []ExtractedShowtime

	for _, t := range resp.Theaters {
		if t.IsTemporarilyClosed {
			continue
		}
		for _, m := range t.Movies {
			movieFID := strconv.Itoa(m.ID)
			for _, v := range m.Variants {
				for _, ag := range v.AmenityGroups {
					for _, st := range ag.Showtimes {
						if st.ShowtimeHashCode == "" {
							continue
						}
						showtimes = append(showtimes, ExtractedShowtime{
							TheaterFandangoID: t.FandangoID,
							MovieFandangoID:   movieFID,
							TicketingDate:     st.Date,
							Expired:           st.Type == "pastshowtime",
							HasMatineeMsg:     st.HasMatineeMsg,
							ShowtimeHashCode:  st.ShowtimeHashCode,
							ShowtimeType:      st.Type,
							FilmFormat:        st.FilmFormat,
							FilmFormatHeader:  ag.FilmFormatHeader,
						})
					}
				}
			}
		}
	}
	return showtimes
}

// NormalizeRating normalizes MPAA ratings (e.g. "PG13" → "PG-13").
func NormalizeRating(rating string) string {
	replacements := map[string]string{
		"PG13": "PG-13",
		"NC17": "NC-17",
	}
	if normalized, ok := replacements[rating]; ok {
		return normalized
	}
	return rating
}
```

**Step 4: Run tests to verify they pass**

Run: `go test ./internal/fandango/ -v`
Expected: All tests PASS

**Step 5: Commit**

```bash
git add internal/fandango/
git commit -m "feat: fandango response types and parsing with tests"
```

---

### Task 4: Database Schema + sqlc Queries

**Files:**
- Create: `internal/store/schema.sql`
- Create: `internal/store/queries/theaters.sql`
- Create: `internal/store/queries/movies.sql`
- Create: `internal/store/queries/showtimes.sql`
- Create: `internal/store/queries/runs.sql`

**Step 1: Create schema.sql**

```sql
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
    observed_at        DATETIME NOT NULL,
    created_at         DATETIME NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX IF NOT EXISTS idx_showtimes_theater_movie ON showtimes(theater_id, movie_id);
CREATE INDEX IF NOT EXISTS idx_showtimes_run ON showtimes(run_id);
CREATE INDEX IF NOT EXISTS idx_showtimes_observed ON showtimes(observed_at);
```

**Step 2: Create theaters.sql queries**

```sql
-- name: UpsertTheater :one
INSERT INTO theaters (id, fandango_id, name, chain_code, chain_name, address, city, state, zip_code, latitude, longitude, is_open, url)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(fandango_id) DO UPDATE SET
  name = excluded.name,
  chain_code = excluded.chain_code,
  chain_name = excluded.chain_name,
  address = CASE WHEN excluded.address = '' THEN theaters.address ELSE excluded.address END,
  city = CASE WHEN excluded.city = '' THEN theaters.city ELSE excluded.city END,
  state = CASE WHEN excluded.state = '' THEN theaters.state ELSE excluded.state END,
  latitude = excluded.latitude,
  longitude = excluded.longitude,
  is_open = excluded.is_open,
  url = CASE WHEN excluded.url = '' THEN theaters.url ELSE excluded.url END,
  updated_at = strftime('%Y-%m-%dT%H:%M:%fZ','now')
RETURNING id;

-- name: GetTheaterByFandangoID :one
SELECT id, fandango_id, name, chain_code, chain_name, address, city, state, zip_code, latitude, longitude, is_open, url, created_at, updated_at
FROM theaters WHERE fandango_id = ?;

-- name: ListTheaters :many
SELECT id, fandango_id, name, chain_code, chain_name, address, city, state, zip_code, latitude, longitude, is_open, url, created_at, updated_at
FROM theaters ORDER BY name;

-- name: CountTheaters :one
SELECT COUNT(*) FROM theaters;
```

**Step 3: Create movies.sql queries**

```sql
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
```

**Step 4: Create showtimes.sql queries**

```sql
-- name: InsertShowtime :one
INSERT INTO showtimes (id, theater_id, movie_id, run_id, ticketing_date, expired, has_matinee_msg, showtime_hash_code, showtime_type, film_format, film_format_header, observed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: CountShowtimesByRunID :one
SELECT COUNT(*) FROM showtimes WHERE run_id = ?;

-- name: ListShowtimesByRunID :many
SELECT id, theater_id, movie_id, run_id, ticketing_date, expired, has_matinee_msg, showtime_hash_code, showtime_type, film_format, film_format_header, observed_at, created_at
FROM showtimes WHERE run_id = ? ORDER BY ticketing_date;
```

**Step 5: Create runs.sql queries**

```sql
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
```

**Step 6: Install sqlc and generate code**

Run: `go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest`
Run: `make sqlc`
Expected: Files generated in `internal/store/db/`

**Step 7: Verify generated code compiles**

Run: `go build ./internal/store/...`
Expected: Compiles successfully

**Step 8: Commit**

```bash
git add internal/store/schema.sql internal/store/queries/ internal/store/db/
git commit -m "feat: database schema and sqlc-generated queries"
```

---

### Task 5: Store Layer

**Files:**
- Create: `internal/store/store.go`
- Create: `internal/store/store_test.go`

**Step 1: Write the failing test**

Create `internal/store/store_test.go`:

```go
package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nano-claw/aisle9/internal/model"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestOpenAndClose(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	// Verify DB file exists
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("DB file not created: %v", err)
	}
}

func TestUpsertTheater(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	id1, err := s.UpsertTheater(ctx, model.Theater{
		FandangoID: "AADAF",
		Name:       "Cinema 123",
		ChainCode:  "AFC",
		ChainName:  "Angelika",
		Latitude:   40.76,
		Longitude:  -73.96,
		IsOpen:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if id1 == "" {
		t.Fatal("expected non-empty ID")
	}

	// Upsert same fandango_id: should return same ID
	id2, err := s.UpsertTheater(ctx, model.Theater{
		FandangoID: "AADAF",
		Name:       "Cinema 123 Updated",
		ChainCode:  "AFC",
		ChainName:  "Angelika Film Center",
		Latitude:   40.76,
		Longitude:  -73.96,
		IsOpen:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if id2 != id1 {
		t.Errorf("upsert should return same ID: got %q, want %q", id2, id1)
	}
}

func TestUpsertMovie(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	runtime := 120
	id1, err := s.UpsertMovie(ctx, model.Movie{
		FandangoID:  "239629",
		Title:       "GOAT",
		RuntimeMins: &runtime,
		Rating:      "PG-13",
		Genres:      `["Action","Drama"]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if id1 == "" {
		t.Fatal("expected non-empty ID")
	}

	// Upsert same fandango_id
	id2, err := s.UpsertMovie(ctx, model.Movie{
		FandangoID:  "239629",
		Title:       "GOAT",
		RuntimeMins: &runtime,
		Rating:      "PG-13",
		Genres:      `["Action","Drama"]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if id2 != id1 {
		t.Errorf("upsert should return same ID: got %q, want %q", id2, id1)
	}

	// Movie with nil runtime
	id3, err := s.UpsertMovie(ctx, model.Movie{
		FandangoID: "243795",
		Title:      "Shorts",
		Rating:     "NR",
		Genres:     `["Documentary"]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if id3 == "" {
		t.Fatal("expected non-empty ID")
	}
}

func TestInsertShowtimeAndRun(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	// Create a run
	runID, err := s.StartRun(ctx, "showtimes", `{"file":"data.json"}`)
	if err != nil {
		t.Fatal(err)
	}

	// Create theater and movie
	theaterID, err := s.UpsertTheater(ctx, model.Theater{
		FandangoID: "AADAF",
		Name:       "Cinema 123",
		IsOpen:     true,
	})
	if err != nil {
		t.Fatal(err)
	}

	runtime := 120
	movieID, err := s.UpsertMovie(ctx, model.Movie{
		FandangoID:  "239629",
		Title:       "GOAT",
		RuntimeMins: &runtime,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Insert showtime
	now := time.Now().UTC()
	stID, err := s.InsertShowtime(ctx, model.Showtime{
		TheaterID:        theaterID,
		MovieID:          movieID,
		RunID:            runID,
		TicketingDate:    "2026-02-28T14:00",
		ShowtimeHashCode: "abc123hash",
		ShowtimeType:     "available",
		FilmFormat:       "Standard",
		FilmFormatHeader: "Standard",
		ObservedAt:       now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if stID == "" {
		t.Fatal("expected non-empty showtime ID")
	}

	// Finish run
	if err := s.FinishRun(ctx, runID, 1, 0); err != nil {
		t.Fatal(err)
	}

	// Verify run status
	run, err := s.GetRun(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != "completed" {
		t.Errorf("run status = %q, want %q", run.Status, "completed")
	}
	if run.ItemsDone != 1 {
		t.Errorf("run items_done = %d, want 1", run.ItemsDone)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/store/ -v`
Expected: FAIL — Store type and methods don't exist yet

**Step 3: Write the implementation**

Create `internal/store/store.go`:

```go
package store

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/nano-claw/aisle9/internal/model"
	"github.com/nano-claw/aisle9/internal/store/db"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

type Store struct {
	sqlDB   *sql.DB
	queries *db.Queries
}

func Open(dbPath string) (*Store, error) {
	if dir := filepath.Dir(dbPath); dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("creating database directory: %w", err)
		}
	}

	sqlDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}

	if _, err := sqlDB.Exec("PRAGMA journal_mode=WAL"); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("setting WAL mode: %w", err)
	}

	if _, err := sqlDB.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("setting busy timeout: %w", err)
	}

	if _, err := sqlDB.Exec(schemaSQL); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("creating schema: %w", err)
	}

	return &Store{sqlDB: sqlDB, queries: db.New(sqlDB)}, nil
}

func (s *Store) Close() error {
	return s.sqlDB.Close()
}

func (s *Store) DB() *sql.DB {
	return s.sqlDB
}

// --- Theaters ---

func (s *Store) UpsertTheater(ctx context.Context, t model.Theater) (string, error) {
	var isOpen int64
	if t.IsOpen {
		isOpen = 1
	}
	id, err := s.queries.UpsertTheater(ctx, db.UpsertTheaterParams{
		ID:         uuid.Must(uuid.NewV7()).String(),
		FandangoID: t.FandangoID,
		Name:       t.Name,
		ChainCode:  t.ChainCode,
		ChainName:  t.ChainName,
		Address:    t.Address,
		City:       t.City,
		State:      t.State,
		ZipCode:    t.ZipCode,
		Latitude:   t.Latitude,
		Longitude:  t.Longitude,
		IsOpen:     isOpen,
		Url:        t.URL,
	})
	if err != nil {
		return "", fmt.Errorf("upserting theater: %w", err)
	}
	return id, nil
}

// --- Movies ---

func (s *Store) UpsertMovie(ctx context.Context, m model.Movie) (string, error) {
	var runtimeMins *int64
	if m.RuntimeMins != nil {
		r := int64(*m.RuntimeMins)
		runtimeMins = &r
	}
	var hasReserved int64
	if m.HasReserved {
		hasReserved = 1
	}
	id, err := s.queries.UpsertMovie(ctx, db.UpsertMovieParams{
		ID:          uuid.Must(uuid.NewV7()).String(),
		FandangoID:  m.FandangoID,
		Title:       m.Title,
		RuntimeMins: runtimeMins,
		ReleaseDate: m.ReleaseDate,
		Rating:      m.Rating,
		Url:         m.URL,
		Genres:      m.Genres,
		HasReserved: hasReserved,
	})
	if err != nil {
		return "", fmt.Errorf("upserting movie: %w", err)
	}
	return id, nil
}

// --- Showtimes ---

func (s *Store) InsertShowtime(ctx context.Context, st model.Showtime) (string, error) {
	var expired, hasMatinee int64
	if st.Expired {
		expired = 1
	}
	if st.HasMatineeMsg {
		hasMatinee = 1
	}
	id, err := s.queries.InsertShowtime(ctx, db.InsertShowtimeParams{
		ID:               uuid.Must(uuid.NewV7()).String(),
		TheaterID:        st.TheaterID,
		MovieID:          st.MovieID,
		RunID:            st.RunID,
		TicketingDate:    st.TicketingDate,
		Expired:          expired,
		HasMatineeMsg:    hasMatinee,
		ShowtimeHashCode: st.ShowtimeHashCode,
		ShowtimeType:     st.ShowtimeType,
		FilmFormat:       st.FilmFormat,
		FilmFormatHeader: st.FilmFormatHeader,
		ObservedAt:       st.ObservedAt,
	})
	if err != nil {
		return "", fmt.Errorf("inserting showtime: %w", err)
	}
	return id, nil
}

// --- Runs ---

func (s *Store) StartRun(ctx context.Context, command, args string) (string, error) {
	id, err := s.queries.StartRun(ctx, db.StartRunParams{
		ID:        uuid.Must(uuid.NewV7()).String(),
		Command:   command,
		Args:      args,
		StartedAt: time.Now().UTC(),
	})
	if err != nil {
		return "", fmt.Errorf("starting run: %w", err)
	}
	return id, nil
}

func (s *Store) FinishRun(ctx context.Context, id string, itemsDone, errors int) error {
	now := time.Now().UTC()
	return s.queries.FinishRun(ctx, db.FinishRunParams{
		FinishedAt: &now,
		ItemsDone:  int64(itemsDone),
		Errors:     int64(errors),
		ID:         id,
	})
}

func (s *Store) FailRun(ctx context.Context, id string, itemsDone, errors int) error {
	now := time.Now().UTC()
	return s.queries.FailRun(ctx, db.FailRunParams{
		FinishedAt: &now,
		ItemsDone:  int64(itemsDone),
		Errors:     int64(errors),
		ID:         id,
	})
}

func (s *Store) UpdateRunTotals(ctx context.Context, id string, itemsTotal, itemsDone, errors int) error {
	return s.queries.UpdateRunTotals(ctx, db.UpdateRunTotalsParams{
		ItemsTotal: int64(itemsTotal),
		ItemsDone:  int64(itemsDone),
		Errors:     int64(errors),
		ID:         id,
	})
}

func (s *Store) GetRun(ctx context.Context, id string) (model.Run, error) {
	r, err := s.queries.GetRun(ctx, id)
	if err != nil {
		return model.Run{}, fmt.Errorf("getting run: %w", err)
	}
	return model.Run{
		ID:         r.ID,
		Command:    r.Command,
		Args:       r.Args,
		Status:     r.Status,
		StartedAt:  r.StartedAt,
		FinishedAt: r.FinishedAt,
		ItemsTotal: int(r.ItemsTotal),
		ItemsDone:  int(r.ItemsDone),
		Errors:     int(r.Errors),
	}, nil
}
```

NOTE: The exact `db.*Params` field names and types will depend on what sqlc generates from the schema and queries. The implementing engineer must adjust field names to match sqlc output (e.g., `Url` vs `URL`, `int64` vs `*int64`). Run `make sqlc` first and inspect `internal/store/db/` to see the generated types. Common adjustments:
- sqlc may generate `Url` instead of `URL` for the column name `url`
- Nullable INTEGER columns may become `*int64` in the generated params
- DATETIME columns stored as TEXT may become `time.Time` depending on sqlc config

**Step 4: Run tests to verify they pass**

Run: `go test ./internal/store/ -v`
Expected: All tests PASS

**Step 5: Commit**

```bash
git add internal/store/store.go internal/store/store_test.go
git commit -m "feat: store layer with theater/movie/showtime/run operations"
```

---

### Task 6: Config Loading

**Files:**
- Create: `internal/config/config.go`
- Create: `internal/config/config_test.go`

**Step 1: Write the failing test**

Create `internal/config/config_test.go`:

```go
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(`
database: db/test.db
log_dir: test_logs
showtimes:
  zip_code: "90210"
  delay_min_ms: 200
`), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Database != "db/test.db" {
		t.Errorf("Database = %q", cfg.Database)
	}
	if cfg.LogDir != "test_logs" {
		t.Errorf("LogDir = %q", cfg.LogDir)
	}
	if cfg.Showtimes.ZipCode != "90210" {
		t.Errorf("ZipCode = %q", cfg.Showtimes.ZipCode)
	}
	if cfg.Showtimes.DelayMinMs != 200 {
		t.Errorf("DelayMinMs = %d", cfg.Showtimes.DelayMinMs)
	}
	// Check defaults
	if cfg.Showtimes.Limit != 10000 {
		t.Errorf("Limit default = %d, want 10000", cfg.Showtimes.Limit)
	}
	if cfg.Showtimes.DelayMaxMs != 1000 {
		t.Errorf("DelayMaxMs default = %d, want 1000", cfg.Showtimes.DelayMaxMs)
	}
}

func TestLoadDefaults(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Database != "db/aisle9.db" {
		t.Errorf("default Database = %q", cfg.Database)
	}
	if cfg.Showtimes.BaseURL != "https://www.fandango.com" {
		t.Errorf("default BaseURL = %q", cfg.Showtimes.BaseURL)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/config/ -v`
Expected: FAIL — package doesn't exist

**Step 3: Write the implementation**

Create `internal/config/config.go`:

```go
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type ShowtimesConfig struct {
	BaseURL    string `yaml:"base_url"`
	ZipCode    string `yaml:"zip_code"`
	Date       string `yaml:"date"`
	Limit      int    `yaml:"limit"`
	DelayMinMs int    `yaml:"delay_min_ms"`
	DelayMaxMs int    `yaml:"delay_max_ms"`
}

type Config struct {
	Database  string          `yaml:"database"`
	LogDir    string          `yaml:"log_dir"`
	Showtimes ShowtimesConfig `yaml:"showtimes"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}

	cfg := &Config{
		Database: "db/aisle9.db",
		LogDir:   "logs",
		Showtimes: ShowtimesConfig{
			BaseURL:    "https://www.fandango.com",
			ZipCode:    "10022",
			Limit:      10000,
			DelayMinMs: 500,
			DelayMaxMs: 1000,
		},
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	return cfg, nil
}
```

**Step 4: Run tests to verify they pass**

Run: `go test ./internal/config/ -v`
Expected: All tests PASS

**Step 5: Commit**

```bash
git add internal/config/
git commit -m "feat: YAML config loading with defaults"
```

---

### Task 7: Showtimes Command

**Files:**
- Create: `cmd/showtimes.go`
- Modify: `cmd/root.go` — add `ShowtimesCmd()`

This is the main command that ties everything together: load config, read JSON file, parse, write to DB via the writer goroutine.

**Step 1: Write cmd/showtimes.go**

```go
package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/nano-claw/aisle9/internal/config"
	"github.com/nano-claw/aisle9/internal/fandango"
	"github.com/nano-claw/aisle9/internal/model"
	"github.com/nano-claw/aisle9/internal/store"
	"github.com/spf13/cobra"
)

// writeResult is sent from the main goroutine to the writer goroutine.
type writeResult struct {
	Theaters  []fandango.ExtractedTheater
	Movies    []fandango.ExtractedMovie
	Showtimes []fandango.ExtractedShowtime
}

func ShowtimesCmd() *cobra.Command {
	var filePath string

	cmd := &cobra.Command{
		Use:   "showtimes",
		Short: "Collect showtime data from Fandango",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgPath, _ := cmd.Root().PersistentFlags().GetString("config")
			return runShowtimes(cmd.Context(), cfgPath, filePath)
		},
	}

	cmd.Flags().StringVar(&filePath, "file", "", "path to local JSON file (required)")
	cmd.MarkFlagRequired("file")

	return cmd
}

func runShowtimes(ctx context.Context, cfgPath, filePath string) error {
	logger := slog.Default()

	// Load config
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	// Open store
	st, err := store.Open(cfg.Database)
	if err != nil {
		return fmt.Errorf("opening store: %w", err)
	}
	defer st.Close()

	// Start a run
	argsJSON, _ := json.Marshal(map[string]string{"file": filePath})
	runID, err := st.StartRun(ctx, "showtimes", string(argsJSON))
	if err != nil {
		return fmt.Errorf("starting run: %w", err)
	}
	logger.Info("run started", "run_id", runID)

	// Read JSON file
	data, err := os.ReadFile(filePath)
	if err != nil {
		st.FailRun(ctx, runID, 0, 1)
		return fmt.Errorf("reading file: %w", err)
	}

	// Parse response
	resp, err := fandango.ParseShowtimesResponse(data)
	if err != nil {
		st.FailRun(ctx, runID, 0, 1)
		return fmt.Errorf("parsing response: %w", err)
	}

	// Extract data
	theaters := fandango.ExtractTheaters(resp)
	movies := fandango.ExtractMovies(resp)
	showtimes := fandango.ExtractShowtimes(resp)

	logger.Info("parsed data",
		"theaters", len(theaters),
		"movies", len(movies),
		"showtimes", len(showtimes),
	)

	// Writer goroutine
	resultCh := make(chan writeResult, 1)
	errCh := make(chan error, 1)

	go func() {
		errCh <- writeData(ctx, st, runID, resultCh, logger)
	}()

	// Send data to writer
	resultCh <- writeResult{
		Theaters:  theaters,
		Movies:    movies,
		Showtimes: showtimes,
	}
	close(resultCh)

	// Wait for writer to finish
	if err := <-errCh; err != nil {
		st.FailRun(ctx, runID, 0, 1)
		return fmt.Errorf("writing data: %w", err)
	}

	return nil
}

func writeData(ctx context.Context, st *store.Store, runID string, results <-chan writeResult, logger *slog.Logger) error {
	var totalShowtimes, totalErrors int

	for result := range results {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		// Build fandango_id → db_id maps for theaters and movies
		theaterIDs := make(map[string]string) // fandango_id → db id
		movieIDs := make(map[string]string)   // fandango_id → db id

		// Upsert theaters
		for _, t := range result.Theaters {
			id, err := st.UpsertTheater(ctx, model.Theater{
				FandangoID: t.FandangoID,
				Name:       t.Name,
				ChainCode:  t.ChainCode,
				ChainName:  t.ChainName,
				Address:    t.Address,
				City:       t.City,
				State:      t.State,
				Latitude:   t.Latitude,
				Longitude:  t.Longitude,
				IsOpen:     t.IsOpen,
				URL:        t.URL,
			})
			if err != nil {
				logger.Error("upsert theater failed", "fandango_id", t.FandangoID, "err", err)
				totalErrors++
				continue
			}
			theaterIDs[t.FandangoID] = id
		}

		// Upsert movies
		for _, m := range result.Movies {
			id, err := st.UpsertMovie(ctx, model.Movie{
				FandangoID:  m.FandangoID,
				Title:       m.Title,
				RuntimeMins: m.RuntimeMins,
				ReleaseDate: m.ReleaseDate,
				Rating:      m.Rating,
				URL:         m.URL,
				Genres:      m.Genres,
				HasReserved: m.HasReserved,
			})
			if err != nil {
				logger.Error("upsert movie failed", "fandango_id", m.FandangoID, "err", err)
				totalErrors++
				continue
			}
			movieIDs[m.FandangoID] = id
		}

		// Insert showtimes
		now := time.Now().UTC()
		for _, s := range result.Showtimes {
			theaterDBID, ok := theaterIDs[s.TheaterFandangoID]
			if !ok {
				logger.Warn("theater not found for showtime", "theater_fandango_id", s.TheaterFandangoID)
				totalErrors++
				continue
			}
			movieDBID, ok := movieIDs[s.MovieFandangoID]
			if !ok {
				logger.Warn("movie not found for showtime", "movie_fandango_id", s.MovieFandangoID)
				totalErrors++
				continue
			}

			_, err := st.InsertShowtime(ctx, model.Showtime{
				TheaterID:        theaterDBID,
				MovieID:          movieDBID,
				RunID:            runID,
				TicketingDate:    s.TicketingDate,
				Expired:          s.Expired,
				HasMatineeMsg:    s.HasMatineeMsg,
				ShowtimeHashCode: s.ShowtimeHashCode,
				ShowtimeType:     s.ShowtimeType,
				FilmFormat:       s.FilmFormat,
				FilmFormatHeader: s.FilmFormatHeader,
				ObservedAt:       now,
			})
			if err != nil {
				logger.Error("insert showtime failed", "hash", s.ShowtimeHashCode, "err", err)
				totalErrors++
				continue
			}
			totalShowtimes++
		}
	}

	logger.Info("write complete", "showtimes_written", totalShowtimes, "errors", totalErrors)

	if err := st.FinishRun(ctx, runID, totalShowtimes, totalErrors); err != nil {
		return fmt.Errorf("finishing run: %w", err)
	}

	return nil
}
```

**Step 2: Wire into root command**

Modify `cmd/root.go` to add `root.AddCommand(ShowtimesCmd())` after the version command.

**Step 3: Verify it compiles**

Run: `go build ./...`
Expected: Compiles with no errors

**Step 4: Test with fixture data**

Run: `go build -o aisle9 . && ./aisle9 showtimes --file internal/fandango/testdata/showtimes_response.json -c config.yaml`
Expected: Runs successfully, prints parsed counts, creates `db/aisle9.db`

**Step 5: Verify DB contents**

Run: `sqlite3 db/aisle9.db "SELECT COUNT(*) FROM theaters; SELECT COUNT(*) FROM movies; SELECT COUNT(*) FROM showtimes; SELECT status FROM runs;"`
Expected: 3 theaters, 3 movies, 4 showtimes, status = "completed"

**Step 6: Commit**

```bash
git add cmd/showtimes.go cmd/root.go
git commit -m "feat: showtimes command with worker/writer pattern"
```

---

### Task 8: gRPC Skeleton

**Files:**
- Create: `internal/dashpb/dashboard.proto`

**Step 1: Create the proto file**

Create `internal/dashpb/dashboard.proto`:

```protobuf
syntax = "proto3";

package dashpb;

option go_package = "github.com/nano-claw/aisle9/internal/dashpb";

service Dashboard {
  rpc GetRunStatus(RunStatusRequest) returns (RunStatusResponse);
}

message RunStatusRequest {
  string run_id = 1;
}

message RunStatusResponse {
  string run_id = 1;
  string command = 2;
  string status = 3;
  int32 items_total = 4;
  int32 items_done = 5;
  int32 errors = 6;
  string started_at = 7;
  string finished_at = 8;
}
```

**Step 2: Generate Go code from proto**

Run: `make proto`
Expected: Generates `internal/dashpb/dashboard.pb.go` and `internal/dashpb/dashboard_grpc.pb.go`

NOTE: This requires `protoc`, `protoc-gen-go`, and `protoc-gen-go-grpc` to be installed. If not available:
- `go install google.golang.org/protobuf/cmd/protoc-gen-go@latest`
- `go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest`
- protoc must be installed via system package manager

If protoc toolchain is not available, skip this task and create a placeholder comment in the proto file. The gRPC skeleton is not required for the showtimes command to function.

**Step 3: Verify generated code compiles**

Run: `go build ./internal/dashpb/`
Expected: Compiles successfully

**Step 4: Commit**

```bash
git add internal/dashpb/
git commit -m "feat: gRPC dashboard proto skeleton"
```

---

### Task 9: Integration Test

**Files:**
- Create: `cmd/showtimes_test.go`

**Step 1: Write integration test**

Create `cmd/showtimes_test.go`:

```go
package cmd

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/nano-claw/aisle9/internal/store"
)

func TestRunShowtimesIntegration(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	// Write a minimal config
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := writeTestConfig(cfgPath, dbPath); err != nil {
		t.Fatal(err)
	}

	// Use the test fixture
	fixturePath := filepath.Join("..", "internal", "fandango", "testdata", "showtimes_response.json")

	// Run the command
	if err := runShowtimes(context.Background(), cfgPath, fixturePath); err != nil {
		t.Fatalf("runShowtimes: %v", err)
	}

	// Verify results
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Check theaters: 3 theaters (including closed one)
	theaterCount := queryCount(t, st, "SELECT COUNT(*) FROM theaters")
	if theaterCount != 3 {
		t.Errorf("theaters = %d, want 3", theaterCount)
	}

	// Check movies: 3 unique movies
	movieCount := queryCount(t, st, "SELECT COUNT(*) FROM movies")
	if movieCount != 3 {
		t.Errorf("movies = %d, want 3", movieCount)
	}

	// Check showtimes: 4 (closed theater showtimes excluded)
	stCount := queryCount(t, st, "SELECT COUNT(*) FROM showtimes")
	if stCount != 4 {
		t.Errorf("showtimes = %d, want 4", stCount)
	}

	// Check run completed
	runStatus := queryString(t, st, "SELECT status FROM runs ORDER BY started_at DESC LIMIT 1")
	if runStatus != "completed" {
		t.Errorf("run status = %q, want %q", runStatus, "completed")
	}

	// Check closed theater stored but marked as closed
	isOpen := queryCount(t, st, "SELECT is_open FROM theaters WHERE fandango_id = 'AANJP'")
	if isOpen != 0 {
		t.Error("AANJP theater should have is_open=0")
	}

	// Check rating normalization
	rating := queryString(t, st, "SELECT rating FROM movies WHERE fandango_id = '239629'")
	if rating != "PG-13" {
		t.Errorf("GOAT rating = %q, want %q", rating, "PG-13")
	}

	// Check nil runtime stored as NULL
	var runtimeNull bool
	st.DB().QueryRow("SELECT runtime_mins IS NULL FROM movies WHERE fandango_id = '243795'").Scan(&runtimeNull)
	if !runtimeNull {
		t.Error("Oscar Nominated Shorts should have NULL runtime")
	}
}

func writeTestConfig(path, dbPath string) error {
	content := "database: " + dbPath + "\nlog_dir: /tmp/aisle9-test-logs\n"
	return writeFile(path, []byte(content))
}

func writeFile(path string, data []byte) error {
	return __import_os__.WriteFile(path, data, 0644)
}

func queryCount(t *testing.T, st *store.Store, query string) int {
	t.Helper()
	var count int
	if err := st.DB().QueryRow(query).Scan(&count); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return count
}

func queryString(t *testing.T, st *store.Store, query string) string {
	t.Helper()
	var val string
	if err := st.DB().QueryRow(query).Scan(&val); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return val
}
```

NOTE: The `writeFile` helper above uses a placeholder — replace `__import_os__` with the actual `os` import and use `os.WriteFile`. The implementing engineer should fix this — it was written this way to avoid confusion in the plan document.

**Step 2: Run integration test**

Run: `go test ./cmd/ -run TestRunShowtimesIntegration -v`
Expected: PASS — all assertions verify end-to-end behavior

**Step 3: Run full test suite**

Run: `go test ./... -v`
Expected: All tests PASS across all packages

**Step 4: Commit**

```bash
git add cmd/showtimes_test.go
git commit -m "test: integration test for showtimes command"
```

---

### Task 10: Final Verification + Cleanup

**Step 1: Run with real data**

If available, test with the real `data_10022.md` file (which contains the actual Fandango JSON). First rename/copy it to `.json`:

Run: `cp /home/nano-claw/aisle9/data_10022.md /tmp/data_10022.json`
Run: `./aisle9 showtimes --file /tmp/data_10022.json -c config.yaml`
Expected: Parses all 44 theaters, 56 movies, ~1026 showtimes successfully

**Step 2: Verify with sqlite3**

Run: `sqlite3 db/aisle9.db ".mode column" "SELECT name, chain_name, is_open FROM theaters LIMIT 5;"`
Run: `sqlite3 db/aisle9.db ".mode column" "SELECT title, rating, runtime_mins FROM movies LIMIT 5;"`
Run: `sqlite3 db/aisle9.db "SELECT COUNT(*) FROM showtimes;"`

**Step 3: Clean up test DB**

Run: `rm -f db/aisle9.db`

**Step 4: Run full test suite one final time**

Run: `go test ./... -v`
Expected: All PASS

**Step 5: Final commit**

```bash
git add -A
git commit -m "chore: final cleanup and verification"
```

---

## Summary

| Task | Component | Key Files | Tests |
|------|-----------|-----------|-------|
| 1 | Project scaffolding | go.mod, main.go, cmd/root.go, Makefile, sqlc.yaml, config.yaml, CLAUDE.md | Build check |
| 2 | Test fixture + models | internal/fandango/testdata/*.json, internal/model/model.go | Compile check |
| 3 | Fandango parsing | internal/fandango/showtimes.go | showtimes_test.go (5 test functions) |
| 4 | Schema + sqlc | internal/store/schema.sql, queries/*.sql, db/* | sqlc generate + compile |
| 5 | Store layer | internal/store/store.go | store_test.go (4 test functions) |
| 6 | Config loading | internal/config/config.go | config_test.go (2 test functions) |
| 7 | Showtimes command | cmd/showtimes.go, cmd/root.go | Manual run |
| 8 | gRPC skeleton | internal/dashpb/dashboard.proto | Compile check |
| 9 | Integration test | cmd/showtimes_test.go | End-to-end test |
| 10 | Final verification | — | Full suite + real data |
