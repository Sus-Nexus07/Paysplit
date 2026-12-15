package domain

import (
	"fmt"
	"sort"
)

// PlannedAllocation represents a single funded allocation computed by the engine.
type PlannedAllocation struct {
	RuleID        string
	RuleName      string
	TargetType    TargetType
	BeneficiaryID string
	AmountKobo    Kobo
	Priority      int
}

// SkippedAllocation represents a rule that could not be funded during execution.
type SkippedAllocation struct {
	RuleID        string
	RuleName      string
	TargetType    TargetType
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
	Allocations        []PlannedAllocation
	Skipped            []SkippedAllocation
}

// ValidateSplitRule checks that a single split rule is structurally and financially valid.
func ValidateSplitRule(rule SplitRule) error {
	if rule.Name == "" {
		return fmt.Errorf("%w: rule name is required", ErrInvalidRule)
	}
	if rule.Priority < 0 {
		return fmt.Errorf("%w: priority must be non-negative", ErrInvalidRule)
	}

	switch rule.TargetType {
	case TargetSavings:
		if rule.BeneficiaryID != "" {
			return fmt.Errorf("%w: savings rule must not reference a beneficiary", ErrInvalidRule)
		}
	case TargetBeneficiary:
		if rule.BeneficiaryID == "" {
			return fmt.Errorf("%w: beneficiary rule requires beneficiary_id", ErrInvalidRule)
		}
	default:
		return fmt.Errorf("%w: unknown target_type %q", ErrInvalidRule, rule.TargetType)
	}

	switch rule.AllocationType {
	case AllocationFixed:
		if rule.FixedAmountKobo <= 0 {
			return fmt.Errorf("%w: fixed allocation must be greater than zero kobo", ErrInvalidRule)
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

// ValidateSplitRules validates a slice of rules and ensures active percentage rules
// do not exceed 100% (10000 basis points) in total.
func ValidateSplitRules(rules []SplitRule) error {
	var totalActiveBps BasisPoints
	for _, r := range rules {
		if err := ValidateSplitRule(r); err != nil {
			return err
		}
		if r.IsActive && r.AllocationType == AllocationPercentage {
			totalActiveBps += r.PercentageBps
			if totalActiveBps > MaxBasisPoints {
				return fmt.Errorf("%w: total active percentage (%d bps) exceeds 100%% (%d bps)", ErrInvalidRule, totalActiveBps, MaxBasisPoints)
			}
		}
	}
	return nil
}

// CalculateAllocationPlan deterministically computes allocations in integer kobo.
//
// Priority & Rounding Policy:
//  1. Active rules are sorted by (Priority ASC, CreatedAt ASC, ID ASC).
//  2. Percentage rules are calculated against GrossAmountKobo using integer floor division.
//  3. Rules are funded strictly in priority order. If remaining funds are less than a rule's
//     target amount, that rule is skipped with reason "insufficient_funds" (no partial transfers)
//     and remaining funds stay available for lower-priority rules or remain unallocated.
//  4. TotalAllocatedKobo + UnallocatedKobo always equals GrossAmountKobo.
func CalculateAllocationPlan(grossAmount Kobo, rules []SplitRule) (AllocationPlan, error) {
	if grossAmount <= 0 {
		return AllocationPlan{}, fmt.Errorf("%w: gross amount must be positive", ErrInvalidAmount)
	}
	if err := ValidateSplitRules(rules); err != nil {
		return AllocationPlan{}, err
	}

	active := make([]SplitRule, 0, len(rules))
	for _, r := range rules {
		if r.IsActive {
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

		// If a tiny gross amount floors a percentage rule to 0 kobo, skip cleanly.
		if target <= 0 {
			plan.Skipped = append(plan.Skipped, SkippedAllocation{
				RuleID:        r.ID,
				RuleName:      r.Name,
				TargetType:    r.TargetType,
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
				BeneficiaryID: r.BeneficiaryID,
				RequestedKobo: target,
				AvailableKobo: remaining,
				Reason:        "insufficient_funds",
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
			BeneficiaryID: r.BeneficiaryID,
			AmountKobo:    target,
			Priority:      r.Priority,
		})
	}

	plan.UnallocatedKobo = remaining
	if plan.TotalAllocatedKobo+plan.UnallocatedKobo != grossAmount {
		return AllocationPlan{}, fmt.Errorf("%w: conservation invariant violated", ErrUnbalancedLedger)
	}

	return plan, nil
}
