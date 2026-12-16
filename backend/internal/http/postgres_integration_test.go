package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newPGTestRouter(t *testing.T, appEnv string) (http.Handler, *pgxpool.Pool, *repository.PostgresStore, string) {
	t.Helper()
	pool := testdb.OpenPool(t)
	store := repository.NewPostgresStore(pool)
	limits := service.TierLimitsConfig{
		VerifiedSingleTxLimitKobo:   domain.NairaToKobo(5_000_000),
		UnverifiedSingleTxLimitKobo: 0,
	}
	pcSvc := service.NewPayCycleServiceWithLimits(store, limits)
	apiSvc := service.NewAPIService(store, pcSvc, nil, limits, appEnv)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	const jwtSecret = "pg-integration-jwt-secret-32-chars!"
	cfg := config.Config{
		AppEnv:                 appEnv,
		FrontendOrigin:         "http://localhost:5173",
		AllowedOrigins:         []string{"http://localhost:5173"},
		TrustedProxy:           true,
		SupabaseJWTSecret:      jwtSecret,
		RateLimitPerIPPerMin:   1000,
		RateLimitPerUserPerMin: 1000,
	}
	router := NewRouterWithDeps(cfg, logger, RouterDeps{
		APIService:  apiSvc,
		PayCycleSvc: pcSvc,
		DBPinger:    pool,
	})
	return router, pool, store, jwtSecret
}

// assertLedgerInvariants verifies across the entire database schema that:
// 1. Every ledger transaction is balanced (sum(debits) == sum(credits)).
// 2. For every user, confirmed incoming salary equals wallet balances (available + reserved) + active/completed external transfers.
func assertLedgerInvariants(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()

	var unbalancedCount int
	err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM (
			SELECT transaction_id,
			       COALESCE(SUM(CASE WHEN entry_type = 'debit' THEN amount_kobo ELSE 0 END), 0) AS debits,
			       COALESCE(SUM(CASE WHEN entry_type = 'credit' THEN amount_kobo ELSE 0 END), 0) AS credits
			FROM ledger_entries
			GROUP BY transaction_id
			HAVING COALESCE(SUM(CASE WHEN entry_type = 'debit' THEN amount_kobo ELSE 0 END), 0)
			    <> COALESCE(SUM(CASE WHEN entry_type = 'credit' THEN amount_kobo ELSE 0 END), 0)
		) t
	`).Scan(&unbalancedCount)
	if err != nil {
		t.Fatalf("check balanced ledger transactions: %v", err)
	}
	if unbalancedCount != 0 {
		t.Fatalf("found %d unbalanced ledger transactions", unbalancedCount)
	}

	rows, err := pool.Query(ctx, `SELECT id FROM profiles`)
	if err != nil {
		t.Fatalf("list profiles for conservation check: %v", err)
	}
	defer rows.Close()
	var userIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan profile id: %v", err)
		}
		userIDs = append(userIDs, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate profiles: %v", err)
	}

	for _, uid := range userIDs {
		var salaryIn int64
		if err := pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(amount_kobo), 0)
			FROM incoming_payments
			WHERE user_id = $1 AND status = 'confirmed'
		`, uid).Scan(&salaryIn); err != nil {
			t.Fatalf("sum incoming_payments for %s: %v", uid, err)
		}

		var walletAvail, walletReserved int64
		if err := pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(available_kobo), 0), COALESCE(SUM(reserved_kobo), 0)
			FROM wallets
			WHERE user_id = $1
		`, uid).Scan(&walletAvail, &walletReserved); err != nil {
			t.Fatalf("sum wallets for %s: %v", uid, err)
		}

		var transfersOut int64
		if err := pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(amount_kobo), 0)
			FROM transfers
			WHERE user_id = $1 AND status = 'success'
		`, uid).Scan(&transfersOut); err != nil {
			t.Fatalf("sum transfers for %s: %v", uid, err)
		}

		totalOut := walletAvail + walletReserved + transfersOut
		if salaryIn != totalOut {
			t.Fatalf("money conservation violated for user %s: salary_in=%d, wallet_avail=%d + wallet_reserved=%d + transfers=%d = %d",
				uid, salaryIn, walletAvail, walletReserved, transfersOut, totalOut)
		}
	}

	// Verify full ledger-to-projection reconciliation (Task C2/C3).
	store := repository.NewPostgresStore(pool)
	var report domain.ReconciliationReport
	if err := store.WithTx(ctx, func(tx repository.TxStore) error {
		r, err := tx.ReconcileLedger(ctx)
		if err != nil {
			return err
		}
		report = r
		return nil
	}); err != nil {
		t.Fatalf("ReconcileLedger failed: %v", err)
	}
	if report.UnbalancedTxCount != 0 || report.MismatchCount != 0 {
		t.Fatalf("ReconcileLedger reported mismatches: %+v", report)
	}
}

func TestPG_Scenario1_ProfileWalletsBeneficiariesAndRules(t *testing.T) {
	router, pool, _, secret := newPGTestRouter(t, "development")
	userID := repository.NewUUID()
	token := makeTestHS256Token(secret, userID, "ada.pg@example.com", "user")

	// Concurrent first GET /api/v1/me requests must all succeed and create exactly 1 profile + 1 main wallet.
	const workers = 6
	var wg sync.WaitGroup
	errs := make(chan int, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := doReq(router, http.MethodGet, "/api/v1/me", token, nil, nil)
			if rec.Code != http.StatusOK {
				errs <- rec.Code
			}
		}()
	}
	wg.Wait()
	close(errs)
	for code := range errs {
		t.Fatalf("concurrent GET /api/v1/me returned %d", code)
	}

	var profileCount int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM profiles WHERE id = $1`, userID).Scan(&profileCount); err != nil {
		t.Fatalf("count profiles: %v", err)
	}
	if profileCount != 1 {
		t.Fatalf("expected 1 profile, got %d", profileCount)
	}

	// Create goal wallet.
	wRec := doReq(router, http.MethodPost, "/api/v1/wallets", token, map[string]any{
		"name":               "Rent",
		"category":           "Rent",
		"target_amount_kobo": domain.NairaToKobo(500_000),
	}, nil)
	if wRec.Code != http.StatusCreated {
		t.Fatalf("POST /wallets failed: %d %s", wRec.Code, wRec.Body.String())
	}
	var wBody struct {
		Data domain.Wallet `json:"data"`
	}
	_ = json.Unmarshal(wRec.Body.Bytes(), &wBody)
	walletID := wBody.Data.ID

	// Call dashboard to ensure main wallet is provisioned, then list wallets -> should include main + Rent.
	if dash := doReq(router, http.MethodGet, "/api/v1/dashboard", token, nil, nil); dash.Code != http.StatusOK {
		t.Fatalf("GET /dashboard failed: %d %s", dash.Code, dash.Body.String())
	}
	listW := doReq(router, http.MethodGet, "/api/v1/wallets", token, nil, nil)
	if listW.Code != http.StatusOK {
		t.Fatalf("GET /wallets failed: %d %s", listW.Code, listW.Body.String())
	}
	var wList struct {
		Data struct {
			Wallets []domain.Wallet `json:"wallets"`
		} `json:"data"`
	}
	_ = json.Unmarshal(listW.Body.Bytes(), &wList)
	if len(wList.Data.Wallets) != 2 {
		t.Fatalf("expected 2 wallets, got %d: %s", len(wList.Data.Wallets), listW.Body.String())
	}
	var mainWalletCount int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM wallets WHERE user_id = $1 AND wallet_type = 'main'`, userID).Scan(&mainWalletCount); err != nil {
		t.Fatalf("count main wallets: %v", err)
	}
	if mainWalletCount != 1 {
		t.Fatalf("expected 1 main wallet, got %d", mainWalletCount)
	}

	// Update wallet.
	updW := doReq(router, http.MethodPatch, "/api/v1/wallets/"+walletID, token, map[string]any{
		"name":     "House Rent",
		"category": "Rent",
	}, nil)
	if updW.Code != http.StatusOK {
		t.Fatalf("PATCH /wallets/{id} failed: %d %s", updW.Code, updW.Body.String())
	}

	// Cannot delete main wallet.
	var mainID string
	for _, w := range wList.Data.Wallets {
		if w.WalletType == "main" {
			mainID = w.ID
		}
	}
	if delMain := doReq(router, http.MethodDelete, "/api/v1/wallets/"+mainID, token, nil, nil); delMain.Code == http.StatusOK || delMain.Code == http.StatusNoContent {
		t.Fatalf("expected deleting main wallet to be rejected, got %d", delMain.Code)
	}

	// Create beneficiary and verify masked number in response.
	bRec := doReq(router, http.MethodPost, "/api/v1/beneficiaries", token, map[string]any{
		"name":           "Mom",
		"category":       "Family",
		"bank_name":      "GTBank",
		"bank_code":      "058",
		"account_number": "0123456789",
	}, nil)
	if bRec.Code != http.StatusCreated {
		t.Fatalf("POST /beneficiaries failed: %d %s", bRec.Code, bRec.Body.String())
	}
	if strings.Contains(bRec.Body.String(), "0123456789") {
		t.Fatalf("beneficiary response must mask account number, got %s", bRec.Body.String())
	}
	var bBody struct {
		Data domain.Beneficiary `json:"data"`
	}
	_ = json.Unmarshal(bRec.Body.Bytes(), &bBody)

	// Create fixed + percentage split rules (draft, because KYC is unverified).
	r1 := doReq(router, http.MethodPost, "/api/v1/split-rules", token, map[string]any{
		"name":            "Rent 25%",
		"target_type":     "savings",
		"wallet_id":       walletID,
		"allocation_type": "percentage",
		"percentage_bps":  2500,
		"priority":        1,
		"activate":        false,
	}, nil)
	if r1.Code != http.StatusCreated {
		t.Fatalf("POST /split-rules (savings) failed: %d %s", r1.Code, r1.Body.String())
	}
	var r1Body struct {
		Data domain.SplitRule `json:"data"`
	}
	_ = json.Unmarshal(r1.Body.Bytes(), &r1Body)

	r2 := doReq(router, http.MethodPost, "/api/v1/split-rules", token, map[string]any{
		"name":              "Mom 50k",
		"target_type":       "beneficiary",
		"beneficiary_id":    bBody.Data.ID,
		"allocation_type":   "fixed",
		"fixed_amount_kobo": domain.NairaToKobo(50_000),
		"priority":          2,
		"activate":          false,
	}, nil)
	if r2.Code != http.StatusCreated {
		t.Fatalf("POST /split-rules (beneficiary) failed: %d %s", r2.Code, r2.Body.String())
	}

	// One-rule-per-destination 409 with existing_rule_id.
	dupRec := doReq(router, http.MethodPost, "/api/v1/split-rules", token, map[string]any{
		"name":            "Duplicate Rent",
		"target_type":     "savings",
		"wallet_id":       walletID,
		"allocation_type": "percentage",
		"percentage_bps":  1000,
		"priority":        3,
	}, nil)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate destination rule, got %d: %s", dupRec.Code, dupRec.Body.String())
	}
	if !strings.Contains(dupRec.Body.String(), r1Body.Data.ID) {
		t.Fatalf("expected 409 to include existing_rule_id %q, got %s", r1Body.Data.ID, dupRec.Body.String())
	}

	// Activate blocked without KYC.
	actRec := doReq(router, http.MethodPost, "/api/v1/split-rules/"+r1Body.Data.ID+"/activate", token, nil, nil)
	if actRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 activating rule without KYC, got %d: %s", actRec.Code, actRec.Body.String())
	}

	// Delete empty goal wallet that has a draft rule: check wallet delete rule enforcement.
	// Deleting a wallet with an existing rule should be blocked or clean depending on policy; let's delete rule first then wallet.
	if delR := doReq(router, http.MethodDelete, "/api/v1/split-rules/"+r1Body.Data.ID, token, nil, nil); delR.Code != http.StatusOK && delR.Code != http.StatusNoContent {
		t.Fatalf("DELETE /split-rules/{id} failed: %d %s", delR.Code, delR.Body.String())
	}
	if delW := doReq(router, http.MethodDelete, "/api/v1/wallets/"+walletID, token, nil, nil); delW.Code != http.StatusOK && delW.Code != http.StatusNoContent {
		t.Fatalf("DELETE /wallets/{id} failed: %d %s", delW.Code, delW.Body.String())
	}

	assertLedgerInvariants(t, pool)
}

func TestPG_Scenario2_SimulatePayIn_AutoSplit_Transactions_Dashboard_Notifications(t *testing.T) {
	router, pool, _, secret := newPGTestRouter(t, "development")
	userID := repository.NewUUID()
	token := makeTestHS256Token(secret, userID, "payin.pg@example.com", "user")

	// Bootstrap profile and approve KYC via test fixture.
	if rec := doReq(router, http.MethodGet, "/api/v1/me", token, nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("GET /me failed: %d", rec.Code)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE profiles SET kyc_status = 'approved' WHERE id = $1`, userID); err != nil {
		t.Fatalf("approve KYC fixture: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO collection_accounts (id, user_id, provider, account_number, bank_name, account_name, provider_reference)
		VALUES ($1, $2, 'hepaid', $3, 'Test Bank', 'PayIn User', $4)
	`, repository.NewUUID(), userID, userID[:10], "ref_"+userID[:8]); err != nil {
		t.Fatalf("seed collection account: %v", err)
	}

	// Create wallet + beneficiary + 3 rules (1st: 20% savings, 2nd: 50k beneficiary, 3rd: 900k beneficiary that will be skipped for insufficient remainder).
	wRec := doReq(router, http.MethodPost, "/api/v1/wallets", token, map[string]any{"name": "Emergency", "category": "Emergency"}, nil)
	if wRec.Code != http.StatusCreated {
		t.Fatalf("POST /wallets failed: %d %s", wRec.Code, wRec.Body.String())
	}
	var wBody struct {
		Data domain.Wallet `json:"data"`
	}
	_ = json.Unmarshal(wRec.Body.Bytes(), &wBody)

	b1Rec := doReq(router, http.MethodPost, "/api/v1/beneficiaries", token, map[string]any{
		"name": "Mom", "category": "Family", "bank_name": "GTBank", "bank_code": "058", "account_number": "0123456789",
	}, nil)
	if b1Rec.Code != http.StatusCreated {
		t.Fatalf("POST /beneficiaries 1 failed: %d %s", b1Rec.Code, b1Rec.Body.String())
	}
	var b1Body struct {
		Data domain.Beneficiary `json:"data"`
	}
	_ = json.Unmarshal(b1Rec.Body.Bytes(), &b1Body)

	b2Rec := doReq(router, http.MethodPost, "/api/v1/beneficiaries", token, map[string]any{
		"name": "Car", "category": "Other", "bank_name": "Access", "bank_code": "044", "account_number": "0987654321",
	}, nil)
	if b2Rec.Code != http.StatusCreated {
		t.Fatalf("POST /beneficiaries 2 failed: %d %s", b2Rec.Code, b2Rec.Body.String())
	}
	var b2Body struct {
		Data domain.Beneficiary `json:"data"`
	}
	_ = json.Unmarshal(b2Rec.Body.Bytes(), &b2Body)

	for _, ruleReq := range []map[string]any{
		{"name": "Emergency 20%", "target_type": "savings", "wallet_id": wBody.Data.ID, "allocation_type": "percentage", "percentage_bps": 2000, "priority": 1, "activate": true},
		{"name": "Mom 50k", "target_type": "beneficiary", "beneficiary_id": b1Body.Data.ID, "allocation_type": "fixed", "fixed_amount_kobo": domain.NairaToKobo(50_000), "priority": 2, "activate": true},
		{"name": "Car 900k", "target_type": "beneficiary", "beneficiary_id": b2Body.Data.ID, "allocation_type": "fixed", "fixed_amount_kobo": domain.NairaToKobo(900_000), "priority": 3, "activate": true},
	} {
		rec := doReq(router, http.MethodPost, "/api/v1/split-rules", token, ruleReq, nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create active rule failed: %d %s", rec.Code, rec.Body.String())
		}
	}

	// Simulate pay-in of 500,000 NGN -> 20% = 100k to Emergency, 50k to Mom, 900k skipped, 350k remainder in main.
	payRec := doReq(router, http.MethodPost, "/dev/simulate-payin", token, map[string]any{
		"amount_kobo": domain.NairaToKobo(500_000),
	}, nil)
	if payRec.Code != http.StatusOK {
		t.Fatalf("POST /dev/simulate-payin failed: %d %s", payRec.Code, payRec.Body.String())
	}

	// List executions & check execution detail.
	execListRec := doReq(router, http.MethodGet, "/api/v1/splits/executions", token, nil, nil)
	if execListRec.Code != http.StatusOK {
		t.Fatalf("GET /splits/executions failed: %d %s", execListRec.Code, execListRec.Body.String())
	}
	var execList struct {
		Data struct {
			Executions []domain.PayCycle `json:"executions"`
		} `json:"data"`
	}
	_ = json.Unmarshal(execListRec.Body.Bytes(), &execList)
	if len(execList.Data.Executions) != 1 {
		t.Fatalf("expected 1 execution, got %d: %s", len(execList.Data.Executions), execListRec.Body.String())
	}
	execID := execList.Data.Executions[0].ID

	detailRec := doReq(router, http.MethodGet, "/api/v1/splits/executions/"+execID, token, nil, nil)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("GET /splits/executions/{id} failed: %d %s", detailRec.Code, detailRec.Body.String())
	}
	if !strings.Contains(detailRec.Body.String(), "skipped") {
		t.Fatalf("expected execution detail to include skipped rule reason, got %s", detailRec.Body.String())
	}

	// Transactions: pagination, filters, search.
	for _, q := range []string{
		"/api/v1/transactions?limit=2&offset=0",
		"/api/v1/transactions?type=salary_in",
		"/api/v1/transactions?type=savings_allocation",
		"/api/v1/transactions?type=beneficiary_payout",
		"/api/v1/transactions?status=posted",
		"/api/v1/transactions?search=Emergency",
	} {
		txRec := doReq(router, http.MethodGet, q, token, nil, nil)
		if txRec.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d %s", q, txRec.Code, txRec.Body.String())
		}
	}

	// Dashboard totals: salary_received_kobo must be 500,000 NGN (not inflated by internal allocations).
	dashRec := doReq(router, http.MethodGet, "/api/v1/dashboard", token, nil, nil)
	if dashRec.Code != http.StatusOK {
		t.Fatalf("GET /dashboard failed: %d %s", dashRec.Code, dashRec.Body.String())
	}
	var dashBody struct {
		Data struct {
			SalaryReceivedKobo domain.Kobo `json:"salary_received_kobo"`
			MainBalanceKobo    domain.Kobo `json:"main_balance_kobo"`
		} `json:"data"`
	}
	_ = json.Unmarshal(dashRec.Body.Bytes(), &dashBody)
	if dashBody.Data.SalaryReceivedKobo != domain.NairaToKobo(500_000) {
		t.Fatalf("expected dashboard salary_received_kobo=%d (internal allocations excluded), got %d",
			domain.NairaToKobo(500_000), dashBody.Data.SalaryReceivedKobo)
	}
	if dashBody.Data.MainBalanceKobo != domain.NairaToKobo(350_000) {
		t.Fatalf("expected main_balance_kobo=%d, got %d", domain.NairaToKobo(350_000), dashBody.Data.MainBalanceKobo)
	}

	// Notifications: should have at least 1 notification, mark read works.
	notifRec := doReq(router, http.MethodGet, "/api/v1/notifications", token, nil, nil)
	if notifRec.Code != http.StatusOK {
		t.Fatalf("GET /notifications failed: %d %s", notifRec.Code, notifRec.Body.String())
	}
	var notifList struct {
		Data struct {
			Notifications []domain.Notification `json:"notifications"`
		} `json:"data"`
	}
	_ = json.Unmarshal(notifRec.Body.Bytes(), &notifList)
	if len(notifList.Data.Notifications) == 0 {
		t.Fatalf("expected notifications after pay-in, got 0: %s", notifRec.Body.String())
	}
	markRec := doReq(router, http.MethodPost, "/api/v1/notifications/"+notifList.Data.Notifications[0].ID+"/read", token, nil, nil)
	if markRec.Code != http.StatusOK {
		t.Fatalf("POST /notifications/{id}/read failed: %d %s", markRec.Code, markRec.Body.String())
	}

	assertLedgerInvariants(t, pool)
}

func TestPG_Scenario3_RunNow_DraftPaymentAndConcurrency(t *testing.T) {
	router, pool, _, secret := newPGTestRouter(t, "development")
	userID := repository.NewUUID()
	token := makeTestHS256Token(secret, userID, "runnow.pg@example.com", "user")

	if rec := doReq(router, http.MethodGet, "/api/v1/me", token, nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("GET /me failed: %d", rec.Code)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE profiles SET kyc_status = 'approved' WHERE id = $1`, userID); err != nil {
		t.Fatalf("approve KYC: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO collection_accounts (id, user_id, provider, account_number, bank_name, account_name, provider_reference)
		VALUES ($1, $2, 'hepaid', $3, 'Test Bank', 'RunNow User', $4)
	`, repository.NewUUID(), userID, userID[:10], "ref_"+userID[:8]); err != nil {
		t.Fatalf("seed collection account: %v", err)
	}

	// Create wallet + draft rule (not active yet).
	wRec := doReq(router, http.MethodPost, "/api/v1/wallets", token, map[string]any{"name": "Goal", "category": "Savings"}, nil)
	var wBody struct {
		Data domain.Wallet `json:"data"`
	}
	_ = json.Unmarshal(wRec.Body.Bytes(), &wBody)

	rRec := doReq(router, http.MethodPost, "/api/v1/split-rules", token, map[string]any{
		"name": "Goal 10%", "target_type": "savings", "wallet_id": wBody.Data.ID,
		"allocation_type": "percentage", "percentage_bps": 1000, "priority": 1, "activate": false,
	}, nil)
	var rBody struct {
		Data domain.SplitRule `json:"data"`
	}
	_ = json.Unmarshal(rRec.Body.Bytes(), &rBody)

	// Payment 1 arrives while rule is draft -> goes to main, NOT split yet.
	if rec := doReq(router, http.MethodPost, "/dev/simulate-payin", token, map[string]any{
		"amount_kobo": domain.NairaToKobo(200_000),
	}, nil); rec.Code != http.StatusOK {
		t.Fatalf("payin 1 failed: %d %s", rec.Code, rec.Body.String())
	}

	// Activate rule.
	if rec := doReq(router, http.MethodPost, "/api/v1/split-rules/"+rBody.Data.ID+"/activate", token, nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("activate rule failed: %d %s", rec.Code, rec.Body.String())
	}

	// Payment 2 arrives while rule is active -> automatically split (10% of 100k = 10k).
	if rec := doReq(router, http.MethodPost, "/dev/simulate-payin", token, map[string]any{
		"amount_kobo": domain.NairaToKobo(100_000),
	}, nil); rec.Code != http.StatusOK {
		t.Fatalf("payin 2 failed: %d %s", rec.Code, rec.Body.String())
	}

	// Simultaneous Run Now calls with DIFFERENT Idempotency-Keys:
	// Payment 1 (200k) must be split once (20k), Payment 2 (100k) already split automatically must NOT be re-split!
	// Total in Goal wallet must be 10k (from payin 2) + 20k (from payin 1) = 30k.
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_ = doReq(router, http.MethodPost, "/api/v1/splits/run-now", token, nil, map[string]string{
				"Idempotency-Key": "pg_rn_diff_" + string(rune('a'+idx)),
			})
		}(i)
	}
	wg.Wait()

	// Also test simultaneous Run Now calls with SAME Idempotency-Key.
	var wg2 sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			_ = doReq(router, http.MethodPost, "/api/v1/splits/run-now", token, nil, map[string]string{
				"Idempotency-Key": "pg_rn_same_key",
			})
		}()
	}
	wg2.Wait()

	var goalAvail domain.Kobo
	if err := pool.QueryRow(context.Background(), `SELECT available_kobo FROM wallets WHERE id = $1`, wBody.Data.ID).Scan(&goalAvail); err != nil {
		t.Fatalf("query goal wallet: %v", err)
	}
	want := domain.NairaToKobo(30_000)
	if goalAvail != want {
		t.Fatalf("expected goal wallet available_kobo=%d (10k auto + 20k run-now), got %d", want, goalAvail)
	}

	assertLedgerInvariants(t, pool)
}

func TestPG_Scenario4_CrossUserIsolation(t *testing.T) {
	router, pool, _, secret := newPGTestRouter(t, "development")
	userA := repository.NewUUID()
	userB := repository.NewUUID()
	tokenA := makeTestHS256Token(secret, userA, "a.iso@example.com", "user")
	tokenB := makeTestHS256Token(secret, userB, "b.iso@example.com", "user")

	_ = doReq(router, http.MethodGet, "/api/v1/me", tokenA, nil, nil)
	_ = doReq(router, http.MethodGet, "/api/v1/me", tokenB, nil, nil)
	_, _ = pool.Exec(context.Background(), `UPDATE profiles SET kyc_status = 'approved' WHERE id = $1`, userA)
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO collection_accounts (id, user_id, provider, account_number, bank_name, account_name, provider_reference)
		VALUES ($1, $2, 'hepaid', $3, 'Test Bank', 'User A', $4)
	`, repository.NewUUID(), userA, userA[:10], "ref_"+userA[:8]); err != nil {
		t.Fatalf("seed collection account: %v", err)
	}

	wRec := doReq(router, http.MethodPost, "/api/v1/wallets", tokenA, map[string]any{"name": "A Wallet", "category": "Savings"}, nil)
	var wBody struct {
		Data domain.Wallet `json:"data"`
	}
	_ = json.Unmarshal(wRec.Body.Bytes(), &wBody)

	bRec := doReq(router, http.MethodPost, "/api/v1/beneficiaries", tokenA, map[string]any{
		"name": "A Ben", "category": "Family", "bank_name": "GTB", "bank_code": "058", "account_number": "0123456789",
	}, nil)
	if bRec.Code != http.StatusCreated {
		t.Fatalf("POST /beneficiaries failed: %d %s", bRec.Code, bRec.Body.String())
	}
	var bBody struct {
		Data domain.Beneficiary `json:"data"`
	}
	_ = json.Unmarshal(bRec.Body.Bytes(), &bBody)

	rRec := doReq(router, http.MethodPost, "/api/v1/split-rules", tokenA, map[string]any{
		"name": "A Rule", "target_type": "savings", "wallet_id": wBody.Data.ID,
		"allocation_type": "percentage", "percentage_bps": 1000, "priority": 1, "activate": true,
	}, nil)
	var rBody struct {
		Data domain.SplitRule `json:"data"`
	}
	_ = json.Unmarshal(rRec.Body.Bytes(), &rBody)

	if payRec := doReq(router, http.MethodPost, "/dev/simulate-payin", tokenA, map[string]any{"amount_kobo": domain.NairaToKobo(100_000)}, nil); payRec.Code != http.StatusOK {
		t.Fatalf("userA payin failed: %d %s", payRec.Code, payRec.Body.String())
	}

	exRec := doReq(router, http.MethodGet, "/api/v1/splits/executions", tokenA, nil, nil)
	if exRec.Code != http.StatusOK {
		t.Fatalf("GET /splits/executions failed: %d %s", exRec.Code, exRec.Body.String())
	}
	var exList struct {
		Data struct {
			Executions []domain.PayCycle `json:"executions"`
		} `json:"data"`
	}
	_ = json.Unmarshal(exRec.Body.Bytes(), &exList)
	if len(exList.Data.Executions) == 0 {
		t.Fatalf("expected at least 1 execution for userA, got 0: %s", exRec.Body.String())
	}

	txRec := doReq(router, http.MethodGet, "/api/v1/transactions", tokenA, nil, nil)
	if txRec.Code != http.StatusOK {
		t.Fatalf("GET /transactions failed: %d %s", txRec.Code, txRec.Body.String())
	}
	var txList struct {
		Data struct {
			Transactions []struct {
				ID string `json:"id"`
			} `json:"transactions"`
		} `json:"data"`
	}
	_ = json.Unmarshal(txRec.Body.Bytes(), &txList)
	if len(txList.Data.Transactions) == 0 {
		t.Fatalf("expected at least 1 transaction for userA, got 0: %s", txRec.Body.String())
	}

	// User B must get 404/403 on all of User A's resource IDs.
	checks := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/wallets/" + wBody.Data.ID},
		{http.MethodPatch, "/api/v1/wallets/" + wBody.Data.ID},
		{http.MethodDelete, "/api/v1/wallets/" + wBody.Data.ID},
		{http.MethodGet, "/api/v1/beneficiaries/" + bBody.Data.ID},
		{http.MethodPatch, "/api/v1/beneficiaries/" + bBody.Data.ID},
		{http.MethodDelete, "/api/v1/beneficiaries/" + bBody.Data.ID},
		{http.MethodGet, "/api/v1/split-rules/" + rBody.Data.ID},
		{http.MethodPatch, "/api/v1/split-rules/" + rBody.Data.ID},
		{http.MethodDelete, "/api/v1/split-rules/" + rBody.Data.ID},
		{http.MethodGet, "/api/v1/splits/executions/" + exList.Data.Executions[0].ID},
		{http.MethodGet, "/api/v1/transactions/" + txList.Data.Transactions[0].ID},
	}
	for _, c := range checks {
		var payload any
		if c.method == http.MethodPatch {
			switch {
			case strings.Contains(c.path, "/wallets/"):
				payload = map[string]any{"name": "hack", "category": "Savings"}
			case strings.Contains(c.path, "/beneficiaries/"):
				payload = map[string]any{"name": "hack", "category": "Family", "bank_name": "GTB", "bank_code": "058", "account_number": "0123456789"}
			case strings.Contains(c.path, "/split-rules/"):
				payload = map[string]any{"name": "hack", "allocation_type": "percentage", "percentage_bps": 500, "priority": 2}
			}
		}
		rec := doReq(router, c.method, c.path, tokenB, payload, nil)
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusForbidden {
			t.Fatalf("cross-user %s %s expected 404/403, got %d: %s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}

	assertLedgerInvariants(t, pool)
}

func TestPG_Scenario5_AdminEndpointsAndAuditImmutability(t *testing.T) {
	router, pool, _, secret := newPGTestRouter(t, "development")
	custID := repository.NewUUID()
	adminID := repository.NewUUID()
	custToken := makeTestHS256Token(secret, custID, "cust.pg@example.com", "admin") // JWT role ignored
	adminToken := makeTestHS256Token(secret, adminID, "admin.pg@example.com", "user")

	_ = doReq(router, http.MethodGet, "/api/v1/me", custToken, nil, nil)
	_ = doReq(router, http.MethodGet, "/api/v1/me", adminToken, nil, nil)
	if _, err := pool.Exec(context.Background(), `UPDATE profiles SET role = 'admin', kyc_status = 'approved' WHERE id = $1`, adminID); err != nil {
		t.Fatalf("promote admin: %v", err)
	}

	// Customer gets 403 on all admin routes.
	for _, p := range []string{
		"/api/v1/admin/users",
		"/api/v1/admin/users/" + custID,
		"/api/v1/admin/salary-transactions",
		"/api/v1/admin/reconciliation",
	} {
		if rec := doReq(router, http.MethodGet, p, custToken, nil, nil); rec.Code != http.StatusForbidden {
			t.Fatalf("customer %s expected 403, got %d", p, rec.Code)
		}
	}

	// Admin gets 200 and each call writes an audit_logs row.
	for _, p := range []string{
		"/api/v1/admin/users",
		"/api/v1/admin/users/" + custID,
		"/api/v1/admin/salary-transactions",
		"/api/v1/admin/reconciliation",
	} {
		rec := doReq(router, http.MethodGet, p, adminToken, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("admin %s expected 200, got %d: %s", p, rec.Code, rec.Body.String())
		}
		if p == "/api/v1/admin/reconciliation" {
			var reconResp struct {
				Data domain.ReconciliationReport `json:"data"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &reconResp)
			if reconResp.Data.MismatchCount != 0 || reconResp.Data.UnbalancedTxCount != 0 {
				t.Fatalf("expected clean reconciliation report, got %+v", reconResp.Data)
			}
		}
	}

	var auditCount int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM audit_logs WHERE user_id = $1 AND action LIKE 'admin_%'`, adminID).Scan(&auditCount); err != nil {
		t.Fatalf("count audit_logs: %v", err)
	}
	if auditCount != 4 {
		t.Fatalf("expected 4 audit_logs rows, got %d", auditCount)
	}

	// audit_logs cannot be updated or deleted.
	if _, err := pool.Exec(context.Background(), `UPDATE audit_logs SET action = 'tampered' WHERE user_id = $1`, adminID); err == nil {
		t.Fatal("expected UPDATE on audit_logs to be rejected by immutability trigger")
	}
	if _, err := pool.Exec(context.Background(), `DELETE FROM audit_logs WHERE user_id = $1`, adminID); err == nil {
		t.Fatal("expected DELETE on audit_logs to be rejected by immutability trigger")
	}

	assertLedgerInvariants(t, pool)
}

func TestPG_Traceability_MultiPaymentRunNow(t *testing.T) {
	router, pool, _, secret := newPGTestRouter(t, "development")
	userID := repository.NewUUID()
	token := makeTestHS256Token(secret, userID, "trace.pg@example.com", "user")

	_ = doReq(router, http.MethodGet, "/api/v1/me", token, nil, nil)
	_, _ = pool.Exec(context.Background(), `UPDATE profiles SET kyc_status = 'approved' WHERE id = $1`, userID)
	_, _ = pool.Exec(context.Background(), `
		INSERT INTO collection_accounts (id, user_id, provider, account_number, bank_name, account_name, provider_reference)
		VALUES ($1, $2, 'hepaid', $3, 'Test Bank', 'Trace User', $4)
	`, repository.NewUUID(), userID, userID[:10], "ref_"+userID[:8])

	wRec := doReq(router, http.MethodPost, "/api/v1/wallets", token, map[string]any{"name": "House", "category": "Savings"}, nil)
	var wBody struct {
		Data domain.Wallet `json:"data"`
	}
	_ = json.Unmarshal(wRec.Body.Bytes(), &wBody)

	bRec := doReq(router, http.MethodPost, "/api/v1/beneficiaries", token, map[string]any{
		"name": "Mom", "category": "Family", "bank_name": "GTB", "bank_code": "058", "account_number": "0123456789",
	}, nil)
	var bBody struct {
		Data domain.Beneficiary `json:"data"`
	}
	_ = json.Unmarshal(bRec.Body.Bytes(), &bBody)

	rSav := doReq(router, http.MethodPost, "/api/v1/split-rules", token, map[string]any{
		"name": "House 10%", "target_type": "savings", "wallet_id": wBody.Data.ID,
		"allocation_type": "percentage", "percentage_bps": 1000, "priority": 1, "activate": false,
	}, nil)
	var rSavBody struct {
		Data domain.SplitRule `json:"data"`
	}
	_ = json.Unmarshal(rSav.Body.Bytes(), &rSavBody)

	rBen := doReq(router, http.MethodPost, "/api/v1/split-rules", token, map[string]any{
		"name": "Mom 20k", "target_type": "beneficiary", "beneficiary_id": bBody.Data.ID,
		"allocation_type": "fixed", "fixed_amount_kobo": domain.NairaToKobo(20_000), "priority": 2, "activate": false,
	}, nil)
	var rBenBody struct {
		Data domain.SplitRule `json:"data"`
	}
	_ = json.Unmarshal(rBen.Body.Bytes(), &rBenBody)

	// Two payments arrive while rules are draft.
	_ = doReq(router, http.MethodPost, "/dev/simulate-payin", token, map[string]any{"amount_kobo": domain.NairaToKobo(100_000)}, nil)
	_ = doReq(router, http.MethodPost, "/dev/simulate-payin", token, map[string]any{"amount_kobo": domain.NairaToKobo(150_000)}, nil)

	// Activate rules and execute Run Now across both payments.
	_ = doReq(router, http.MethodPost, "/api/v1/split-rules/"+rSavBody.Data.ID+"/activate", token, nil, nil)
	_ = doReq(router, http.MethodPost, "/api/v1/split-rules/"+rBenBody.Data.ID+"/activate", token, nil, nil)

	rnRec := doReq(router, http.MethodPost, "/api/v1/splits/run-now", token, nil, map[string]string{"Idempotency-Key": "trace_rn_1"})
	if rnRec.Code != http.StatusOK {
		t.Fatalf("Run Now failed: %d %s", rnRec.Code, rnRec.Body.String())
	}

	// Prove traceability (FR-28): every manual pay_cycle, allocation, and transfer traces
	// to its originating incoming_payments (via pay_cycle_payments) and split_rule_id.
	var linkedPayments int
	if err := pool.QueryRow(context.Background(), `
		SELECT COUNT(DISTINCT pcp.incoming_payment_id)
		FROM pay_cycles pc
		JOIN pay_cycle_payments pcp ON pcp.pay_cycle_id = pc.id
		WHERE pc.user_id = $1 AND pc.trigger_type = 'manual'
	`, userID).Scan(&linkedPayments); err != nil {
		t.Fatalf("query pay_cycle_payments: %v", err)
	}
	if linkedPayments != 2 {
		t.Fatalf("expected manual Run Now cycle to trace to 2 incoming payments, got %d", linkedPayments)
	}

	var untraceableAllocs int
	if err := pool.QueryRow(context.Background(), `
		SELECT COUNT(*)
		FROM pay_cycle_allocations pca
		LEFT JOIN pay_cycle_payments pcp ON pcp.pay_cycle_id = pca.pay_cycle_id
		WHERE pca.user_id = $1 AND (pca.split_rule_id IS NULL OR pcp.incoming_payment_id IS NULL)
	`, userID).Scan(&untraceableAllocs); err != nil {
		t.Fatalf("query allocation traceability: %v", err)
	}
	if untraceableAllocs != 0 {
		t.Fatalf("found %d untraceable allocations", untraceableAllocs)
	}

	var untraceableTransfers int
	if err := pool.QueryRow(context.Background(), `
		SELECT COUNT(*)
		FROM transfers t
		LEFT JOIN pay_cycle_payments pcp ON pcp.pay_cycle_id = t.pay_cycle_id
		WHERE t.user_id = $1 AND (t.split_rule_id IS NULL OR pcp.incoming_payment_id IS NULL)
	`, userID).Scan(&untraceableTransfers); err != nil {
		t.Fatalf("query transfer traceability: %v", err)
	}
	if untraceableTransfers != 0 {
		t.Fatalf("found %d untraceable transfers", untraceableTransfers)
	}

	assertLedgerInvariants(t, pool)
}

func TestPG_IdempotencyKey_PersistenceReplayAndConflict(t *testing.T) {
	router, pool, _, secret := newPGTestRouter(t, "development")
	userID := repository.NewUUID()
	token := makeTestHS256Token(secret, userID, "idem.pg@example.com", "user")

	_ = doReq(router, http.MethodGet, "/api/v1/me", token, nil, nil)
	_, _ = pool.Exec(context.Background(), `UPDATE profiles SET kyc_status = 'approved' WHERE id = $1`, userID)
	_, _ = pool.Exec(context.Background(), `
		INSERT INTO collection_accounts (id, user_id, provider, account_number, bank_name, account_name, provider_reference)
		VALUES ($1, $2, 'hepaid', $3, 'Test Bank', 'Idem User', $4)
	`, repository.NewUUID(), userID, userID[:10], "ref_"+userID[:8])

	wRec := doReq(router, http.MethodPost, "/api/v1/wallets", token, map[string]any{"name": "Stash", "category": "Savings"}, nil)
	var wBody struct {
		Data domain.Wallet `json:"data"`
	}
	_ = json.Unmarshal(wRec.Body.Bytes(), &wBody)

	_ = doReq(router, http.MethodPost, "/api/v1/split-rules", token, map[string]any{
		"name": "Stash 50%", "target_type": "savings", "wallet_id": wBody.Data.ID,
		"allocation_type": "percentage", "percentage_bps": 5000, "priority": 1, "activate": true,
	}, nil)

	_ = doReq(router, http.MethodPost, "/dev/simulate-payin", token, map[string]any{"amount_kobo": domain.NairaToKobo(100_000)}, nil)

	// 1. Move 10,000 NGN from Stash -> Main with Idempotency-Key "mv_key_1".
	mv1 := doReq(router, http.MethodPost, "/api/v1/wallets/"+wBody.Data.ID+"/move-to-main", token,
		map[string]any{"amount_kobo": domain.NairaToKobo(10_000)},
		map[string]string{"Idempotency-Key": "mv_key_1"},
	)
	if mv1.Code != http.StatusOK {
		t.Fatalf("first move-to-main failed: %d %s", mv1.Code, mv1.Body.String())
	}

	// 2. Replay with same key & same body -> returns stored response with Idempotent-Replayed: true.
	mv2 := doReq(router, http.MethodPost, "/api/v1/wallets/"+wBody.Data.ID+"/move-to-main", token,
		map[string]any{"amount_kobo": domain.NairaToKobo(10_000)},
		map[string]string{"Idempotency-Key": "mv_key_1"},
	)
	if mv2.Code != http.StatusOK || mv2.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatalf("expected replayed 200 with Idempotent-Replayed=true, got %d header=%q body=%s",
			mv2.Code, mv2.Header().Get("Idempotent-Replayed"), mv2.Body.String())
	}
	var obj1, obj2 map[string]any
	if err := json.Unmarshal(mv1.Body.Bytes(), &obj1); err != nil {
		t.Fatalf("unmarshal mv1: %v", err)
	}
	if err := json.Unmarshal(mv2.Body.Bytes(), &obj2); err != nil {
		t.Fatalf("unmarshal mv2: %v", err)
	}
	if !reflect.DeepEqual(obj1, obj2) {
		t.Fatalf("replayed body mismatch: %s vs %s", mv1.Body.String(), mv2.Body.String())
	}

	// 3. Reuse same key with DIFFERENT body -> 409 IDEMPOTENCY_KEY_CONFLICT.
	mvConflict := doReq(router, http.MethodPost, "/api/v1/wallets/"+wBody.Data.ID+"/move-to-main", token,
		map[string]any{"amount_kobo": domain.NairaToKobo(20_000)},
		map[string]string{"Idempotency-Key": "mv_key_1"},
	)
	if mvConflict.Code != http.StatusConflict {
		t.Fatalf("expected 409 IDEMPOTENCY_KEY_CONFLICT, got %d: %s", mvConflict.Code, mvConflict.Body.String())
	}

	// Verify wallet only moved 10,000 NGN once (50k - 10k = 40k).
	var stashAvail domain.Kobo
	if err := pool.QueryRow(context.Background(), `SELECT available_kobo FROM wallets WHERE id = $1`, wBody.Data.ID).Scan(&stashAvail); err != nil {
		t.Fatalf("query wallet: %v", err)
	}
	if stashAvail != domain.NairaToKobo(40_000) {
		t.Fatalf("expected 40000 NGN remaining, got %s", stashAvail.FormatNaira())
	}

	// 4. Cannot delete non-empty wallet (B5).
	delNonEmpty := doReq(router, http.MethodDelete, "/api/v1/wallets/"+wBody.Data.ID, token, nil, nil)
	if delNonEmpty.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting non-empty wallet, got %d: %s", delNonEmpty.Code, delNonEmpty.Body.String())
	}

	assertLedgerInvariants(t, pool)
}

func TestPG_SQLInjection_SearchAndFilters(t *testing.T) {
	router, pool, _, secret := newPGTestRouter(t, "development")
	adminID := repository.NewUUID()
	token := makeTestHS256Token(secret, adminID, "sqli.pg@example.com", "user")

	_ = doReq(router, http.MethodGet, "/api/v1/me", token, nil, nil)
	_, _ = pool.Exec(context.Background(), `UPDATE profiles SET role = 'admin', kyc_status = 'approved' WHERE id = $1`, adminID)

	payloads := []string{
		"' OR '1'='1",
		"'; DROP TABLE profiles; --",
		"1 UNION SELECT id, email FROM profiles --",
	}
	for _, p := range payloads {
		txRec := doReq(router, http.MethodGet, "/api/v1/transactions?search="+strings.ReplaceAll(p, " ", "%20")+"&type=salary_in&status=posted", token, nil, nil)
		if txRec.Code != http.StatusOK {
			t.Fatalf("transactions search injection payload %q returned %d: %s", p, txRec.Code, txRec.Body.String())
		}
		adminRec := doReq(router, http.MethodGet, "/api/v1/admin/users?search="+strings.ReplaceAll(p, " ", "%20")+"&kyc_status=approved", token, nil, nil)
		if adminRec.Code != http.StatusOK {
			t.Fatalf("admin users search injection payload %q returned %d: %s", p, adminRec.Code, adminRec.Body.String())
		}
	}

	var profileCount int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM profiles`).Scan(&profileCount); err != nil || profileCount == 0 {
		t.Fatalf("profiles table integrity check failed: count=%d err=%v", profileCount, err)
	}
}
