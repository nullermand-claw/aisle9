package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupWritesJSON(t *testing.T) {
	// Setup with no log dir (stderr only); we can't easily capture stderr,
	// so test with a log file and verify its contents.
	dir := t.TempDir()
	logger, cleanup, err := Setup(Config{Level: "info", LogDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	logger.Info("test_message", "key", "value")

	// Find the log file
	entries, _ := os.ReadDir(dir)
	if len(entries) == 0 {
		t.Fatal("no log file created")
	}

	data, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}

	var record map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(data), &record); err != nil {
		t.Fatalf("log line is not valid JSON: %v\nraw: %s", err, data)
	}

	if record["msg"] != "test_message" {
		t.Errorf("msg = %q, want %q", record["msg"], "test_message")
	}
	if record["key"] != "value" {
		t.Errorf("key = %q, want %q", record["key"], "value")
	}
	if record["level"] != "INFO" {
		t.Errorf("level = %q, want %q", record["level"], "INFO")
	}
}

func TestSetupLogFilename(t *testing.T) {
	dir := t.TempDir()
	_, cleanup, err := Setup(Config{Level: "info", LogDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("expected 1 log file, got %d", len(entries))
	}

	name := entries[0].Name()
	if !strings.HasPrefix(name, "aisle9-") || !strings.HasSuffix(name, ".jsonl") {
		t.Errorf("unexpected log filename: %s", name)
	}
}

func TestSetupNoLogDir(t *testing.T) {
	logger, cleanup, err := Setup(Config{Level: "info", LogDir: ""})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	if logger == nil {
		t.Fatal("expected non-nil logger")
	}
}

func TestParseLevelDebug(t *testing.T) {
	if got := parseLevel("debug"); got != slog.LevelDebug {
		t.Errorf("parseLevel(\"debug\") = %v, want DEBUG", got)
	}
}

func TestParseLevelWarn(t *testing.T) {
	if got := parseLevel("warn"); got != slog.LevelWarn {
		t.Errorf("parseLevel(\"warn\") = %v, want WARN", got)
	}
}

func TestParseLevelError(t *testing.T) {
	if got := parseLevel("error"); got != slog.LevelError {
		t.Errorf("parseLevel(\"error\") = %v, want ERROR", got)
	}
}

func TestParseLevelDefaultsToInfo(t *testing.T) {
	for _, input := range []string{"", "info", "INFO", "unknown", "  info  "} {
		if got := parseLevel(input); got != slog.LevelInfo {
			t.Errorf("parseLevel(%q) = %v, want INFO", input, got)
		}
	}
}

func TestSetupDebugLevelFilters(t *testing.T) {
	dir := t.TempDir()

	// Setup with INFO level — DEBUG messages should be suppressed
	logger, cleanup, err := Setup(Config{Level: "info", LogDir: dir})
	if err != nil {
		t.Fatal(err)
	}

	logger.Debug("should_be_filtered")
	logger.Info("should_appear")
	cleanup()

	entries, _ := os.ReadDir(dir)
	data, _ := os.ReadFile(filepath.Join(dir, entries[0].Name()))

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Errorf("expected 1 log line (DEBUG filtered), got %d: %s", len(lines), string(data))
	}
}

func TestContextRoundTrip(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx := WithLogger(context.Background(), logger)

	got := FromContext(ctx)
	if got != logger {
		t.Error("FromContext did not return the logger set by WithLogger")
	}
}

func TestFromContextFallback(t *testing.T) {
	got := FromContext(context.Background())
	if got == nil {
		t.Error("FromContext returned nil for empty context")
	}
}
