package cmd

import (
	"context"
	"os"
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
	if err := runShowtimes(context.Background(), cfgPath, fixturePath, ""); err != nil {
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

	// Check ticketing dates are in UTC format (ending in Z)
	td := queryString(t, st, "SELECT ticketing_date FROM showtimes LIMIT 1")
	if len(td) == 0 || td[len(td)-1] != 'Z' {
		t.Errorf("ticketing_date = %q, want UTC format ending in Z", td)
	}
}

func writeTestConfig(path, dbPath string) error {
	content := "database: " + dbPath + "\nlog_dir: /tmp/aisle9-test-logs\n"
	return os.WriteFile(path, []byte(content), 0644)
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
