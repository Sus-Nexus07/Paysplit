package domain

import "time"

type KYCStatus string

const (
	KYCUnverified KYCStatus = "unverified"
	KYCPending    KYCStatus = "pending"
	KYCVerified   KYCStatus = "verified"
	KYCRejected   KYCStatus = "rejected"
	KYCFailed     KYCStatus = "failed"
)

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

type PayCycleStatus string

const (
	PayCyclePending        PayCycleStatus = "pending"
	PayCycleProcessing     PayCycleStatus = "processing"
	PayCycleCompleted      PayCycleStatus = "completed"
	PayCyclePartialFailure PayCycleStatus = "partial_failure"
	PayCycleFailed         PayCycleStatus = "failed"
)

type TransferStatus string

const (
	TransferPending    TransferStatus = "pending"
	TransferProcessing TransferStatus = "processing"
	TransferSuccess    TransferStatus = "success"
	TransferFailed     TransferStatus = "failed"
	TransferReversed   TransferStatus = "reversed"
)

type Profile struct {
	ID        string
	Email     string
	FullName  string
	Phone     string
	KYCStatus KYCStatus
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Wallet struct {
	ID            string
	UserID        string
	WalletType    WalletType
	Currency      string
	AvailableKobo Kobo
	ReservedKobo  Kobo
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Beneficiary struct {
	ID            string
	UserID        string
	Name          string
	BankName      string
	BankCode      string
	AccountNumber string
	Status        BeneficiaryStatus
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type SplitRule struct {
	ID              string
	UserID          string
	Name            string
	TargetType      TargetType
	BeneficiaryID   string
	AllocationType  AllocationType
	FixedAmountKobo Kobo
	PercentageBps   BasisPoints
	Priority        int
	IsActive        bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type IncomingPayment struct {
	ID                  string
	UserID              string
	CollectionAccountID string
	Provider            string
	ProviderReference   string
	AmountKobo          Kobo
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
	Status            TransferStatus
	FailureReason     string
	InitiatedAt       *time.Time
	CompletedAt       *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type Notification struct {
	ID        string
	UserID    string
	Type      string
	Title     string
	Message   string
	Channel   string
	IsRead    bool
	EmailSent bool
	CreatedAt time.Time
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
