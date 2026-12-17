package domain

import (
	"fmt"
	"time"
)

type LedgerAccountType string

const (
	LedgerExternalClearing   LedgerAccountType = "external_clearing"
	LedgerUserMainAvailable  LedgerAccountType = "user_main_available"
	LedgerUserMainReserved   LedgerAccountType = "user_main_reserved"
	LedgerUserSavings        LedgerAccountType = "user_savings"
	LedgerExternalPayout     LedgerAccountType = "external_payout"
	LedgerProviderFeeExpense LedgerAccountType = "provider_fee_expense"
)

type LedgerEntryType string

const (
	EntryDebit  LedgerEntryType = "debit"
	EntryCredit LedgerEntryType = "credit"
)

type LedgerAccount struct {
	ID          string
	UserID      string
	WalletID    string
	AccountType LedgerAccountType
	Name        string
	Currency    string
	CreatedAt   time.Time
}

type LedgerEntry struct {
	ID              string
	TransactionID   string
	LedgerAccountID string
	EntryType       LedgerEntryType
	AmountKobo      Kobo
	CreatedAt       time.Time
}

type LedgerTransaction struct {
	ID             string
	UserID         string
	PayCycleID     string
	IdempotencyKey string
	Description    string
	Reference      string
	Entries        []LedgerEntry
	CreatedAt      time.Time
}

// Validate enforces double-entry accounting invariants:
// - Non-empty user, idempotency key, and description
// - At least 2 entries
// - Every entry has positive AmountKobo and valid EntryType
// - Total Debits == Total Credits
func (tx LedgerTransaction) Validate() error {
	if tx.UserID == "" {
		return fmt.Errorf("%w: ledger transaction missing user_id", ErrInvalidRule)
	}
	if tx.IdempotencyKey == "" {
		return fmt.Errorf("%w: ledger transaction missing idempotency_key", ErrInvalidRule)
	}
	if tx.Description == "" {
		return fmt.Errorf("%w: ledger transaction missing description", ErrInvalidRule)
	}
	if len(tx.Entries) < 2 {
		return fmt.Errorf("%w: ledger transaction requires at least 2 entries", ErrUnbalancedLedger)
	}

	var totalDebits, totalCredits Kobo
	for _, e := range tx.Entries {
		if e.LedgerAccountID == "" {
			return fmt.Errorf("%w: ledger entry missing ledger_account_id", ErrInvalidRule)
		}
		if e.AmountKobo <= 0 {
			return fmt.Errorf("%w: ledger entry amount must be positive", ErrInvalidAmount)
		}
		switch e.EntryType {
		case EntryDebit:
			totalDebits += e.AmountKobo
		case EntryCredit:
			totalCredits += e.AmountKobo
		default:
			return fmt.Errorf("%w: invalid ledger entry type %q", ErrInvalidRule, e.EntryType)
		}
	}

	if totalDebits != totalCredits {
		return fmt.Errorf("%w: debits (%d) != credits (%d)", ErrUnbalancedLedger, totalDebits, totalCredits)
	}
	return nil
}
