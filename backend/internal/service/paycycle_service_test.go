package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
)

func assertAllLedgerBalanced(t *testing.T, store *repository.MemoryStore) {
	t.Helper()
	txs := store.SnapshotLedgerTransactions()
	for _, tx := range txs {
		if err := tx.Validate(); err != nil {
			t.Fatalf("ledger transaction %s failed invariant: %v", tx.ID, err)
		}
	}
}

func seedStandardScenario(t *testing.T, kycStatus domain.KYCStatus) (*repository.MemoryStore, string, string) {
	t.Helper()
	store := repository.NewMemoryStore()
	now := time.Now().UTC()
	userID := "usr_1"
	paymentID := "inc_1"

	store.SeedProfile(domain.Profile{
		ID:        userID,
		Email:     "ada@example.com",
		FullName:  "Ada Lovelace",
		KYCStatus: kycStatus,
		CreatedAt: now,
	})
	store.SeedBeneficiary(domain.Beneficiary{
		ID:            "ben_mom",
		UserID:        userID,
		Name:          "Mom",
		BankCode:      "058",
		AccountNumber: "0123456789",
		Status:        domain.BeneficiaryActive,
	})
	store.SeedSplitRule(domain.SplitRule{
		ID:             "rule_sav",
		UserID:         userID,
		Name:           "10% Savings",
		TargetType:     domain.TargetSavings,
		AllocationType: domain.AllocationPercentage,
		PercentageBps:  1000,
		Priority:       1,
		IsActive:       true,
		CreatedAt:      now,
	})
	store.SeedSplitRule(domain.SplitRule{
		ID:              "rule_mom",
		UserID:          userID,
		Name:            "Mom Allowance",
		TargetType:      domain.TargetBeneficiary,
		BeneficiaryID:   "ben_mom",
		AllocationType:  domain.AllocationFixed,
		FixedAmountKobo: domain.NairaToKobo(100_000),
		Priority:        2,
		IsActive:        true,
		CreatedAt:       now,
	})
	store.SeedIncomingPayment(domain.IncomingPayment{
		ID:                paymentID,
		UserID:            userID,
		Provider:          "hepaid",
		ProviderReference: "hp_ref_001",
		AmountKobo:        domain.NairaToKobo(600_000),
		Currency:          "NGN",
		Status:            "confirmed",
		CreatedAt:         now,
	})

	return store, userID, paymentID
}

func TestPayCycleService_ConcurrentIdempotency(t *testing.T) {
	store, userID, paymentID := seedStandardScenario(t, domain.KYCVerified)
	svc := NewPayCycleService(store)

	const workers = 10
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	results := make(chan ProcessSalaryResult, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := svc.ProcessIncomingSalary(context.Background(), ProcessSalaryInput{
				UserID:            userID,
				IncomingPaymentID: paymentID,
				IdempotencyKey:    "idem_pay_" + paymentID,
			})
			if err != nil {
				errs <- err
				return
			}
			results <- res
		}()
	}
	wg.Wait()
	close(errs)
	close(results)

	for err := range errs {
		t.Fatalf("unexpected error in concurrent processing: %v", err)
	}

	transfers := store.SnapshotTransfers()
	if len(transfers) != 1 {
		t.Fatalf("expected exactly 1 transfer despite %d concurrent calls, got %d", workers, len(transfers))
	}

	wallets := store.SnapshotWallets(userID)
	if wallets[domain.WalletSavings].AvailableKobo != domain.NairaToKobo(60_000) {
		t.Fatalf("expected 60000 NGN savings, got %s", wallets[domain.WalletSavings].AvailableKobo.FormatNaira())
	}
	if wallets[domain.WalletMain].ReservedKobo != domain.NairaToKobo(100_000) {
		t.Fatalf("expected 100000 NGN reserved, got %s", wallets[domain.WalletMain].ReservedKobo.FormatNaira())
	}
	if wallets[domain.WalletMain].AvailableKobo != domain.NairaToKobo(440_000) {
		t.Fatalf("expected 440000 NGN available, got %s", wallets[domain.WalletMain].AvailableKobo.FormatNaira())
	}

	assertAllLedgerBalanced(t, store)
}

func TestPayCycleService_KYCRequiredBlocksBeneficiaryTransfers(t *testing.T) {
	store, userID, paymentID := seedStandardScenario(t, domain.KYCUnverified)
	svc := NewPayCycleService(store)

	res, err := svc.ProcessIncomingSalary(context.Background(), ProcessSalaryInput{
		UserID:            userID,
		IncomingPaymentID: paymentID,
		IdempotencyKey:    "idem_unverified",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.KYCBlockedCount != 1 {
		t.Fatalf("expected KYCBlockedCount=1, got %d", res.KYCBlockedCount)
	}
	if len(store.SnapshotTransfers()) != 0 {
		t.Fatalf("expected 0 transfers for unverified user")
	}

	wallets := store.SnapshotWallets(userID)
	if wallets[domain.WalletSavings].AvailableKobo != domain.NairaToKobo(60_000) {
		t.Fatalf("expected savings still funded (60000 NGN), got %s", wallets[domain.WalletSavings].AvailableKobo.FormatNaira())
	}
	if wallets[domain.WalletMain].AvailableKobo != domain.NairaToKobo(540_000) {
		t.Fatalf("expected 540000 NGN available when beneficiary transfer blocked, got %s", wallets[domain.WalletMain].AvailableKobo.FormatNaira())
	}

	assertAllLedgerBalanced(t, store)
}

func TestPayCycleService_TransferLifecycleAndCompensatingEntries(t *testing.T) {
	ctx := context.Background()

	t.Run("failed transfer posts compensating entry and restores available balance", func(t *testing.T) {
		store, userID, paymentID := seedStandardScenario(t, domain.KYCVerified)
		svc := NewPayCycleService(store)

		res, err := svc.ProcessIncomingSalary(ctx, ProcessSalaryInput{
			UserID:            userID,
			IncomingPaymentID: paymentID,
			IdempotencyKey:    "idem_fail_flow",
		})
		if err != nil {
			t.Fatalf("process salary: %v", err)
		}
		tr := res.Transfers[0]
		txCountBefore := len(store.SnapshotLedgerTransactions())

		if err := svc.FailTransfer(ctx, tr.ID, "invalid destination account"); err != nil {
			t.Fatalf("fail transfer: %v", err)
		}
		// Idempotent repeat must not post another compensating entry.
		if err := svc.FailTransfer(ctx, tr.ID, "invalid destination account"); err != nil {
			t.Fatalf("repeat fail transfer: %v", err)
		}

		txs := store.SnapshotLedgerTransactions()
		if len(txs) != txCountBefore+1 {
			t.Fatalf("expected exactly 1 compensating ledger tx, got %d -> %d", txCountBefore, len(txs))
		}

		wallets := store.SnapshotWallets(userID)
		if wallets[domain.WalletMain].ReservedKobo != 0 {
			t.Fatalf("expected 0 reserved after failure, got %d", wallets[domain.WalletMain].ReservedKobo)
		}
		if wallets[domain.WalletMain].AvailableKobo != domain.NairaToKobo(540_000) {
			t.Fatalf("expected 540000 NGN available after compensating release, got %s", wallets[domain.WalletMain].AvailableKobo.FormatNaira())
		}
		assertAllLedgerBalanced(t, store)
	})

	t.Run("completed transfer settles reserved funds and supports reversal", func(t *testing.T) {
		store, userID, paymentID := seedStandardScenario(t, domain.KYCVerified)
		svc := NewPayCycleService(store)

		res, err := svc.ProcessIncomingSalary(ctx, ProcessSalaryInput{
			UserID:            userID,
			IncomingPaymentID: paymentID,
			IdempotencyKey:    "idem_success_flow",
		})
		if err != nil {
			t.Fatalf("process salary: %v", err)
		}
		tr := res.Transfers[0]

		if err := svc.CompleteTransfer(ctx, tr.ID, "hp_tr_999"); err != nil {
			t.Fatalf("complete transfer: %v", err)
		}
		// Cannot fail an already completed transfer.
		if err := svc.FailTransfer(ctx, tr.ID, "late failure"); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("expected ErrConflict failing completed transfer, got %v", err)
		}

		wallets := store.SnapshotWallets(userID)
		if wallets[domain.WalletMain].ReservedKobo != 0 {
			t.Fatalf("expected 0 reserved after completion, got %d", wallets[domain.WalletMain].ReservedKobo)
		}
		if wallets[domain.WalletMain].AvailableKobo != domain.NairaToKobo(440_000) {
			t.Fatalf("expected 440000 NGN available, got %s", wallets[domain.WalletMain].AvailableKobo.FormatNaira())
		}

		if err := svc.ReverseTransfer(ctx, tr.ID, "bank reversal"); err != nil {
			t.Fatalf("reverse transfer: %v", err)
		}
		wallets = store.SnapshotWallets(userID)
		if wallets[domain.WalletMain].AvailableKobo != domain.NairaToKobo(540_000) {
			t.Fatalf("expected 540000 NGN available after reversal, got %s", wallets[domain.WalletMain].AvailableKobo.FormatNaira())
		}
		assertAllLedgerBalanced(t, store)
	})
}
