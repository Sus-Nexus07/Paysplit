package domain

import (
	"errors"
	"testing"
	"time"
)

func TestCalculateAllocationPlan_PromptExample(t *testing.T) {
	now := time.Now().UTC()
	rules := []SplitRule{
		{ID: "r1", Name: "10% Savings", TargetType: TargetSavings, AllocationType: AllocationPercentage, PercentageBps: 1000, Priority: 1, IsActive: true, CreatedAt: now},
		{ID: "r2", Name: "Mother", TargetType: TargetBeneficiary, BeneficiaryID: "ben_mom", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(100_000), Priority: 2, IsActive: true, CreatedAt: now},
		{ID: "r3", Name: "Brother", TargetType: TargetBeneficiary, BeneficiaryID: "ben_bro", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(50_000), Priority: 3, IsActive: true, CreatedAt: now},
		{ID: "r4", Name: "Extra Savings", TargetType: TargetSavings, AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(200_000), Priority: 4, IsActive: true, CreatedAt: now},
	}

	gross := NairaToKobo(600_000)
	plan, err := CalculateAllocationPlan(gross, rules)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(plan.Allocations) != 4 {
		t.Fatalf("expected 4 allocations, got %d", len(plan.Allocations))
	}
	if plan.TotalAllocatedKobo != NairaToKobo(410_000) {
		t.Fatalf("expected total allocated 410000 NGN, got %s", plan.TotalAllocatedKobo.FormatNaira())
	}
	if plan.UnallocatedKobo != NairaToKobo(190_000) {
		t.Fatalf("expected unallocated 190000 NGN, got %s", plan.UnallocatedKobo.FormatNaira())
	}
}

func TestCalculateAllocationPlan_PriorityAndInsufficientFunds(t *testing.T) {
	now := time.Now().UTC()
	rules := []SplitRule{
		{ID: "r3", Name: "Brother", TargetType: TargetBeneficiary, BeneficiaryID: "ben_bro", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(50_000), Priority: 3, IsActive: true, CreatedAt: now},
		{ID: "r1", Name: "10% Savings", TargetType: TargetSavings, AllocationType: AllocationPercentage, PercentageBps: 1000, Priority: 1, IsActive: true, CreatedAt: now},
		{ID: "r2", Name: "Mother", TargetType: TargetBeneficiary, BeneficiaryID: "ben_mom", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(100_000), Priority: 2, IsActive: true, CreatedAt: now},
		{ID: "r4", Name: "Small Buffer", TargetType: TargetSavings, AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(20_000), Priority: 4, IsActive: true, CreatedAt: now},
	}

	// Gross = 150,000 NGN:
	// Priority 1 (10% = 15,000) -> remaining 135,000
	// Priority 2 (100,000)      -> remaining 35,000
	// Priority 3 (50,000)       -> skipped (insufficient_funds)
	// Priority 4 (20,000)       -> funded! remaining 15,000 unallocated
	gross := NairaToKobo(150_000)
	plan, err := CalculateAllocationPlan(gross, rules)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(plan.Allocations) != 3 {
		t.Fatalf("expected 3 funded allocations, got %d", len(plan.Allocations))
	}
	if plan.Allocations[0].RuleID != "r1" || plan.Allocations[1].RuleID != "r2" || plan.Allocations[2].RuleID != "r4" {
		t.Fatalf("unexpected priority execution order: %+v", plan.Allocations)
	}
	if len(plan.Skipped) != 1 || plan.Skipped[0].RuleID != "r3" || plan.Skipped[0].Reason != "insufficient_funds" {
		t.Fatalf("expected r3 skipped for insufficient_funds, got %+v", plan.Skipped)
	}
	if plan.TotalAllocatedKobo+plan.UnallocatedKobo != gross {
		t.Fatalf("conservation invariant violated: %d + %d != %d", plan.TotalAllocatedKobo, plan.UnallocatedKobo, gross)
	}
}

func TestCalculateAllocationPlan_RoundingAndValidation(t *testing.T) {
	now := time.Now().UTC()

	t.Run("deterministic floor rounding preserves conservation", func(t *testing.T) {
		rules := []SplitRule{
			{ID: "p1", Name: "Third A", TargetType: TargetSavings, AllocationType: AllocationPercentage, PercentageBps: 3333, Priority: 1, IsActive: true, CreatedAt: now},
			{ID: "p2", Name: "Third B", TargetType: TargetBeneficiary, BeneficiaryID: "b1", AllocationType: AllocationPercentage, PercentageBps: 3333, Priority: 2, IsActive: true, CreatedAt: now},
		}
		plan, err := CalculateAllocationPlan(100, rules) // 100 kobo
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if plan.Allocations[0].AmountKobo != 33 || plan.Allocations[1].AmountKobo != 33 {
			t.Fatalf("expected 33 kobo each, got %+v", plan.Allocations)
		}
		if plan.UnallocatedKobo != 34 {
			t.Fatalf("expected 34 kobo unallocated, got %d", plan.UnallocatedKobo)
		}
	})

	t.Run("active percentages exceeding 100 percent rejected", func(t *testing.T) {
		rules := []SplitRule{
			{ID: "p1", Name: "60%", TargetType: TargetSavings, AllocationType: AllocationPercentage, PercentageBps: 6000, Priority: 1, IsActive: true, CreatedAt: now},
			{ID: "p2", Name: "50%", TargetType: TargetSavings, AllocationType: AllocationPercentage, PercentageBps: 5000, Priority: 2, IsActive: true, CreatedAt: now},
		}
		_, err := CalculateAllocationPlan(NairaToKobo(10_000), rules)
		if !errors.Is(err, ErrInvalidRule) {
			t.Fatalf("expected ErrInvalidRule, got %v", err)
		}
	})

	t.Run("inactive rule over 100 percent combined does not trigger when inactive", func(t *testing.T) {
		rules := []SplitRule{
			{ID: "p1", Name: "60%", TargetType: TargetSavings, AllocationType: AllocationPercentage, PercentageBps: 6000, Priority: 1, IsActive: true, CreatedAt: now},
			{ID: "p2", Name: "50% inactive", TargetType: TargetSavings, AllocationType: AllocationPercentage, PercentageBps: 5000, Priority: 2, IsActive: false, CreatedAt: now},
		}
		plan, err := CalculateAllocationPlan(NairaToKobo(10_000), rules)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if plan.TotalAllocatedKobo != NairaToKobo(6_000) {
			t.Fatalf("expected 6000 NGN allocated, got %s", plan.TotalAllocatedKobo.FormatNaira())
		}
	})

	t.Run("zero and invalid rules rejected", func(t *testing.T) {
		badRules := []SplitRule{
			{ID: "z1", Name: "Zero fixed", TargetType: TargetSavings, AllocationType: AllocationFixed, FixedAmountKobo: 0, Priority: 1, IsActive: true},
			{ID: "b1", Name: "Missing ben", TargetType: TargetBeneficiary, AllocationType: AllocationFixed, FixedAmountKobo: 100, Priority: 1, IsActive: true},
		}
		for _, r := range badRules {
			if err := ValidateSplitRule(r); !errors.Is(err, ErrInvalidRule) {
				t.Fatalf("expected ErrInvalidRule for %+v, got %v", r, err)
			}
		}
	})
}
