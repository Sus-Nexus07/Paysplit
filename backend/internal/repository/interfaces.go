package repository

import (
	"context"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

type TransactionFilter struct {
	Type          string
	Status        string
	WalletID      string
	BeneficiaryID string
	From          *time.Time
	To            *time.Time
	Search        string
	Limit         int
	Offset        int
}

type AdminUserFilter struct {
	Search    string
	KYCStatus string
	Limit     int
	Offset    int
}

type AdminSalaryFilter struct {
	UserID   string
	Provider string
	Status   string
	From     *time.Time
	To       *time.Time
	Limit    int
	Offset   int
}

// TxStore defines atomic operations executed within a single database transaction.
type TxStore interface {
	GetProfile(ctx context.Context, userID string) (domain.Profile, error)
	GetOrCreateProfile(ctx context.Context, userID, email string) (domain.Profile, error)
	UpdateProfileSettings(ctx context.Context, userID, country, phone string, expectedSalaryDay *int) (domain.Profile, error)
	UpdateProfileKYCStatus(ctx context.Context, userID string, status domain.KYCStatus) error

	// KYC Verifications
	CreateKYCVerification(ctx context.Context, v domain.KYCVerification) (domain.KYCVerification, error)
	UpdateKYCVerification(ctx context.Context, v domain.KYCVerification) error
	CountKYCVerifications(ctx context.Context, userID string) (int, error)
	GetLatestKYCVerification(ctx context.Context, userID string) (domain.KYCVerification, error)
	GetKYCVerificationByID(ctx context.Context, id string) (domain.KYCVerification, error)
	ListPendingKYCVerifications(ctx context.Context, limit, offset int) ([]domain.KYCVerification, int, error)
	GetUserRole(ctx context.Context, userID string) (domain.UserRole, error)
	GetCollectionAccount(ctx context.Context, userID string) (domain.CollectionAccount, error)
	UpsertCollectionAccount(ctx context.Context, ca domain.CollectionAccount) (domain.CollectionAccount, error)
	GetCollectionAccountByProviderRef(ctx context.Context, provider, providerRef string) (domain.CollectionAccount, error)
	ListActiveCollectionAccounts(ctx context.Context, provider string, limit, offset int) ([]domain.CollectionAccount, error)

	GetOrCreateMainWallet(ctx context.Context, userID string) (domain.Wallet, error)
	GetWalletByID(ctx context.Context, userID, walletID string) (domain.Wallet, error)
	CreateWallet(ctx context.Context, w domain.Wallet) (domain.Wallet, error)
	ListWallets(ctx context.Context, userID string) ([]domain.Wallet, error)
	UpdateWalletDetails(ctx context.Context, w domain.Wallet) (domain.Wallet, error)
	UpdateWalletBalances(ctx context.Context, wallet domain.Wallet) error
	DeleteWallet(ctx context.Context, userID, walletID string) error

	CreateBeneficiary(ctx context.Context, b domain.Beneficiary) (domain.Beneficiary, error)
	ListBeneficiaries(ctx context.Context, userID string) ([]domain.Beneficiary, error)
	GetBeneficiaryByID(ctx context.Context, userID, beneficiaryID string) (domain.Beneficiary, error)
	UpdateBeneficiary(ctx context.Context, b domain.Beneficiary) (domain.Beneficiary, error)
	DeleteBeneficiary(ctx context.Context, userID, beneficiaryID string) error

	CreateSplitRule(ctx context.Context, r domain.SplitRule) (domain.SplitRule, error)
	ListSplitRules(ctx context.Context, userID string, statusFilter string) ([]domain.SplitRule, error)
	ListActiveSplitRules(ctx context.Context, userID string) ([]domain.SplitRule, error)
	GetSplitRuleByID(ctx context.Context, userID, ruleID string) (domain.SplitRule, error)
	FindSplitRuleByDestination(ctx context.Context, userID string, targetType domain.TargetType, walletID, beneficiaryID string) (domain.SplitRule, error)
	UpdateSplitRule(ctx context.Context, r domain.SplitRule) (domain.SplitRule, error)
	DeleteSplitRule(ctx context.Context, userID, ruleID string) error

	GetIncomingPayment(ctx context.Context, userID, incomingPaymentID string) (domain.IncomingPayment, error)
	GetIncomingPaymentByProviderRef(ctx context.Context, provider, providerRef string) (domain.IncomingPayment, error)
	SaveIncomingPayment(ctx context.Context, payment domain.IncomingPayment) error
	ConfirmPendingIncomingPayment(ctx context.Context, paymentID string, confirmedAt time.Time, rawPayload []byte) error
	ListConfirmedUnallocatedPayments(ctx context.Context, userID string) ([]domain.IncomingPayment, error)
	UpdateIncomingPaymentAllocated(ctx context.Context, userID, paymentID string, allocatedKobo domain.Kobo) error
	SumConfirmedSalary(ctx context.Context, userID string, from, to *time.Time) (domain.Kobo, error)

	GetPayCycleByIncomingPayment(ctx context.Context, incomingPaymentID string) (domain.PayCycle, error)
	GetPayCycleByIdempotencyKey(ctx context.Context, idempotencyKey string) (domain.PayCycle, error)
	CreatePayCycle(ctx context.Context, cycle domain.PayCycle) error
	UpdatePayCycle(ctx context.Context, cycle domain.PayCycle) error
	CreatePayCycleAllocations(ctx context.Context, allocs []domain.PayCycleAllocation) error
	CreatePayCyclePayments(ctx context.Context, links []domain.PayCyclePayment) error
	ListPayCyclePayments(ctx context.Context, userID, cycleID string) ([]domain.PayCyclePayment, error)
	ListPayCycles(ctx context.Context, userID string, limit, offset int) ([]domain.PayCycle, error)
	GetPayCycleByID(ctx context.Context, userID, cycleID string) (domain.PayCycle, error)
	ListPayCycleAllocations(ctx context.Context, userID, cycleID string) ([]domain.PayCycleAllocation, error)

	GetOrCreateLedgerAccount(ctx context.Context, userID string, accountType domain.LedgerAccountType) (domain.LedgerAccount, error)
	GetOrCreateWalletLedgerAccount(ctx context.Context, userID, walletID string) (domain.LedgerAccount, error)
	GetLedgerTransactionByIdempotencyKey(ctx context.Context, idempotencyKey string) (domain.LedgerTransaction, error)
	PostLedgerTransaction(ctx context.Context, tx domain.LedgerTransaction) error
	ReconcileLedger(ctx context.Context) (domain.ReconciliationReport, error)

	AcquireIdempotencyLock(ctx context.Context, userID, endpoint, key string) error
	GetIdempotencyRecord(ctx context.Context, userID, endpoint, key string) (domain.IdempotencyRecord, error)
	SaveIdempotencyRecord(ctx context.Context, rec domain.IdempotencyRecord) error

	GetTransfer(ctx context.Context, transferID string) (domain.Transfer, error)
	GetTransferByIdempotencyKey(ctx context.Context, idempotencyKey string) (domain.Transfer, error)
	GetTransferByProviderRef(ctx context.Context, provider, providerRef string) (domain.Transfer, error)
	ClaimPendingTransfers(ctx context.Context, limit int) ([]domain.Transfer, error)
	ListProcessingTransfers(ctx context.Context, limit int) ([]domain.Transfer, error)
	CreateTransfer(ctx context.Context, transfer domain.Transfer) error
	UpdateTransfer(ctx context.Context, transfer domain.Transfer) error
	CreateTransferAttempt(ctx context.Context, attempt domain.TransferAttempt) error

	InsertWebhookEvent(ctx context.Context, ev domain.WebhookEvent) (bool, error)
	UpdateWebhookEventStatus(ctx context.Context, provider, eventID, status, errMsg string) error
	ListUnprocessedWebhookEvents(ctx context.Context, provider string, limit int) ([]domain.WebhookEvent, error)

	RecordSweepRun(ctx context.Context, run domain.SweepRun) error
	GetLastSuccessfulSweepAt(ctx context.Context) (*time.Time, error)

	ListTransactions(ctx context.Context, userID string, filter TransactionFilter) ([]domain.TransactionRecord, int, error)
	GetTransactionByID(ctx context.Context, userID, txID string) (domain.TransactionRecord, error)

	CreateNotification(ctx context.Context, n domain.Notification) error
	CreateNotificationReturningID(ctx context.Context, n domain.Notification) (domain.Notification, error)
	ListNotifications(ctx context.Context, userID string, limit, offset int) ([]domain.Notification, error)
	MarkNotificationRead(ctx context.Context, userID, notificationID string) error
	CreateEmailJob(ctx context.Context, job domain.EmailJob) (domain.EmailJob, error)
	ClaimDueEmailJobs(ctx context.Context, limit int) ([]domain.EmailJob, error)
	MarkEmailJobSent(ctx context.Context, jobID string) error
	MarkEmailJobFailedOrRetry(ctx context.Context, jobID string, attempts int, nextAttemptAt *time.Time, lastErr string, finalFailed bool) error
	GetNotificationPreferences(ctx context.Context, userID string) (domain.NotificationPreferences, error)
	UpsertNotificationPreferences(ctx context.Context, prefs domain.NotificationPreferences) (domain.NotificationPreferences, error)

	CreateAuditLog(ctx context.Context, log domain.AuditLog) error

	AdminGetPlatformStats(ctx context.Context) (domain.AdminPlatformStats, error)
	AdminListUsers(ctx context.Context, filter AdminUserFilter) ([]domain.AdminUserSummary, int, error)
	AdminListSalaryTransactions(ctx context.Context, filter AdminSalaryFilter) ([]domain.IncomingPayment, int, error)
}

// PaySplitStore provides transactional execution boundaries.
type PaySplitStore interface {
	WithTx(ctx context.Context, fn func(tx TxStore) error) error
}
