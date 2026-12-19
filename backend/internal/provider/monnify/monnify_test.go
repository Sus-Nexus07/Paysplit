package monnify

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/service"
)

func TestClientAuthRefreshAndPorts(t *testing.T) {
	td := NewTestDoubleServer("mk_test_key", "mk_test_secret")
	defer td.Close()

	client, err := NewClient(Config{
		BaseURL:       td.Server.URL,
		APIKey:        "mk_test_key",
		SecretKey:     "mk_test_secret",
		ContractCode:  "1234567890",
		SourceAccount: "9999999999",
		Env:           EnvSandbox,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	adapter := NewServiceAdapter(client)

	ctx := context.Background()
	banks, err := adapter.ListBanks(ctx, "NGN")
	if err != nil || len(banks) != 3 {
		t.Fatalf("ListBanks failed: len=%d err=%v", len(banks), err)
	}

	// Force 401 on next request -> client must refresh token once and succeed.
	td.mu.Lock()
	td.ExpireNextToken = true
	td.mu.Unlock()

	acctName, err := adapter.LookupAccountName(ctx, "NG", "058", "0123456789")
	if err != nil || acctName != "Funke Adebayo" {
		t.Fatalf("LookupAccountName after 401 refresh: name=%q err=%v", acctName, err)
	}
	if td.AuthCalls != 2 {
		t.Fatalf("expected 2 auth calls after 401 refresh, got %d", td.AuthCalls)
	}

	// Provision reserved account with multiple banks returned.
	va, err := adapter.ProvisionVirtualAccount(ctx, service.ProvisionVirtualAccountInput{
		UserID:         "user-1",
		Email:          "ada@example.com",
		FullName:       "Ada Obi",
		Reference:      "ps-va-user-1",
		AccountName:    "Ada Obi",
		Currency:       "NGN",
		IdentityType:   "bvn",
		IdentityNumber: "22234918239",
	})
	if err != nil {
		t.Fatalf("ProvisionVirtualAccount: %v", err)
	}
	if va.Status != "active" || len(va.Accounts) != 2 {
		t.Fatalf("unexpected provisioned virtual account: %+v", va)
	}
}

func TestTransferStatusesAndAmbiguousOutcomes(t *testing.T) {
	td := NewTestDoubleServer("mk_test_key", "mk_test_secret")
	defer td.Close()

	client, err := NewClient(Config{
		BaseURL:       td.Server.URL,
		APIKey:        "mk_test_key",
		SecretKey:     "mk_test_secret",
		ContractCode:  "1234567890",
		SourceAccount: "9999999999",
		Env:           EnvSandbox,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	adapter := NewServiceAdapter(client)
	ctx := context.Background()

	// 1. D07 duplicate returns ErrAmbiguousOutcome so orchestrator queries GetTransfer first.
	td.mu.Lock()
	td.TransferMode = "duplicate_d07"
	td.mu.Unlock()
	_, err = adapter.CreateTransfer(ctx, service.ProviderTransferInput{
		TransferID:    "tr-d07",
		Reference:     "tr-d07",
		AmountKobo:    500000,
		Currency:      "NGN",
		BankCode:      "058",
		AccountNumber: "0123456789",
		AccountName:   "Funke Adebayo",
		Narration:     "Salary split",
	})
	if !errors.Is(err, domain.ErrAmbiguousOutcome) {
		t.Fatalf("expected ErrAmbiguousOutcome on D07, got %v", err)
	}
	polled, err := adapter.GetTransfer(ctx, "tr-d07")
	if err != nil || polled.Status != "success" || polled.FeeKobo != 1075 {
		t.Fatalf("GetTransfer after D07: res=%+v err=%v", polled, err)
	}

	// 2. PENDING_AUTHORIZATION & OTP_EMAIL_DISPATCH_FAILED map to pending + awaiting_authorization.
	for _, mode := range []string{"pending_auth", "otp_dispatch_failed"} {
		td.mu.Lock()
		td.TransferMode = mode
		td.mu.Unlock()
		res, err := adapter.CreateTransfer(ctx, service.ProviderTransferInput{
			TransferID:    "tr-" + mode,
			Reference:     "tr-" + mode,
			AmountKobo:    100000,
			Currency:      "NGN",
			BankCode:      "058",
			AccountNumber: "0123456789",
			Narration:     "OTP test",
		})
		if err != nil {
			t.Fatalf("CreateTransfer (%s): %v", mode, err)
		}
		if res.Status != "pending" || res.SubStatus != "awaiting_authorization" {
			t.Fatalf("mode=%s: got status=%q sub=%q, want pending/awaiting_authorization", mode, res.Status, res.SubStatus)
		}
	}
}

func TestWebhookSignatureAndParsing(t *testing.T) {
	secret := "91MUDL9N6U3BQRXBQ2PJ9M0PW4J22M1Y"
	payload := []byte(`{"eventType":"SUCCESSFUL_TRANSACTION","eventData":{"product":{"reference":"ps-va-1","type":"RESERVED_ACCOUNT"},"transactionReference":"MNFY|TX|1","paymentReference":"PAY|1","amountPaid":10000.00,"settlementAmount":9825.00,"fee":175.00,"paymentStatus":"PAID","paidOn":"2026-12-19T10:00:00.000+0000"}}`)

	sig := ComputeWebhookSignature(payload, secret)
	if err := VerifyWebhookSignature(payload, sig, secret); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	if err := VerifyWebhookSignature(payload, "deadbeef", secret); err == nil {
		t.Fatal("expected invalid signature to fail")
	}
	if err := VerifyWebhookSignature([]byte(`{"tampered":true}`), sig, secret); err == nil {
		t.Fatal("expected tampered body to fail")
	}

	ev, err := ParseServiceWebhookEvent(payload)
	if err != nil {
		t.Fatalf("ParseServiceWebhookEvent: %v", err)
	}
	if ev.EventType != "virtual_account.credited" || ev.AmountKobo != 1000000 || ev.FeeKobo != 17500 || ev.AccountRef != "ps-va-1" {
		t.Fatalf("unexpected parsed event: %+v", ev)
	}

	// Unknown event type should succeed and map to "unknown".
	unk, err := ParseServiceWebhookEvent([]byte(`{"eventType":"SOMETHING_NEW","eventData":{}}`))
	if err != nil || unk.EventType != "unknown" {
		t.Fatalf("expected unknown event, got %+v err=%v", unk, err)
	}
	_ = json.Number("0")
}
