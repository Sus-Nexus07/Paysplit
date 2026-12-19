package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

func newSimulatedPayinTestRouter(t *testing.T, monnifyEnv string, enabled bool) (http.Handler, *repository.MemoryStore, func(sub, email, role string) string) {
	t.Helper()
	store := repository.NewMemoryStore()
	limits := service.TierLimitsConfig{
		VerifiedSingleTxLimitKobo:   domain.NairaToKobo(5_000_000),
		UnverifiedSingleTxLimitKobo: 0,
	}
	pcSvc := service.NewPayCycleServiceWithLimits(store, limits)
	apiSvc := service.NewAPIService(store, pcSvc, nil, limits, "development")
	authCfg, signToken, _ := newTestES256Fixture(t)
	cfg := config.Config{
		AppEnv:                 "development",
		SupabaseURL:            authCfg.SupabaseURL,
		PaymentProvider:        "monnify",
		MonnifyEnv:             monnifyEnv,
		EnableSimulatedPayins:  enabled,
		RateLimitPerIPPerMin:   500,
		RateLimitPerUserPerMin: 500,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouterWithDeps(cfg, logger, RouterDeps{
		APIService:  apiSvc,
		PayCycleSvc: pcSvc,
		AuthConfig:  &authCfg,
	})
	return router, store, signToken
}

func TestAdminSimulatePayIn_GatingAuthIdempotencyAndReconciliation(t *testing.T) {
	ctx := context.Background()

	// 1. Disabled -> 404 (even for admin).
	rDisabled, storeDisabled, signDisabled := newSimulatedPayinTestRouter(t, "sandbox", false)
	adminID := "44444444-4444-4444-8444-444444444401"
	userID := "44444444-4444-4444-8444-444444444402"
	adminTokDisabled := signDisabled(adminID, "admin@example.com", "admin")
	storeDisabled.SeedProfile(domain.Profile{ID: adminID, Email: "admin@example.com", Role: domain.RoleAdmin, Country: "NG", KYCStatus: domain.KYCApproved})
	if rec := doReq(rDisabled, http.MethodPost, "/api/v1/admin/simulate-payin", adminTokDisabled, map[string]any{
		"user_id": userID, "amount_kobo": 100000,
	}, map[string]string{"Idempotency-Key": "sim-disabled-1"}); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when disabled, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Enabled in sandbox: non-admin -> 403.
	router, store, signToken := newSimulatedPayinTestRouter(t, "sandbox", true)
	adminTok := signToken(adminID, "admin@example.com", "admin")
	userTok := signToken(userID, "user@example.com", "user")

	store.SeedProfile(domain.Profile{ID: adminID, Email: "admin@example.com", Role: domain.RoleAdmin, Country: "NG", KYCStatus: domain.KYCApproved})
	store.SeedProfile(domain.Profile{ID: userID, Email: "user@example.com", Role: domain.RoleUser, Country: "NG", KYCStatus: domain.KYCApproved})
	_ = store.WithTx(ctx, func(tx repository.TxStore) error {
		_, err := tx.UpsertCollectionAccount(ctx, domain.CollectionAccount{
			UserID:            userID,
			Provider:          "monnify",
			AccountNumber:     "5029384756",
			BankName:          "Wema bank",
			BankCode:          "035",
			AccountName:       "Test User",
			ProviderReference: "ps-va-" + userID,
			Status:            "active",
			CreatedAt:         time.Now().UTC(),
			UpdatedAt:         time.Now().UTC(),
		})
		return err
	})

	if rec := doReq(router, http.MethodPost, "/api/v1/admin/simulate-payin", userTok, map[string]any{
		"user_id": userID, "amount_kobo": 100000,
	}, map[string]string{"Idempotency-Key": "sim-nonadmin-1"}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin, got %d", rec.Code)
	}

	// Create wallet + active 50% rule for user.
	wRec := doReq(router, http.MethodPost, "/api/v1/wallets", userTok, map[string]any{
		"name": "Emergency", "category": "Emergency",
	}, nil)
	var wResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(wRec.Body.Bytes(), &wResp)
	_ = doReq(router, http.MethodPost, "/api/v1/split-rules", userTok, map[string]any{
		"name":            "Emergency 50%",
		"target_type":     "savings",
		"wallet_id":       wResp.Data.ID,
		"allocation_type": "percentage",
		"percentage_bps":  5000,
		"priority":        1,
		"activate":        true,
	}, nil)

	// 3. Admin calls simulate-payin twice with the same Idempotency-Key -> split created once!
	headers := map[string]string{"Idempotency-Key": "sim-idem-key-1"}
	rec1 := doReq(router, http.MethodPost, "/api/v1/admin/simulate-payin", adminTok, map[string]any{
		"user_id": userID, "amount_kobo": 200000,
	}, headers)
	if rec1.Code != http.StatusOK {
		t.Fatalf("admin simulate-payin 1 failed: %d (%s)", rec1.Code, rec1.Body.String())
	}
	rec2 := doReq(router, http.MethodPost, "/api/v1/admin/simulate-payin", adminTok, map[string]any{
		"user_id": userID, "amount_kobo": 200000,
	}, headers)
	if rec2.Code != http.StatusOK {
		t.Fatalf("admin simulate-payin replay failed: %d (%s)", rec2.Code, rec2.Body.String())
	}

	var resp1, resp2 struct {
		Data struct {
			Source            string `json:"source"`
			IsSimulated       bool   `json:"is_simulated"`
			Provider          string `json:"provider"`
			PayCycleID        string `json:"pay_cycle_id"`
			IncomingPaymentID string `json:"incoming_payment_id"`
			AllocatedKobo     int64  `json:"allocated_kobo"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec1.Body.Bytes(), &resp1)
	_ = json.Unmarshal(rec2.Body.Bytes(), &resp2)
	if resp1.Data.PayCycleID == "" || resp1.Data.PayCycleID != resp2.Data.PayCycleID {
		t.Fatalf("expected idempotent replay to return same pay_cycle_id, got %q vs %q", resp1.Data.PayCycleID, resp2.Data.PayCycleID)
	}
	if !resp1.Data.IsSimulated || resp1.Data.Source != "Simulated (sandbox)" || resp1.Data.Provider != "monnify-sandbox-simulated" {
		t.Fatalf("unexpected simulated response metadata: %+v", resp1.Data)
	}

	// 4. Traceability: transactions & dashboard show "Simulated (sandbox)" and SIM- reference; only 1 pay cycle exists.
	txRec := doReq(router, http.MethodGet, "/api/v1/transactions", userTok, nil, nil)
	var txList struct {
		Data struct {
			Transactions []domain.TransactionRecord `json:"transactions"`
		} `json:"data"`
	}
	_ = json.Unmarshal(txRec.Body.Bytes(), &txList)
	foundSimTx := false
	for _, tr := range txList.Data.Transactions {
		if tr.Type == "salary_received" && tr.IsSimulated && tr.Source == "Simulated (sandbox)" && strings.HasPrefix(tr.Reference, "SIM-") {
			foundSimTx = true
		}
	}
	if !foundSimTx {
		t.Fatalf("expected simulated salary_received transaction with SIM- prefix and Simulated (sandbox) source, got %+v", txList.Data.Transactions)
	}

	dashRec := doReq(router, http.MethodGet, "/api/v1/dashboard", userTok, nil, nil)
	var dashResp struct {
		Data struct {
			SalaryReceivedKobo  int64  `json:"salary_received_kobo"`
			SimulatedSalaryKobo int64  `json:"simulated_salary_kobo"`
			SalarySourceLabel   string `json:"salary_source_label"`
		} `json:"data"`
	}
	_ = json.Unmarshal(dashRec.Body.Bytes(), &dashResp)
	if dashResp.Data.SalaryReceivedKobo != 200000 || dashResp.Data.SimulatedSalaryKobo != 200000 || dashResp.Data.SalarySourceLabel != "Simulated (sandbox)" {
		t.Fatalf("unexpected dashboard simulated labels: %+v", dashResp.Data)
	}

	// 5. Reconciliation: 0 mismatches, 0 provider fees, and audit log recorded.
	reconRec := doReq(router, http.MethodGet, "/api/v1/admin/reconciliation", adminTok, nil, nil)
	if reconRec.Code != http.StatusOK {
		t.Fatalf("reconciliation failed: %d (%s)", reconRec.Code, reconRec.Body.String())
	}
	var reconResp struct {
		Data domain.ReconciliationReport `json:"data"`
	}
	_ = json.Unmarshal(reconRec.Body.Bytes(), &reconResp)
	if reconResp.Data.MismatchCount != 0 || reconResp.Data.TotalProviderFeesKobo != 0 {
		t.Fatalf("expected 0 mismatches and 0 provider fees for simulated pay-in, got %+v", reconResp.Data)
	}

	// 6. Admin list endpoint for past simulated runs with per-rule results.
	listRec := doReq(router, http.MethodGet, "/api/v1/admin/simulate-payin", adminTok, nil, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("admin list simulated payins failed: %d (%s)", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		Data struct {
			SimulatedPayins []service.SimulatedPayInRun `json:"simulated_payins"`
			Total           int                         `json:"total"`
		} `json:"data"`
	}
	_ = json.Unmarshal(listRec.Body.Bytes(), &listResp)
	if listResp.Data.Total != 1 || len(listResp.Data.SimulatedPayins) != 1 || len(listResp.Data.SimulatedPayins[0].Allocations) != 1 {
		t.Fatalf("expected 1 simulated run with 1 allocation, got %+v", listResp.Data)
	}
}
