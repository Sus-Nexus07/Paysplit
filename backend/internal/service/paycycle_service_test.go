package service

import (
	"context"
	"errors"
	"fmt"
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
	store.SeedWallet(domain.Wallet{
		ID:         "wal_sav",
		UserID:     userID,
		WalletType: domain.WalletSavings,
		Name:       "General Savings",
		Currency:   "NGN",
		CreatedAt:  now,
		UpdatedAt:  now,
	})
	store.SeedSplitRule(domain.SplitRule{
		ID:             "rule_sav",
		UserID:         userID,
		Name:           "10% Savings",
		TargetType:     domain.TargetSavings,
		WalletID:       "wal_sav",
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

	var firstCycleID string
	for res := range results {
		if res.PayCycle.ID == "" {
			t.Fatalf("expected non-empty PayCycle.ID")
		}
		if firstCycleID == "" {
			firstCycleID = res.PayCycle.ID
		} else if res.PayCycle.ID != firstCycleID {
			t.Fatalf("expected all concurrent callers to receive same PayCycle.ID %q, got %q", firstCycleID, res.PayCycle.ID)
		}
	}

	transfers := store.SnapshotTransfers()
	if len(transfers) != 1 {
		t.Fatalf("expected exactly 1 transfer despite %d concurrent calls, got %d", workers, len(transfers))
	}

	wallets := store.SnapshotWallets(userID)
	savWallet, ok := store.SnapshotWalletByID("wal_sav")
	if !ok {
		t.Fatalf("expected wal_sav to exist")
	}
	if savWallet.AvailableKobo != domain.NairaToKobo(60_000) {
		t.Fatalf("expected 60000 NGN savings, got %s", savWallet.AvailableKobo.FormatNaira())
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
	savWallet, ok := store.SnapshotWalletByID("wal_sav")
	if !ok {
		t.Fatalf("expected wal_sav to exist")
	}
	if savWallet.AvailableKobo != domain.NairaToKobo(60_000) {
		t.Fatalf("expected savings still funded (60000 NGN), got %s", savWallet.AvailableKobo.FormatNaira())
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

func TestPayCycleService_MultipleSavingsWalletsAndSkippedRule(t *testing.T) {
	store := repository.NewMemoryStore()
	now := time.Now().UTC()
	userID := "usr_multi"
	paymentID := "inc_multi"

	store.SeedProfile(domain.Profile{
		ID:        userID,
		Email:     "multi@example.com",
		FullName:  "Multi Wallet User",
		KYCStatus: domain.KYCApproved,
		CreatedAt: now,
	})
	store.SeedWallet(domain.Wallet{
		ID:         "wal_rent",
		UserID:     userID,
		WalletType: domain.WalletSavings,
		Name:       "Rent",
		Currency:   "NGN",
		CreatedAt:  now,
	})
	store.SeedWallet(domain.Wallet{
		ID:         "wal_car",
		UserID:     userID,
		WalletType: domain.WalletSavings,
		Name:       "Car",
		Currency:   "NGN",
		CreatedAt:  now,
	})
	store.SeedWallet(domain.Wallet{
		ID:         "wal_emergency",
		UserID:     userID,
		WalletType: domain.WalletSavings,
		Name:       "Emergency",
		Currency:   "NGN",
		CreatedAt:  now,
	})

	// Salary = 100,000 NGN. Rent = 60k (applied), Car = 80k (skipped), Emergency = 25k (applied), remainder = 15k in main.
	store.SeedSplitRule(domain.SplitRule{
		ID:              "r_rent",
		UserID:          userID,
		Name:            "Rent",
		TargetType:      domain.TargetSavings,
		WalletID:        "wal_rent",
		AllocationType:  domain.AllocationFixed,
		FixedAmountKobo: domain.NairaToKobo(60_000),
		Priority:        1,
		Status:          domain.RuleStatusActive,
		IsActive:        true,
		CreatedAt:       now,
	})
	store.SeedSplitRule(domain.SplitRule{
		ID:              "r_car",
		UserID:          userID,
		Name:            "Car",
		TargetType:      domain.TargetSavings,
		WalletID:        "wal_car",
		AllocationType:  domain.AllocationFixed,
		FixedAmountKobo: domain.NairaToKobo(80_000),
		Priority:        2,
		Status:          domain.RuleStatusActive,
		IsActive:        true,
		CreatedAt:       now,
	})
	store.SeedSplitRule(domain.SplitRule{
		ID:              "r_emergency",
		UserID:          userID,
		Name:            "Emergency",
		TargetType:      domain.TargetSavings,
		WalletID:        "wal_emergency",
		AllocationType:  domain.AllocationFixed,
		FixedAmountKobo: domain.NairaToKobo(25_000),
		Priority:        3,
		Status:          domain.RuleStatusActive,
		IsActive:        true,
		CreatedAt:       now,
	})
	store.SeedIncomingPayment(domain.IncomingPayment{
		ID:                paymentID,
		UserID:            userID,
		Provider:          "hepaid",
		ProviderReference: "hp_multi_001",
		AmountKobo:        domain.NairaToKobo(100_000),
		Currency:          "NGN",
		Status:            "confirmed",
		CreatedAt:         now,
	})

	svc := NewPayCycleService(store)
	res, err := svc.ProcessIncomingSalary(context.Background(), ProcessSalaryInput{
		UserID:            userID,
		IncomingPaymentID: paymentID,
		IdempotencyKey:    "idem_multi",
	})
	if err != nil {
		t.Fatalf("process salary: %v", err)
	}
	if res.PayCycle.AllocatedKobo != domain.NairaToKobo(85_000) {
		t.Fatalf("expected 85000 NGN allocated, got %s", res.PayCycle.AllocatedKobo.FormatNaira())
	}
	if res.PayCycle.UnallocatedKobo != domain.NairaToKobo(15_000) {
		t.Fatalf("expected 15000 NGN unallocated remainder, got %s", res.PayCycle.UnallocatedKobo.FormatNaira())
	}

	if w, ok := store.SnapshotWalletByID("wal_rent"); !ok || w.AvailableKobo != domain.NairaToKobo(60_000) {
		t.Fatalf("expected wal_rent=60000 NGN, got %+v", w)
	}
	if w, ok := store.SnapshotWalletByID("wal_car"); !ok || w.AvailableKobo != 0 {
		t.Fatalf("expected skipped wal_car=0 NGN, got %+v", w)
	}
	if w, ok := store.SnapshotWalletByID("wal_emergency"); !ok || w.AvailableKobo != domain.NairaToKobo(25_000) {
		t.Fatalf("expected wal_emergency=25000 NGN, got %+v", w)
	}
	mainWallets := store.SnapshotWallets(userID)
	if mainWallets[domain.WalletMain].AvailableKobo != domain.NairaToKobo(15_000) {
		t.Fatalf("expected 15000 NGN remainder in main wallet, got %s", mainWallets[domain.WalletMain].AvailableKobo.FormatNaira())
	}

	assertAllLedgerBalanced(t, store)
}

type raceCreatePayCycleStore struct {
	*repository.MemoryStore
	committedCycle domain.PayCycle
	txAttempts     int
	injectErr      error
}

type raceCreatePayCycleTx struct {
	repository.TxStore
	parent *raceCreatePayCycleStore
}

func (s *raceCreatePayCycleStore) WithTx(ctx context.Context, fn func(tx repository.TxStore) error) error {
	s.txAttempts++
	attempt := s.txAttempts
	return s.MemoryStore.WithTx(ctx, func(tx repository.TxStore) error {
		if attempt == 1 {
			return fn(&raceCreatePayCycleTx{TxStore: tx, parent: s})
		}
		return fn(tx)
	})
}

func (t *raceCreatePayCycleTx) GetPayCycleByIncomingPayment(_ context.Context, _ string) (domain.PayCycle, error) {
	return domain.PayCycle{}, domain.ErrNotFound
}

func (t *raceCreatePayCycleTx) GetPayCycleByIdempotencyKey(_ context.Context, _ string) (domain.PayCycle, error) {
	return domain.PayCycle{}, domain.ErrNotFound
}

func (t *raceCreatePayCycleTx) CreatePayCycle(_ context.Context, _ domain.PayCycle) error {
	return t.parent.injectErr
}

func TestPayCycleService_DuplicatePayCycleFallbackReloadAndUnexpectedError(t *testing.T) {
	ctx := context.Background()

	t.Run("rolls back and reloads committed cycle on ErrDuplicatePayCycle", func(t *testing.T) {
		base, userID, paymentID := seedStandardScenario(t, domain.KYCApproved)
		svc := NewPayCycleService(base)
		firstRes, err := svc.ProcessIncomingSalary(ctx, ProcessSalaryInput{
			UserID:            userID,
			IncomingPaymentID: paymentID,
			IdempotencyKey:    "idem_race_reload",
		})
		if err != nil {
			t.Fatalf("seed committed cycle: %v", err)
		}

		racingStore := &raceCreatePayCycleStore{
			MemoryStore:    base,
			committedCycle: firstRes.PayCycle,
			injectErr:      fmt.Errorf("%w: pay_cycles_idempotency_key_key", domain.ErrDuplicatePayCycle),
		}
		racingSvc := NewPayCycleService(racingStore)
		res, err := racingSvc.ProcessIncomingSalary(ctx, ProcessSalaryInput{
			UserID:            userID,
			IncomingPaymentID: paymentID,
			IdempotencyKey:    "idem_race_reload",
		})
		if err != nil {
			t.Fatalf("expected idempotent recovery, got error: %v", err)
		}
		if !res.AlreadyProcessed {
			t.Fatalf("expected AlreadyProcessed=true")
		}
		if res.PayCycle.ID != firstRes.PayCycle.ID {
			t.Fatalf("expected PayCycle.ID %q, got %q", firstRes.PayCycle.ID, res.PayCycle.ID)
		}
		if racingStore.txAttempts != 2 {
			t.Fatalf("expected 2 transactions (aborted + fresh reload), got %d", racingStore.txAttempts)
		}
	})

	t.Run("unexpected unique violation surfaces as error", func(t *testing.T) {
		base, userID, paymentID := seedStandardScenario(t, domain.KYCApproved)
		racingStore := &raceCreatePayCycleStore{
			MemoryStore: base,
			injectErr:   fmt.Errorf("%w: unexpected_constraint", domain.ErrDuplicateEvent),
		}
		racingSvc := NewPayCycleService(racingStore)
		_, err := racingSvc.ProcessIncomingSalary(ctx, ProcessSalaryInput{
			UserID:            userID,
			IncomingPaymentID: paymentID,
			IdempotencyKey:    "idem_unexpected",
		})
		if !errors.Is(err, domain.ErrDuplicateEvent) {
			t.Fatalf("expected ErrDuplicateEvent, got %v", err)
		}
	})
}
