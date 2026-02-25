package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Config holds logger configuration.
type Config struct {
	Level string // "debug", "info", "warn", "error"
}

// TeeWriter is an io.Writer that fans out writes to multiple writers.
// Writers can be added after creation so the log file can be attached
// once the run ID is known.
type TeeWriter struct {
	mu      sync.Mutex
	writers []io.Writer
}

func (tw *TeeWriter) Write(p []byte) (n int, err error) {
	tw.mu.Lock()
	defer tw.mu.Unlock()
	for _, w := range tw.writers {
		if _, err = w.Write(p); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// AddWriter appends w so all subsequent log output also goes to it.
func (tw *TeeWriter) AddWriter(w io.Writer) {
	tw.mu.Lock()
	defer tw.mu.Unlock()
	tw.writers = append(tw.writers, w)
}

// Setup creates a JSON logger that writes to stderr.
// Returns the logger and a TeeWriter that commands can attach a log file to.
func Setup(cfg Config) (*slog.Logger, *TeeWriter) {
	tw := &TeeWriter{writers: []io.Writer{os.Stderr}}
	handler := slog.NewJSONHandler(tw, &slog.HandlerOptions{
		Level: parseLevel(cfg.Level),
	})
	return slog.New(handler), tw
}

// OpenRunLog opens a log file named <command>-<runID>.log in logDir and
// attaches it to the TeeWriter. Returns the log file path, a cleanup func
// that closes the file, and any error.
func OpenRunLog(tw *TeeWriter, logDir, command, runID string) (string, func(), error) {
	noop := func() {}
	if tw == nil || logDir == "" {
		return "", noop, nil
	}

	if err := os.MkdirAll(logDir, 0755); err != nil {
		return "", noop, fmt.Errorf("creating log dir: %w", err)
	}

	filename := fmt.Sprintf("%s-%s.jsonl", command, runID)
	path := filepath.Join(logDir, filename)

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return "", noop, fmt.Errorf("opening log file: %w", err)
	}

	tw.AddWriter(f)
	return path, func() { f.Close() }, nil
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
