package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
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
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

type stubPinger struct{ err error }

func (s stubPinger) Ping(_ context.Context) error { return s.err }

func makeTestHS256Token(secret, sub, email, role string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	claimsBytes, _ := json.Marshal(map[string]any{
		"sub":   sub,
		"email": email,
		"role":  role,
		"exp":   time.Now().Add(time.Hour).Unix(),
	})
	payload := base64.RawURLEncoding.EncodeToString(claimsBytes)
	signingInput := header + "." + payload
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signingInput))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + sig
}

func newTestRouterAndStore(t *testing.T, appEnv string, pinger DBPinger) (http.Handler, *repository.MemoryStore, string) {
	t.Helper()
	const jwtSecret = "test-jwt-secret-32-chars-minimum!"
	store := repository.NewMemoryStore()
	limits := service.TierLimitsConfig{
		VerifiedSingleTxLimitKobo:   domain.NairaToKobo(5_000_000),
		UnverifiedSingleTxLimitKobo: 0,
	}
	pcSvc := service.NewPayCycleServiceWithLimits(store, limits)
	apiSvc := service.NewAPIService(store, pcSvc, provider.NewCountryRegionRouter(nil, nil), limits, appEnv)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	cfg := config.Config{
		AppEnv:                 appEnv,
		FrontendOrigin:         "http://localhost:5173",
		AllowedOrigins:         []string{"http://localhost:5173"},
		TrustedProxy:           true,
		SupabaseJWTSecret:      jwtSecret,
		RateLimitPerIPPerMin:   200,
		RateLimitPerUserPerMin: 100,
	}
	router := NewRouterWithDeps(cfg, logger, RouterDeps{
		APIService:  apiSvc,
		PayCycleSvc: pcSvc,
		DBPinger:    pinger,
	})
	return router, store, jwtSecret
}

func doReq(router http.Handler, method, path, token string, body any, extraHeaders map[string]string) *httptest.ResponseRecorder {
	var rBody io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rBody = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rBody)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestSecurityHeadersAndServerHardening(t *testing.T) {
	prodRouter, _, _ := newTestRouterAndStore(t, "production", stubPinger{})

	for _, path := range []string{"/healthz", "/api/v1/status", "/api/v1/does-not-exist"} {
		rec := doReq(prodRouter, http.MethodGet, path, "", nil, map[string]string{"X-Forwarded-Proto": "https"})
		h := rec.Header()
		if h.Get("Server") != "" || h.Get("X-Powered-By") != "" {
			t.Fatalf("unexpected Server/X-Powered-By header on %s: Server=%q X-Powered-By=%q", path, h.Get("Server"), h.Get("X-Powered-By"))
		}
		if h.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("missing X-Content-Type-Options on %s", path)
		}
		if h.Get("Content-Security-Policy") != "default-src 'none'; frame-ancestors 'none'" {
			t.Fatalf("unexpected CSP on %s: %q", path, h.Get("Content-Security-Policy"))
		}
		if h.Get("Referrer-Policy") != "no-referrer" {
			t.Fatalf("unexpected Referrer-Policy on %s", path)
		}
		if h.Get("Permissions-Policy") != "camera=(), microphone=(), geolocation=()" {
			t.Fatalf("unexpected Permissions-Policy on %s", path)
		}
		if h.Get("X-Frame-Options") != "DENY" {
			t.Fatalf("unexpected X-Frame-Options on %s", path)
		}
		if h.Get("Strict-Transport-Security") == "" {
			t.Fatalf("expected HSTS in production HTTPS on %s", path)
		}
		if strings.HasPrefix(path, "/api/v1/") && h.Get("Cache-Control") != "no-store" {
			t.Fatalf("expected Cache-Control: no-store on %s", path)
		}
		if strings.Contains(rec.Body.String(), "go1.") || strings.Contains(rec.Body.String(), ".go:") {
			t.Fatalf("response leaked runtime/file path on %s: %s", path, rec.Body.String())
		}
	}

	// Dev router must NOT send HSTS.
	devRouter, _, _ := newTestRouterAndStore(t, "development", stubPinger{})
	devRec := doReq(devRouter, http.MethodGet, "/healthz", "", nil, map[string]string{"X-Forwarded-Proto": "https"})
	if devRec.Header().Get("Strict-Transport-Security") != "" {
		t.Fatalf("expected no HSTS in development, got %q", devRec.Header().Get("Strict-Transport-Security"))
	}
}

func TestReadinessEndpoint(t *testing.T) {
	okRouter, _, _ := newTestRouterAndStore(t, "development", stubPinger{})
	if rec := doReq(okRouter, http.MethodGet, "/readyz", "", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /readyz, got %d", rec.Code)
	}

	failRouter, _, _ := newTestRouterAndStore(t, "development", stubPinger{err: errors.New("db down")})
	if rec := doReq(failRouter, http.MethodGet, "/readyz", "", nil, nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on /readyz when db down, got %d", rec.Code)
	}
}

func TestAuthz_CrossUserIsolationAndAdminRBAC(t *testing.T) {
	router, store, secret := newTestRouterAndStore(t, "development", stubPinger{})
	tokenA := makeTestHS256Token(secret, "usr_a", "a@example.com", "admin") // client claim role=admin must be ignored!
	tokenB := makeTestHS256Token(secret, "usr_b", "b@example.com", "user")

	// User A creates a wallet.
	rec := doReq(router, http.MethodPost, "/api/v1/wallets", tokenA, map[string]any{
		"name":     "Rent",
		"category": "Rent",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating wallet, got %d: %s", rec.Code, rec.Body.String())
	}
	var wResp struct {
		Data domain.Wallet `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &wResp)
	walletID := wResp.Data.ID

	// User B cannot read, update, or delete User A's wallet.
	if rec := doReq(router, http.MethodGet, "/api/v1/wallets/"+walletID, tokenB, nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 reading another user's wallet, got %d", rec.Code)
	}
	if rec := doReq(router, http.MethodDelete, "/api/v1/wallets/"+walletID, tokenB, nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting another user's wallet, got %d", rec.Code)
	}

	// User A (with JWT role="admin", DB role="user") must get 403 on admin endpoint.
	if rec := doReq(router, http.MethodGet, "/api/v1/admin/users", tokenA, nil, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for customer on admin route even with JWT role=admin, got %d: %s", rec.Code, rec.Body.String())
	}

	// Promote usr_b to admin in DB; now usr_b can access admin routes and audit log is written.
	store.SeedProfile(domain.Profile{
		ID:        "usr_b",
		Email:     "b@example.com",
		Role:      domain.RoleAdmin,
		Country:   "NG",
		KYCStatus: domain.KYCApproved,
	})
	if rec := doReq(router, http.MethodGet, "/api/v1/admin/users", tokenB, nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for DB admin, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(store.SnapshotAuditLogs()) == 0 {
		t.Fatal("expected admin action to write audit log")
	}
}

func TestKYCGate_OneRulePerDestination409_AndProvider503(t *testing.T) {
	router, store, secret := newTestRouterAndStore(t, "development", stubPinger{})
	token := makeTestHS256Token(secret, "usr_kyc", "kyc@example.com", "user")

	// First /me creates profile with kyc_status=unverified.
	if rec := doReq(router, http.MethodGet, "/api/v1/me", token, nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("GET /me failed: %d", rec.Code)
	}

	// Provider-backed endpoints return 503 until adapters exist.
	if rec := doReq(router, http.MethodPost, "/api/v1/kyc/start", token, nil, nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on /kyc/start, got %d", rec.Code)
	}
	if rec := doReq(router, http.MethodPost, "/api/v1/beneficiaries/lookup", token, map[string]any{
		"bank_code":      "058",
		"account_number": "0123456789",
	}, nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on /beneficiaries/lookup, got %d", rec.Code)
	}

	// Create wallet & beneficiary (allowed while unverified).
	wRec := doReq(router, http.MethodPost, "/api/v1/wallets", token, map[string]any{
		"name":     "Emergency",
		"category": "Emergency",
	}, nil)
	var wBody struct {
		Data domain.Wallet `json:"data"`
	}
	_ = json.Unmarshal(wRec.Body.Bytes(), &wBody)

	// Create draft rule (allowed while unverified).
	rRec := doReq(router, http.MethodPost, "/api/v1/split-rules", token, map[string]any{
		"name":            "Emergency 10%",
		"target_type":     "savings",
		"wallet_id":       wBody.Data.ID,
		"allocation_type": "percentage",
		"percentage_bps":  1000,
		"priority":        1,
		"activate":        false,
	}, nil)
	if rRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating draft rule, got %d: %s", rRec.Code, rRec.Body.String())
	}
	var rBody struct {
		Data domain.SplitRule `json:"data"`
	}
	_ = json.Unmarshal(rRec.Body.Bytes(), &rBody)

	// Second rule for same wallet returns 409 with existing_rule_id.
	dupRec := doReq(router, http.MethodPost, "/api/v1/split-rules", token, map[string]any{
		"name":            "Duplicate",
		"target_type":     "savings",
		"wallet_id":       wBody.Data.ID,
		"allocation_type": "percentage",
		"percentage_bps":  500,
		"priority":        2,
	}, nil)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate destination rule, got %d", dupRec.Code)
	}
	if !strings.Contains(dupRec.Body.String(), rBody.Data.ID) {
		t.Fatalf("expected 409 body to include existing_rule_id %q, got %s", rBody.Data.ID, dupRec.Body.String())
	}

	// Activating rule while unverified is blocked by KYC gate (403).
	if rec := doReq(router, http.MethodPost, "/api/v1/split-rules/"+rBody.Data.ID+"/activate", token, nil, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 KYC_REQUIRED activating rule, got %d: %s", rec.Code, rec.Body.String())
	}

	// Run Now while unverified is blocked (403).
	if rec := doReq(router, http.MethodPost, "/api/v1/splits/run-now", token, nil, map[string]string{"Idempotency-Key": "rk_1"}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 KYC_REQUIRED on run-now, got %d", rec.Code)
	}

	// Approve KYC, activate rule, and verify Run Now works concurrently without double-allocating.
	store.SeedProfile(domain.Profile{
		ID:        "usr_kyc",
		Email:     "kyc@example.com",
		Role:      domain.RoleUser,
		Country:   "NG",
		KYCStatus: domain.KYCApproved,
	})
	if rec := doReq(router, http.MethodPost, "/api/v1/split-rules/"+rBody.Data.ID+"/activate", token, nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 activating rule after KYC, got %d: %s", rec.Code, rec.Body.String())
	}

	// Seed confirmed unallocated payment and main wallet balance.
	now := time.Now().UTC()
	store.SeedCollectionAccount(domain.CollectionAccount{ID: "ca_1", UserID: "usr_kyc", Status: "active"})
	store.SeedIncomingPayment(domain.IncomingPayment{
		ID: "inc_runnow", UserID: "usr_kyc", CollectionAccountID: "ca_1",
		Provider: "hepaid", ProviderReference: "ref_rn_1",
		AmountKobo: domain.NairaToKobo(100_000), Currency: "NGN", Status: "confirmed", CreatedAt: now,
	})
	_ = store.WithTx(context.Background(), func(tx repository.TxStore) error {
		mw, err := tx.GetOrCreateMainWallet(context.Background(), "usr_kyc")
		if err != nil {
			return err
		}
		mw.AvailableKobo = domain.NairaToKobo(100_000)
		return tx.UpdateWalletBalances(context.Background(), mw)
	})

	// Simultaneous Run Now calls with different Idempotency-Keys: at most 1 allocates, never double-allocates!
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			rec := doReq(router, http.MethodPost, "/api/v1/splits/run-now", token, nil, map[string]string{
				"Idempotency-Key": "rn_concurrent_" + string(rune('a'+idx)),
			})
			codes <- rec.Code
		}(i)
	}
	wg.Wait()
	close(codes)

	wAfter, ok := store.SnapshotWalletByID(wBody.Data.ID)
	if !ok {
		t.Fatal("expected savings wallet to exist")
	}
	if wAfter.AvailableKobo != domain.NairaToKobo(10_000) {
		t.Fatalf("expected exactly 10000 NGN allocated once (no double allocation), got %s", wAfter.AvailableKobo.FormatNaira())
	}
}

func TestDevSimulatePayIn_404InProduction_WorksInDevelopment(t *testing.T) {
	prodRouter, _, secret := newTestRouterAndStore(t, "production", stubPinger{})
	prodToken := makeTestHS256Token(secret, "usr_dev", "dev@example.com", "user")
	if rec := doReq(prodRouter, http.MethodPost, "/dev/simulate-payin", prodToken, map[string]any{"amount_kobo": 100000}, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for /dev/simulate-payin in production, got %d", rec.Code)
	}

	devRouter, store, devSecret := newTestRouterAndStore(t, "development", stubPinger{})
	devToken := makeTestHS256Token(devSecret, "usr_dev", "dev@example.com", "user")
	store.SeedProfile(domain.Profile{ID: "usr_dev", Email: "dev@example.com", Role: domain.RoleUser, Country: "NG", KYCStatus: domain.KYCApproved})
	store.SeedCollectionAccount(domain.CollectionAccount{ID: "ca_dev", UserID: "usr_dev", Status: "active"})

	rec := doReq(devRouter, http.MethodPost, "/dev/simulate-payin", devToken, map[string]any{"amount_kobo": 500000}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 in development, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRateLimiter_Returns429(t *testing.T) {
	const jwtSecret = "test-jwt-secret-32-chars-minimum!"
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{
		AppEnv:                 "development",
		AllowedOrigins:         []string{"http://localhost:5173"},
		SupabaseJWTSecret:      jwtSecret,
		RateLimitPerIPPerMin:   2,
		RateLimitPerUserPerMin: 2,
	}
	router := NewRouterWithDeps(cfg, logger, RouterDeps{})
	for i := 0; i < 2; i++ {
		if rec := doReq(router, http.MethodGet, "/healthz", "", nil, nil); rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on request %d, got %d", i+1, rec.Code)
		}
	}
	rec := doReq(router, http.MethodGet, "/healthz", "", nil, nil)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd request, got %d", rec.Code)
	}
}
