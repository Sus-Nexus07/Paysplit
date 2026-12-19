package service

import (
	"context"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

// Vendor-neutral ports implemented by external payment gateway adapters.
// Appendix B: service must remain vendor-independent and never import provider packages.

type ProvisionVirtualAccountInput struct {
	UserID         string
	Email          string
	FullName       string
	Reference      string
	AccountName    string
	Currency       string
	IdentityType   string // "bvn" or "nin"
	IdentityNumber string // kept in memory only; never logged or stored
	IdempotencyKey string
}

type ProvisionedVirtualAccount struct {
	ProviderReference string
	Status            string // "pending", "active", "failed"
	BankName          string
	BankCode          string
	AccountNumber     string
	AccountName       string
	Accounts          []domain.VirtualAccountBank
	FailureReason     string
}

type SalaryAccountProvisionPort interface {
	ProvisionVirtualAccount(ctx context.Context, in ProvisionVirtualAccountInput) (ProvisionedVirtualAccount, error)
}

type ProviderCredit struct {
	ProviderReference string
	Status            string // "confirmed", "pending", "failed"
	AmountKobo        domain.Kobo
	FeeKobo           domain.Kobo
	PaidAt            time.Time
	RawPayload        []byte
}

type CreditPollingPort interface {
	ListVirtualAccountCredits(ctx context.Context, accountRef string, page, pageSize int) ([]ProviderCredit, int, error)
}

type ProviderTransferInput struct {
	TransferID     string
	Reference      string
	IdempotencyKey string
	AmountKobo     domain.Kobo
	Currency       string
	BankCode       string
	AccountNumber  string
	AccountName    string
	Narration      string
}

type ProviderTransferResult struct {
	ProviderReference string
	Status            string // "pending", "processing", "success", "failed", "reversed"
	SubStatus         string // e.g. "awaiting_authorization"
	FeeKobo           domain.Kobo
	FailureReason     string
}

type TransferExecutionPort interface {
	CreateTransfer(ctx context.Context, in ProviderTransferInput) (ProviderTransferResult, error)
	GetTransfer(ctx context.Context, reference string) (ProviderTransferResult, error)
}

type BankInfo struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	LogoURL string `json:"logo_url,omitempty"`
}

type BankDirectoryPort interface {
	ListBanks(ctx context.Context, currency string) ([]BankInfo, error)
}

type KYCVerifyInput struct {
	UserID      string
	CountryCode string
	IDType      string // "BVN" or "NIN"
	IDNumber    string // 11 digits, in-memory only
	SelfieB64   string // base64 JPEG, in-memory only
}

type KYCVerifyResult struct {
	Provider          string
	ProviderReference string
	Status            domain.KYCStatus // pending, in_review, approved, rejected
	MaskedID          string
	ReturnedFullName  string
	SelfieMatch       bool
	SelfieConfidence  float64
	LivenessPassed    bool
	FailureReason     string
}

type KYCVerifierPort interface {
	VerifyIdentity(ctx context.Context, in KYCVerifyInput) (KYCVerifyResult, error)
}

type ParsedWebhookEvent struct {
	EventID           string
	EventType         string // "virtual_account.credited", "transfer.succeeded", "transfer.failed", "transfer.reversed", etc.
	AccountRef        string
	ProviderReference string
	TransferReference string
	Status            string
	AmountKobo        domain.Kobo
	FeeKobo           domain.Kobo
	PaidAt            time.Time
	FailureReason     string
	RawPayload        []byte
}
