package domain

import (
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"
)

func TestCalculateAllocationPlan_TableDriven(t *testing.T) {
	baseTime := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	tests := []struct {
		name           string
		gross          Kobo
		rules          []SplitRule
		wantErr        error
		wantStatus     PayCycleStatus
		wantAllocated  Kobo
		wantUnalloc    Kobo
		wantOrder      []string
		wantSkippedIDs []string
	}{
		{
			name:  "PRD mixed example (10% + 100k + 50k + 200k out of 600k)",
			gross: NairaToKobo(600_000),
			rules: []SplitRule{
				{ID: "r1", Name: "10% Savings", TargetType: TargetSavings, WalletID: "w1", AllocationType: AllocationPercentage, PercentageBps: 1000, Priority: 1, Status: RuleStatusActive, CreatedAt: baseTime},
				{ID: "r2", Name: "Mother", TargetType: TargetBeneficiary, BeneficiaryID: "b1", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(100_000), Priority: 2, Status: RuleStatusActive, CreatedAt: baseTime},
				{ID: "r3", Name: "Brother", TargetType: TargetBeneficiary, BeneficiaryID: "b2", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(50_000), Priority: 3, Status: RuleStatusActive, CreatedAt: baseTime},
				{ID: "r4", Name: "Extra Savings", TargetType: TargetSavings, WalletID: "w2", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(200_000), Priority: 4, Status: RuleStatusActive, CreatedAt: baseTime},
			},
			wantStatus:    PayCycleSuccessful,
			wantAllocated: NairaToKobo(410_000),
			wantUnalloc:   NairaToKobo(190_000),
			wantOrder:     []string{"r1", "r2", "r3", "r4"},
		},
		{
			name:  "fixed only",
			gross: NairaToKobo(100_000),
			rules: []SplitRule{
				{ID: "f1", Name: "Rent", TargetType: TargetSavings, WalletID: "w1", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(40_000), Priority: 1, Status: RuleStatusActive, CreatedAt: baseTime},
				{ID: "f2", Name: "Food", TargetType: TargetBeneficiary, BeneficiaryID: "b1", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(25_000), Priority: 2, Status: RuleStatusActive, CreatedAt: baseTime},
			},
			wantStatus:    PayCycleSuccessful,
			wantAllocated: NairaToKobo(65_000),
			wantUnalloc:   NairaToKobo(35_000),
			wantOrder:     []string{"f1", "f2"},
		},
		{
			name:  "percentage uses original gross salary base (not reduced by earlier rules)",
			gross: NairaToKobo(100_000),
			rules: []SplitRule{
				{ID: "f1", Name: "Fixed 50k", TargetType: TargetSavings, WalletID: "w1", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(50_000), Priority: 1, Status: RuleStatusActive, CreatedAt: baseTime},
				{ID: "p1", Name: "20% of original 100k = 20k", TargetType: TargetSavings, WalletID: "w2", AllocationType: AllocationPercentage, PercentageBps: 2000, Priority: 2, Status: RuleStatusActive, CreatedAt: baseTime},
			},
			wantStatus:    PayCycleSuccessful,
			wantAllocated: NairaToKobo(70_000),
			wantUnalloc:   NairaToKobo(30_000),
			wantOrder:     []string{"f1", "p1"},
		},
		{
			name:  "priority ties broken by earlier CreatedAt then ID",
			gross: NairaToKobo(100_000),
			rules: []SplitRule{
				{ID: "b", Name: "Same time ID b", TargetType: TargetSavings, WalletID: "w1", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(10_000), Priority: 1, Status: RuleStatusActive, CreatedAt: baseTime.Add(time.Minute)},
				{ID: "a", Name: "Same time ID a", TargetType: TargetSavings, WalletID: "w2", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(10_000), Priority: 1, Status: RuleStatusActive, CreatedAt: baseTime.Add(time.Minute)},
				{ID: "c", Name: "Earlier CreatedAt", TargetType: TargetSavings, WalletID: "w3", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(10_000), Priority: 1, Status: RuleStatusActive, CreatedAt: baseTime},
			},
			wantStatus:    PayCycleSuccessful,
			wantAllocated: NairaToKobo(30_000),
			wantUnalloc:   NairaToKobo(70_000),
			wantOrder:     []string{"c", "a", "b"},
		},
		{
			name:  "insufficient funds skips full rule and continues evaluating later rules (partially_completed)",
			gross: NairaToKobo(150_000),
			rules: []SplitRule{
				{ID: "r1", Name: "10% Savings", TargetType: TargetSavings, WalletID: "w1", AllocationType: AllocationPercentage, PercentageBps: 1000, Priority: 1, Status: RuleStatusActive, CreatedAt: baseTime},
				{ID: "r2", Name: "Mother", TargetType: TargetBeneficiary, BeneficiaryID: "b1", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(100_000), Priority: 2, Status: RuleStatusActive, CreatedAt: baseTime},
				{ID: "r3", Name: "Brother", TargetType: TargetBeneficiary, BeneficiaryID: "b2", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(50_000), Priority: 3, Status: RuleStatusActive, CreatedAt: baseTime},
				{ID: "r4", Name: "Small Buffer", TargetType: TargetSavings, WalletID: "w2", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(20_000), Priority: 4, Status: RuleStatusActive, CreatedAt: baseTime},
			},
			wantStatus:     PayCyclePartiallyCompleted,
			wantAllocated:  NairaToKobo(135_000),
			wantUnalloc:    NairaToKobo(15_000),
			wantOrder:      []string{"r1", "r2", "r4"},
			wantSkippedIDs: []string{"r3"},
		},
		{
			name:  "all active rules skipped yields failed status",
			gross: NairaToKobo(10_000),
			rules: []SplitRule{
				{ID: "r1", Name: "Big Fixed", TargetType: TargetSavings, WalletID: "w1", AllocationType: AllocationFixed, FixedAmountKobo: NairaToKobo(50_000), Priority: 1, Status: RuleStatusActive, CreatedAt: baseTime},
			},
			wantStatus:     PayCycleFailed,
			wantAllocated:  0,
			wantUnalloc:    NairaToKobo(10_000),
			wantSkippedIDs: []string{"r1"},
		},
		{
			name:  "deterministic floor rounding preserves conservation",
			gross: 100, // ₦1.00 = 100 kobo
			rules: []SplitRule{
				{ID: "p1", Name: "33.33%", TargetType: TargetSavings, WalletID: "w1", AllocationType: AllocationPercentage, PercentageBps: 3333, Priority: 1, Status: RuleStatusActive, CreatedAt: baseTime},
				{ID: "p2", Name: "33.33%", TargetType: TargetBeneficiary, BeneficiaryID: "b1", AllocationType: AllocationPercentage, PercentageBps: 3333, Priority: 2, Status: RuleStatusActive, CreatedAt: baseTime},
			},
			wantStatus:    PayCycleSuccessful,
			wantAllocated: 66,
			wantUnalloc:   34,
			wantOrder:     []string{"p1", "p2"},
		},
		{
			name:    "zero salary rejected",
			gross:   0,
			rules:   nil,
			wantErr: ErrInvalidAmount,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := CalculateAllocationPlan(tc.gross, tc.rules)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected error %v, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if plan.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", plan.Status, tc.wantStatus)
			}
			if plan.TotalAllocatedKobo != tc.wantAllocated {
				t.Fatalf("allocated = %d, want %d", plan.TotalAllocatedKobo, tc.wantAllocated)
			}
			if plan.UnallocatedKobo != tc.wantUnalloc {
				t.Fatalf("unallocated = %d, want %d", plan.UnallocatedKobo, tc.wantUnalloc)
			}
			if plan.TotalAllocatedKobo+plan.UnallocatedKobo != tc.gross {
				t.Fatalf("conservation invariant violated: %d + %d != %d", plan.TotalAllocatedKobo, plan.UnallocatedKobo, tc.gross)
			}
			if len(tc.wantOrder) > 0 {
				if len(plan.Allocations) != len(tc.wantOrder) {
					t.Fatalf("allocations len = %d, want %d", len(plan.Allocations), len(tc.wantOrder))
				}
				for i, id := range tc.wantOrder {
					if plan.Allocations[i].RuleID != id {
						t.Fatalf("alloc[%d] = %s, want %s", i, plan.Allocations[i].RuleID, id)
					}
				}
			}
			if len(tc.wantSkippedIDs) > 0 {
				if len(plan.Skipped) != len(tc.wantSkippedIDs) {
					t.Fatalf("skipped len = %d, want %d", len(plan.Skipped), len(tc.wantSkippedIDs))
				}
				for i, id := range tc.wantSkippedIDs {
					if plan.Skipped[i].RuleID != id || plan.Skipped[i].Reason != "skipped_insufficient_funds" {
						t.Fatalf("skipped[%d] = %+v, want rule %s with skipped_insufficient_funds", i, plan.Skipped[i], id)
					}
				}
			}
		})
	}
}

func TestCalculateAllocationPlan_ValidationRejectsInvalidConfigs(t *testing.T) {
	now := time.Now().UTC()

	t.Run("active percentages exceeding 100 percent rejected", func(t *testing.T) {
		rules := []SplitRule{
			{ID: "p1", Name: "60%", TargetType: TargetSavings, WalletID: "w1", AllocationType: AllocationPercentage, PercentageBps: 6000, Priority: 1, Status: RuleStatusActive, CreatedAt: now},
			{ID: "p2", Name: "50%", TargetType: TargetSavings, WalletID: "w2", AllocationType: AllocationPercentage, PercentageBps: 5000, Priority: 2, Status: RuleStatusActive, CreatedAt: now},
		}
		if _, err := CalculateAllocationPlan(NairaToKobo(10_000), rules); !errors.Is(err, ErrInvalidRule) {
			t.Fatalf("expected ErrInvalidRule, got %v", err)
		}
	})

	t.Run("duplicate rule for same wallet or beneficiary rejected", func(t *testing.T) {
		dupWallet := []SplitRule{
			{ID: "r1", Name: "W1 A", TargetType: TargetSavings, WalletID: "w1", AllocationType: AllocationFixed, FixedAmountKobo: 1000, Priority: 1, Status: RuleStatusActive},
			{ID: "r2", Name: "W1 B", TargetType: TargetSavings, WalletID: "w1", AllocationType: AllocationFixed, FixedAmountKobo: 2000, Priority: 2, Status: RuleStatusActive},
		}
		if err := ValidateSplitRules(dupWallet); !errors.Is(err, ErrInvalidRule) {
			t.Fatalf("expected ErrInvalidRule for duplicate wallet rule, got %v", err)
		}
	})

	t.Run("priority out of 1..10 rejected", func(t *testing.T) {
		for _, p := range []int{0, 11} {
			r := SplitRule{ID: "p", Name: "Bad Priority", TargetType: TargetSavings, WalletID: "w1", AllocationType: AllocationFixed, FixedAmountKobo: 1000, Priority: p, Status: RuleStatusActive}
			if err := ValidateSplitRule(r); !errors.Is(err, ErrInvalidRule) {
				t.Fatalf("expected ErrInvalidRule for priority %d, got %v", p, err)
			}
		}
	})
}

func TestCalculateAllocationPlan_PropertyConservationAndBounds(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	baseTime := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	for trial := 0; trial < 500; trial++ {
		gross := Kobo(rng.Int63n(50_000_000_00) + 1) // 1 kobo up to ₦50,000,000
		numRules := rng.Intn(8) + 1
		rules := make([]SplitRule, 0, numRules)
		var usedBps BasisPoints

		for i := 0; i < numRules; i++ {
			id := fmt.Sprintf("r_%d_%d", trial, i)
			priority := rng.Intn(MaxRulePriority) + MinRulePriority
			createdAt := baseTime.Add(time.Duration(rng.Intn(100)) * time.Second)
			r := SplitRule{
				ID:        id,
				Name:      id,
				Priority:  priority,
				Status:    RuleStatusActive,
				CreatedAt: createdAt,
			}
			if i%2 == 0 {
				r.TargetType = TargetSavings
				r.WalletID = "w_" + id
			} else {
				r.TargetType = TargetBeneficiary
				r.BeneficiaryID = "b_" + id
			}

			if rng.Intn(2) == 0 && usedBps < MaxBasisPoints {
				maxRem := int64(MaxBasisPoints - usedBps)
				bps := BasisPoints(rng.Int63n(maxRem) + 1)
				usedBps += bps
				r.AllocationType = AllocationPercentage
				r.PercentageBps = bps
			} else {
				r.AllocationType = AllocationFixed
				r.FixedAmountKobo = Kobo(rng.Int63n(int64(gross)*2) + 1)
			}
			rules = append(rules, r)
		}

		plan, err := CalculateAllocationPlan(gross, rules)
		if err != nil {
			t.Fatalf("trial %d failed unexpectedly: %v", trial, err)
		}
		if plan.TotalAllocatedKobo < 0 || plan.UnallocatedKobo < 0 {
			t.Fatalf("trial %d produced negative balance: %+v", trial, plan)
		}
		if plan.TotalAllocatedKobo > gross {
			t.Fatalf("trial %d over-allocated: %d > %d", trial, plan.TotalAllocatedKobo, gross)
		}
		if plan.TotalAllocatedKobo+plan.UnallocatedKobo != gross {
			t.Fatalf("trial %d conservation violated: %d + %d != %d", trial, plan.TotalAllocatedKobo, plan.UnallocatedKobo, gross)
		}
	}
}
