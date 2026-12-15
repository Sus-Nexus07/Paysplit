package provider

import (
	"context"
	"errors"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

var (
	// ErrProviderNotConfigured indicates credentials or base URL for a real sandbox are missing.
	ErrProviderNotConfigured = errors.New("provider not configured")
	// ErrUnsupportedFeature indicates the sandbox provider does not support the requested capability.
	ErrUnsupportedFeature = errors.New("feature unsupported by provider")
)

type KYCNINRequest struct {
	UserID string
	NIN    string
}

type KYCBVNRequest struct {
	UserID string
	BVN    string
}

type KYCVerificationResult struct {
	ProviderReference string
	Verified          bool
	MaskedID          string
	FailureReason     string
	RawMetadata       map[string]any
}

// KYCProvider defines identity verification operations (e.g. Dojah sandbox).
type KYCProvider interface {
	VerifyNIN(ctx context.Context, req KYCNINRequest) (KYCVerificationResult, error)
	VerifyBVN(ctx context.Context, req KYCBVNRequest) (KYCVerificationResult, error)
	VerifyLiveness(ctx context.Context, userID string, imageBase64 string) (KYCVerificationResult, error)
}

type ProvisionAccountRequest struct {
	UserID      string
	Email       string
	AccountName string
}

type ProvisionedAccount struct {
	ProviderReference string
	AccountNumber     string
	BankName          string
	BankCode          string
	AccountName       string
}

type TransferRequest struct {
	IdempotencyKey  string
	AmountKobo      domain.Kobo
	Currency        string
	AccountNumber   string
	BankCode        string
	BeneficiaryName string
	Narration       string
}

type TransferResponse struct {
	ProviderReference string
	Status            domain.TransferStatus
	FailureReason     string
}

// PaymentProvider defines collection account and disbursement operations (e.g. HePaid sandbox).
type PaymentProvider interface {
	ProvisionCollectionAccount(ctx context.Context, req ProvisionAccountRequest) (ProvisionedAccount, error)
	InitiateTransfer(ctx context.Context, req TransferRequest) (TransferResponse, error)
	GetTransferStatus(ctx context.Context, providerReference string) (TransferResponse, error)
	VerifyWebhookSignature(headers map[string]string, rawBody []byte) bool
}

type EmailMessage struct {
	ToEmail string
	ToName  string
	Subject string
	Text    string
	HTML    string
}

// EmailNotifier defines transactional email delivery (e.g. ZeptoMail SMTP).
type EmailNotifier interface {
	SendEmail(ctx context.Context, msg EmailMessage) error
}
