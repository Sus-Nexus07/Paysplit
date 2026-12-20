package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/config"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

func runCrossUserOwnershipBeforeValidationSuite(
	t *testing.T,
	router http.Handler,
	store repository.PaySplitStore,
	signToken func(sub, email, role string) string,
	userAID, userBID string,
) {
	t.Helper()
	ctx := context.Background()
	tokA := signToken(userAID, "owner-cross@example.com", "user")
	tokB := signToken(userBID, "attacker-cross@example.com", "user")

	// Seed profiles, wallet, beneficiary, split rule, and notification for User A.
	_ = doReq(router, http.MethodGet, "/api/v1/me", tokA, nil, nil)
	_ = doReq(router, http.MethodGet, "/api/v1/me", tokB, nil, nil)

	wRec := doReq(router, http.MethodPost, "/api/v1/wallets", tokA, map[string]any{
		"name": "Owner Savings", "category": "Savings",
	}, nil)
	if wRec.Code != http.StatusCreated {
		t.Fatalf("create wallet: %d %s", wRec.Code, wRec.Body.String())
	}
	var wEnv struct {
		Data domain.Wallet `json:"data"`
	}
	_ = json.Unmarshal(wRec.Body.Bytes(), &wEnv)
	walletID := wEnv.Data.ID

	bRec := doReq(router, http.MethodPost, "/api/v1/beneficiaries", tokA, map[string]any{
		"name": "Owner Ben", "category": "Family", "bank_name": "GTBank", "bank_code": "058",
		"account_number": "0123456789", "account_name": "Owner Ben",
	}, nil)
	if bRec.Code != http.StatusCreated {
		t.Fatalf("create beneficiary: %d %s", bRec.Code, bRec.Body.String())
	}
	var bEnv struct {
		Data domain.Beneficiary `json:"data"`
	}
	_ = json.Unmarshal(bRec.Body.Bytes(), &bEnv)
	benID := bEnv.Data.ID

	rRec := doReq(router, http.MethodPost, "/api/v1/split-rules", tokA, map[string]any{
		"name": "Owner Rule", "target_type": "savings", "wallet_id": walletID,
		"allocation_type": "fixed", "fixed_amount_kobo": 100000, "priority": 1, "activate": false,
	}, nil)
	if rRec.Code != http.StatusCreated {
		t.Fatalf("create split rule: %d %s", rRec.Code, rRec.Body.String())
	}
	var rEnv struct {
		Data domain.SplitRule `json:"data"`
	}
	_ = json.Unmarshal(rRec.Body.Bytes(), &rEnv)
	ruleID := rEnv.Data.ID

	var notifID string
	_ = store.WithTx(ctx, func(tx repository.TxStore) error {
		n, err := tx.CreateNotificationReturningID(ctx, domain.Notification{
			UserID: userAID, Type: "info", Title: "Hi", Message: "Msg", Channel: "in_app",
		})
		notifID = n.ID
		return err
	})

	type pairCase struct {
		name        string
		method      string
		path        string
		validBody   any
		invalidBody any
		headers     map[string]string
		ownErrSub   string
	}

	cases := []pairCase{
		{
			name:        "wallet PATCH",
			method:      http.MethodPatch,
			path:        "/api/v1/wallets/" + walletID,
			validBody:   map[string]any{"name": "Renamed", "category": "Savings"},
			invalidBody: map[string]any{"name": "", "category": "InvalidCat"},
			ownErrSub:   "invalid wallet:",
		},
		{
			name:        "wallet move-to-main POST",
			method:      http.MethodPost,
			path:        "/api/v1/wallets/" + walletID + "/move-to-main",
			validBody:   map[string]any{"amount_kobo": 1000},
			invalidBody: map[string]any{"amount_kobo": -50},
			headers:     map[string]string{"Idempotency-Key": "cross-move-1"},
			ownErrSub:   "invalid monetary amount",
		},
		{
			name:      "wallet DELETE",
			method:    http.MethodDelete,
			path:      "/api/v1/wallets/" + walletID,
			validBody: nil,
		},
		{
			name:        "beneficiary PATCH",
			method:      http.MethodPatch,
			path:        "/api/v1/beneficiaries/" + benID,
			validBody:   map[string]any{"name": "Ben2", "category": "Family", "bank_name": "GTBank", "bank_code": "058", "account_number": "0123456789"},
			invalidBody: map[string]any{"name": "", "category": "InvalidCat", "bank_name": "", "bank_code": "", "account_number": "bad", "name_verified": false},
			ownErrSub:   "invalid beneficiary:",
		},
		{
			name:      "beneficiary DELETE",
			method:    http.MethodDelete,
			path:      "/api/v1/beneficiaries/" + benID,
			validBody: nil,
		},
		{
			name:        "split-rule PATCH",
			method:      http.MethodPatch,
			path:        "/api/v1/split-rules/" + ruleID,
			validBody:   map[string]any{"name": "Updated Rule", "allocation_type": "fixed", "fixed_amount_kobo": 200000, "priority": 2},
			invalidBody: map[string]any{"name": "", "allocation_type": "fixed", "fixed_amount_kobo": -1, "priority": 99},
			ownErrSub:   "invalid split rule",
		},
		{
			name:      "split-rule activate POST",
			method:    http.MethodPost,
			path:      "/api/v1/split-rules/" + ruleID + "/activate",
			validBody: nil,
		},
		{
			name:      "split-rule pause POST",
			method:    http.MethodPost,
			path:      "/api/v1/split-rules/" + ruleID + "/pause",
			validBody: nil,
		},
		{
			name:      "split-rule DELETE",
			method:    http.MethodDelete,
			path:      "/api/v1/split-rules/" + ruleID,
			validBody: nil,
		},
		{
			name:      "notification read POST",
			method:    http.MethodPost,
			path:      "/api/v1/notifications/" + notifID + "/read",
			validBody: nil,
		},
	}

	for _, tc := range cases {
		recValid := doReq(router, tc.method, tc.path, tokB, tc.validBody, tc.headers)
		if recValid.Code != http.StatusNotFound {
			t.Fatalf("%s cross-user valid body: expected 404, got %d (%s)", tc.name, recValid.Code, recValid.Body.String())
		}

		if tc.invalidBody != nil {
			hdrs := map[string]string{}
			for k, v := range tc.headers {
				hdrs[k] = v
			}
			if hdrs["Idempotency-Key"] != "" {
				hdrs["Idempotency-Key"] = hdrs["Idempotency-Key"] + "-inv"
			}
			recInvalid := doReq(router, tc.method, tc.path, tokB, tc.invalidBody, hdrs)
			if recInvalid.Code != http.StatusNotFound {
				t.Fatalf("%s cross-user invalid body: expected 404, got %d (%s)", tc.name, recInvalid.Code, recInvalid.Body.String())
			}
			if strings.TrimSpace(recValid.Body.String()) != strings.TrimSpace(recInvalid.Body.String()) {
				t.Fatalf("%s cross-user valid vs invalid body response mismatch:\nvalid:   %s\ninvalid: %s",
					tc.name, recValid.Body.String(), recInvalid.Body.String())
			}

			// Own-resource invalid body must return 400/422 with accurate wording.
			if hdrs["Idempotency-Key"] != "" {
				hdrs["Idempotency-Key"] = hdrs["Idempotency-Key"] + "-own"
			}
			recOwn := doReq(router, tc.method, tc.path, tokA, tc.invalidBody, hdrs)
			if recOwn.Code != http.StatusBadRequest && recOwn.Code != http.StatusUnprocessableEntity {
				t.Fatalf("%s own invalid body: expected 400/422, got %d (%s)", tc.name, recOwn.Code, recOwn.Body.String())
			}
			if tc.ownErrSub != "" && !strings.Contains(strings.ToLower(recOwn.Body.String()), strings.ToLower(tc.ownErrSub)) {
				t.Fatalf("%s own invalid body: expected substring %q in %s", tc.name, tc.ownErrSub, recOwn.Body.String())
			}
		}
	}
}

func TestCrossUser_OwnershipBeforeValidation_Memory(t *testing.T) {
	store := repository.NewMemoryStore()
	limits := service.TierLimitsConfig{VerifiedSingleTxLimitKobo: domain.NairaToKobo(5_000_000)}
	pcSvc := service.NewPayCycleServiceWithLimits(store, limits)
	apiSvc := service.NewAPIService(store, pcSvc, nil, limits, "development")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	apiSvc.SetEmailSender(nil, logger)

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

	runCrossUserOwnershipBeforeValidationSuite(
		t, router, store, signToken,
		"00000000-0000-4000-8000-000000000501",
		"00000000-0000-4000-8000-000000000502",
	)
}

func TestPG_CrossUser_OwnershipBeforeValidation(t *testing.T) {
	router, _, store, signToken := newPGTestRouter(t, "development")
	runCrossUserOwnershipBeforeValidationSuite(
		t, router, store, signToken,
		"00000000-0000-4000-8000-000000000511",
		"00000000-0000-4000-8000-000000000512",
	)
}
