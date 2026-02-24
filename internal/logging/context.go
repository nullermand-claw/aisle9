package logging

import (
	"context"
	"log/slog"
)

type contextKey struct{}
type teeWriterKey struct{}

// WithLogger returns a new context carrying the given logger.
func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, contextKey{}, logger)
}

// FromContext extracts the logger from the context.
// Falls back to slog.Default() if none is set.
func FromContext(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(contextKey{}).(*slog.Logger); ok {
		return l
	}
	return slog.Default()
}

// WithTeeWriter returns a new context carrying the TeeWriter.
func WithTeeWriter(ctx context.Context, tw *TeeWriter) context.Context {
	return context.WithValue(ctx, teeWriterKey{}, tw)
}

// TeeWriterFromContext extracts the TeeWriter from the context.
func TeeWriterFromContext(ctx context.Context) *TeeWriter {
	if tw, ok := ctx.Value(teeWriterKey{}).(*TeeWriter); ok {
		return tw
	}
	return nil
}
