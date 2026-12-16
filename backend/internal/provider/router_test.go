package provider_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/provider"
)

type stubNGVerification struct{}

func (stubNGVerification) StartKYC(context.Context, provider.StartKYCRequest) (provider.VerificationResult, error) {
	return provider.VerificationResult{Status: provider.VerificationPending}, nil
}
func (stubNGVerification) GetStatus(context.Context, string) (provider.VerificationResult, error) {
	return provider.VerificationResult{Status: provider.VerificationApproved}, nil
}
func (stubNGVerification) HandleWebhook(map[string]string, []byte) (provider.WebhookEvent, error) {
	return provider.WebhookEvent{}, nil
}

type stubNGPayment struct{}

func (stubNGPayment) ProvisionCollectionAccount(context.Context, provider.ProvisionAccountRequest) (provider.ProvisionedAccount, error) {
	return provider.ProvisionedAccount{}, nil
}
func (stubNGPayment) PayIn(context.Context, provider.PayInRequest) (provider.PayInResponse, error) {
	return provider.PayInResponse{Status: provider.TransferPending}, nil
}
func (stubNGPayment) Transfer(context.Context, provider.TransferRequest) (provider.TransferResponse, error) {
	return provider.TransferResponse{Status: provider.TransferRetrying}, nil
}
func (stubNGPayment) GetTransferStatus(context.Context, string) (provider.TransferResponse, error) {
	return provider.TransferResponse{Status: provider.TransferSuccess}, nil
}
func (stubNGPayment) HandleWebhook(map[string]string, []byte) (provider.WebhookEvent, error) {
	return provider.WebhookEvent{}, nil
}

func TestCountryRegionRouter_NigeriaAndUnsupported(t *testing.T) {
	router := provider.NewCountryRegionRouter(
		map[string]provider.VerificationProvider{"NG": stubNGVerification{}},
		map[string]provider.PaymentProvider{"NG": stubNGPayment{}},
	)

	if _, err := router.SelectVerificationProvider("ng"); err != nil {
		t.Fatalf("expected NG verification adapter, got %v", err)
	}
	if _, err := router.SelectPaymentProvider("NG"); err != nil {
		t.Fatalf("expected NG payment adapter, got %v", err)
	}
	if _, err := router.SelectVerificationProvider("XX"); !errors.Is(err, provider.ErrUnsupportedRegion) {
		t.Fatalf("expected ErrUnsupportedRegion, got %v", err)
	}
	if _, err := router.SelectPaymentProvider("XX"); !errors.Is(err, provider.ErrUnsupportedRegion) {
		t.Fatalf("expected ErrUnsupportedRegion, got %v", err)
	}
}
