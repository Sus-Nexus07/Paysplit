package repository_test

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

func getTestPostgresPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("PAYSPLIT_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("skipping PostgreSQL integration test: PAYSPLIT_TEST_DATABASE_URL is not set")
	}

	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("invalid PAYSPLIT_TEST_DATABASE_URL: %v", err)
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "localhost" && host != "127.0.0.1" && host != "::1" {
		t.Fatalf("refusing to run integration tests against non-localhost host %q", host)
	}
	dbName := strings.TrimPrefix(parsed.Path, "/")
	if !strings.HasSuffix(dbName, "_test") {
		t.Fatalf("refusing to run integration tests against database %q: name must end in _test", dbName)
	}

	schemaName := "test_run_" + strings.ReplaceAll(repository.NewUUID(), "-", "")

	// Configure pool so every connection uses the throwaway schema.
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse test dsn: %v", err)
	}
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schemaName

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// Create the throwaway schema using a temporary default connection first.
	adminPool, err := repository.NewPostgresPool(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test postgres: %v", err)
	}
	if _, err := adminPool.Exec(ctx, `CREATE SCHEMA `+schemaName); err != nil {
		adminPool.Close()
		t.Fatalf("create throwaway schema %s: %v", schemaName, err)
	}
	adminPool.Close()

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("create scoped test pool: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		if ap, err := repository.NewPostgresPool(cleanupCtx, dsn); err == nil {
			_, _ = ap.Exec(cleanupCtx, `DROP SCHEMA IF EXISTS `+schemaName+` CASCADE`)
			ap.Close()
		}
	})

	migrations := []string{
		"001_initial_schema.sql",
		"002_ledger_balance_invariant.sql",
		"003_ledger_immutability.sql",
		"004_prd_alignment.sql",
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
	savWalletID := repository.NewUUID()
	ruleSavID := repository.NewUUID()
	ruleBenID := repository.NewUUID()
	paymentID := repository.NewUUID()
	now := time.Now().UTC()

	_, err := pool.Exec(ctx, `
		INSERT INTO profiles (id, email, full_name, role, country, kyc_status) VALUES ($1, $2, 'Ada Test', 'user', 'NG', 'approved')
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
		INSERT INTO wallets (id, user_id, wallet_type, name, category, currency, available_kobo, reserved_kobo)
		VALUES ($1, $2, 'savings', 'General Savings', 'Savings', 'NGN', 0, 0)
	`, savWalletID, userID)
	if err != nil {
		t.Fatalf("seed savings wallet: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO split_rules (id, user_id, name, target_type, wallet_id, allocation_type, percentage_bps, priority, status, is_active)
		VALUES ($1, $2, '10% Savings', 'savings', $3, 'percentage', 1000, 1, 'active', TRUE)
	`, ruleSavID, userID, savWalletID)
	if err != nil {
		t.Fatalf("seed savings rule: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO split_rules (id, user_id, name, target_type, beneficiary_id, allocation_type, fixed_amount_kobo, priority, status, is_active)
		VALUES ($1, $2, 'Mom', 'beneficiary', $3, 'fixed', 10000000, 2, 'active', TRUE)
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
				TriggerType:       "automatic",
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

	// Verify append-only audit_logs immutability trigger prevents mutating audit_logs.
	_, err = pool.Exec(ctx, `UPDATE audit_logs SET action = 'tampered' WHERE user_id = $1`, userID)
	if err == nil {
		t.Fatalf("expected audit_logs immutability trigger to reject UPDATE")
	}
}

func TestPostgresStore_ConcurrentGetOrCreateMainWallet(t *testing.T) {
	pool := getTestPostgresPool(t)
	ctx := context.Background()

	userID := repository.NewUUID()
	_, err := pool.Exec(ctx, `
		INSERT INTO profiles (id, email, full_name, role, country, kyc_status)
		VALUES ($1, $2, 'Main Wallet User', 'user', 'NG', 'approved')
	`, userID, "mainwallet+"+userID+"@example.com")
	if err != nil {
		t.Fatalf("seed profile: %v", err)
	}

	store := repository.NewPostgresStore(pool)
	const workers = 6
	var wg sync.WaitGroup
	walletIDs := make(chan string, workers)
	errs := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := store.WithTx(ctx, func(tx repository.TxStore) error {
				w, err := tx.GetOrCreateMainWallet(ctx, userID)
				if err != nil {
					return err
				}
				walletIDs <- w.ID
				return nil
			})
			if err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(walletIDs)
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent GetOrCreateMainWallet failed: %v", err)
	}

	var firstID string
	for id := range walletIDs {
		if firstID == "" {
			firstID = id
		} else if id != firstID {
			t.Fatalf("expected all concurrent calls to return same main wallet ID %q, got %q", firstID, id)
		}
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM wallets WHERE user_id = $1 AND wallet_type = 'main'`, userID).Scan(&count); err != nil {
		t.Fatalf("count main wallets: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected exactly 1 main wallet row, got %d", count)
	}
}
