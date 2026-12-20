package domain

import "time"

type UserRole string

const (
	RoleUser  UserRole = "user"
	RoleAdmin UserRole = "admin"
)

// KYCStatus follows Appendix B normalized verification statuses plus legacy aliases.
type KYCStatus string

const (
	KYCUnverified KYCStatus = "unverified"
	KYCPending    KYCStatus = "pending"
	KYCInReview   KYCStatus = "in_review"
	KYCApproved   KYCStatus = "approved"
	KYCVerified   KYCStatus = "verified" // legacy alias for approved
	KYCRejected   KYCStatus = "rejected"
	KYCFailed     KYCStatus = "failed"
)

// IsApproved reports whether KYC verification is complete and approved for financial execution.
func (s KYCStatus) IsApproved() bool {
	return s == KYCApproved || s == KYCVerified
}

// DisplayStatus maps normalized KYCStatus to the PRD UI display labels.
func (s KYCStatus) DisplayStatus() string {
	switch s {
	case KYCApproved, KYCVerified:
		return "Approved"
	case KYCPending:
		return "In progress"
	case KYCInReview:
		return "Pending review"
	case KYCRejected:
		return "Action required"
	case KYCFailed:
		return "Rejected"
	default:
		return "Not started"
	}
}

type KYCVerification struct {
	ID                string
	UserID            string
	Provider          string
	VerificationType  string // "nin", "bvn", "liveness"
	Status            KYCStatus
	ProviderReference string
	MaskedIDNumber    string
	FailureReason     string
	Metadata          map[string]any
	VerifiedAt        *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type WalletType string

const (
	WalletMain    WalletType = "main"
	WalletSavings WalletType = "savings"
)

type BeneficiaryStatus string

const (
	BeneficiaryActive   BeneficiaryStatus = "active"
	BeneficiaryInactive BeneficiaryStatus = "inactive"
	BeneficiaryArchived BeneficiaryStatus = "archived"
)

type TargetType string

const (
	TargetSavings     TargetType = "savings"
	TargetBeneficiary TargetType = "beneficiary"
)

type AllocationType string

const (
	AllocationFixed      AllocationType = "fixed"
	AllocationPercentage AllocationType = "percentage"
)

type RuleStatus string

const (
	RuleStatusDraft  RuleStatus = "draft"
	RuleStatusActive RuleStatus = "active"
	RuleStatusPaused RuleStatus = "paused"
)

type TriggerType string

const (
	TriggerAutomatic TriggerType = "automatic"
	TriggerManual    TriggerType = "manual"
	TriggerAdminTest TriggerType = "admin_test"
)

type PayCycleStatus string

const (
	PayCyclePending            PayCycleStatus = "pending"
	PayCycleProcessing         PayCycleStatus = "processing"
	PayCycleSuccessful         PayCycleStatus = "successful"
	PayCyclePartiallyCompleted PayCycleStatus = "partially_completed"
	PayCycleCompleted          PayCycleStatus = "completed"
	PayCyclePartialFailure     PayCycleStatus = "partial_failure"
	PayCycleFailed             PayCycleStatus = "failed"
)

// TransferStatus follows Appendix B normalized transfer statuses.
type TransferStatus string

const (
	TransferPending    TransferStatus = "pending"
	TransferProcessing TransferStatus = "processing"
	TransferRetrying   TransferStatus = "retrying"
	TransferSuccess    TransferStatus = "success"
	TransferFailed     TransferStatus = "failed"
	TransferReversed   TransferStatus = "reversed"
)

type Profile struct {
	ID                string
	Email             string
	FullName          string
	Phone             string
	Role              UserRole
	Country           string
	ExpectedSalaryDay *int
	KYCStatus         KYCStatus
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type Wallet struct {
	ID               string     `json:"id"`
	UserID           string     `json:"user_id"`
	WalletType       WalletType `json:"wallet_type"`
	Name             string     `json:"name"`
	Category         string     `json:"category"`
	TargetAmountKobo *Kobo      `json:"target_amount_kobo"`
	Description      string     `json:"description"`
	Currency         string     `json:"currency"`
	AvailableKobo    Kobo       `json:"available_kobo"`
	ReservedKobo     Kobo       `json:"reserved_kobo"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type Beneficiary struct {
	ID            string            `json:"id"`
	UserID        string            `json:"user_id"`
	Name          string            `json:"name"`
	Category      string            `json:"category"`
	BankName      string            `json:"bank_name"`
	BankCode      string            `json:"bank_code"`
	AccountNumber string            `json:"account_number"`
	AccountName   string            `json:"account_name"`
	NameVerified  bool              `json:"name_verified"`
	Narration     string            `json:"narration"`
	Status        BeneficiaryStatus `json:"status"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

type SplitRule struct {
	ID              string         `json:"id"`
	UserID          string         `json:"user_id"`
	Name            string         `json:"name"`
	TargetType      TargetType     `json:"target_type"`
	WalletID        string         `json:"wallet_id"`
	BeneficiaryID   string         `json:"beneficiary_id"`
	AllocationType  AllocationType `json:"allocation_type"`
	FixedAmountKobo Kobo           `json:"fixed_amount_kobo"`
	PercentageBps   BasisPoints    `json:"percentage_bps"`
	Priority        int            `json:"priority"`
	Status          RuleStatus     `json:"status"`
	IsActive        bool           `json:"is_active"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

func (r SplitRule) IsRuleActive() bool {
	if r.Status != "" {
		return r.Status == RuleStatusActive
	}
	return r.IsActive
}

type IncomingPayment struct {
	ID                  string
	UserID              string
	CollectionAccountID string
	Provider            string
	ProviderReference   string
	AmountKobo          Kobo
	FeeKobo             Kobo
	AllocatedKobo       Kobo
	Currency            string
	Status              string
	ConfirmedAt         *time.Time
	CreatedAt           time.Time
}

type PayCycle struct {
	ID                string
	UserID            string
	IncomingPaymentID string
	IdempotencyKey    string
	TriggerType       TriggerType
	Status            PayCycleStatus
	TotalAmountKobo   Kobo
	AllocatedKobo     Kobo
	UnallocatedKobo   Kobo
	CreatedAt         time.Time
	CompletedAt       *time.Time
}

type Transfer struct {
	ID                string
	UserID            string
	PayCycleID        string
	BeneficiaryID     string
	SplitRuleID       string
	AmountKobo        Kobo
	IdempotencyKey    string
	Provider          string
	ProviderReference string
	FeeKobo           Kobo
	AttemptCount      int
	NextRetryAt       *time.Time
	Status            TransferStatus
	SubStatus         string
	FailureReason     string
	InitiatedAt       *time.Time
	CompletedAt       *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type Notification struct {
	ID          string
	UserID      string
	Type        string
	Title       string
	Message     string
	Channel     string
	IsRead      bool
	EmailSent   bool
	EmailStatus string
	DedupeKey   string
	CreatedAt   time.Time
}

type EmailJob struct {
	ID             string
	NotificationID string
	UserID         string
	DedupeKey      string
	ToEmail        string
	ToName         string
	Subject        string
	TextBody       string
	HTMLBody       string
	Status         string // pending, processing, sent, failed
	Attempts       int
	MaxAttempts    int
	NextAttemptAt  time.Time
	LastError      string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type AuditLog struct {
	ID           string
	UserID       string
	ActorType    string
	Action       string
	ResourceType string
	ResourceID   string
	Metadata     map[string]any
	IPAddress    string
	CreatedAt    time.Time
}

type VirtualAccountBank struct {
	BankCode      string `json:"bank_code"`
	BankName      string `json:"bank_name"`
	AccountNumber string `json:"account_number"`
	AccountName   string `json:"account_name"`
}

type CollectionAccount struct {
	ID                string               `json:"id"`
	UserID            string               `json:"user_id"`
	Provider          string               `json:"provider"`
	AccountNumber     string               `json:"account_number"`
	BankName          string               `json:"bank_name"`
	BankCode          string               `json:"bank_code"`
	AccountName       string               `json:"account_name"`
	ProviderReference string               `json:"provider_reference"`
	Status            string               `json:"status"`
	Accounts          []VirtualAccountBank `json:"accounts"`
	CreatedAt         time.Time            `json:"created_at"`
	UpdatedAt         time.Time            `json:"updated_at"`
}

type PayCycleAllocation struct {
	ID             string
	PayCycleID     string
	UserID         string
	SplitRuleID    string
	RuleName       string
	TargetType     TargetType
	WalletID       string
	BeneficiaryID  string
	AllocationType AllocationType
	RequestedKobo  Kobo
	ActualKobo     Kobo
	Priority       int
	Status         string
	SkipReason     string
	TransferID     string
	CreatedAt      time.Time
}

type NotificationPreferences struct {
	UserID                   string
	EmailEnabled             bool
	SalaryReceivedEmail      bool
	DisbursementReceiptEmail bool
	FailedTransferEmail      bool
	MonthlySummaryEmail      bool
	InAppEnabled             bool
	UpdatedAt                time.Time
}

type TransactionRecord struct {
	ID            string    `json:"id"`
	UserID        string    `json:"user_id"`
	PayCycleID    string    `json:"pay_cycle_id,omitempty"`
	Reference     string    `json:"reference"`
	Description   string    `json:"description"`
	Type          string    `json:"type"`
	Status        string    `json:"status"`
	Source        string    `json:"source,omitempty"`
	IsSimulated   bool      `json:"is_simulated,omitempty"`
	AmountKobo    Kobo      `json:"amount_kobo"`
	Currency      string    `json:"currency"`
	WalletID      string    `json:"wallet_id,omitempty"`
	BeneficiaryID string    `json:"beneficiary_id,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type AdminUserSummary struct {
	ID               string
	Email            string
	FullName         string
	Role             UserRole
	Country          string
	KYCStatus        KYCStatus
	HasSalaryAccount bool
	EligibleForPayIn bool
	CreatedAt        time.Time
}

type AdminPlatformStats struct {
	TotalUsers               int
	VerifiedUsers            int
	UnverifiedUsers          int
	TotalConfirmedSalaryKobo Kobo
}

// PayCyclePayment links a pay_cycle (automatic or multi-payment manual Run Now)
// to each originating incoming_payment and the amount evaluated from it.
type PayCyclePayment struct {
	ID                string
	PayCycleID        string
	IncomingPaymentID string
	UserID            string
	AmountKobo        Kobo
	CreatedAt         time.Time
}

// IdempotencyRecord stores a persisted HTTP idempotency response keyed by
// (UserID, Endpoint, Key) with a SHA-256 hash of the request payload.
type IdempotencyRecord struct {
	ID           string
	UserID       string
	Endpoint     string
	Key          string
	RequestHash  string
	StatusCode   int
	ResponseBody []byte
	CreatedAt    time.Time
}

// ReconciliationFinding describes a mismatch between ledger-derived balances and stored wallet projections.
type ReconciliationFinding struct {
	UserID         string `json:"user_id"`
	WalletID       string `json:"wallet_id,omitempty"`
	TransferID     string `json:"transfer_id,omitempty"`
	WalletType     string `json:"wallet_type"`
	Field          string `json:"field"`
	LedgerKobo     Kobo   `json:"ledger_kobo"`
	ProjectedKobo  Kobo   `json:"projected_kobo"`
	DifferenceKobo Kobo   `json:"difference_kobo"`
	Note           string `json:"note,omitempty"`
}

// ReconciliationReport summarizes a full ledger-to-projection reconciliation pass.
type ReconciliationReport struct {
	CheckedUsers           int                     `json:"checked_users"`
	CheckedWallets         int                     `json:"checked_wallets"`
	UnbalancedTxCount      int                     `json:"unbalanced_transactions"`
	MismatchCount          int                     `json:"mismatch_count"`
	TotalProviderFeesKobo  Kobo                    `json:"total_provider_fees_kobo"`
	LedgerProviderFeesKobo Kobo                    `json:"ledger_provider_fees_kobo"`
	PollingIntervalSeconds int                     `json:"polling_interval_seconds"`
	LastSuccessfulSweepAt  *time.Time              `json:"last_successful_sweep_at,omitempty"`
	Findings               []ReconciliationFinding `json:"findings"`
}

type WebhookEvent struct {
	ID             string
	Provider       string
	EventID        string
	EventType      string
	SignatureValid bool
	Payload        []byte
	Status         string // received, processed, ignored, failed
	ErrorMessage   string
	ProcessedAt    *time.Time
	CreatedAt      time.Time
}

type TransferAttempt struct {
	ID                string
	TransferID        string
	UserID            string
	AttemptNumber     int
	Status            string
	ProviderReference string
	FeeKobo           Kobo
	ErrorCode         string
	ErrorMessage      string
	CreatedAt         time.Time
}

type SweepRun struct {
	ID                 string
	Status             string // running, succeeded, failed
	EventsProcessed    int
	TransfersSubmitted int
	TransfersPolled    int
	CreditsPolled      int
	MismatchCount      int
	ErrorMessage       string
	StartedAt          time.Time
	CompletedAt        *time.Time
}
