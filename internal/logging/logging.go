package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Config holds logger configuration.
type Config struct {
	Level  string // "debug", "info", "warn", "error"
	LogDir string // directory for log files; empty disables file logging
}

// Setup creates a JSON logger that writes to stderr and optionally a log file.
// Returns the logger and a cleanup function that closes the log file.
func Setup(cfg Config) (*slog.Logger, func(), error) {
	level := parseLevel(cfg.Level)
	noop := func() {}

	var w io.Writer = os.Stderr

	if cfg.LogDir != "" {
		if err := os.MkdirAll(cfg.LogDir, 0755); err != nil {
			return nil, noop, fmt.Errorf("creating log dir: %w", err)
		}

		filename := fmt.Sprintf("aisle9-%s.jsonl", time.Now().UTC().Format("20060102-150405"))
		path := filepath.Join(cfg.LogDir, filename)

		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			return nil, noop, fmt.Errorf("opening log file: %w", err)
		}

		w = io.MultiWriter(os.Stderr, f)
		noop = func() { f.Close() }
	}

	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: level,
	})

	return slog.New(handler), noop, nil
}

// parseLevel maps a string to a slog.Level. Defaults to INFO.
func parseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
