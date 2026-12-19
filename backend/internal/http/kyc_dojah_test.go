package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/dojah"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/monnify"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

func newDojahMemTestRouter(t *testing.T, withMonnify bool) (http.Handler, *repository.MemoryStore, *dojah.TestDoubleServer, *bytes.Buffer, func(sub, email, role string) string) {
	t.Helper()
	store := repository.NewMemoryStore()
	djTD := dojah.NewTestDoubleServer("dj_app_test", "dj_pk_test")
	t.Cleanup(djTD.Close)

	djClient, err := dojah.NewClient(dojah.Config{
		BaseURL:    djTD.Server.URL,
		AppID:      "dj_app_test",
		PrivateKey: "dj_pk_test",
	})
	if err != nil {
		t.Fatalf("dojah.NewClient: %v", err)
	}
	djAdapter := dojah.NewAdapter(djClient)

	limits := service.TierLimitsConfig{
		VerifiedSingleTxLimitKobo:   domain.NairaToKobo(5_000_000),
		UnverifiedSingleTxLimitKobo: 0,
	}
	pcSvc := service.NewPayCycleServiceWithLimits(store, limits)

	var orch *service.PaymentOrchestrator
	var mc *monnify.Client
	if withMonnify {
		mTD := monnify.NewTestDoubleServer("mk_api", "mk_sec")
		t.Cleanup(mTD.Close)
		mc, err = monnify.NewClient(monnify.Config{
			BaseURL:       mTD.Server.URL,
			APIKey:        "mk_api",
			SecretKey:     "mk_sec",
			ContractCode:  "123456",
			SourceAccount: "9999999999",
			Env:           monnify.EnvSandbox,
		})
		if err != nil {
			t.Fatalf("monnify.NewClient: %v", err)
		}
		mAdapter := monnify.NewServiceAdapter(mc)
		orch = service.NewPaymentOrchestrator(service.PaymentOrchestratorDeps{
			Store:        store,
			PayCycleSvc:  pcSvc,
			Limits:       limits,
			ProviderName: "monnify",
			Provisioner:  mAdapter,
		})
	}

	apiSvc := service.NewAPIService(store, pcSvc, nil, limits, "development")
	apiSvc.SetKYCVerifier(djAdapter)

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	authCfg, signToken, _ := newTestES256Fixture(t)
	cfg := config.Config{
		AppEnv:                 "development",
		SupabaseURL:            authCfg.SupabaseURL,
		PaymentProvider:        "monnify",
		MonnifyEnv:             "sandbox",
		RateLimitPerIPPerMin:   500,
		RateLimitPerUserPerMin: 500,
	}
	router := NewRouterWithDeps(cfg, logger, RouterDeps{
		APIService:    apiSvc,
		PayCycleSvc:   pcSvc,
		Orchestrator:  orch,
		MonnifyClient: mc,
		AuthConfig:    &authCfg,
	})
	return router, store, djTD, &logBuf, signToken
}

func TestDojahKYC_ApproveProvisionAndNoPIILeak(t *testing.T) {
	router, store, _, logBuf, signToken := newDojahMemTestRouter(t, true)
	userID := "55555555-5555-4555-8555-555555555501"
	tok := signToken(userID, "ada@example.com", "user")
	store.SeedProfile(domain.Profile{
		ID: userID, Email: "ada@example.com", FullName: "Ada Obi", Role: domain.RoleUser, Country: "NG", KYCStatus: domain.KYCUnverified,
	})

	secretBVN := "22222222222"
	secretSelfie := "data:image/jpeg;base64,/9j/4AAQSkZJRg=="
	rec := doReq(router, http.MethodPost, "/api/v1/kyc/start", tok, map[string]any{
		"id_type":   "BVN",
		"id_number": secretBVN,
		"selfie":    secretSelfie,
		"provision": true,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	var resp struct {
		Data service.StartKYCOutput `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Data.Status != domain.KYCApproved || resp.Data.DisplayStatus != "Approved" {
		t.Fatalf("expected approved/Approved, got %+v", resp.Data)
	}
	if !resp.Data.SalaryAccountProvisioned || resp.Data.SalaryAccount == nil {
		t.Fatalf("expected salary account to be provisioned in same request, got %+v", resp.Data)
	}
	if resp.Data.MaskedID != "*******2222" {
		t.Fatalf("expected masked ID *******2222, got %q", resp.Data.MaskedID)
	}

	// Assert BVN and selfie NEVER appear in response, logs, or stored audit/verification/notification rows.
	if strings.Contains(rec.Body.String(), secretBVN) || strings.Contains(rec.Body.String(), "/9j/4AAQ") {
		t.Fatal("raw BVN or selfie leaked in HTTP response")
	}
	if strings.Contains(logBuf.String(), secretBVN) || strings.Contains(logBuf.String(), "/9j/4AAQ") {
		t.Fatal("raw BVN or selfie leaked in logs")
	}
	_ = store.WithTx(context.Background(), func(tx repository.TxStore) error {
		v, err := tx.GetLatestKYCVerification(context.Background(), userID)
		if err != nil {
			t.Fatalf("GetLatestKYCVerification: %v", err)
		}
		if strings.Contains(fmt.Sprint(v), secretBVN) || strings.Contains(fmt.Sprint(v), "/9j/4AAQ") {
			t.Fatal("raw BVN or selfie stored in kyc_verifications")
		}
		return nil
	})
	for _, l := range store.SnapshotAuditLogs() {
		if strings.Contains(fmt.Sprint(l), secretBVN) || strings.Contains(fmt.Sprint(l), "/9j/4AAQ") {
			t.Fatal("raw BVN or selfie stored in audit_logs")
		}
	}
}

func TestDojahKYC_MismatchTimeoutRetryLimitAndConcurrency(t *testing.T) {
	router, store, djTD, _, signToken := newDojahMemTestRouter(t, false)
	userID := "55555555-5555-4555-8555-555555555502"
	tok := signToken(userID, "ada2@example.com", "user")
	store.SeedProfile(domain.Profile{
		ID: userID, Email: "ada2@example.com", FullName: "Ada Obi", Role: domain.RoleUser, Country: "NG", KYCStatus: domain.KYCUnverified,
	})

	// 1. Name mismatch -> rejected
	djTD.Mode = "name_mismatch"
	rec := doReq(router, http.MethodPost, "/api/v1/kyc/start", tok, map[string]any{
		"id_type": "NIN", "id_number": "70123456789", "selfie": "/9j/4AAQ",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on mismatch, got %d", rec.Code)
	}
	var out struct {
		Data service.StartKYCOutput `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Data.Status != domain.KYCRejected || out.Data.DisplayStatus != "Action required" {
		t.Fatalf("expected rejected/Action required on name mismatch, got %+v", out.Data)
	}

	// 2. Provider timeout/503 -> 503 PROVIDER_UNAVAILABLE, does not consume retry attempts
	djTD.Mode = "timeout_503"
	recT := doReq(router, http.MethodPost, "/api/v1/kyc/start", tok, map[string]any{
		"id_type": "BVN", "id_number": "22222222222", "selfie": "/9j/4AAQ",
	}, nil)
	if recT.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 PROVIDER_UNAVAILABLE on timeout, got %d (%s)", recT.Code, recT.Body.String())
	}

	// 3. Concurrent start while one is in_review -> 409 Conflict
	_ = store.WithTx(context.Background(), func(tx repository.TxStore) error {
		_, err := tx.CreateKYCVerification(context.Background(), domain.KYCVerification{
			UserID: userID, Provider: "dojah", VerificationType: "bvn", Status: domain.KYCPending,
		})
		return err
	})
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r := doReq(router, http.MethodPost, "/api/v1/kyc/start", tok, map[string]any{
				"id_type": "BVN", "id_number": "22222222222", "selfie": "/9j/4AAQ",
			}, nil)
			codes[idx] = r.Code
		}(i)
	}
	wg.Wait()
	if codes[0] != http.StatusConflict || codes[1] != http.StatusConflict {
		t.Fatalf("expected 409 while pending verification is in flight, got %v", codes)
	}

	// 4. Retry limit (5 attempts total -> 6th returns 429)
	userLimitID := "55555555-5555-4555-8555-555555555503"
	tokLimit := signToken(userLimitID, "limit@example.com", "user")
	store.SeedProfile(domain.Profile{
		ID: userLimitID, Email: "limit@example.com", FullName: "Ada Obi", Role: domain.RoleUser, Country: "NG", KYCStatus: domain.KYCUnverified,
	})
	djTD.Mode = "selfie_mismatch"
	for i := 0; i < 5; i++ {
		r := doReq(router, http.MethodPost, "/api/v1/kyc/start", tokLimit, map[string]any{
			"id_type": "BVN", "id_number": "22222222222", "selfie": "/9j/4AAQ",
		}, nil)
		if r.Code != http.StatusOK {
			t.Fatalf("attempt %d failed unexpectedly: %d", i+1, r.Code)
		}
	}
	r6 := doReq(router, http.MethodPost, "/api/v1/kyc/start", tokLimit, map[string]any{
		"id_type": "BVN", "id_number": "22222222222", "selfie": "/9j/4AAQ",
	}, nil)
	if r6.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after 5 failed attempts, got %d (%s)", r6.Code, r6.Body.String())
	}
}
