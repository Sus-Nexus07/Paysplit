package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/domain"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
)

type ProcessSalaryInput struct {
	UserID            string
	IncomingPaymentID string
	IdempotencyKey    string
	TriggerType       domain.TriggerType
}

type ProcessSalaryResult struct {
	PayCycle         domain.PayCycle
	Plan             domain.AllocationPlan
	Transfers        []domain.Transfer
	KYCBlockedCount  int
	AlreadyProcessed bool
}

type PayCycleService struct {
	store  repository.PaySplitStore
	limits TierLimitsConfig
}

func NewPayCycleService(store repository.PaySplitStore) *PayCycleService {
	return &PayCycleService{
		store:  store,
		limits: DefaultTierLimits(),
	}
}

func NewPayCycleServiceWithLimits(store repository.PaySplitStore, limits TierLimitsConfig) *PayCycleService {
	return &PayCycleService{
		store:  store,
		limits: limits,
	}
}

// ProcessIncomingSalary atomically and idempotently credits the user's main wallet,
// computes split allocations in integer kobo, posts double-entry ledger transactions,
// funds savings, and creates pending beneficiary transfers (if KYC verified).
func (s *PayCycleService) ProcessIncomingSalary(ctx context.Context, in ProcessSalaryInput) (ProcessSalaryResult, error) {
	if in.UserID == "" || in.IncomingPaymentID == "" || in.IdempotencyKey == "" {
		return ProcessSalaryResult{}, fmt.Errorf("%w: user_id, incoming_payment_id, and idempotency_key are required", domain.ErrInvalidRule)
	}

	triggerType := in.TriggerType
	if triggerType == "" {
		triggerType = domain.TriggerAutomatic
	}

	var result ProcessSalaryResult
	err := s.store.WithTx(ctx, func(tx repository.TxStore) error {
		var txErr error
		result, txErr = s.ProcessIncomingSalaryTx(ctx, tx, in)
		return txErr
	})
	if errors.Is(err, domain.ErrDuplicatePayCycle) {
		// Defense in depth: the previous transaction was rolled back on unique violation;
		// open a fresh transaction to load and return the committed pay cycle.
		var reloadErr error
		reloadErr = s.store.WithTx(ctx, func(tx repository.TxStore) error {
			existing, lookupErr := tx.GetPayCycleByIdempotencyKey(ctx, in.IdempotencyKey)
			if errors.Is(lookupErr, domain.ErrNotFound) && triggerType == domain.TriggerAutomatic {
				existing, lookupErr = tx.GetPayCycleByIncomingPayment(ctx, in.IncomingPaymentID)
			}
			if lookupErr != nil {
				return lookupErr
			}
			result.PayCycle = existing
			result.AlreadyProcessed = true
			return nil
		})
		if reloadErr == nil {
			return result, nil
		}
		return ProcessSalaryResult{}, fmt.Errorf("%w (reload failed: %v)", err, reloadErr)
	}
	return result, err
}

// ProcessIncomingSalaryTx executes ProcessIncomingSalary inside an existing transaction.
func (s *PayCycleService) ProcessIncomingSalaryTx(ctx context.Context, tx repository.TxStore, in ProcessSalaryInput) (ProcessSalaryResult, error) {
	if in.UserID == "" || in.IncomingPaymentID == "" || in.IdempotencyKey == "" {
		return ProcessSalaryResult{}, fmt.Errorf("%w: user_id, incoming_payment_id, and idempotency_key are required", domain.ErrInvalidRule)
	}

	triggerType := in.TriggerType
	if triggerType == "" {
		triggerType = domain.TriggerAutomatic
	}

	var result ProcessSalaryResult
	err := func() error {
		// Acquire row lock on incoming_payments BEFORE checking for an existing pay cycle
		// so concurrent workers for the same payment serialize on the row lock.
		payment, err := tx.GetIncomingPayment(ctx, in.UserID, in.IncomingPaymentID)
		if err != nil {
			return err
		}
		if payment.AmountKobo <= 0 {
			return fmt.Errorf("%w: incoming payment amount must be positive", domain.ErrInvalidAmount)
		}

		if triggerType == domain.TriggerAutomatic {
			if existing, err := tx.GetPayCycleByIncomingPayment(ctx, in.IncomingPaymentID); err == nil {
				result.PayCycle = existing
				result.AlreadyProcessed = true
				return nil
			} else if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
		}

		if existing, err := tx.GetPayCycleByIdempotencyKey(ctx, in.IdempotencyKey); err == nil {
			result.PayCycle = existing
			result.AlreadyProcessed = true
			return nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}

		profile, err := tx.GetProfile(ctx, in.UserID)
		if err != nil {
			return err
		}

		mainWallet, err := tx.GetOrCreateMainWallet(ctx, in.UserID)
		if err != nil {
			return err
		}

		extClearingAcc, err := tx.GetOrCreateLedgerAccount(ctx, in.UserID, domain.LedgerExternalClearing)
		if err != nil {
			return err
		}
		mainAvailAcc, err := tx.GetOrCreateLedgerAccount(ctx, in.UserID, domain.LedgerUserMainAvailable)
		if err != nil {
			return err
		}
		mainResAcc, err := tx.GetOrCreateLedgerAccount(ctx, in.UserID, domain.LedgerUserMainReserved)
		if err != nil {
			return err
		}

		rules, err := tx.ListActiveSplitRules(ctx, in.UserID)
		if err != nil {
			return err
		}

		plan, err := domain.CalculateAllocationPlan(payment.AmountKobo, rules)
		if err != nil {
			return err
		}

		now := time.Now().UTC()
		cycle := domain.PayCycle{
			ID:                generateServiceID("pc"),
			UserID:            in.UserID,
			IncomingPaymentID: payment.ID,
			IdempotencyKey:    in.IdempotencyKey,
			TriggerType:       triggerType,
			Status:            domain.PayCycleProcessing,
			TotalAmountKobo:   payment.AmountKobo,
			CreatedAt:         now,
		}
		if err := tx.CreatePayCycle(ctx, cycle); err != nil {
			return err
		}
		if err := tx.CreatePayCyclePayments(ctx, []domain.PayCyclePayment{{
			PayCycleID:        cycle.ID,
			IncomingPaymentID: payment.ID,
			UserID:            in.UserID,
			AmountKobo:        payment.AmountKobo,
		}}); err != nil {
			return err
		}

		// 1. Record incoming salary into main available balance.
		mainWallet.AvailableKobo += payment.AmountKobo
		if err := tx.PostLedgerTransaction(ctx, domain.LedgerTransaction{
			UserID:         in.UserID,
			PayCycleID:     cycle.ID,
			IdempotencyKey: "salary_in:" + payment.ID,
			Description:    "Incoming salary credited to main wallet",
			Reference:      payment.ProviderReference,
			Entries: []domain.LedgerEntry{
				{LedgerAccountID: extClearingAcc.ID, EntryType: domain.EntryDebit, AmountKobo: payment.AmountKobo},
				{LedgerAccountID: mainAvailAcc.ID, EntryType: domain.EntryCredit, AmountKobo: payment.AmountKobo},
			},
			CreatedAt: now,
		}); err != nil {
			return err
		}

		// 2. Apply planned allocations in priority order.
		var allocatedKobo domain.Kobo
		var cycleAllocs []domain.PayCycleAllocation
		kycErr := CheckFinancialEligibility(profile, ActionTransfer, 0, s.limits)
		kycVerified := kycErr == nil

		for _, alloc := range plan.Allocations {
			switch alloc.TargetType {
			case domain.TargetSavings:
				if alloc.WalletID == "" {
					return fmt.Errorf("%w: savings split rule %s has no destination wallet_id", domain.ErrInvalidRule, alloc.RuleID)
				}
				destWallet, err := tx.GetWalletByID(ctx, in.UserID, alloc.WalletID)
				if err != nil {
					return err
				}
				if destWallet.WalletType == domain.WalletMain {
					return fmt.Errorf("%w: savings split rule %s cannot target main wallet", domain.ErrInvalidRule, alloc.RuleID)
				}
				if mainWallet.AvailableKobo < alloc.AmountKobo {
					return domain.ErrInsufficientFunds
				}
				mainWallet.AvailableKobo -= alloc.AmountKobo
				destWallet.AvailableKobo += alloc.AmountKobo
				allocatedKobo += alloc.AmountKobo

				if err := tx.UpdateWalletBalances(ctx, destWallet); err != nil {
					return err
				}

				walletLedgerAcc, err := tx.GetOrCreateWalletLedgerAccount(ctx, in.UserID, destWallet.ID)
				if err != nil {
					return err
				}

				if err := tx.PostLedgerTransaction(ctx, domain.LedgerTransaction{
					UserID:         in.UserID,
					PayCycleID:     cycle.ID,
					IdempotencyKey: fmt.Sprintf("alloc_savings:%s:%s", cycle.ID, alloc.RuleID),
					Description:    "Salary split allocation to savings: " + alloc.RuleName,
					Reference:      cycle.ID,
					Entries: []domain.LedgerEntry{
						{LedgerAccountID: mainAvailAcc.ID, EntryType: domain.EntryDebit, AmountKobo: alloc.AmountKobo},
						{LedgerAccountID: walletLedgerAcc.ID, EntryType: domain.EntryCredit, AmountKobo: alloc.AmountKobo},
					},
					CreatedAt: now,
				}); err != nil {
					return err
				}
				cycleAllocs = append(cycleAllocs, domain.PayCycleAllocation{
					PayCycleID:     cycle.ID,
					UserID:         in.UserID,
					SplitRuleID:    alloc.RuleID,
					RuleName:       alloc.RuleName,
					TargetType:     alloc.TargetType,
					WalletID:       alloc.WalletID,
					AllocationType: domain.AllocationFixed,
					RequestedKobo:  alloc.AmountKobo,
					ActualKobo:     alloc.AmountKobo,
					Priority:       alloc.Priority,
					Status:         "successful",
				})

			case domain.TargetBeneficiary:
				if !kycVerified || CheckFinancialEligibility(profile, ActionTransfer, alloc.AmountKobo, s.limits) != nil {
					result.KYCBlockedCount++
					skipReason := "kyc_required"
					if kycVerified {
						skipReason = "tier_limit_exceeded"
					}
					cycleAllocs = append(cycleAllocs, domain.PayCycleAllocation{
						PayCycleID:     cycle.ID,
						UserID:         in.UserID,
						SplitRuleID:    alloc.RuleID,
						RuleName:       alloc.RuleName,
						TargetType:     alloc.TargetType,
						BeneficiaryID:  alloc.BeneficiaryID,
						AllocationType: domain.AllocationFixed,
						RequestedKobo:  alloc.AmountKobo,
						ActualKobo:     0,
						Priority:       alloc.Priority,
						Status:         "skipped",
						SkipReason:     skipReason,
					})
					continue
				}
				if mainWallet.AvailableKobo < alloc.AmountKobo {
					return domain.ErrInsufficientFunds
				}
				mainWallet.AvailableKobo -= alloc.AmountKobo
				mainWallet.ReservedKobo += alloc.AmountKobo
				allocatedKobo += alloc.AmountKobo

				if err := tx.PostLedgerTransaction(ctx, domain.LedgerTransaction{
					UserID:         in.UserID,
					PayCycleID:     cycle.ID,
					IdempotencyKey: fmt.Sprintf("reserve_transfer:%s:%s", cycle.ID, alloc.RuleID),
					Description:    "Reserve funds for beneficiary transfer: " + alloc.RuleName,
					Reference:      cycle.ID,
					Entries: []domain.LedgerEntry{
						{LedgerAccountID: mainAvailAcc.ID, EntryType: domain.EntryDebit, AmountKobo: alloc.AmountKobo},
						{LedgerAccountID: mainResAcc.ID, EntryType: domain.EntryCredit, AmountKobo: alloc.AmountKobo},
					},
					CreatedAt: now,
				}); err != nil {
					return err
				}

				transfer := domain.Transfer{
					ID:             generateServiceID("tr"),
					UserID:         in.UserID,
					PayCycleID:     cycle.ID,
					BeneficiaryID:  alloc.BeneficiaryID,
					SplitRuleID:    alloc.RuleID,
					AmountKobo:     alloc.AmountKobo,
					IdempotencyKey: fmt.Sprintf("tr:%s:%s", cycle.ID, alloc.RuleID),
					Provider:       "hepaid",
					Status:         domain.TransferPending,
					CreatedAt:      now,
					UpdatedAt:      now,
				}
				if err := tx.CreateTransfer(ctx, transfer); err != nil {
					return err
				}
				result.Transfers = append(result.Transfers, transfer)
				cycleAllocs = append(cycleAllocs, domain.PayCycleAllocation{
					PayCycleID:     cycle.ID,
					UserID:         in.UserID,
					SplitRuleID:    alloc.RuleID,
					RuleName:       alloc.RuleName,
					TargetType:     alloc.TargetType,
					BeneficiaryID:  alloc.BeneficiaryID,
					AllocationType: domain.AllocationFixed,
					RequestedKobo:  alloc.AmountKobo,
					ActualKobo:     alloc.AmountKobo,
					Priority:       alloc.Priority,
					Status:         "pending",
					TransferID:     transfer.ID,
				})
			}
		}
		for _, skipped := range plan.Skipped {
			cycleAllocs = append(cycleAllocs, domain.PayCycleAllocation{
				PayCycleID:     cycle.ID,
				UserID:         in.UserID,
				SplitRuleID:    skipped.RuleID,
				RuleName:       skipped.RuleName,
				TargetType:     skipped.TargetType,
				WalletID:       skipped.WalletID,
				BeneficiaryID:  skipped.BeneficiaryID,
				AllocationType: domain.AllocationFixed,
				RequestedKobo:  skipped.RequestedKobo,
				ActualKobo:     0,
				Priority:       skipped.Priority,
				Status:         "skipped",
				SkipReason:     skipped.Reason,
			})
		}
		if len(cycleAllocs) > 0 {
			if err := tx.CreatePayCycleAllocations(ctx, cycleAllocs); err != nil {
				return err
			}
		}
		// Mark the incoming payment as split only when active rules were evaluated,
		// so payments arriving while rules are draft remain eligible for Run Now.
		if len(rules) > 0 {
			if err := tx.UpdateIncomingPaymentAllocated(ctx, in.UserID, payment.ID, payment.AmountKobo); err != nil {
				return err
			}
		}

		if err := tx.UpdateWalletBalances(ctx, mainWallet); err != nil {
			return err
		}

		completedAt := time.Now().UTC()
		cycle.AllocatedKobo = allocatedKobo
		cycle.UnallocatedKobo = payment.AmountKobo - allocatedKobo
		switch {
		case len(result.Transfers) > 0:
			cycle.Status = domain.PayCyclePending
		case result.KYCBlockedCount > 0 && allocatedKobo > 0:
			cycle.Status = domain.PayCyclePartiallyCompleted
		case result.KYCBlockedCount > 0 && allocatedKobo == 0:
			cycle.Status = domain.PayCycleFailed
		default:
			cycle.Status = plan.Status
		}
		cycle.CompletedAt = &completedAt
		if err := tx.UpdatePayCycle(ctx, cycle); err != nil {
			return err
		}

		if result.KYCBlockedCount > 0 {
			_ = tx.CreateNotification(ctx, domain.Notification{
				UserID:  in.UserID,
				Type:    "kyc_required",
				Title:   "KYC Required for Beneficiary Transfers",
				Message: fmt.Sprintf("Incoming salary %s was credited, but %d beneficiary transfer(s) were held pending KYC verification.", payment.AmountKobo.FormatNaira(), result.KYCBlockedCount),
				Channel: "in_app",
			})
		}

		_ = tx.CreateNotification(ctx, domain.Notification{
			UserID:  in.UserID,
			Type:    "salary_split_processed",
			Title:   "Salary Split Processed",
			Message: fmt.Sprintf("Processed %s: %s allocated, %s unallocated.", payment.AmountKobo.FormatNaira(), allocatedKobo.FormatNaira(), cycle.UnallocatedKobo.FormatNaira()),
			Channel: "in_app",
		})

		_ = tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       in.UserID,
			ActorType:    "system",
			Action:       "pay_cycle_processed",
			ResourceType: "pay_cycle",
			ResourceID:   cycle.ID,
			Metadata: map[string]any{
				"total_kobo":       payment.AmountKobo,
				"allocated_kobo":   allocatedKobo,
				"unallocated_kobo": cycle.UnallocatedKobo,
				"kyc_blocked":      result.KYCBlockedCount,
			},
		})

		result.PayCycle = cycle
		result.Plan = plan
		return nil
	}()
	return result, err
}

// CompleteTransfer settles a pending/processing transfer and posts the final payout ledger entry.
func (s *PayCycleService) CompleteTransfer(ctx context.Context, transferID, providerRef string) error {
	return s.store.WithTx(ctx, func(tx repository.TxStore) error {
		tr, err := tx.GetTransfer(ctx, transferID)
		if err != nil {
			return err
		}
		if tr.Status == domain.TransferSuccess {
			return nil
		}
		if tr.Status != domain.TransferPending && tr.Status != domain.TransferProcessing && tr.Status != domain.TransferRetrying {
			return fmt.Errorf("%w: cannot complete transfer in status %s", domain.ErrConflict, tr.Status)
		}

		mainWallet, err := tx.GetOrCreateMainWallet(ctx, tr.UserID)
		if err != nil {
			return err
		}
		if mainWallet.ReservedKobo < tr.AmountKobo {
			return domain.ErrInsufficientFunds
		}
		mainWallet.ReservedKobo -= tr.AmountKobo
		if err := tx.UpdateWalletBalances(ctx, mainWallet); err != nil {
			return err
		}

		mainResAcc, err := tx.GetOrCreateLedgerAccount(ctx, tr.UserID, domain.LedgerUserMainReserved)
		if err != nil {
			return err
		}
		extPayoutAcc, err := tx.GetOrCreateLedgerAccount(ctx, tr.UserID, domain.LedgerExternalPayout)
		if err != nil {
			return err
		}

		now := time.Now().UTC()
		if err := tx.PostLedgerTransaction(ctx, domain.LedgerTransaction{
			UserID:         tr.UserID,
			PayCycleID:     tr.PayCycleID,
			IdempotencyKey: "transfer_complete:" + tr.ID,
			Description:    "Beneficiary transfer settled",
			Reference:      providerRef,
			Entries: []domain.LedgerEntry{
				{LedgerAccountID: mainResAcc.ID, EntryType: domain.EntryDebit, AmountKobo: tr.AmountKobo},
				{LedgerAccountID: extPayoutAcc.ID, EntryType: domain.EntryCredit, AmountKobo: tr.AmountKobo},
			},
			CreatedAt: now,
		}); err != nil {
			return err
		}

		tr.Status = domain.TransferSuccess
		tr.ProviderReference = providerRef
		tr.CompletedAt = &now
		if err := tx.UpdateTransfer(ctx, tr); err != nil {
			return err
		}

		_ = tx.CreateNotification(ctx, domain.Notification{
			UserID:  tr.UserID,
			Type:    "transfer_success",
			Title:   "Transfer Completed",
			Message: fmt.Sprintf("Transfer of %s completed.", tr.AmountKobo.FormatNaira()),
			Channel: "in_app",
		})
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       tr.UserID,
			ActorType:    "system",
			Action:       "transfer_completed",
			ResourceType: "transfer",
			ResourceID:   tr.ID,
		})
	})
}

// FailTransfer marks a pending/processing transfer as failed and posts a compensating
// ledger transaction returning reserved funds to the user's main available balance.
func (s *PayCycleService) FailTransfer(ctx context.Context, transferID, reason string) error {
	return s.store.WithTx(ctx, func(tx repository.TxStore) error {
		tr, err := tx.GetTransfer(ctx, transferID)
		if err != nil {
			return err
		}
		if tr.Status == domain.TransferFailed {
			return nil
		}
		if tr.Status != domain.TransferPending && tr.Status != domain.TransferProcessing && tr.Status != domain.TransferRetrying {
			return fmt.Errorf("%w: cannot fail transfer in status %s", domain.ErrConflict, tr.Status)
		}

		mainWallet, err := tx.GetOrCreateMainWallet(ctx, tr.UserID)
		if err != nil {
			return err
		}
		if mainWallet.ReservedKobo < tr.AmountKobo {
			return domain.ErrInsufficientFunds
		}
		mainWallet.ReservedKobo -= tr.AmountKobo
		mainWallet.AvailableKobo += tr.AmountKobo
		if err := tx.UpdateWalletBalances(ctx, mainWallet); err != nil {
			return err
		}

		mainResAcc, err := tx.GetOrCreateLedgerAccount(ctx, tr.UserID, domain.LedgerUserMainReserved)
		if err != nil {
			return err
		}
		mainAvailAcc, err := tx.GetOrCreateLedgerAccount(ctx, tr.UserID, domain.LedgerUserMainAvailable)
		if err != nil {
			return err
		}

		now := time.Now().UTC()
		if err := tx.PostLedgerTransaction(ctx, domain.LedgerTransaction{
			UserID:         tr.UserID,
			PayCycleID:     tr.PayCycleID,
			IdempotencyKey: "transfer_fail_comp:" + tr.ID,
			Description:    "Compensating entry: release reserved funds for failed transfer",
			Reference:      tr.ID,
			Entries: []domain.LedgerEntry{
				{LedgerAccountID: mainResAcc.ID, EntryType: domain.EntryDebit, AmountKobo: tr.AmountKobo},
				{LedgerAccountID: mainAvailAcc.ID, EntryType: domain.EntryCredit, AmountKobo: tr.AmountKobo},
			},
			CreatedAt: now,
		}); err != nil {
			return err
		}

		tr.Status = domain.TransferFailed
		tr.FailureReason = reason
		tr.CompletedAt = &now
		if err := tx.UpdateTransfer(ctx, tr); err != nil {
			return err
		}

		_ = tx.CreateNotification(ctx, domain.Notification{
			UserID:  tr.UserID,
			Type:    "transfer_failed",
			Title:   "Transfer Failed",
			Message: fmt.Sprintf("Transfer of %s failed and funds were returned to your main balance.", tr.AmountKobo.FormatNaira()),
			Channel: "in_app",
		})
		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       tr.UserID,
			ActorType:    "system",
			Action:       "transfer_failed",
			ResourceType: "transfer",
			ResourceID:   tr.ID,
			Metadata:     map[string]any{"reason": reason},
		})
	})
}

// ReverseTransfer posts a compensating entry for a previously succeeded transfer that was reversed.
func (s *PayCycleService) ReverseTransfer(ctx context.Context, transferID, reason string) error {
	return s.store.WithTx(ctx, func(tx repository.TxStore) error {
		tr, err := tx.GetTransfer(ctx, transferID)
		if err != nil {
			return err
		}
		if tr.Status == domain.TransferReversed {
			return nil
		}
		if tr.Status != domain.TransferSuccess {
			return fmt.Errorf("%w: only successful transfers can be reversed (status=%s)", domain.ErrConflict, tr.Status)
		}

		mainWallet, err := tx.GetOrCreateMainWallet(ctx, tr.UserID)
		if err != nil {
			return err
		}
		mainWallet.AvailableKobo += tr.AmountKobo
		if err := tx.UpdateWalletBalances(ctx, mainWallet); err != nil {
			return err
		}

		extPayoutAcc, err := tx.GetOrCreateLedgerAccount(ctx, tr.UserID, domain.LedgerExternalPayout)
		if err != nil {
			return err
		}
		mainAvailAcc, err := tx.GetOrCreateLedgerAccount(ctx, tr.UserID, domain.LedgerUserMainAvailable)
		if err != nil {
			return err
		}

		now := time.Now().UTC()
		if err := tx.PostLedgerTransaction(ctx, domain.LedgerTransaction{
			UserID:         tr.UserID,
			PayCycleID:     tr.PayCycleID,
			IdempotencyKey: "transfer_reverse_comp:" + tr.ID,
			Description:    "Compensating entry: reverse settled transfer",
			Reference:      tr.ProviderReference,
			Entries: []domain.LedgerEntry{
				{LedgerAccountID: extPayoutAcc.ID, EntryType: domain.EntryDebit, AmountKobo: tr.AmountKobo},
				{LedgerAccountID: mainAvailAcc.ID, EntryType: domain.EntryCredit, AmountKobo: tr.AmountKobo},
			},
			CreatedAt: now,
		}); err != nil {
			return err
		}

		tr.Status = domain.TransferReversed
		tr.FailureReason = reason
		if err := tx.UpdateTransfer(ctx, tr); err != nil {
			return err
		}

		return tx.CreateAuditLog(ctx, domain.AuditLog{
			UserID:       tr.UserID,
			ActorType:    "system",
			Action:       "transfer_reversed",
			ResourceType: "transfer",
			ResourceID:   tr.ID,
			Metadata:     map[string]any{"reason": reason},
		})
	})
}

func generateServiceID(_ string) string {
	return repository.NewUUID()
}
