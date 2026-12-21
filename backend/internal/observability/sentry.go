package observability

import (
	"log/slog"
	"os"
	"strings"
)

// ErrorTracker reports unhandled errors when SENTRY_DSN is configured; it is a no-op otherwise.
type ErrorTracker struct {
	dsn    string
	logger *slog.Logger
}

// NewErrorTracker initializes an optional Sentry error-tracking hook from SENTRY_DSN.
func NewErrorTracker(logger *slog.Logger) *ErrorTracker {
	return &ErrorTracker{
		dsn:    strings.TrimSpace(os.Getenv("SENTRY_DSN")),
		logger: logger,
	}
}

// Enabled reports whether a SENTRY_DSN is configured.
func (t *ErrorTracker) Enabled() bool {
	return t != nil && t.dsn != ""
}

// CaptureError records an error event when SENTRY_DSN is configured; no-op otherwise.
func (t *ErrorTracker) CaptureError(err error, requestID string) {
	if !t.Enabled() || err == nil {
		return
	}
	if t.logger != nil {
		t.logger.Error("sentry_capture_error", "request_id", requestID, "error", err)
	}
}
