package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

var (
	// ErrProviderNotConfigured indicates credentials or base URL for a real sandbox are missing.
	ErrProviderNotConfigured = errors.New("provider not configured")
	// ErrUnsupportedFeature indicates the sandbox provider does not support the requested capability.
	ErrUnsupportedFeature = errors.New("feature unsupported by provider")
	// ErrUnsupportedRegion indicates no provider adapter is registered for the requested country/region.
	ErrUnsupportedRegion = errors.New("unsupported region")
)

// VerificationStatus is the normalized Appendix B verification status set.
type VerificationStatus string

const (
	VerificationPending  VerificationStatus = "pending"
	VerificationInReview VerificationStatus = "in_review"
	VerificationApproved VerificationStatus = "approved"
	VerificationRejected VerificationStatus = "rejected"
)

// TransferStatus is the normalized Appendix B transfer status set.
type TransferStatus string

const (
	TransferPending  TransferStatus = "pending"
	TransferSuccess  TransferStatus = "success"
	TransferFailed   TransferStatus = "failed"
	TransferRetrying TransferStatus = "retrying"
)

type StartKYCRequest struct {
	UserID      string
	CountryCode string
	Method      string // e.g., "nin", "bvn", "liveness"
	IDNumber    string // never logged
	ImageBase64 string // for liveness check where supported
}

type VerificationResult struct {
	ProviderReference string
	Status            VerificationStatus
	MaskedID          string
	FailureReason     string
	RawMetadata       map[string]any
}

type WebhookEvent struct {
	EventID           string
	EventType         string
	ProviderReference string
	Status            string
	AmountKobo        domain.Kobo
	FailureReason     string
}

// VerificationProvider is the Appendix B verification port.
type VerificationProvider interface {
	StartKYC(ctx context.Context, req StartKYCRequest) (VerificationResult, error)
	GetStatus(ctx context.Context, providerReference string) (VerificationResult, error)
	HandleWebhook(headers map[string]string, rawBody []byte) (WebhookEvent, error)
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

type PayInRequest struct {
	UserID            string
	CollectionAccount string
	AmountKobo        domain.Kobo
	Currency          string
	IdempotencyKey    string
}

type PayInResponse struct {
	ProviderReference string
	Status            TransferStatus
	FailureReason     string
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
	Status            TransferStatus
	FailureReason     string
}

// PaymentProvider is the Appendix B payments port.
type PaymentProvider interface {
	ProvisionCollectionAccount(ctx context.Context, req ProvisionAccountRequest) (ProvisionedAccount, error)
	PayIn(ctx context.Context, req PayInRequest) (PayInResponse, error)
	Transfer(ctx context.Context, req TransferRequest) (TransferResponse, error)
	GetTransferStatus(ctx context.Context, providerReference string) (TransferResponse, error)
	HandleWebhook(headers map[string]string, rawBody []byte) (WebhookEvent, error)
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

// RegionRouter selects the regional VerificationProvider and PaymentProvider by country code.
type RegionRouter interface {
	SelectVerificationProvider(countryCode string) (VerificationProvider, error)
	SelectPaymentProvider(countryCode string) (PaymentProvider, error)
}

// CountryRegionRouter maps ISO 3166-1 alpha-2 country codes (e.g. "NG") to provider adapters.
type CountryRegionRouter struct {
	verification map[string]VerificationProvider
	payments     map[string]PaymentProvider
}

func NewCountryRegionRouter(
	verification map[string]VerificationProvider,
	payments map[string]PaymentProvider,
) *CountryRegionRouter {
	v := make(map[string]VerificationProvider)
	for k, adapter := range verification {
		if adapter != nil {
			v[strings.ToUpper(strings.TrimSpace(k))] = adapter
		}
	}
	p := make(map[string]PaymentProvider)
	for k, adapter := range payments {
		if adapter != nil {
			p[strings.ToUpper(strings.TrimSpace(k))] = adapter
		}
	}
	// Ensure Nigeria ("NG") is explicitly registered when adapters are provided.
	return &CountryRegionRouter{
		verification: v,
		payments:     p,
	}
}

func (r *CountryRegionRouter) SelectVerificationProvider(countryCode string) (VerificationProvider, error) {
	code := strings.ToUpper(strings.TrimSpace(countryCode))
	adapter, ok := r.verification[code]
	if !ok {
		return nil, fmt.Errorf("%w: no verification provider registered for %q", ErrUnsupportedRegion, code)
	}
	return adapter, nil
}

func (r *CountryRegionRouter) SelectPaymentProvider(countryCode string) (PaymentProvider, error) {
	code := strings.ToUpper(strings.TrimSpace(countryCode))
	adapter, ok := r.payments[code]
	if !ok {
		return nil, fmt.Errorf("%w: no payment provider registered for %q", ErrUnsupportedRegion, code)
	}
	return adapter, nil
}
