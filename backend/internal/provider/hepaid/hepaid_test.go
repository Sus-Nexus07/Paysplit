package hepaid

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestWebhookSignature_Vectors(t *testing.T) {
	const secret = "whsec_test_secret_123456"
	raw := []byte(`{"id":"evt_1","type":"virtual_account.credited","data":{"transaction":{"id":"tx_1"}}}`)
	now := time.Unix(1762011100, 0).UTC()

	// 1. Valid signature within 5-minute tolerance.
	validHeader := SignWebhookPayload(raw, secret, now.Add(-2*time.Minute).Unix())
	if err := verifyWebhookSignatureAt(raw, validHeader, secret, DefaultWebhookTolerance, now); err != nil {
		t.Fatalf("expected valid signature to pass, got %v", err)
	}

	// 2. Wrong secret.
	if err := verifyWebhookSignatureAt(raw, validHeader, "whsec_wrong_secret", DefaultWebhookTolerance, now); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature for wrong secret, got %v", err)
	}

	// 3. Tampered body.
	tampered := []byte(`{"id":"evt_1","type":"virtual_account.credited","data":{"transaction":{"id":"tx_999"}}}`)
	if err := verifyWebhookSignatureAt(tampered, validHeader, secret, DefaultWebhookTolerance, now); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature for tampered body, got %v", err)
	}

	// 4. Stale timestamp (> 5 minutes old).
	staleHeader := SignWebhookPayload(raw, secret, now.Add(-6*time.Minute).Unix())
	if err := verifyWebhookSignatureAt(raw, staleHeader, secret, DefaultWebhookTolerance, now); !errors.Is(err, ErrStaleSignature) {
		t.Fatalf("expected ErrStaleSignature for stale timestamp, got %v", err)
	}
}

func TestClient_WithTestDouble(t *testing.T) {
	td := NewTestDoubleServer()
	defer td.Close()

	client, err := NewClient(Config{
		BaseURL:   td.Server.URL + "/v1",
		SecretKey: "hp_test_sk_dummy",
		Timeout:   2 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	ctx := context.Background()

	// ListBanks should cache for 24h.
	banks1, err := client.ListBanks(ctx, "NGN")
	if err != nil || len(banks1) != 2 {
		t.Fatalf("ListBanks 1 failed: %v %+v", err, banks1)
	}
	_, err = client.ListBanks(ctx, "NGN")
	if err != nil {
		t.Fatalf("ListBanks 2 failed: %v", err)
	}
	if td.BanksCalls != 1 {
		t.Fatalf("expected ListBanks cache hit (1 HTTP call), got %d", td.BanksCalls)
	}

	// ResolveBankAccount.
	res, err := client.ResolveBankAccount(ctx, "NGN", "058", "0123456789")
	if err != nil || res.AccountName != "CHUKWU EMEKA JOHN" {
		t.Fatalf("ResolveBankAccount failed: %v %+v", err, res)
	}

	// CreateVirtualAccount -> Active.
	va, err := client.CreateVirtualAccount(ctx, CreateVirtualAccountInput{
		Reference:      "va_usr_1",
		Customer:       CustomerInput{Email: "ada@example.com", Name: "Ada Obi", ExternalID: "usr_1"},
		AccountName:    "PaySplit - Ada Obi",
		Currency:       "NGN",
		Identity:       IdentityInput{Type: "Bvn", Number: "22222222222"},
		IdempotencyKey: "va_usr_1",
	})
	if err != nil || va.Status != "Active" || len(va.Accounts) == 0 {
		t.Fatalf("CreateVirtualAccount failed: %v %+v", err, va)
	}

	// Ambiguous 5xx on transfer must return ErrAmbiguousOutcome.
	td.ForceTransferHook = func(_ CreateTransferInput, _ int) (int, any) {
		return http.StatusBadGateway, map[string]any{
			"success": false,
			"data":    nil,
			"error":   map[string]any{"code": "gateway_unavailable", "message": "gateway timeout"},
		}
	}
	_, err = client.CreateTransfer(ctx, CreateTransferInput{
		Reference:      "tr_1",
		Amount:         100000,
		Currency:       "NGN",
		Recipient:      TransferRecipient{BankCode: "058", AccountNumber: "0123456789", AccountName: "CHUKWU EMEKA JOHN"},
		IdempotencyKey: "tr_1",
	})
	if !errors.Is(err, ErrAmbiguousOutcome) {
		t.Fatalf("expected ErrAmbiguousOutcome on 502, got %v", err)
	}
}
