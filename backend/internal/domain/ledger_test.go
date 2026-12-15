package domain

import (
	"errors"
	"testing"
)

func TestLedgerTransactionValidate(t *testing.T) {
	t.Run("balanced transaction succeeds", func(t *testing.T) {
		tx := LedgerTransaction{
			UserID:         "u1",
			IdempotencyKey: "k1",
			Description:    "Salary split",
			Entries: []LedgerEntry{
				{LedgerAccountID: "acc_main", EntryType: EntryDebit, AmountKobo: 50000},
				{LedgerAccountID: "acc_sav", EntryType: EntryCredit, AmountKobo: 20000},
				{LedgerAccountID: "acc_res", EntryType: EntryCredit, AmountKobo: 30000},
			},
		}
		if err := tx.Validate(); err != nil {
			t.Fatalf("expected valid transaction, got %v", err)
		}
	})

	t.Run("unbalanced transaction fails", func(t *testing.T) {
		tx := LedgerTransaction{
			UserID:         "u1",
			IdempotencyKey: "k2",
			Description:    "Unbalanced",
			Entries: []LedgerEntry{
				{LedgerAccountID: "acc_main", EntryType: EntryDebit, AmountKobo: 50000},
				{LedgerAccountID: "acc_sav", EntryType: EntryCredit, AmountKobo: 49999},
			},
		}
		if err := tx.Validate(); !errors.Is(err, ErrUnbalancedLedger) {
			t.Fatalf("expected ErrUnbalancedLedger, got %v", err)
		}
	})

	t.Run("single entry fails", func(t *testing.T) {
		tx := LedgerTransaction{
			UserID:         "u1",
			IdempotencyKey: "k3",
			Description:    "Single",
			Entries: []LedgerEntry{
				{LedgerAccountID: "acc_main", EntryType: EntryDebit, AmountKobo: 50000},
			},
		}
		if err := tx.Validate(); !errors.Is(err, ErrUnbalancedLedger) {
			t.Fatalf("expected ErrUnbalancedLedger, got %v", err)
		}
	})

	t.Run("non-positive entry fails", func(t *testing.T) {
		tx := LedgerTransaction{
			UserID:         "u1",
			IdempotencyKey: "k4",
			Description:    "Zero amount",
			Entries: []LedgerEntry{
				{LedgerAccountID: "acc_main", EntryType: EntryDebit, AmountKobo: 0},
				{LedgerAccountID: "acc_sav", EntryType: EntryCredit, AmountKobo: 0},
			},
		}
		if err := tx.Validate(); !errors.Is(err, ErrInvalidAmount) {
			t.Fatalf("expected ErrInvalidAmount, got %v", err)
		}
	})
}
