package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/dojah"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

func TestKYC_Dojah401_DoesNotRejectOrConsumeRetries_AndFallsBackToManualReview(t *testing.T) {
	td := dojah.NewTestDoubleServer("correct-app", "correct-pk")
	defer td.Close()

	// Wrong credentials trigger 401 from Dojah test double.
	badClient, err := dojah.NewClient(dojah.Config{
		BaseURL:    td.Server.URL,
		AppID:      "wrong-app",
		PrivateKey: "wrong-pk",
	})
	if err != nil {
		t.Fatalf("dojah.NewClient: %v", err)
	}

	store := repository.NewMemoryStore()
	limits := service.TierLimitsConfig{VerifiedSingleTxLimitKobo: domain.NairaToKobo(5_000_000)}
	pcSvc := service.NewPayCycleServiceWithLimits(store, limits)
	apiSvc := service.NewAPIService(store, pcSvc, nil, limits, "development")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	apiSvc.SetEmailSender(nil, logger)
	apiSvc.SetKYCVerifier(dojah.NewAdapter(badClient))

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
		APIService:  apiSvc,
		PayCycleSvc: pcSvc,
		AuthConfig:  &authCfg,
	})

	token := signToken("00000000-0000-4000-8000-000000000777", "kyc-unavail@example.com", "user")
	selfie := base64.StdEncoding.EncodeToString([]byte("fake-jpeg-bytes"))
	body, _ := json.Marshal(map[string]any{
		"id_type":   "BVN",
		"id_number": "22222222222",
		"selfie":    selfie,
	})

	// Call 6 times (> maxKYCAttempts=5) with 401: must return 503 PROVIDER_UNAVAILABLE every time,
	// never 429 RATE_LIMIT_EXCEEDED, and never mark KYC as rejected.
	for i := 0; i < 6; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/kyc/start", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("attempt %d: expected 503, got %d (%s)", i+1, rec.Code, rec.Body.String())
		}
		var errEnv struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &errEnv)
		if errEnv.Error.Code != "PROVIDER_UNAVAILABLE" {
			t.Fatalf("attempt %d: expected PROVIDER_UNAVAILABLE, got %q", i+1, errEnv.Error.Code)
		}
	}

	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+token)
	meRec := httptest.NewRecorder()
	router.ServeHTTP(meRec, meReq)
	var meEnv struct {
		Data struct {
			Profile struct {
				KYCStatus string `json:"kyc_status"`
			} `json:"profile"`
		} `json:"data"`
	}
	_ = json.Unmarshal(meRec.Body.Bytes(), &meEnv)
	if meEnv.Data.Profile.KYCStatus == "rejected" {
		t.Fatalf("expected profile kyc_status not to be rejected after provider 401, got %q", meEnv.Data.Profile.KYCStatus)
	}

	// With ENABLE_MANUAL_KYC_REVIEW=true, provider 401 falls back cleanly to in_review.
	apiSvc.SetManualKYCReview(true)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/kyc/start", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 manual fallback on 401, got %d (%s)", rec.Code, rec.Body.String())
	}
	var okEnv struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &okEnv)
	if okEnv.Data.Status != "in_review" {
		t.Fatalf("expected status=in_review on fallback, got %q", okEnv.Data.Status)
	}

	// 5xx from Dojah (with manual review off) keeps KYC pending, not rejected.
	goodClient, _ := dojah.NewClient(dojah.Config{
		BaseURL:    td.Server.URL,
		AppID:      "correct-app",
		PrivateKey: "correct-pk",
	})
	td.Mode = "timeout_503"
	apiSvc.SetManualKYCReview(false)
	apiSvc.SetKYCVerifier(dojah.NewAdapter(goodClient))
	token2 := signToken("00000000-0000-4000-8000-000000000778", "kyc-503@example.com", "user")
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/kyc/start", bytes.NewReader(body))
	req2.Header.Set("Authorization", "Bearer "+token2)
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 pending on 5xx timeout, got %d (%s)", rec2.Code, rec2.Body.String())
	}
	var env2 struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &env2)
	if env2.Data.Status != "pending" {
		t.Fatalf("expected pending on 5xx, got %q", env2.Data.Status)
	}
}
