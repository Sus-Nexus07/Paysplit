package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"testing"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/dojah"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/monnify"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/testdb"
)

func TestPG_Dojah_KYC_ApproveMismatchTimeoutConcurrency(t *testing.T) {
	ctx := context.Background()
	pool := testdb.OpenPool(t)
	store := repository.NewPostgresStore(pool)

	djTD := dojah.NewTestDoubleServer("dj_app_pg", "dj_pk_pg")
	t.Cleanup(djTD.Close)
	djClient, err := dojah.NewClient(dojah.Config{
		BaseURL: djTD.Server.URL, AppID: "dj_app_pg", PrivateKey: "dj_pk_pg",
	})
	if err != nil {
		t.Fatalf("dojah.NewClient: %v", err)
	}
	djAdapter := dojah.NewAdapter(djClient)

	mTD := monnify.NewTestDoubleServer("mk_pg", "mk_sec_pg")
	t.Cleanup(mTD.Close)
	mc, err := monnify.NewClient(monnify.Config{
		BaseURL: mTD.Server.URL, APIKey: "mk_pg", SecretKey: "mk_sec_pg",
		ContractCode: "123456", SourceAccount: "9999999999", Env: monnify.EnvSandbox,
	})
	if err != nil {
		t.Fatalf("monnify.NewClient: %v", err)
	}
	mAdapter := monnify.NewServiceAdapter(mc)

	limits := service.TierLimitsConfig{VerifiedSingleTxLimitKobo: domain.NairaToKobo(5_000_000)}
	pcSvc := service.NewPayCycleServiceWithLimits(store, limits)
	orch := service.NewPaymentOrchestrator(service.PaymentOrchestratorDeps{
		Store: store, PayCycleSvc: pcSvc, Limits: limits, ProviderName: "monnify", Provisioner: mAdapter,
	})
	apiSvc := service.NewAPIService(store, pcSvc, mAdapter, limits, "development")
	apiSvc.SetKYCVerifier(djAdapter)

	authCfg, signToken, _ := newTestES256Fixture(t)
	cfg := config.Config{
		AppEnv: "development", SupabaseURL: authCfg.SupabaseURL, PaymentProvider: "monnify", MonnifyEnv: "sandbox",
		RateLimitPerIPPerMin: 500, RateLimitPerUserPerMin: 500,
	}
	router := NewRouterWithDeps(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), RouterDeps{
		APIService: apiSvc, PayCycleSvc: pcSvc, Orchestrator: orch, MonnifyClient: mc, AuthConfig: &authCfg,
	})

	userID := "66666666-6666-4666-8666-666666666601"
	tok := signToken(userID, "ada-pg@example.com", "user")
	_ = doReq(router, http.MethodGet, "/api/v1/me", tok, nil, nil)
	_, _ = pool.Exec(ctx, `UPDATE profiles SET full_name = 'Ada Obi' WHERE id = $1`, userID)

	// Approve + provision in same request
	rec := doReq(router, http.MethodPost, "/api/v1/kyc/start", tok, map[string]any{
		"id_type": "BVN", "id_number": "22222222222", "selfie": "/9j/4AAQ", "provision": true,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var out struct {
		Data service.StartKYCOutput `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Data.Status != domain.KYCApproved || !out.Data.SalaryAccountProvisioned {
		t.Fatalf("expected approved + salary account provisioned, got %+v", out.Data)
	}

	// Verify no raw BVN or selfie stored in DB
	var cnt int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM kyc_verifications WHERE user_id = $1 AND (masked_id_number LIKE '%22222222222%' OR metadata::text LIKE '%22222222222%' OR metadata::text LIKE '%/9j/4AAQ%')`, userID).Scan(&cnt)
	if cnt != 0 {
		t.Fatalf("raw identity data found in kyc_verifications")
	}

	// Concurrency test on a second user (timeout_503 falls back to 1 in_review row when manual review is enabled)
	user2 := "66666666-6666-4666-8666-666666666602"
	tok2 := signToken(user2, "ada2-pg@example.com", "user")
	_ = doReq(router, http.MethodGet, "/api/v1/me", tok2, nil, nil)
	_, _ = pool.Exec(ctx, `UPDATE profiles SET full_name = 'Ada Obi' WHERE id = $1`, user2)
	apiSvc.SetManualKYCReview(true)
	djTD.Mode = "timeout_503"
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r := doReq(router, http.MethodPost, "/api/v1/kyc/start", tok2, map[string]any{
				"id_type": "BVN", "id_number": "22222222222", "selfie": "/9j/4AAQ",
			}, nil)
			codes[idx] = r.Code
		}(i)
	}
	wg.Wait()
	var kycCount int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM kyc_verifications WHERE user_id = $1`, user2).Scan(&kycCount)
	if kycCount != 1 {
		t.Fatalf("expected exactly 1 verification row for concurrent starts, got %d (codes=%v)", kycCount, codes)
	}
}
