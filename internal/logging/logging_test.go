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
	dir := t.TempDir()
	logger, tw := Setup(Config{Level: "info"})

	// Attach a log file via OpenRunLog
	_, closeLog, err := OpenRunLog(tw, dir, "test", "run123")
	if err != nil {
		t.Fatal(err)
	}
	defer closeLog()

	logger.Info("test_message", "key", "value")

	data, err := os.ReadFile(filepath.Join(dir, "test-run123.jsonl"))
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

func TestOpenRunLogFilename(t *testing.T) {
	dir := t.TempDir()
	_, tw := Setup(Config{Level: "info"})

	_, closeLog, err := OpenRunLog(tw, dir, "reservations", "019c-abc")
	if err != nil {
		t.Fatal(err)
	}
	defer closeLog()

	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("expected 1 log file, got %d", len(entries))
	}

	if entries[0].Name() != "reservations-019c-abc.jsonl" {
		t.Errorf("unexpected log filename: %s", entries[0].Name())
	}
}

func TestSetupNoLogDir(t *testing.T) {
	logger, tw := Setup(Config{Level: "info"})
	if logger == nil {
		t.Fatal("expected non-nil logger")
	}
	// OpenRunLog with empty dir is a no-op
	_, closeLog, err := OpenRunLog(tw, "", "test", "run1")
	if err != nil {
		t.Fatal(err)
	}
	closeLog()
}

func TestOpenRunLogNilTeeWriter(t *testing.T) {
	_, closeLog, err := OpenRunLog(nil, "/tmp", "test", "run1")
	if err != nil {
		t.Fatal(err)
	}
	closeLog() // should be a noop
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
	logger, tw := Setup(Config{Level: "info"})

	_, closeLog, err := OpenRunLog(tw, dir, "test", "filter-run")
	if err != nil {
		t.Fatal(err)
	}

	logger.Debug("should_be_filtered")
	logger.Info("should_appear")
	closeLog()

	data, _ := os.ReadFile(filepath.Join(dir, "test-filter-run.jsonl"))
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Errorf("expected 1 log line (DEBUG filtered), got %d: %s", len(lines), string(data))
	}
}

func TestTeeWriterLateAttach(t *testing.T) {
	dir := t.TempDir()
	logger, tw := Setup(Config{Level: "info"})

	// Log before file attached — should not appear in file
	logger.Info("before_file")

	_, closeLog, err := OpenRunLog(tw, dir, "test", "late")
	if err != nil {
		t.Fatal(err)
	}

	// Log after file attached — should appear
	logger.Info("after_file")
	closeLog()

	data, _ := os.ReadFile(filepath.Join(dir, "test-late.jsonl"))
	content := string(data)

	if strings.Contains(content, "before_file") {
		t.Error("log file should not contain messages from before file was attached")
	}
	if !strings.Contains(content, "after_file") {
		t.Error("log file should contain messages from after file was attached")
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

func TestTeeWriterContextRoundTrip(t *testing.T) {
	_, tw := Setup(Config{Level: "info"})
	ctx := WithTeeWriter(context.Background(), tw)

	got := TeeWriterFromContext(ctx)
	if got != tw {
		t.Error("TeeWriterFromContext did not return the TeeWriter set by WithTeeWriter")
	}
}

func TestTeeWriterFromContextFallback(t *testing.T) {
	got := TeeWriterFromContext(context.Background())
	if got != nil {
		t.Error("TeeWriterFromContext should return nil for empty context")
	}
}
