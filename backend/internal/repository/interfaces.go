package repository

import (
	"context"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
)

// TxStore defines atomic operations executed within a single database transaction.
type TxStore interface {
	GetProfile(ctx context.Context, userID string) (domain.Profile, error)
	GetOrCreateMainWallet(ctx context.Context, userID string) (domain.Wallet, error)
	GetWalletByID(ctx context.Context, userID, walletID string) (domain.Wallet, error)
	UpdateWalletBalances(ctx context.Context, wallet domain.Wallet) error

	ListActiveSplitRules(ctx context.Context, userID string) ([]domain.SplitRule, error)

	GetIncomingPayment(ctx context.Context, userID, incomingPaymentID string) (domain.IncomingPayment, error)
	SaveIncomingPayment(ctx context.Context, payment domain.IncomingPayment) error

	GetPayCycleByIncomingPayment(ctx context.Context, incomingPaymentID string) (domain.PayCycle, error)
	GetPayCycleByIdempotencyKey(ctx context.Context, idempotencyKey string) (domain.PayCycle, error)
	CreatePayCycle(ctx context.Context, cycle domain.PayCycle) error
	UpdatePayCycle(ctx context.Context, cycle domain.PayCycle) error

	GetOrCreateLedgerAccount(ctx context.Context, userID string, accountType domain.LedgerAccountType) (domain.LedgerAccount, error)
	GetLedgerTransactionByIdempotencyKey(ctx context.Context, idempotencyKey string) (domain.LedgerTransaction, error)
	PostLedgerTransaction(ctx context.Context, tx domain.LedgerTransaction) error

	GetTransfer(ctx context.Context, transferID string) (domain.Transfer, error)
	GetTransferByIdempotencyKey(ctx context.Context, idempotencyKey string) (domain.Transfer, error)
	CreateTransfer(ctx context.Context, transfer domain.Transfer) error
	UpdateTransfer(ctx context.Context, transfer domain.Transfer) error

	CreateNotification(ctx context.Context, n domain.Notification) error
	CreateAuditLog(ctx context.Context, log domain.AuditLog) error
}

// PaySplitStore provides transactional execution boundaries.
type PaySplitStore interface {
	WithTx(ctx context.Context, fn func(tx TxStore) error) error
}
