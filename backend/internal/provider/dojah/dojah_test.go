package dojah

import (
	"context"
	"errors"
	"testing"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

func TestAdapter_HeadersAndFlows(t *testing.T) {
	td := NewTestDoubleServer("app_test_1", "sk_test_raw_secret")
	defer td.Close()

	client, err := NewClient(Config{
		BaseURL:    td.Server.URL,
		AppID:      "app_test_1",
		PrivateKey: "sk_test_raw_secret",
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	adapter := NewAdapter(client)

	// Verify it plugs into CountryRegionRouter for NG.
	router := provider.NewCountryRegionRouter(
		map[string]provider.VerificationProvider{"NG": adapter},
		nil,
	)
	if _, err := router.SelectVerificationProvider("NG"); err != nil {
		t.Fatalf("SelectVerificationProvider(NG): %v", err)
	}

	ctx := context.Background()

	// 1. Approve BVN (sandbox value 22222222222)
	res, err := adapter.VerifyIdentity(ctx, service.KYCVerifyInput{
		UserID:      "u1",
		CountryCode: "NG",
		IDType:      "BVN",
		IDNumber:    "22222222222",
		SelfieB64:   "data:image/jpeg;base64,/9j/4AAQ",
	})
	if err != nil {
		t.Fatalf("VerifyIdentity BVN approve: %v", err)
	}
	if res.Status != domain.KYCApproved || res.MaskedID != "*******2222" || !res.LivenessPassed || !res.SelfieMatch {
		t.Fatalf("unexpected BVN approve result: %+v", res)
	}

	// 2. Approve NIN (sandbox value 70123456789)
	resNIN, err := adapter.VerifyIdentity(ctx, service.KYCVerifyInput{
		UserID:      "u1",
		CountryCode: "NG",
		IDType:      "NIN",
		IDNumber:    "70123456789",
		SelfieB64:   "/9j/4AAQ",
	})
	if err != nil || resNIN.Status != domain.KYCApproved || resNIN.MaskedID != "*******6789" {
		t.Fatalf("unexpected NIN approve result: %+v err=%v", resNIN, err)
	}

	// 3. Selfie mismatch -> rejected
	td.Mode = "selfie_mismatch"
	resMis, err := adapter.VerifyIdentity(ctx, service.KYCVerifyInput{
		UserID: "u1", CountryCode: "NG", IDType: "BVN", IDNumber: "22222222222", SelfieB64: "/9j/4AAQ",
	})
	if err != nil || resMis.Status != domain.KYCRejected {
		t.Fatalf("expected rejected on selfie mismatch, got %+v err=%v", resMis, err)
	}

	// 4. Liveness fail -> rejected
	td.Mode = "liveness_fail"
	resLive, err := adapter.VerifyIdentity(ctx, service.KYCVerifyInput{
		UserID: "u1", CountryCode: "NG", IDType: "BVN", IDNumber: "22222222222", SelfieB64: "/9j/4AAQ",
	})
	if err != nil || resLive.Status != domain.KYCRejected {
		t.Fatalf("expected rejected on liveness fail, got %+v err=%v", resLive, err)
	}

	// 5. Timeout / 503 -> ErrAmbiguousOutcome (never approved)
	td.Mode = "timeout_503"
	_, err = adapter.VerifyIdentity(ctx, service.KYCVerifyInput{
		UserID: "u1", CountryCode: "NG", IDType: "BVN", IDNumber: "22222222222", SelfieB64: "/9j/4AAQ",
	})
	if !errors.Is(err, domain.ErrAmbiguousOutcome) {
		t.Fatalf("expected ErrAmbiguousOutcome on 503, got %v", err)
	}
}
