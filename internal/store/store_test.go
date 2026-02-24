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
		TicketingDate:    "2026-02-28T19:00:00Z",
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
