package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

const maxRequestBodyBytes int64 = 1 << 20 // 1 MiB

type APIResponse struct {
	Success bool      `json:"success"`
	Data    any       `json:"data,omitempty"`
	Error   *APIError `json:"error,omitempty"`
}

type APIError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(APIResponse{
		Success: true,
		Data:    normalizeNilSlices(data),
	})
}

func marshalSuccessResponse(data any) ([]byte, error) {
	return json.Marshal(APIResponse{
		Success: true,
		Data:    normalizeNilSlices(data),
	})
}

// normalizeNilSlices recursively replaces nil slices (except []byte) with empty
// non-nil slices so JSON responses serialize empty lists as [] rather than null.
func normalizeNilSlices(v any) any {
	if v == nil {
		return nil
	}
	return normalizeValue(reflect.ValueOf(v)).Interface()
}

var timeType = reflect.TypeOf(time.Time{})

func normalizeValue(val reflect.Value) reflect.Value {
	if !val.IsValid() {
		return val
	}
	if val.Kind() == reflect.Interface {
		if val.IsNil() {
			return val
		}
		inner := normalizeValue(val.Elem())
		out := reflect.New(val.Type()).Elem()
		out.Set(inner)
		return out
	}

	switch val.Kind() {
	case reflect.Pointer:
		if val.IsNil() {
			return val
		}
		elem := normalizeValue(val.Elem())
		ptr := reflect.New(val.Type().Elem())
		ptr.Elem().Set(elem)
		return ptr

	case reflect.Slice:
		if val.Type().Elem().Kind() == reflect.Uint8 {
			return val
		}
		if val.IsNil() {
			return reflect.MakeSlice(val.Type(), 0, 0)
		}
		out := reflect.MakeSlice(val.Type(), val.Len(), val.Len())
		for i := 0; i < val.Len(); i++ {
			out.Index(i).Set(normalizeValue(val.Index(i)))
		}
		return out

	case reflect.Map:
		if val.IsNil() {
			return val
		}
		out := reflect.MakeMapWithSize(val.Type(), val.Len())
		iter := val.MapRange()
		for iter.Next() {
			k := iter.Key()
			v := iter.Value()
			if v.IsValid() && !(v.Kind() == reflect.Interface && v.IsNil()) {
				v = normalizeValue(v)
			}
			out.SetMapIndex(k, v)
		}
		return out

	case reflect.Struct:
		if val.Type() == timeType {
			return val
		}
		out := reflect.New(val.Type()).Elem()
		out.Set(val)
		for i := 0; i < val.NumField(); i++ {
			sf := val.Type().Field(i)
			if !sf.IsExported() {
				continue
			}
			out.Field(i).Set(normalizeValue(val.Field(i)))
		}
		return out

	default:
		return val
	}
}

func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteErrorWithDetails(w, status, code, message, nil)
}

func WriteErrorWithDetails(w http.ResponseWriter, status int, code, message string, details map[string]any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(APIResponse{
		Success: false,
		Error: &APIError{
			Code:    code,
			Message: message,
			Details: details,
		},
	})
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

// WriteDomainError maps domain errors to safe HTTP status codes and messages
// without leaking internal implementation details or secrets.
func WriteDomainError(w http.ResponseWriter, logger *slog.Logger, err error) {
	WriteDomainErrorCtx(context.Background(), w, logger, err)
}

// WriteDomainErrorCtx maps domain errors to safe HTTP status codes and messages,
// logging internal errors server-side with the request ID from ctx or response headers.
func WriteDomainErrorCtx(ctx context.Context, w http.ResponseWriter, logger *slog.Logger, err error) {
	var ruleConflict *service.RuleConflictError
	if errors.As(err, &ruleConflict) {
		WriteErrorWithDetails(w, http.StatusConflict, "RULE_ALREADY_EXISTS", "This destination already has a split rule", map[string]any{
			"existing_rule_id": ruleConflict.ExistingRuleID,
		})
		return
	}

	switch {
	case errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrInvalidRule),
		errors.Is(err, domain.ErrInvalidBeneficiary),
		errors.Is(err, domain.ErrInvalidWallet),
		errors.Is(err, domain.ErrValidation):
		WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, domain.ErrUnauthorized):
		WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
	case errors.Is(err, domain.ErrForbidden):
		WriteError(w, http.StatusForbidden, "FORBIDDEN", "You do not have permission to access this resource")
	case errors.Is(err, domain.ErrKYCRequired):
		WriteError(w, http.StatusForbidden, "KYC_REQUIRED", "KYC verification must be completed before performing this action")
	case errors.Is(err, domain.ErrTierLimitExceeded):
		WriteError(w, http.StatusUnprocessableEntity, "TIER_LIMIT_EXCEEDED", err.Error())
	case errors.Is(err, domain.ErrRateLimitExceeded):
		WriteError(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many verification attempts. Please try again later.")
	case errors.Is(err, domain.ErrNotFound):
		WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource not found")
	case errors.Is(err, domain.ErrIdempotencyConflict):
		WriteError(w, http.StatusConflict, "IDEMPOTENCY_KEY_CONFLICT", "Idempotency-Key reused with a different request payload")
	case errors.Is(err, domain.ErrRuleAlreadyExists):
		WriteError(w, http.StatusConflict, "RULE_ALREADY_EXISTS", "This destination already has a split rule")
	case errors.Is(err, domain.ErrWalletNotEmpty):
		WriteError(w, http.StatusConflict, "WALLET_NOT_EMPTY", "Wallet cannot be deleted with a non-zero balance or pending transactions")
	case errors.Is(err, domain.ErrNoUnallocatedFunds):
		WriteError(w, http.StatusConflict, "NO_UNALLOCATED_FUNDS", "No unallocated salary funds are available to split")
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
	case errors.Is(err, domain.ErrIdentityRequired):
		WriteError(w, http.StatusUnprocessableEntity, "IDENTITY_REQUIRED", "A valid 11-digit BVN or NIN is required to provision your salary account")
	case errors.Is(err, domain.ErrGatewayRefused):
		WriteError(w, http.StatusUnprocessableEntity, "GATEWAY_REFUSED", "The banking partner could not verify your identity details; please check your BVN/NIN and try again")
	case errors.Is(err, domain.ErrInvalidRecipient):
		WriteError(w, http.StatusUnprocessableEntity, "INVALID_RECIPIENT", "No bank account matches that bank code and account number")
	case errors.Is(err, domain.ErrProviderNotConfigured):
		WriteError(w, http.StatusServiceUnavailable, "PROVIDER_NOT_CONFIGURED", "Provider not configured")
	case errors.Is(err, domain.ErrBeneficiaryLookupUnavailable):
		WriteError(w, http.StatusServiceUnavailable, "BENEFICIARY_LOOKUP_UNAVAILABLE", "Bank account verification is temporarily unavailable. Please try again shortly.")
	case errors.Is(err, domain.ErrProviderUnavailable):
		WriteError(w, http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE", "Verification is temporarily unavailable. Please try again shortly.")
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
