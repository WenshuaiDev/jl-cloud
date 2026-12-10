// Package logging configures structured loggers.
package logging

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
)

func Validate(level, format string) error {
	if _, err := parseLevel(level); err != nil {
		return err
	}
	if _, err := parseFormat(format); err != nil {
		return err
	}
	return nil
}

func New(out io.Writer, service, level, format string) (*slog.Logger, error) {
	if out == nil {
		return nil, fmt.Errorf("output writer is required")
	}
	if err := Validate(level, format); err != nil {
		return nil, err
	}
	slogLevel, _ := parseLevel(level)
	normalizedFormat, _ := parseFormat(format)
	opts := &slog.HandlerOptions{Level: slogLevel}
	var handler slog.Handler
	switch normalizedFormat {
	case "json":
		handler = slog.NewJSONHandler(out, opts)
	case "text":
		handler = slog.NewTextHandler(out, opts)
	}
	return slog.New(handler).With("service", service), nil
}

func parseLevel(level string) (slog.Level, error) {
	switch strings.ToLower(level) {
	case "debug":
		return slog.LevelDebug, nil
	case "", "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("unsupported log level %q", level)
	}
}

func parseFormat(format string) (string, error) {
	switch strings.ToLower(format) {
	case "", "json":
		return "json", nil
	case "text":
		return "text", nil
	default:
		return "", fmt.Errorf("unsupported log format %q", format)
	}
}
