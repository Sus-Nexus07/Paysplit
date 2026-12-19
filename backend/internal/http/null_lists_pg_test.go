package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

var expectedArrayKeys = map[string]bool{
	"wallets":             true,
	"recent_splits":       true,
	"recent_transactions": true,
	"setup_prompts":       true,
	"accounts":            true,
	"notifications":       true,
	"transactions":        true,
	"beneficiaries":       true,
	"split_rules":         true,
	"executions":          true,
	"Allocations":         true,
	"Skipped":             true,
	"Transfers":           true,
	"users":               true,
	"salary_transactions": true,
	"findings":            true,
	"verifications":       true,
	"simulated_payins":    true,
	"banks":               true,
	"allocations":         true,
}

func assertNoNullListFields(t *testing.T, endpoint string, v any) {
	t.Helper()
	switch node := v.(type) {
	case map[string]any:
		for k, child := range node {
			if expectedArrayKeys[k] && child == nil {
				t.Fatalf("%s: expected array [] for field %q, got null", endpoint, k)
			}
			assertNoNullListFields(t, endpoint, child)
		}
	case []any:
		for _, item := range node {
			assertNoNullListFields(t, endpoint, item)
		}
	}
}

func TestPG_BrandNewUser_NoNullLists(t *testing.T) {
	router, pool, store, signToken := newPGTestRouter(t, "development")

	const userSub = "00000000-0000-4000-8000-000000000901"
	const adminSub = "00000000-0000-4000-8000-000000000902"

	// Ensure admin profile exists with role=admin in DB.
	userToken := signToken(userSub, "brandnew@example.com", "user")
	adminToken := signToken(adminSub, "admin-nullcheck@example.com", "admin")

	// Seed admin profile by calling /api/v1/me once, then promote role in DB.
	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+adminToken)
	meRec := httptest.NewRecorder()
	router.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("admin /api/v1/me failed: %d %s", meRec.Code, meRec.Body.String())
	}
	if _, err := pool.Exec(context.Background(), `UPDATE profiles SET role = 'admin' WHERE id = $1`, adminSub); err != nil {
		t.Fatalf("promote admin: %v", err)
	}
	_ = store

	userEndpoints := []string{
		"/api/v1/me",
		"/api/v1/dashboard",
		"/api/v1/wallets",
		"/api/v1/beneficiaries",
		"/api/v1/split-rules",
		"/api/v1/splits/executions",
		"/api/v1/transactions",
		"/api/v1/notifications",
	}

	for _, ep := range userEndpoints {
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		req.Header.Set("Authorization", "Bearer "+userToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s returned %d: %s", ep, rec.Code, rec.Body.String())
		}
		var decoded any
		if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("%s invalid json: %v", ep, err)
		}
		assertNoNullListFields(t, ep, decoded)
	}

	adminEndpoints := []string{
		"/api/v1/admin/users",
		"/api/v1/admin/users/" + userSub,
		"/api/v1/admin/salary-transactions",
		"/api/v1/admin/reconciliation",
		"/api/v1/admin/kyc/pending",
	}

	for _, ep := range adminEndpoints {
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s returned %d: %s", ep, rec.Code, rec.Body.String())
		}
		var decoded any
		if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("%s invalid json: %v", ep, err)
		}
		assertNoNullListFields(t, ep, decoded)
	}
}
