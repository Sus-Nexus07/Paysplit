package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

type APIResponse struct {
	Success bool      `json:"success"`
	Data    any       `json:"data,omitempty"`
	Error   *APIError `json:"error,omitempty"`
}

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(APIResponse{
		Success: true,
		Data:    data,
	})
}

func WriteError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(APIResponse{
		Success: false,
		Error: &APIError{
			Code:    code,
			Message: message,
		},
	})
}

// WriteDomainError maps domain errors to safe HTTP status codes and messages
// without leaking internal implementation details or secrets.
func WriteDomainError(w http.ResponseWriter, logger *slog.Logger, err error) {
	WriteDomainErrorCtx(context.Background(), w, logger, err)
}

// WriteDomainErrorCtx maps domain errors to safe HTTP status codes and messages,
// logging internal errors server-side with the request ID from ctx or response headers.
func WriteDomainErrorCtx(ctx context.Context, w http.ResponseWriter, logger *slog.Logger, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidAmount), errors.Is(err, domain.ErrInvalidRule):
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, domain.ErrUnauthorized):
		WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
	case errors.Is(err, domain.ErrForbidden):
		WriteError(w, http.StatusForbidden, "FORBIDDEN", "You do not have permission to access this resource")
	case errors.Is(err, domain.ErrKYCRequired):
		WriteError(w, http.StatusForbidden, "KYC_REQUIRED", "KYC verification must be completed before executing beneficiary disbursements")
	case errors.Is(err, domain.ErrNotFound):
		WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource not found")
	case errors.Is(err, domain.ErrConflict), errors.Is(err, domain.ErrDuplicateEvent), errors.Is(err, domain.ErrDuplicatePayCycle):
		if logger != nil {
			reqID := RequestIDFromContext(ctx)
			if reqID == "" && w != nil {
				reqID = w.Header().Get("X-Request-ID")
			}
			if reqID != "" {
				logger.Warn("conflict error", "request_id", reqID, "error", err)
			} else {
				logger.Warn("conflict error", "error", err)
			}
		}
		WriteError(w, http.StatusConflict, "CONFLICT", "Resource conflict")
	case errors.Is(err, domain.ErrInsufficientFunds):
		WriteError(w, http.StatusUnprocessableEntity, "INSUFFICIENT_FUNDS", "Insufficient funds for this operation")
	case errors.Is(err, domain.ErrProviderUnavailable):
		WriteError(w, http.StatusBadGateway, "PROVIDER_UNAVAILABLE", "External service is temporarily unavailable")
	default:
		if logger != nil {
			reqID := RequestIDFromContext(ctx)
			if reqID == "" && w != nil {
				reqID = w.Header().Get("X-Request-ID")
			}
			if reqID != "" {
				logger.Error("unhandled internal error", "request_id", reqID, "error", err)
			} else {
				logger.Error("unhandled internal error", "error", err)
			}
		}
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred")
	}
}
