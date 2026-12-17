package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/hepaid"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newHePaidPGTestRouter(t *testing.T, webhookSecret, sweepSecret string) (http.Handler, *pgxpool.Pool, *hepaid.TestDoubleServer, *service.PaymentOrchestrator, func(sub, email, role string) string) {
	t.Helper()
	pool := testdb.OpenPool(t)
	store := repository.NewPostgresStore(pool)
	td := hepaid.NewTestDoubleServer()
	t.Cleanup(td.Close)

	hpClient, err := hepaid.NewClient(hepaid.Config{
		BaseURL:       td.Server.URL + "/v1",
		SecretKey:     "hp_test_sk_dummy",
		WebhookSecret: webhookSecret,
		Timeout:       2 * time.Second,
	})
	if err != nil {
		t.Fatalf("hepaid.NewClient: %v", err)
	}
	adapter := hepaid.NewServiceAdapter(hpClient)

	limits := service.TierLimitsConfig{
		VerifiedSingleTxLimitKobo:   domain.NairaToKobo(5_000_000),
		UnverifiedSingleTxLimitKobo: 0,
	}
	pcSvc := service.NewPayCycleServiceWithLimits(store, limits)
	apiSvc := service.NewAPIService(store, pcSvc, adapter, limits, "development")
	orch := service.NewPaymentOrchestrator(service.PaymentOrchestratorDeps{
		Store:         store,
		PayCycleSvc:   pcSvc,
		Limits:        limits,
		ProviderName:  "hepaid",
		Provisioner:   adapter,
		CreditPoller:  adapter,
		TransferExec:  adapter,
		AccountLookup: adapter,
		BankDir:       adapter,
		WebhookParser: hepaid.ParseServiceWebhookEvent,
	})

	authCfg, signToken, _ := newTestES256Fixture(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{
		AppEnv:                 "development",
		FrontendOrigin:         "http://localhost:5173",
		AllowedOrigins:         []string{"http://localhost:5173"},
		TrustedProxy:           true,
		TrustedProxyCount:      1,
		SupabaseURL:            authCfg.SupabaseURL,
		RateLimitPerIPPerMin:   1000,
		RateLimitPerUserPerMin: 1000,
		HePaidWebhookSecret:    webhookSecret,
		SweepSecret:            sweepSecret,
		PollingIntervalSeconds: 45,
	}
	router := NewRouterWithDeps(cfg, logger, RouterDeps{
		APIService:   apiSvc,
		PayCycleSvc:  pcSvc,
		Orchestrator: orch,
		DBPinger:     pool,
		AuthConfig:   &authCfg,
	})
	return router, pool, td, orch, signToken
}

func TestPG_HePaid_Provisioning_And_BeneficiaryLookup(t *testing.T) {
	router, pool, td, _, signToken := newHePaidPGTestRouter(t, "", "sweep_sec_1")
	userID := repository.NewUUID()
	token := signToken(userID, "prov@example.com", "user")

	_ = doReq(router, http.MethodGet, "/api/v1/me", token, nil, nil)

	// Blocked without KYC (403).
	if rec := doReq(router, http.MethodPost, "/api/v1/salary-account/provision", token, map[string]any{
		"identity_type":   "bvn",
		"identity_number": "22222222222",
	}, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 before KYC, got %d: %s", rec.Code, rec.Body.String())
	}

	_, _ = pool.Exec(context.Background(), `UPDATE profiles SET kyc_status = 'approved' WHERE id = $1`, userID)

	// Invalid 10-digit BVN -> 400.
	if rec := doReq(router, http.MethodPost, "/api/v1/salary-account/provision", token, map[string]any{
		"identity_type":   "bvn",
		"identity_number": "1234567890",
	}, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for 10-digit BVN, got %d: %s", rec.Code, rec.Body.String())
	}

	// gateway_refused -> 422.
	td.ForceCreateVAErrorCode = "gateway_refused"
	if rec := doReq(router, http.MethodPost, "/api/v1/salary-account/provision", token, map[string]any{
		"identity_type":   "bvn",
		"identity_number": "22222222222",
	}, nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for gateway_refused, got %d: %s", rec.Code, rec.Body.String())
	}
	td.ForceCreateVAErrorCode = ""

	// Valid provisioning -> 200, BVN never echoed or stored.
	rec := doReq(router, http.MethodPost, "/api/v1/salary-account/provision", token, map[string]any{
		"identity_type":   "bvn",
		"identity_number": "22222222222",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("provision failed: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "22222222222") {
		t.Fatalf("BVN must NEVER be echoed in response: %s", rec.Body.String())
	}

	// Repeated call must be idempotent and not create a second account.
	rec2 := doReq(router, http.MethodPost, "/api/v1/salary-account/provision", token, map[string]any{
		"identity_type":   "bvn",
		"identity_number": "22222222222",
	}, nil)
	if rec2.Code != http.StatusOK {
		t.Fatalf("second provision failed: %d %s", rec2.Code, rec2.Body.String())
	}

	var acctCount int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM collection_accounts WHERE user_id = $1`, userID).Scan(&acctCount); err != nil {
		t.Fatalf("count collection_accounts: %v", err)
	}
	if acctCount != 1 {
		t.Fatalf("expected 1 collection_account, got %d", acctCount)
	}

	// Verify BVN never leaked into audit_logs.
	var auditMatch int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM audit_logs WHERE metadata::text LIKE '%22222222222%'`).Scan(&auditMatch); err != nil {
		t.Fatalf("check audit_logs for BVN: %v", err)
	}
	if auditMatch != 0 {
		t.Fatalf("BVN leaked into audit_logs!")
	}

	// GET /api/v1/me/salary-account must return all partner bank accounts[]
	getSA := doReq(router, http.MethodGet, "/api/v1/me/salary-account", token, nil, nil)
	if getSA.Code != http.StatusOK || !strings.Contains(getSA.Body.String(), "6254727989") || !strings.Contains(getSA.Body.String(), "0012345678") {
		t.Fatalf("GET /me/salary-account failed or missing all accounts[]: %d %s", getSA.Code, getSA.Body.String())
	}

	// GET /api/v1/banks & POST /api/v1/beneficiaries/lookup
	banksRec := doReq(router, http.MethodGet, "/api/v1/banks", token, nil, nil)
	if banksRec.Code != http.StatusOK || !strings.Contains(banksRec.Body.String(), "GTBank") {
		t.Fatalf("GET /banks failed: %d %s", banksRec.Code, banksRec.Body.String())
	}
	lookupRec := doReq(router, http.MethodPost, "/api/v1/beneficiaries/lookup", token, map[string]any{
		"bank_code":      "058",
		"account_number": "0123456789",
	}, nil)
	if lookupRec.Code != http.StatusOK || !strings.Contains(lookupRec.Body.String(), "CHUKWU EMEKA JOHN") {
		t.Fatalf("POST /beneficiaries/lookup failed: %d %s", lookupRec.Code, lookupRec.Body.String())
	}
}

func TestPG_HePaid_Webhook_Concurrency_And_PollingInterchangeability(t *testing.T) {
	// 1. When HEPAID_WEBHOOK_SECRET is unset, /webhooks/hepaid returns 404.
	rNoWH, _, _, _, _ := newHePaidPGTestRouter(t, "", "sweep_sec_1")
	if rec := doReq(rNoWH, http.MethodPost, "/webhooks/hepaid", "", map[string]any{"id": "1"}, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when webhook secret unset, got %d", rec.Code)
	}

	// 2. With webhook secret & sweep secret configured.
	const whSecret = "whsec_pg_test_secret"
	const sweepSecret = "sweep_pg_secret"
	router, pool, td, _, signToken := newHePaidPGTestRouter(t, whSecret, sweepSecret)

	userID := repository.NewUUID()
	adminID := repository.NewUUID()
	token := signToken(userID, "wh@example.com", "user")
	adminToken := signToken(adminID, "admin.wh@example.com", "user")

	_ = doReq(router, http.MethodGet, "/api/v1/me", token, nil, nil)
	_ = doReq(router, http.MethodGet, "/api/v1/me", adminToken, nil, nil)
	_, _ = pool.Exec(context.Background(), `UPDATE profiles SET kyc_status = 'approved' WHERE id = $1`, userID)
	_, _ = pool.Exec(context.Background(), `UPDATE profiles SET role = 'admin', kyc_status = 'approved' WHERE id = $1`, adminID)

	_ = doReq(router, http.MethodPost, "/api/v1/salary-account/provision", token, map[string]any{
		"identity_type": "bvn", "identity_number": "22222222222",
	}, nil)

	wRec := doReq(router, http.MethodPost, "/api/v1/wallets", token, map[string]any{"name": "Save", "category": "Savings"}, nil)
	var wBody struct {
		Data domain.Wallet `json:"data"`
	}
	_ = json.Unmarshal(wRec.Body.Bytes(), &wBody)
	_ = doReq(router, http.MethodPost, "/api/v1/split-rules", token, map[string]any{
		"name": "Save 20%", "target_type": "savings", "wallet_id": wBody.Data.ID,
		"allocation_type": "percentage", "percentage_bps": 2000, "priority": 1, "activate": true,
	}, nil)

	// Invalid signature -> 400 with empty body.
	badReq := httptest.NewRequest(http.MethodPost, "/webhooks/hepaid", bytes.NewBufferString(`{"id":"e1","type":"ping"}`))
	badReq.Header.Set("HePaid-Signature", "t=1700000000,v1=deadbeef")
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest || badRec.Body.Len() != 0 {
		t.Fatalf("expected 400 with empty body on bad sig, got %d body=%q", badRec.Code, badRec.Body.String())
	}

	// Concurrent duplicate webhook deliveries for virtual_account.credited.
	vaRef := "va_" + userID
	txRef := "va-MNFY-credit-1"
	whPayload, _ := json.Marshal(map[string]any{
		"id":        "evt_credit_1",
		"type":      "virtual_account.credited",
		"createdAt": time.Now().UTC().Format(time.RFC3339),
		"mode":      "Test",
		"data": map[string]any{
			"transaction": map[string]any{
				"id":         "hp_tx_1",
				"reference":  txRef,
				"status":     "Succeeded",
				"amount":     10000000,
				"amountPaid": 10000000,
				"fee":        25000,
				"currency":   "NGN",
				"paidAt":     time.Now().UTC().Format(time.RFC3339),
			},
			"virtualAccount": map[string]any{
				"id":        "va_id_" + vaRef,
				"reference": vaRef,
				"status":    "Active",
			},
		},
	})
	sig := hepaid.SignWebhookPayload(whPayload, whSecret, time.Now().UTC().Unix())

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/webhooks/hepaid", bytes.NewReader(whPayload))
			req.Header.Set("HePaid-Signature", sig)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("webhook expected 200, got %d", rec.Code)
			}
		}()
	}
	wg.Wait()

	// Also add the SAME credit + a PENDING credit + a SECOND confirmed credit to the polling test double, then sweep!
	td.VATransactions[vaRef] = []hepaid.Transaction{
		{ID: "hp_tx_1", Reference: txRef, Status: "Succeeded", Amount: 10000000, AmountPaid: 10000000, Fee: 25000, Currency: "NGN", PaidAt: time.Now().UTC().Format(time.RFC3339)},
		{ID: "hp_tx_pending", Reference: "va-MNFY-pending-2", Status: "Pending", Amount: 5000000, AmountPaid: 5000000, Currency: "NGN", CreatedAt: time.Now().UTC().Format(time.RFC3339)},
		{ID: "hp_tx_poll", Reference: "va-MNFY-poll-3", Status: "Succeeded", Amount: 5000000, AmountPaid: 5000000, Fee: 15000, Currency: "NGN", PaidAt: time.Now().UTC().Format(time.RFC3339)},
	}

	// Wrong sweep secret -> 401.
	if rec := doReq(router, http.MethodPost, "/internal/jobs/sweep", "", nil, map[string]string{"X-Sweep-Secret": "wrong"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong sweep secret, got %d", rec.Code)
	}

	// Valid sweep -> polls credits, skips already-recorded txRef, records pending without splitting, splits tx_poll once!
	swRec := doReq(router, http.MethodPost, "/internal/jobs/sweep", "", nil, map[string]string{"X-Sweep-Secret": sweepSecret})
	if swRec.Code != http.StatusOK {
		t.Fatalf("sweep failed: %d %s", swRec.Code, swRec.Body.String())
	}

	// Now deliver webhook for tx_poll AFTER polling already processed it -> must be a no-op!
	whPollPayload, _ := json.Marshal(map[string]any{
		"id": "evt_credit_poll_after", "type": "virtual_account.credited", "createdAt": time.Now().UTC().Format(time.RFC3339), "mode": "Test",
		"data": map[string]any{
			"transaction":    map[string]any{"id": "hp_tx_poll", "reference": "va-MNFY-poll-3", "status": "Succeeded", "amount": 5000000, "amountPaid": 5000000, "currency": "NGN", "paidAt": time.Now().UTC().Format(time.RFC3339)},
			"virtualAccount": map[string]any{"id": "va_id_" + vaRef, "reference": vaRef, "status": "Active"},
		},
	})
	reqAfter := httptest.NewRequest(http.MethodPost, "/webhooks/hepaid", bytes.NewReader(whPollPayload))
	reqAfter.Header.Set("HePaid-Signature", hepaid.SignWebhookPayload(whPollPayload, whSecret, time.Now().UTC().Unix()))
	recAfter := httptest.NewRecorder()
	router.ServeHTTP(recAfter, reqAfter)
	if recAfter.Code != http.StatusOK {
		t.Fatalf("webhook after poll expected 200, got %d", recAfter.Code)
	}

	// Total confirmed salary = 100k + 50k = 150k (pending 50k must NOT be split); Save wallet = 20% = 30k.
	var saveAvail domain.Kobo
	if err := pool.QueryRow(context.Background(), `SELECT available_kobo FROM wallets WHERE id = $1`, wBody.Data.ID).Scan(&saveAvail); err != nil {
		t.Fatalf("query save wallet: %v", err)
	}
	if saveAvail != domain.NairaToKobo(30_000) {
		t.Fatalf("expected Save wallet=30000 NGN (150k * 20%%), got %s", saveAvail.FormatNaira())
	}

	// Admin reconciliation endpoint must expose polling_interval_seconds, last_successful_sweep_at, and 0 mismatches.
	reconRec := doReq(router, http.MethodGet, "/api/v1/admin/reconciliation", adminToken, nil, nil)
	if reconRec.Code != http.StatusOK {
		t.Fatalf("GET /admin/reconciliation failed: %d %s", reconRec.Code, reconRec.Body.String())
	}
	var reconBody struct {
		Data domain.ReconciliationReport `json:"data"`
	}
	_ = json.Unmarshal(reconRec.Body.Bytes(), &reconBody)
	if reconBody.Data.PollingIntervalSeconds != 45 || reconBody.Data.LastSuccessfulSweepAt == nil || reconBody.Data.MismatchCount != 0 {
		t.Fatalf("unexpected reconciliation report: %+v", reconBody.Data)
	}
	if reconBody.Data.TotalProviderFeesKobo != 40000 || reconBody.Data.LedgerProviderFeesKobo != 40000 {
		t.Fatalf("expected credit fees=40000 in reconciliation, got total=%d ledger=%d",
			reconBody.Data.TotalProviderFeesKobo, reconBody.Data.LedgerProviderFeesKobo)
	}

	assertLedgerInvariants(t, pool)
}

func TestPG_HePaid_TransferWorker_Race_Timeout_And_Outcome(t *testing.T) {
	const whSecret = "whsec_tr_test_secret"
	router, pool, td, orch, signToken := newHePaidPGTestRouter(t, whSecret, "sweep_tr_sec")

	userID := repository.NewUUID()
	token := signToken(userID, "tr@example.com", "user")
	_ = doReq(router, http.MethodGet, "/api/v1/me", token, nil, nil)
	_, _ = pool.Exec(context.Background(), `UPDATE profiles SET kyc_status = 'approved' WHERE id = $1`, userID)
	_ = doReq(router, http.MethodPost, "/api/v1/salary-account/provision", token, map[string]any{
		"identity_type": "bvn", "identity_number": "22222222222",
	}, nil)

	bRec := doReq(router, http.MethodPost, "/api/v1/beneficiaries", token, map[string]any{
		"name": "Mom", "category": "Family", "bank_name": "GTBank", "bank_code": "058", "account_number": "0123456789",
	}, nil)
	var bBody struct {
		Data domain.Beneficiary `json:"data"`
	}
	_ = json.Unmarshal(bRec.Body.Bytes(), &bBody)

	_ = doReq(router, http.MethodPost, "/api/v1/split-rules", token, map[string]any{
		"name": "Mom 40k", "target_type": "beneficiary", "beneficiary_id": bBody.Data.ID,
		"allocation_type": "fixed", "fixed_amount_kobo": domain.NairaToKobo(40_000), "priority": 1, "activate": true,
	}, nil)

	// Simulate pay-in of 100k -> creates 1 pending transfer of 40k.
	if rec := doReq(router, http.MethodPost, "/dev/simulate-payin", token, map[string]any{"amount_kobo": domain.NairaToKobo(100_000)}, nil); rec.Code != http.StatusOK {
		t.Fatalf("simulate-payin failed: %d %s", rec.Code, rec.Body.String())
	}

	var transferID string
	if err := pool.QueryRow(context.Background(), `SELECT id FROM transfers WHERE user_id = $1`, userID).Scan(&transferID); err != nil {
		t.Fatalf("fetch transfer id: %v", err)
	}

	// Simulate 502 ambiguous outcome on CreateTransfer, while GetTransfer returns Succeeded!
	td.ForceTransferHook = func(req hepaid.CreateTransferInput, _ int) (int, any) {
		td.Transfers[req.Reference] = hepaid.Transfer{
			ID:        "tr_hp_" + req.Reference,
			Reference: req.Reference,
			Status:    "Succeeded",
			Amount:    req.Amount,
			Currency:  "NGN",
			Fee:       2500,
		}
		return http.StatusBadGateway, map[string]any{
			"success": false, "data": nil,
			"error": map[string]any{"code": "gateway_unavailable", "message": "timeout"},
		}
	}

	// Two workers racing on the same pending transfer -> only 1 claims & submits!
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = orch.ProcessPendingTransfers(context.Background(), 10)
		}()
	}
	wg.Wait()

	if td.TransferAttempts[transferID] != 1 {
		t.Fatalf("expected exactly 1 provider transfer attempt across 2 racing workers, got %d", td.TransferAttempts[transferID])
	}

	var trStatus string
	if err := pool.QueryRow(context.Background(), `SELECT status FROM transfers WHERE id = $1`, transferID).Scan(&trStatus); err != nil {
		t.Fatalf("query transfer status: %v", err)
	}
	if trStatus != "success" {
		t.Fatalf("expected transfer status 'success' after timeout reconciliation, got %q", trStatus)
	}

	// Out-of-order transfer.failed webhook after final 'success' must NEVER regress to 'failed'!
	failWH, _ := json.Marshal(map[string]any{
		"id": "evt_tr_fail_late", "type": "transfer.failed", "createdAt": time.Now().UTC().Format(time.RFC3339), "mode": "Test",
		"data": map[string]any{
			"id": "tr_hp_" + transferID, "reference": transferID, "status": "Failed", "amount": 4000000, "failureReason": "late",
		},
	})
	reqFail := httptest.NewRequest(http.MethodPost, "/webhooks/hepaid", bytes.NewReader(failWH))
	reqFail.Header.Set("HePaid-Signature", hepaid.SignWebhookPayload(failWH, whSecret, time.Now().UTC().Unix()))
	recFail := httptest.NewRecorder()
	router.ServeHTTP(recFail, reqFail)
	if recFail.Code != http.StatusOK {
		t.Fatalf("late webhook expected 200, got %d", recFail.Code)
	}

	if err := pool.QueryRow(context.Background(), `SELECT status FROM transfers WHERE id = $1`, transferID).Scan(&trStatus); err != nil {
		t.Fatalf("query transfer status after late webhook: %v", err)
	}
	if trStatus != "success" {
		t.Fatalf("expected final status 'success' to never regress, got %q", trStatus)
	}

	// Verify transfer fee (2500 kobo) is booked on provider_fee_expense without reducing user balance.
	var ledgerFees domain.Kobo
	if err := pool.QueryRow(context.Background(), `
		SELECT COALESCE(SUM(le.amount_kobo), 0)
		FROM ledger_entries le
		JOIN ledger_accounts la ON la.id = le.ledger_account_id
		WHERE la.account_type = 'provider_fee_expense' AND le.entry_type = 'debit'
	`).Scan(&ledgerFees); err != nil {
		t.Fatalf("query provider_fee_expense: %v", err)
	}
	if ledgerFees != 2500 {
		t.Fatalf("expected transfer fee=2500 booked on provider_fee_expense, got %d", ledgerFees)
	}

	assertLedgerInvariants(t, pool)
}
