package repository

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPostgresPool creates and verifies a pgxpool connection pool for Supabase/PostgreSQL.
func NewPostgresPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("%w: DATABASE_URL is required", domain.ErrInvalidRule)
	}

	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid database configuration: %w", err)
	}

	cfg.MaxConns = 15
	cfg.MinConns = 2
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.HealthCheckPeriod = 1 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create database pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return pool, nil
}

// mapPGError translates PostgreSQL/pgx errors into safe domain errors without leaking SQL details.
func mapPGError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			switch pgErr.ConstraintName {
			case "pay_cycles_idempotency_key_key", "idx_pay_cycles_one_auto_per_payment":
				return fmt.Errorf("%w: %w", domain.ErrDuplicatePayCycle, err)
			case "idx_split_rules_unique_wallet", "idx_split_rules_unique_beneficiary":
				return fmt.Errorf("%w: %w", domain.ErrRuleAlreadyExists, err)
			default:
				return fmt.Errorf("%w: %w", domain.ErrDuplicateEvent, err)
			}
		case "23503": // foreign_key_violation
			return domain.ErrNotFound
		case "23514": // check_violation
			if pgErr.ConstraintName == "wallets_available_kobo_check" || pgErr.ConstraintName == "wallets_reserved_kobo_check" {
				return domain.ErrInsufficientFunds
			}
			return domain.ErrInvalidRule
		case "22P02": // invalid_text_representation (e.g. malformed UUID)
			return domain.ErrInvalidRule
		}
	}
	return fmt.Errorf("database operation failed: %w", err)
}

// NewUUID generates a random RFC 4122 version 4 UUID string.
func NewUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
