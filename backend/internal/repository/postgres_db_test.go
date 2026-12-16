package repository

import (
	"errors"
	"strings"
	"testing"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestMapPGError_WrapsOriginalCause(t *testing.T) {
	pgErr := &pgconn.PgError{
		Code:    "42P10",
		Message: "there is no unique or exclusion constraint matching the ON CONFLICT specification",
	}

	mapped := mapPGError(pgErr)
	if mapped == nil {
		t.Fatal("expected non-nil error")
	}
	if !strings.Contains(mapped.Error(), "database operation failed") {
		t.Fatalf("expected generic prefix in error, got %q", mapped.Error())
	}

	var unwrapped *pgconn.PgError
	if !errors.As(mapped, &unwrapped) {
		t.Fatalf("expected mapped error to unwrap to *pgconn.PgError, got %T", mapped)
	}
	if unwrapped.Code != "42P10" {
		t.Fatalf("expected PgError code 42P10, got %q", unwrapped.Code)
	}
	if !errors.Is(mapped, pgErr) {
		t.Fatal("expected errors.Is(mapped, pgErr) to be true")
	}
}

func TestMapPGError_UniqueViolationByConstraintName(t *testing.T) {
	tests := []struct {
		name           string
		constraintName string
		wantTarget     error
		wantNotTarget  error
	}{
		{
			name:           "pay_cycles idempotency key constraint",
			constraintName: "pay_cycles_idempotency_key_key",
			wantTarget:     domain.ErrDuplicatePayCycle,
			wantNotTarget:  domain.ErrDuplicateEvent,
		},
		{
			name:           "pay_cycles one automatic per payment partial index",
			constraintName: "idx_pay_cycles_one_auto_per_payment",
			wantTarget:     domain.ErrDuplicatePayCycle,
			wantNotTarget:  domain.ErrDuplicateEvent,
		},
		{
			name:           "other unique constraint",
			constraintName: "transfers_idempotency_key_key",
			wantTarget:     domain.ErrDuplicateEvent,
			wantNotTarget:  domain.ErrDuplicatePayCycle,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pgErr := &pgconn.PgError{
				Code:           "23505",
				ConstraintName: tc.constraintName,
				Message:        "duplicate key value violates unique constraint",
			}
			mapped := mapPGError(pgErr)
			if !errors.Is(mapped, tc.wantTarget) {
				t.Fatalf("expected errors.Is(mapped, %v) to be true, got %v", tc.wantTarget, mapped)
			}
			if errors.Is(mapped, tc.wantNotTarget) {
				t.Fatalf("expected errors.Is(mapped, %v) to be false, got %v", tc.wantNotTarget, mapped)
			}
			var unwrapped *pgconn.PgError
			if !errors.As(mapped, &unwrapped) || unwrapped.ConstraintName != tc.constraintName {
				t.Fatalf("expected wrapped *pgconn.PgError with constraint %q, got %v", tc.constraintName, mapped)
			}
		})
	}
}
