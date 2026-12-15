package repository_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

func getTestPostgresPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("PAYSPLIT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("skipping PostgreSQL integration test: PAYSPLIT_TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := repository.NewPostgresPool(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test postgres: %v", err)
	}
	t.Cleanup(pool.Close)

	// Apply migrations idempotently for the test schema.
	migrations := []string{
		"001_initial_schema.sql",
		"002_ledger_balance_invariant.sql",
		"003_ledger_immutability.sql",
	}
	for _, m := range migrations {
		sqlBytes, err := os.ReadFile(filepath.Join("..", "..", "migrations", m))
		if err != nil {
			t.Fatalf("read migration %s: %v", m, err)
		}
		if _, err := pool.Exec(ctx, string(sqlBytes)); err != nil {
			t.Fatalf("apply migration %s: %v", m, err)
		}
	}

	return pool
}

func TestPostgresStore_ConcurrentIdempotencyAndLedgerInvariants(t *testing.T) {
	pool := getTestPostgresPool(t)
	ctx := context.Background()

	userID := repository.NewUUID()
	colAccID := repository.NewUUID()
	benID := repository.NewUUID()
	ruleSavID := repository.NewUUID()
	ruleBenID := repository.NewUUID()
	paymentID := repository.NewUUID()
	now := time.Now().UTC()

	// Seed test records and clean up afterwards.
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM profiles WHERE id = $1`, userID)
	})

	_, err := pool.Exec(ctx, `
		INSERT INTO profiles (id, email, full_name, kyc_status) VALUES ($1, $2, 'Ada Test', 'verified')
	`, userID, "pgtest+"+userID+"@example.com")
	if err != nil {
		t.Fatalf("seed profile: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO collection_accounts (id, user_id, provider, account_number, bank_name, account_name, provider_reference)
		VALUES ($1, $2, 'hepaid', $3, 'Test Bank', 'Ada Test', $4)
	`, colAccID, userID, userID[:10], "ref_"+userID[:8])
	if err != nil {
		t.Fatalf("seed collection account: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO beneficiaries (id, user_id, name, bank_name, bank_code, account_number)
		VALUES ($1, $2, 'Mom', 'GTB', '058', '0123456789')
	`, benID, userID)
	if err != nil {
		t.Fatalf("seed beneficiary: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO split_rules (id, user_id, name, target_type, allocation_type, percentage_bps, priority, is_active)
		VALUES ($1, $2, '10% Savings', 'savings', 'percentage', 1000, 1, TRUE)
	`, ruleSavID, userID)
	if err != nil {
		t.Fatalf("seed savings rule: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO split_rules (id, user_id, name, target_type, beneficiary_id, allocation_type, fixed_amount_kobo, priority, is_active)
		VALUES ($1, $2, 'Mom', 'beneficiary', $3, 'fixed', 10000000, 2, TRUE)
	`, ruleBenID, userID, benID)
	if err != nil {
		t.Fatalf("seed beneficiary rule: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO incoming_payments (id, user_id, collection_account_id, provider, provider_reference, amount_kobo, currency, status, confirmed_at)
		VALUES ($1, $2, $3, 'hepaid', $4, 60000000, 'NGN', 'confirmed', $5)
	`, paymentID, userID, colAccID, "hp_pg_"+paymentID[:8], now)
	if err != nil {
		t.Fatalf("seed incoming payment: %v", err)
	}

	store := repository.NewPostgresStore(pool)
	svc := service.NewPayCycleService(store)

	const workers = 6
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.ProcessIncomingSalary(ctx, service.ProcessSalaryInput{
				UserID:            userID,
				IncomingPaymentID: paymentID,
				IdempotencyKey:    "pg_idem_" + paymentID,
			})
			if err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent ProcessIncomingSalary failed: %v", err)
	}

	var transferCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM transfers WHERE user_id = $1`, userID).Scan(&transferCount); err != nil {
		t.Fatalf("count transfers: %v", err)
	}
	if transferCount != 1 {
		t.Fatalf("expected 1 transfer in PostgreSQL, got %d", transferCount)
	}

	// Verify immutability trigger prevents mutating ledger_entries.
	_, err = pool.Exec(ctx, `UPDATE ledger_entries SET amount_kobo = 1 WHERE transaction_id IN (SELECT id FROM ledger_transactions WHERE user_id = $1)`, userID)
	if err == nil {
		t.Fatalf("expected ledger immutability trigger to reject UPDATE")
	}
}
