package logging

import (
	"io"
	"log/slog"
	"os"
)

// New returns a structured logger writing text records to w at the given level.
// If w is nil, it defaults to os.Stderr.
func New(w io.Writer, level slog.Level) *slog.Logger {
	if w == nil {
		w = os.Stderr
	}
	handler := slog.NewTextHandler(w, &slog.HandlerOptions{
		Level: level,
	})
	return slog.New(handler)
}

// Nop returns a logger that discards all log records.
func Nop() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
