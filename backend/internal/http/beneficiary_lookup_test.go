package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider/monnify"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

func TestBeneficiaryLookup_MonnifyErrorsAndSandboxFallback(t *testing.T) {
	// Test double returning 500 on a specific bank code, 404 on account 0000000000, and 200 otherwise.
	var force500 bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/auth/login" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"requestSuccessful": true,
				"responseMessage":   "success",
				"responseCode":      "0",
				"responseBody":      map[string]any{"accessToken": "tok-1", "expiresIn": 3600},
			})
			return
		}
		if force500 {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"requestSuccessful": false,
				"responseMessage":   "Upstream error",
				"responseCode":      "99",
			})
			return
		}
		if r.URL.Query().Get("accountNumber") == "0000000000" {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"requestSuccessful": false,
				"responseMessage":   "Account number could not be validated",
				"responseCode":      "D03",
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"requestSuccessful": true,
			"responseMessage":   "success",
			"responseCode":      "0",
			"responseBody": map[string]any{
				"accountNumber": r.URL.Query().Get("accountNumber"),
				"accountName":   "Funke Adebayo",
				"bankCode":      r.URL.Query().Get("bankCode"),
			},
		})
	}))
	defer srv.Close()

	mc, err := monnify.NewClient(monnify.Config{
		BaseURL:       srv.URL,
		APIKey:        "mk",
		SecretKey:     "sk",
		ContractCode:  "123",
		SourceAccount: "9999999999",
		Env:           monnify.EnvSandbox,
	})
	if err != nil {
		t.Fatalf("monnify.NewClient: %v", err)
	}
	adapter := monnify.NewServiceAdapter(mc)

	store := repository.NewMemoryStore()
	limits := service.TierLimitsConfig{VerifiedSingleTxLimitKobo: domain.NairaToKobo(5_000_000)}
	pcSvc := service.NewPayCycleServiceWithLimits(store, limits)
	apiSvc := service.NewAPIService(store, pcSvc, adapter, limits, "development")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	apiSvc.SetEmailSender(nil, logger)

	authCfg, signToken, _ := newTestES256Fixture(t)
	cfg := config.Config{
		AppEnv:                          "development",
		SupabaseURL:                     authCfg.SupabaseURL,
		PaymentProvider:                 "monnify",
		MonnifyEnv:                      "sandbox",
		AllowUnverifiedBeneficiaryNames: false,
		RateLimitPerIPPerMin:            500,
		RateLimitPerUserPerMin:          500,
	}
	router := NewRouterWithDeps(cfg, logger, RouterDeps{
		APIService:  apiSvc,
		PayCycleSvc: pcSvc,
		AuthConfig:  &authCfg,
	})

	tok := signToken("00000000-0000-4000-8000-000000000601", "lookup@example.com", "user")

	// 1. Lookup success -> 200
	rec := doReq(router, http.MethodPost, "/api/v1/beneficiaries/lookup", tok, map[string]any{
		"bank_code": "058", "account_number": "0123456789",
	}, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Funke Adebayo") {
		t.Fatalf("expected 200 with Funke Adebayo, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Invalid account -> 422 INVALID_RECIPIENT
	recInv := doReq(router, http.MethodPost, "/api/v1/beneficiaries/lookup", tok, map[string]any{
		"bank_code": "058", "account_number": "0000000000",
	}, nil)
	if recInv.Code != http.StatusUnprocessableEntity || !strings.Contains(recInv.Body.String(), "INVALID_RECIPIENT") {
		t.Fatalf("expected 422 INVALID_RECIPIENT, got %d (%s)", recInv.Code, recInv.Body.String())
	}

	// 3. Provider 500 -> 503 BENEFICIARY_LOOKUP_UNAVAILABLE (NEVER 500)
	force500 = true
	rec500 := doReq(router, http.MethodPost, "/api/v1/beneficiaries/lookup", tok, map[string]any{
		"bank_code": "058", "account_number": "0123456789",
	}, nil)
	if rec500.Code != http.StatusServiceUnavailable || !strings.Contains(rec500.Body.String(), "BENEFICIARY_LOOKUP_UNAVAILABLE") {
		t.Fatalf("expected 503 BENEFICIARY_LOOKUP_UNAVAILABLE, got %d (%s)", rec500.Code, rec500.Body.String())
	}

	// 4. Fallback off: name_verified=false rejected (400 VALIDATION_ERROR)
	recNoFallback := doReq(router, http.MethodPost, "/api/v1/beneficiaries", tok, map[string]any{
		"name": "Funke", "category": "Family", "bank_name": "GTBank", "bank_code": "058",
		"account_number": "0123456789", "account_name": "Funke", "name_verified": false,
	}, nil)
	if recNoFallback.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when ALLOW_UNVERIFIED_BENEFICIARY_NAMES=false, got %d (%s)", recNoFallback.Code, recNoFallback.Body.String())
	}

	// 5. Fallback on: name_verified=false accepted (201) and persisted as false
	apiSvc.SetAllowUnverifiedBeneficiaryNames(true)
	recFallback := doReq(router, http.MethodPost, "/api/v1/beneficiaries", tok, map[string]any{
		"name": "Funke", "category": "Family", "bank_name": "GTBank", "bank_code": "058",
		"account_number": "0123456789", "account_name": "Funke", "name_verified": false,
	}, nil)
	if recFallback.Code != http.StatusCreated || !strings.Contains(recFallback.Body.String(), `"name_verified":false`) {
		t.Fatalf("expected 201 with name_verified=false, got %d (%s)", recFallback.Code, recFallback.Body.String())
	}
}
