package main

import (
	"log/slog"
	"os"
	"strings"
)

// newLogger builds a JSON structured logger with secret redaction.
func newLogger(levelName string) *slog.Logger {
	var level slog.Level
	switch strings.ToLower(strings.TrimSpace(levelName)) {
	case "debug":
		level = slog.LevelDebug
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			key := strings.ToLower(a.Key)
			for _, sensitive := range []string{"secret", "token", "password", "api_key", "authorization"} {
				if strings.Contains(key, sensitive) {
					return slog.String(a.Key, "[REDACTED]")
				}
			}
			return a
		},
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}
