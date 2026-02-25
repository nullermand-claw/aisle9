package cmd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nano-claw/aisle9/internal/model"
	"github.com/nano-claw/aisle9/internal/store"
)

// seedShowtimes creates a test DB with theaters, movies, and showtimes.
// Returns the config path and DB path.
func seedShowtimes(t *testing.T, dir string) (cfgPath, dbPath string) {
	t.Helper()
	dbPath = filepath.Join(dir, "test.db")

	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	theaterID, err := st.UpsertTheater(ctx, model.Theater{
		FandangoID: "AADAF",
		Name:       "Cinema 123",
		IsOpen:     true,
	})
	if err != nil {
		t.Fatal(err)
	}

	runtime := 120
	movieID, err := st.UpsertMovie(ctx, model.Movie{
		FandangoID:  "239629",
		Title:       "GOAT",
		RuntimeMins: &runtime,
	})
	if err != nil {
		t.Fatal(err)
	}

	runID, err := st.StartRun(ctx, "showtimes", `{"file":"test"}`)
	if err != nil {
		t.Fatal(err)
	}

	_, err = st.InsertShowtime(ctx, model.Showtime{
		TheaterID:        theaterID,
		MovieID:          movieID,
		RunID:            runID,
		TicketingDate:    "2099-12-31T19:00:00Z",
		ShowtimeHashCode: "abc123hash",
		ShowtimeType:     "available",
		ObservedAt:       mustParseTime(t, "2026-02-28T12:00:00Z"),
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = st.InsertShowtime(ctx, model.Showtime{
		TheaterID:        theaterID,
		MovieID:          movieID,
		RunID:            runID,
		TicketingDate:    "2099-12-31T22:00:00Z",
		ShowtimeHashCode: "def456hash",
		ShowtimeType:     "available",
		ObservedAt:       mustParseTime(t, "2026-02-28T12:00:00Z"),
	})
	if err != nil {
		t.Fatal(err)
	}

	st.FinishRun(ctx, runID, 2, 0)
	st.Close()
	return
}

func TestRunReservationsIntegration(t *testing.T) {
	dir := t.TempDir()
	_, dbPath := seedShowtimes(t, dir)
	ctx := context.Background()

	// Set up httptest server with seatmap fixture
	fixture, err := os.ReadFile(filepath.Join("..", "internal", "fandango", "testdata", "seatmap_response.json"))
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"etag-v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"etag-v1"`)
		w.Header().Set("Content-Type", "application/json")
		w.Write(fixture)
	}))
	defer srv.Close()

	cfgPath := filepath.Join(dir, "config.yaml")
	cfgContent := "database: " + dbPath + "\nlog_dir: /tmp/aisle9-test-logs\n" +
		"reservations:\n" +
		"  base_url: " + srv.URL + "\n" +
		"  delay_min_ms: 0\n" +
		"  delay_max_ms: 0\n" +
		"  timeout_sec: 5\n"
	if err := os.WriteFile(cfgPath, []byte(cfgContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Run reservations command (no file — uses HTTP)
	if err := runReservations(ctx, cfgPath, "", "", 0, false, ""); err != nil {
		t.Fatalf("runReservations: %v", err)
	}

	// Verify results
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Should have 2 reservation rows (one per distinct hash code)
	resCount := queryCount(t, st, "SELECT COUNT(*) FROM reservations")
	if resCount != 2 {
		t.Errorf("reservations = %d, want 2", resCount)
	}

	// Verify counts match fixture: 6 available, 2 occupied
	available := queryCount(t, st, "SELECT available FROM reservations WHERE showtime_hash_code = 'abc123hash'")
	if available != 6 {
		t.Errorf("available = %d, want 6", available)
	}

	occupied := queryCount(t, st, "SELECT occupied FROM reservations WHERE showtime_hash_code = 'abc123hash'")
	if occupied != 2 {
		t.Errorf("occupied = %d, want 2", occupied)
	}

	// Verify price: best price is $9.50 = 950 cents
	priceCents := queryCount(t, st, "SELECT price_cents FROM reservations WHERE showtime_hash_code = 'abc123hash'")
	if priceCents != 950 {
		t.Errorf("price_cents = %d, want 950", priceCents)
	}

	// Verify ETag stored
	etag := queryString(t, st, "SELECT etag FROM reservations WHERE showtime_hash_code = 'abc123hash'")
	if etag != `"etag-v1"` {
		t.Errorf("etag = %q, want %q", etag, `"etag-v1"`)
	}

	// Verify run completed
	runStatus := queryString(t, st, "SELECT status FROM runs WHERE command = 'reservations' ORDER BY started_at DESC LIMIT 1")
	if runStatus != "completed" {
		t.Errorf("run status = %q, want %q", runStatus, "completed")
	}

	// Verify queue items all completed
	pendingQ := queryCount(t, st, "SELECT COUNT(*) FROM reservations_q WHERE status != 'completed'")
	if pendingQ != 0 {
		t.Errorf("non-completed queue items = %d, want 0", pendingQ)
	}

	// Run again — ETag unchanged, but should still copy previous observations
	if err := runReservations(ctx, cfgPath, "", "", 0, false, ""); err != nil {
		t.Fatalf("second runReservations: %v", err)
	}

	// 4 reservations: 2 original + 2 copied observations
	resCount2 := queryCount(t, st, "SELECT COUNT(*) FROM reservations")
	if resCount2 != 4 {
		t.Errorf("after re-run: reservations = %d, want 4", resCount2)
	}

	// Copied rows should have the new run_id
	newRunID := queryString(t, st, "SELECT id FROM runs WHERE command = 'reservations' ORDER BY started_at DESC LIMIT 1")
	copiedCount := queryCount(t, st, "SELECT COUNT(*) FROM reservations WHERE run_id = '"+newRunID+"'")
	if copiedCount != 2 {
		t.Errorf("copied reservations for new run = %d, want 2", copiedCount)
	}
}

func TestRunReservationsFromFile(t *testing.T) {
	dir := t.TempDir()
	_, dbPath := seedShowtimes(t, dir)
	ctx := context.Background()

	cfgPath := filepath.Join(dir, "config.yaml")
	cfgContent := "database: " + dbPath + "\nlog_dir: /tmp/aisle9-test-logs\n"
	if err := os.WriteFile(cfgPath, []byte(cfgContent), 0644); err != nil {
		t.Fatal(err)
	}

	fixturePath := filepath.Join("..", "internal", "fandango", "testdata", "seatmap_response.json")

	if err := runReservations(ctx, cfgPath, fixturePath, "", 0, false, ""); err != nil {
		t.Fatalf("runReservations --file: %v", err)
	}

	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// 2 reservations (one per distinct hash code)
	resCount := queryCount(t, st, "SELECT COUNT(*) FROM reservations")
	if resCount != 2 {
		t.Errorf("reservations = %d, want 2", resCount)
	}

	// Counts match fixture
	available := queryCount(t, st, "SELECT available FROM reservations WHERE showtime_hash_code = 'abc123hash'")
	if available != 6 {
		t.Errorf("available = %d, want 6", available)
	}

	occupied := queryCount(t, st, "SELECT occupied FROM reservations WHERE showtime_hash_code = 'abc123hash'")
	if occupied != 2 {
		t.Errorf("occupied = %d, want 2", occupied)
	}

	priceCents := queryCount(t, st, "SELECT price_cents FROM reservations WHERE showtime_hash_code = 'abc123hash'")
	if priceCents != 950 {
		t.Errorf("price_cents = %d, want 950", priceCents)
	}

	// No ETag in file mode
	etag := queryString(t, st, "SELECT etag FROM reservations WHERE showtime_hash_code = 'abc123hash'")
	if etag != "" {
		t.Errorf("etag = %q, want empty for file mode", etag)
	}

	// Run completed
	runStatus := queryString(t, st, "SELECT status FROM runs WHERE command = 'reservations' ORDER BY started_at DESC LIMIT 1")
	if runStatus != "completed" {
		t.Errorf("run status = %q, want %q", runStatus, "completed")
	}
}

func TestRunReservationsNoHashCodes(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	cfgPath := filepath.Join(dir, "config.yaml")
	cfgContent := "database: " + dbPath + "\nlog_dir: /tmp/aisle9-test-logs\n" +
		"reservations:\n" +
		"  base_url: http://localhost:9999\n" +
		"  delay_min_ms: 0\n" +
		"  delay_max_ms: 0\n" +
		"  timeout_sec: 5\n"
	if err := os.WriteFile(cfgPath, []byte(cfgContent), 0644); err != nil {
		t.Fatal(err)
	}

	if err := runReservations(context.Background(), cfgPath, "", "", 0, false, ""); err != nil {
		t.Fatalf("runReservations with no data: %v", err)
	}
}

func TestRunReservationsResume(t *testing.T) {
	dir := t.TempDir()
	_, dbPath := seedShowtimes(t, dir)
	ctx := context.Background()

	// Set up httptest server with seatmap fixture
	fixture, err := os.ReadFile(filepath.Join("..", "internal", "fandango", "testdata", "seatmap_response.json"))
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"etag-resume"`)
		w.Header().Set("Content-Type", "application/json")
		w.Write(fixture)
	}))
	defer srv.Close()

	cfgPath := filepath.Join(dir, "config.yaml")
	cfgContent := "database: " + dbPath + "\nlog_dir: /tmp/aisle9-test-logs\n" +
		"reservations:\n" +
		"  base_url: " + srv.URL + "\n" +
		"  delay_min_ms: 0\n" +
		"  delay_max_ms: 0\n" +
		"  timeout_sec: 5\n"
	if err := os.WriteFile(cfgPath, []byte(cfgContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Simulate an incomplete run: start a run, populate queue, mark one item as working (stuck)
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	runID, err := st.StartRun(ctx, "reservations", `{}`)
	if err != nil {
		t.Fatal(err)
	}

	queueSize, err := st.PopulateQueue(ctx, runID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if queueSize != 2 {
		t.Fatalf("queue size = %d, want 2", queueSize)
	}

	// Mark one item as "working" (simulates interrupted worker)
	items, err := st.ListPendingQueueItems(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateQueueItemStatus(ctx, items[0].ID, "working"); err != nil {
		t.Fatal(err)
	}
	// Mark the other as "completed" (already done)
	if err := st.UpdateQueueItemStatus(ctx, items[1].ID, "completed"); err != nil {
		t.Fatal(err)
	}
	st.Close()

	// Resume — should reset "working" to "pending" and process only 1 item
	if err := runReservations(ctx, cfgPath, "", "", 0, true, ""); err != nil {
		t.Fatalf("runReservations --resume: %v", err)
	}

	st, err = store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Should have exactly 1 new reservation (only the previously-working item)
	resCount := queryCount(t, st, "SELECT COUNT(*) FROM reservations")
	if resCount != 1 {
		t.Errorf("reservations = %d, want 1", resCount)
	}

	// All queue items should be completed now
	pendingQ := queryCount(t, st, "SELECT COUNT(*) FROM reservations_q WHERE status != 'completed'")
	if pendingQ != 0 {
		t.Errorf("non-completed queue items = %d, want 0", pendingQ)
	}

	// Run should be completed
	runStatus := queryString(t, st, "SELECT status FROM runs WHERE id = '"+runID+"'")
	if runStatus != "completed" {
		t.Errorf("run status = %q, want %q", runStatus, "completed")
	}
}

func TestRunReservationsResumeNoIncompleteRun(t *testing.T) {
	dir := t.TempDir()
	_, dbPath := seedShowtimes(t, dir)
	ctx := context.Background()

	// Set up httptest server
	fixture, err := os.ReadFile(filepath.Join("..", "internal", "fandango", "testdata", "seatmap_response.json"))
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(fixture)
	}))
	defer srv.Close()

	cfgPath := filepath.Join(dir, "config.yaml")
	cfgContent := "database: " + dbPath + "\nlog_dir: /tmp/aisle9-test-logs\n" +
		"reservations:\n" +
		"  base_url: " + srv.URL + "\n" +
		"  delay_min_ms: 0\n" +
		"  delay_max_ms: 0\n" +
		"  timeout_sec: 5\n"
	if err := os.WriteFile(cfgPath, []byte(cfgContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Resume with no incomplete run — should start a fresh run
	if err := runReservations(ctx, cfgPath, "", "", 0, true, ""); err != nil {
		t.Fatalf("runReservations --resume (no incomplete): %v", err)
	}

	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Should have processed both hash codes
	resCount := queryCount(t, st, "SELECT COUNT(*) FROM reservations")
	if resCount != 2 {
		t.Errorf("reservations = %d, want 2", resCount)
	}
}

func mustParseTime(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("parse time %q: %v", s, err)
	}
	return ts
}
