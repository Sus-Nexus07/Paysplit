package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

func TestHealthAndStatusRoutes(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{
		AppEnv:         "test",
		FrontendOrigin: "http://localhost:5173",
	}

	router := NewRouter(cfg, logger, nil)

	t.Run("GET /healthz", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var body APIResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("failed to decode json: %v", err)
		}
		if !body.Success {
			t.Fatalf("expected success=true")
		}
	})

	t.Run("OPTIONS preflight sets CORS headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/status", nil)
		req.Header.Set("Origin", "http://localhost:5173")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d", rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
			t.Fatalf("unexpected CORS origin: %q", got)
		}
	})
}

func TestWriteDomainError_GenericAPIResponseLogsWrappedCauseWithRequestID(t *testing.T) {
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

	rootCause := errors.New("pq: there is no unique or exclusion constraint matching the ON CONFLICT specification")
	wrappedErr := fmt.Errorf("database operation failed: %w", rootCause)

	handler := RequestLogger(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		WriteDomainErrorCtx(r.Context(), w, logger, wrappedErr)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/test", nil)
	req.Header.Set("X-Request-ID", "req-test-123")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", rec.Code)
	}

	var body APIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode json: %v", err)
	}
	if body.Success || body.Error == nil {
		t.Fatalf("expected error response, got %+v", body)
	}
	if body.Error.Code != "INTERNAL_ERROR" || body.Error.Message != "An unexpected error occurred" {
		t.Fatalf("unexpected error payload: %+v", body.Error)
	}
	if strings.Contains(rec.Body.String(), "ON CONFLICT") || strings.Contains(rec.Body.String(), "database operation failed") {
		t.Fatalf("API response leaked internal error details: %s", rec.Body.String())
	}

	logged := logBuf.String()
	if !strings.Contains(logged, `"request_id":"req-test-123"`) {
		t.Fatalf("expected server log to contain request_id, got: %s", logged)
	}
	if !strings.Contains(logged, "ON CONFLICT") {
		t.Fatalf("expected server log to contain wrapped root cause, got: %s", logged)
	}
}

func TestWriteDomainError_ConflictDoesNotLeakWrappedConstraint(t *testing.T) {
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

	wrappedErr := fmt.Errorf("%w: duplicate key value violates unique constraint \"pay_cycles_idempotency_key_key\"", domain.ErrDuplicateEvent)

	handler := RequestLogger(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		WriteDomainErrorCtx(r.Context(), w, logger, wrappedErr)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/test", nil)
	req.Header.Set("X-Request-ID", "req-conflict-456")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected status 409, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "pay_cycles_idempotency_key_key") {
		t.Fatalf("API response leaked constraint name: %s", rec.Body.String())
	}
	if !strings.Contains(logBuf.String(), `"request_id":"req-conflict-456"`) || !strings.Contains(logBuf.String(), "pay_cycles_idempotency_key_key") {
		t.Fatalf("expected server log to contain request_id and constraint name, got: %s", logBuf.String())
	}
}
