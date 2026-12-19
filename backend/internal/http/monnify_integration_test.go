package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/monnify"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newMonnifyPGTestRouter(t *testing.T, monnifyEnv, secretKey, sweepSecret string) (http.Handler, *pgxpool.Pool, *monnify.TestDoubleServer, *service.PaymentOrchestrator, func(sub, email, role string) string) {
	t.Helper()
	pool := testdb.OpenPool(t)
	store := repository.NewPostgresStore(pool)
	td := monnify.NewTestDoubleServer("mk_test_api", secretKey)
	t.Cleanup(td.Close)

	mc, err := monnify.NewClient(monnify.Config{
		BaseURL:       td.Server.URL,
		APIKey:        "mk_test_api",
		SecretKey:     secretKey,
		ContractCode:  "1234567890",
		SourceAccount: "9999999999",
		Env:           monnify.Env(monnifyEnv),
	})
	if err != nil {
		t.Fatalf("monnify.NewClient: %v", err)
	}
	adapter := monnify.NewServiceAdapter(mc)

	limits := service.TierLimitsConfig{
		VerifiedSingleTxLimitKobo:   domain.NairaToKobo(5_000_000),
		UnverifiedSingleTxLimitKobo: 0,
	}
	payCycleSvc := service.NewPayCycleServiceWithLimits(store, limits)
	orchestrator := service.NewPaymentOrchestrator(service.PaymentOrchestratorDeps{
		Store:         store,
		PayCycleSvc:   payCycleSvc,
		Limits:        limits,
		ProviderName:  "monnify",
		Provisioner:   adapter,
		CreditPoller:  adapter,
		TransferExec:  adapter,
		AccountLookup: adapter,
		BankDir:       adapter,
		WebhookParser: monnify.ParseServiceWebhookEvent,
	})
	apiSvc := service.NewAPIService(store, payCycleSvc, adapter, limits, "development")

	authCfg, signToken, _ := newTestES256Fixture(t)
	cfg := config.Config{
		AppEnv:                 "development",
		SupabaseURL:            authCfg.SupabaseURL,
		PaymentProvider:        "monnify",
		MonnifyBaseURL:         td.Server.URL,
		MonnifyAPIKey:          "mk_test_api",
		MonnifySecretKey:       secretKey,
		MonnifyContractCode:    "1234567890",
		MonnifySourceAccount:   "9999999999",
		MonnifyEnv:             monnifyEnv,
		SweepSecret:            sweepSecret,
		PollingIntervalSeconds: 60,
		RateLimitPerIPPerMin:   500,
		RateLimitPerUserPerMin: 500,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouterWithDeps(cfg, logger, RouterDeps{
		APIService:    apiSvc,
		PayCycleSvc:   payCycleSvc,
		Orchestrator:  orchestrator,
		MonnifyClient: mc,
		AuthConfig:    &authCfg,
	})
	return router, pool, td, orchestrator, signToken
}

func TestPG_Monnify_WebhookAndPollingBothOrders(t *testing.T) {
	ctx := context.Background()
	secret := "mk_live_secret_123"
	router, pool, td, orch, signToken := newMonnifyPGTestRouter(t, "live", secret, "sweep-sec")

	userID := "33333333-3333-4333-8333-333333333331"
	tok := signToken(userID, "monnify-user@example.com", "user")

	// Bootstrap profile + KYC approved + provision salary account.
	_ = doReq(router, http.MethodGet, "/api/v1/me", tok, nil, nil)
	if _, err := pool.Exec(ctx, `UPDATE profiles SET kyc_status = 'approved' WHERE id = $1`, userID); err != nil {
		t.Fatalf("approve kyc: %v", err)
	}
	saRec := doReq(router, http.MethodPost, "/api/v1/salary-account/provision", tok, map[string]any{
		"identity_type":   "bvn",
		"identity_number": "22234918239",
	}, nil)
	if saRec.Code != http.StatusOK && saRec.Code != http.StatusCreated {
		t.Fatalf("provision salary account failed: %d (%s)", saRec.Code, saRec.Body.String())
	}

	var acctRef string
	if err := pool.QueryRow(ctx, `SELECT provider_reference FROM collection_accounts WHERE user_id = $1 AND provider = 'monnify'`, userID).Scan(&acctRef); err != nil {
		t.Fatalf("query collection account ref: %v", err)
	}

	// Create 1 wallet + active 50% rule.
	wRec := doReq(router, http.MethodPost, "/api/v1/wallets", tok, map[string]any{
		"name": "Emergency", "category": "Emergency",
	}, nil)
	var wData struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(wRec.Body.Bytes(), &wData)
	_ = doReq(router, http.MethodPost, "/api/v1/split-rules", tok, map[string]any{
		"name":            "Emergency 50%",
		"target_type":     "savings",
		"wallet_id":       wData.Data.ID,
		"allocation_type": "percentage",
		"percentage_bps":  5000,
		"priority":        1,
		"activate":        true,
	}, nil)

	// Seed credit in Monnify test double (for polling) AND send signed webhook first.
	txRef := "MNFY|TEST|001"
	td.CreditsByAccountRef[acctRef] = []monnify.ReservedAccountTransaction{
		{
			TransactionReference: txRef,
			PaymentReference:     txRef,
			AmountPaid:           json.Number("100000.00"),
			Fee:                  json.Number("500.00"),
			PaymentStatus:        "PAID",
			PaidOn:               time.Now().UTC().Format(time.RFC3339),
		},
	}

	whPayload := []byte(`{"eventType":"SUCCESSFUL_TRANSACTION","eventData":{"product":{"reference":"` + acctRef + `","type":"RESERVED_ACCOUNT"},"transactionReference":"` + txRef + `","paymentReference":"` + txRef + `","amountPaid":100000.00,"settlementAmount":99500.00,"fee":500.00,"paymentStatus":"PAID","paidOn":"2026-12-19T10:00:00.000+0000"}}`)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/monnify", bytes.NewReader(whPayload))
	req.Header.Set("monnify-signature", monnify.ComputeWebhookSignature(whPayload, secret))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("signed webhook returned %d", rec.Code)
	}

	// Duplicate webhook + polling sweep must NOT create a second incoming payment or pay cycle.
	req2 := httptest.NewRequest(http.MethodPost, "/webhooks/monnify", bytes.NewReader(whPayload))
	req2.Header.Set("monnify-signature", monnify.ComputeWebhookSignature(whPayload, secret))
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("duplicate webhook returned %d", rec2.Code)
	}
	if _, err := orch.RunSweep(ctx); err != nil {
		t.Fatalf("RunSweep: %v", err)
	}

	var payCount, cycleCount int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM incoming_payments WHERE user_id = $1`, userID).Scan(&payCount)
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM pay_cycles WHERE user_id = $1`, userID).Scan(&cycleCount)
	if payCount != 1 || cycleCount != 1 {
		t.Fatalf("expected 1 incoming payment and 1 pay cycle, got payments=%d cycles=%d", payCount, cycleCount)
	}

	// Reverse order: polling first, then webhook for a second credit.
	txRef2 := "MNFY|TEST|002"
	td.CreditsByAccountRef[acctRef] = append(td.CreditsByAccountRef[acctRef], monnify.ReservedAccountTransaction{
		TransactionReference: txRef2,
		PaymentReference:     txRef2,
		AmountPaid:           json.Number("20000.00"),
		Fee:                  json.Number("100.00"),
		PaymentStatus:        "PAID",
		PaidOn:               time.Now().UTC().Format(time.RFC3339),
	})
	if _, err := orch.RunSweep(ctx); err != nil {
		t.Fatalf("RunSweep second credit: %v", err)
	}
	whPayload2 := []byte(`{"eventType":"SUCCESSFUL_TRANSACTION","eventData":{"product":{"reference":"` + acctRef + `","type":"RESERVED_ACCOUNT"},"transactionReference":"` + txRef2 + `","paymentReference":"` + txRef2 + `","amountPaid":20000.00,"settlementAmount":19900.00,"fee":100.00,"paymentStatus":"PAID","paidOn":"2026-12-19T11:00:00.000+0000"}}`)
	req3 := httptest.NewRequest(http.MethodPost, "/webhooks/monnify", bytes.NewReader(whPayload2))
	req3.Header.Set("monnify-signature", monnify.ComputeWebhookSignature(whPayload2, secret))
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("second webhook returned %d", rec3.Code)
	}
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM incoming_payments WHERE user_id = $1`, userID).Scan(&payCount)
	if payCount != 2 {
		t.Fatalf("expected 2 incoming payments total, got %d", payCount)
	}

	// Verify reconciliation has 0 mismatches and provider fees booked.
	store := repository.NewPostgresStore(pool)
	var rep domain.ReconciliationReport
	if err := store.WithTx(ctx, func(tx repository.TxStore) error {
		var rErr error
		rep, rErr = tx.ReconcileLedger(ctx)
		return rErr
	}); err != nil {
		t.Fatalf("ReconcileLedger: %v", err)
	}
	if rep.MismatchCount != 0 {
		t.Fatalf("expected 0 reconciliation mismatches, got %+v", rep)
	}
	if rep.TotalProviderFeesKobo != 60000 {
		t.Fatalf("expected 60000 kobo provider fees, got %d", rep.TotalProviderFeesKobo)
	}
}

func TestPG_Monnify_SandboxUnsignedWebhookAndDefensiveOTP(t *testing.T) {
	ctx := context.Background()
	router, pool, td, orch, signToken := newMonnifyPGTestRouter(t, "sandbox", "mk_sbx_secret", "sweep-sec")

	userID := "33333333-3333-4333-8333-333333333332"
	tok := signToken(userID, "monnify-sbx@example.com", "user")

	_ = doReq(router, http.MethodGet, "/api/v1/me", tok, nil, nil)
	if _, err := pool.Exec(ctx, `UPDATE profiles SET kyc_status = 'approved' WHERE id = $1`, userID); err != nil {
		t.Fatalf("approve kyc: %v", err)
	}
	_ = doReq(router, http.MethodPost, "/api/v1/salary-account/provision", tok, map[string]any{
		"identity_type":   "bvn",
		"identity_number": "22234918239",
	}, nil)

	var acctRef string
	_ = pool.QueryRow(ctx, `SELECT provider_reference FROM collection_accounts WHERE user_id = $1 AND provider = 'monnify'`, userID).Scan(&acctRef)

	// Unsigned sandbox webhook for an unverified/spoofed transaction must be ignored.
	spoofPayload := []byte(`{"eventType":"SUCCESSFUL_TRANSACTION","eventData":{"product":{"reference":"` + acctRef + `","type":"RESERVED_ACCOUNT"},"transactionReference":"MNFY|SPOOF|999","amountPaid":999999.00,"paymentStatus":"PAID"}}`)
	reqSpoof := httptest.NewRequest(http.MethodPost, "/webhooks/monnify", bytes.NewReader(spoofPayload))
	recSpoof := httptest.NewRecorder()
	router.ServeHTTP(recSpoof, reqSpoof)
	if recSpoof.Code != http.StatusOK {
		t.Fatalf("sandbox webhook returned %d", recSpoof.Code)
	}
	var spoofCount int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM incoming_payments WHERE user_id = $1`, userID).Scan(&spoofCount)
	if spoofCount != 0 {
		t.Fatalf("spoofed unsigned sandbox webhook must not credit account, got count=%d", spoofCount)
	}

	// Create beneficiary + active fixed payout rule of ₦10,000, and set Monnify test double to PENDING_AUTHORIZATION.
	bRec := doReq(router, http.MethodPost, "/api/v1/beneficiaries", tok, map[string]any{
		"name":           "Funke Adebayo",
		"category":       "Family",
		"bank_name":      "Guaranty Trust Bank",
		"bank_code":      "058",
		"account_number": "0123456789",
	}, nil)
	var bData struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(bRec.Body.Bytes(), &bData)
	_ = doReq(router, http.MethodPost, "/api/v1/split-rules", tok, map[string]any{
		"name":              "Family Support",
		"target_type":       "beneficiary",
		"beneficiary_id":    bData.Data.ID,
		"allocation_type":   "fixed",
		"fixed_amount_kobo": 1000000,
		"priority":          1,
		"activate":          true,
	}, nil)

	td.TransferMode = "pending_auth"
	// Verified sandbox credit triggers split -> transfer created -> worker gets PENDING_AUTHORIZATION.
	td.VerifiedTransactions["MNFY|SBX|1"] = monnify.VerifyTransactionResponse{
		TransactionReference: "MNFY|SBX|1",
		AmountPaid:           json.Number("50000.00"),
		SettlementAmount:     json.Number("49750.00"),
		Fee:                  json.Number("250.00"),
		PaymentStatus:        "PAID",
	}
	realPayload := []byte(`{"eventType":"SUCCESSFUL_TRANSACTION","eventData":{"product":{"reference":"` + acctRef + `","type":"RESERVED_ACCOUNT"},"transactionReference":"MNFY|SBX|1","amountPaid":1.00,"paymentStatus":"PAID"}}`)
	reqReal := httptest.NewRequest(http.MethodPost, "/webhooks/monnify", bytes.NewReader(realPayload))
	recReal := httptest.NewRecorder()
	router.ServeHTTP(recReal, reqReal)
	if recReal.Code != http.StatusOK {
		t.Fatalf("real sandbox webhook returned %d", recReal.Code)
	}

	// Run sweep: transfer must be submitted once, receive PENDING_AUTHORIZATION -> pending/awaiting_authorization.
	if _, err := orch.RunSweep(ctx); err != nil {
		t.Fatalf("RunSweep 1: %v", err)
	}
	var trID, trStatus, trSubStatus string
	if err := pool.QueryRow(ctx, `SELECT id, status, sub_status FROM transfers WHERE user_id = $1`, userID).Scan(&trID, &trStatus, &trSubStatus); err != nil {
		t.Fatalf("query transfer: %v", err)
	}
	if trStatus != "pending" || trSubStatus != "awaiting_authorization" {
		t.Fatalf("got status=%q sub_status=%q, want pending/awaiting_authorization", trStatus, trSubStatus)
	}

	// Second sweep must NOT re-initiate the transfer.
	if _, err := orch.RunSweep(ctx); err != nil {
		t.Fatalf("RunSweep 2: %v", err)
	}
	if td.TransferAttemptCounts[trID] != 1 {
		t.Fatalf("expected transfer to be attempted exactly once, got %d", td.TransferAttemptCounts[trID])
	}

	// Reconciliation must report 0 balance mismatches AND include the awaiting_authorization finding.
	store := repository.NewPostgresStore(pool)
	var rep domain.ReconciliationReport
	_ = store.WithTx(ctx, func(tx repository.TxStore) error {
		var err error
		rep, err = tx.ReconcileLedger(ctx)
		return err
	})
	if rep.MismatchCount != 0 {
		t.Fatalf("expected 0 balance mismatches, got %d", rep.MismatchCount)
	}
	foundAwaiting := false
	for _, f := range rep.Findings {
		if f.TransferID == trID && f.Field == "awaiting_authorization" {
			foundAwaiting = true
		}
	}
	if !foundAwaiting {
		t.Fatalf("expected reconciliation findings to include awaiting_authorization for transfer %s, got %+v", trID, rep.Findings)
	}
}
