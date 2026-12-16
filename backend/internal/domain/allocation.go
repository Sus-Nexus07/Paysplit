package domain

import (
	"fmt"
	"sort"
)

const (
	MinRulePriority = 1
	MaxRulePriority = 10
)

// PlannedAllocation represents a single funded allocation computed by the engine.
type PlannedAllocation struct {
	RuleID        string
	RuleName      string
	TargetType    TargetType
	WalletID      string
	BeneficiaryID string
	AmountKobo    Kobo
	Priority      int
}

// SkippedAllocation represents a rule that could not be funded during execution.
type SkippedAllocation struct {
	RuleID        string
	RuleName      string
	TargetType    TargetType
	WalletID      string
	BeneficiaryID string
	RequestedKobo Kobo
	AvailableKobo Kobo
	Reason        string
	Priority      int
}

// AllocationPlan is the deterministic result of applying split rules to an incoming salary.
// Invariant: TotalAllocatedKobo + UnallocatedKobo == GrossAmountKobo.
type AllocationPlan struct {
	GrossAmountKobo    Kobo
	TotalAllocatedKobo Kobo
	UnallocatedKobo    Kobo
	Status             PayCycleStatus
	Allocations        []PlannedAllocation
	Skipped            []SkippedAllocation
}

// ValidateSplitRule checks that a single split rule is structurally and financially valid per FR-14/FR-15.
func ValidateSplitRule(rule SplitRule) error {
	if rule.Name == "" {
		return fmt.Errorf("%w: rule name is required", ErrInvalidRule)
	}
	if rule.Priority < MinRulePriority || rule.Priority > MaxRulePriority {
		return fmt.Errorf("%w: priority must be between %d and %d", ErrInvalidRule, MinRulePriority, MaxRulePriority)
	}
	if rule.Status != "" && rule.Status != RuleStatusDraft && rule.Status != RuleStatusActive && rule.Status != RuleStatusPaused {
		return fmt.Errorf("%w: invalid rule status %q", ErrInvalidRule, rule.Status)
	}

	switch rule.TargetType {
	case TargetSavings:
		if rule.BeneficiaryID != "" {
			return fmt.Errorf("%w: savings/wallet rule must not reference a beneficiary", ErrInvalidRule)
		}
	case TargetBeneficiary:
		if rule.BeneficiaryID == "" {
			return fmt.Errorf("%w: beneficiary rule requires beneficiary_id", ErrInvalidRule)
		}
		if rule.WalletID != "" {
			return fmt.Errorf("%w: beneficiary rule must not reference a wallet", ErrInvalidRule)
		}
	default:
		return fmt.Errorf("%w: unknown target_type %q", ErrInvalidRule, rule.TargetType)
	}

	switch rule.AllocationType {
	case AllocationFixed:
		if rule.FixedAmountKobo <= 0 || rule.FixedAmountKobo > MaxKoboAmount {
			return fmt.Errorf("%w: fixed allocation must be between 1 and %d kobo", ErrInvalidRule, MaxKoboAmount)
		}
		if rule.PercentageBps != 0 {
			return fmt.Errorf("%w: fixed allocation must have percentage_bps = 0", ErrInvalidRule)
		}
	case AllocationPercentage:
		if rule.PercentageBps <= 0 || rule.PercentageBps > MaxBasisPoints {
			return fmt.Errorf("%w: percentage_bps must be between 1 and %d", ErrInvalidRule, MaxBasisPoints)
		}
		if rule.FixedAmountKobo != 0 {
			return fmt.Errorf("%w: percentage allocation must have fixed_amount_kobo = 0", ErrInvalidRule)
		}
	default:
		return fmt.Errorf("%w: unknown allocation_type %q", ErrInvalidRule, rule.AllocationType)
	}

	return nil
}

// ValidateSplitRules validates a slice of rules, enforces at most one rule per destination,
// and ensures active percentage rules do not exceed 100% (10000 basis points) in total.
func ValidateSplitRules(rules []SplitRule) error {
	var totalActiveBps BasisPoints
	seenWallets := make(map[string]struct{})
	seenBeneficiaries := make(map[string]struct{})

	for _, r := range rules {
		if err := ValidateSplitRule(r); err != nil {
			return err
		}
		if r.WalletID != "" {
			if _, exists := seenWallets[r.WalletID]; exists {
				return fmt.Errorf("%w: wallet %s already has a split rule", ErrInvalidRule, r.WalletID)
			}
			seenWallets[r.WalletID] = struct{}{}
		}
		if r.BeneficiaryID != "" {
			if _, exists := seenBeneficiaries[r.BeneficiaryID]; exists {
				return fmt.Errorf("%w: beneficiary %s already has a split rule", ErrInvalidRule, r.BeneficiaryID)
			}
			seenBeneficiaries[r.BeneficiaryID] = struct{}{}
		}
		if r.IsRuleActive() && r.AllocationType == AllocationPercentage {
			totalActiveBps += r.PercentageBps
			if totalActiveBps > MaxBasisPoints {
				return fmt.Errorf("%w: total active percentage (%d bps) exceeds 100%% (%d bps)", ErrInvalidRule, totalActiveBps, MaxBasisPoints)
			}
		}
	}
	return nil
}

// CalculateAllocationPlan deterministically computes allocations in integer kobo per FR-15 and FR-19.
//
// Priority & Rounding Policy:
//  1. Active rules are sorted by (Priority ASC, CreatedAt ASC, ID ASC) where 1 is highest.
//  2. Percentage rules are calculated against the ORIGINAL GrossAmountKobo using overflow-safe
//     integer floor division (never reduced by earlier rules).
//  3. Rules are funded strictly in priority order. If remaining funds are less than a rule's
//     full requested amount, that rule is skipped with reason "skipped_insufficient_funds"
//     (never partially fulfilled) and evaluation continues with subsequent rules.
//  4. TotalAllocatedKobo + UnallocatedKobo always equals GrossAmountKobo.
//  5. Overall plan status is derived per FR-19: successful, partially_completed, or failed.
func CalculateAllocationPlan(grossAmount Kobo, rules []SplitRule) (AllocationPlan, error) {
	if grossAmount <= 0 || grossAmount > MaxKoboAmount {
		return AllocationPlan{}, fmt.Errorf("%w: gross amount must be between 1 and %d kobo", ErrInvalidAmount, MaxKoboAmount)
	}
	if err := ValidateSplitRules(rules); err != nil {
		return AllocationPlan{}, err
	}

	active := make([]SplitRule, 0, len(rules))
	for _, r := range rules {
		if r.IsRuleActive() {
			active = append(active, r)
		}
	}

	sort.SliceStable(active, func(i, j int) bool {
		if active[i].Priority != active[j].Priority {
			return active[i].Priority < active[j].Priority
		}
		if !active[i].CreatedAt.Equal(active[j].CreatedAt) {
			return active[i].CreatedAt.Before(active[j].CreatedAt)
		}
		return active[i].ID < active[j].ID
	})

	plan := AllocationPlan{
		GrossAmountKobo: grossAmount,
	}

	remaining := grossAmount
	for _, r := range active {
		var target Kobo
		var err error
		if r.AllocationType == AllocationFixed {
			target = r.FixedAmountKobo
		} else {
			target, err = grossAmount.PercentageOf(r.PercentageBps)
			if err != nil {
				return AllocationPlan{}, err
			}
		}

		if target <= 0 {
			plan.Skipped = append(plan.Skipped, SkippedAllocation{
				RuleID:        r.ID,
				RuleName:      r.Name,
				TargetType:    r.TargetType,
				WalletID:      r.WalletID,
				BeneficiaryID: r.BeneficiaryID,
				RequestedKobo: target,
				AvailableKobo: remaining,
				Reason:        "zero_rounded_amount",
				Priority:      r.Priority,
			})
			continue
		}

		if remaining < target {
			plan.Skipped = append(plan.Skipped, SkippedAllocation{
				RuleID:        r.ID,
				RuleName:      r.Name,
				TargetType:    r.TargetType,
				WalletID:      r.WalletID,
				BeneficiaryID: r.BeneficiaryID,
				RequestedKobo: target,
				AvailableKobo: remaining,
				Reason:        "skipped_insufficient_funds",
				Priority:      r.Priority,
			})
			continue
		}

		remaining -= target
		plan.TotalAllocatedKobo += target
		plan.Allocations = append(plan.Allocations, PlannedAllocation{
			RuleID:        r.ID,
			RuleName:      r.Name,
			TargetType:    r.TargetType,
			WalletID:      r.WalletID,
			BeneficiaryID: r.BeneficiaryID,
			AmountKobo:    target,
			Priority:      r.Priority,
		})
	}

	plan.UnallocatedKobo = remaining
	if plan.TotalAllocatedKobo+plan.UnallocatedKobo != grossAmount {
		return AllocationPlan{}, fmt.Errorf("%w: conservation invariant violated", ErrUnbalancedLedger)
	}

	switch {
	case len(active) == 0:
		plan.Status = PayCycleSuccessful
	case len(plan.Allocations) == 0 && len(plan.Skipped) > 0:
		plan.Status = PayCycleFailed
	case len(plan.Allocations) > 0 && len(plan.Skipped) > 0:
		plan.Status = PayCyclePartiallyCompleted
	default:
		plan.Status = PayCycleSuccessful
	}

	return plan, nil
}
