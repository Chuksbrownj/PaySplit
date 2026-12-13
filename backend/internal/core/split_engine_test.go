package core

import (
	"testing"
	"time"
)

func TestCalculateSplitPlan_PRDExample(t *testing.T) {
	now := time.Now().UTC()
	salary := int64(60_000_000) // ₦600,000 in kobo

	rules := []SplitRuleSpec{
		{RuleID: "r4", RuleName: "Savings", DestinationType: "wallet", DestinationID: "w1", DestinationLabel: "Savings", RuleType: "fixed", FixedAmountKobo: 20_000_000, Priority: 4, CreatedAt: now},
		{RuleID: "r1", RuleName: "Tithe", DestinationType: "beneficiary", DestinationID: "b1", DestinationLabel: "Church", RuleType: "percentage", PercentageBps: 1000, Priority: 1, CreatedAt: now},
		{RuleID: "r3", RuleName: "Brother", DestinationType: "beneficiary", DestinationID: "b3", DestinationLabel: "Brother", RuleType: "fixed", FixedAmountKobo: 5_000_000, Priority: 3, CreatedAt: now},
		{RuleID: "r2", RuleName: "Mom", DestinationType: "beneficiary", DestinationID: "b2", DestinationLabel: "Mother", RuleType: "fixed", FixedAmountKobo: 10_000_000, Priority: 2, CreatedAt: now},
	}

	plan := CalculateSplitPlan(salary, salary, rules)

	if plan.TotalAllocatedKobo != 41_000_000 {
		t.Fatalf("expected 41000000 allocated, got %d", plan.TotalAllocatedKobo)
	}
	if plan.RemainderKobo != 19_000_000 {
		t.Fatalf("expected 19000000 remainder, got %d", plan.RemainderKobo)
	}
	if plan.Items[0].RuleID != "r1" || plan.Items[0].AllocatedKobo != 6_000_000 {
		t.Fatalf("expected r1 first with 6000000, got %+v", plan.Items[0])
	}
}

func TestCalculateSplitPlan_PercentageUsesOriginalSalary(t *testing.T) {
	now := time.Now().UTC()
	salary := int64(50_000_000) // ₦500,000

	rules := []SplitRuleSpec{
		{RuleID: "r1", RuleName: "Rent Fixed", RuleType: "fixed", FixedAmountKobo: 20_000_000, Priority: 1, CreatedAt: now},
		{RuleID: "r2", RuleName: "10% Savings", RuleType: "percentage", PercentageBps: 1000, Priority: 2, CreatedAt: now.Add(time.Second)},
	}

	plan := CalculateSplitPlan(salary, salary, rules)

	// 10% of original 50,000,000 = 5,000,000 (not 10% of remaining 30,000,000).
	if plan.Items[1].RequestedKobo != 5_000_000 || plan.Items[1].AllocatedKobo != 5_000_000 {
		t.Fatalf("expected percentage on original salary (5000000), got %+v", plan.Items[1])
	}
	if plan.TotalAllocatedKobo+plan.RemainderKobo != salary {
		t.Fatal("money conservation invariant violated")
	}
}

func TestCalculateSplitPlan_SkipInsufficientAndContinue(t *testing.T) {
	now := time.Now().UTC()
	salary := int64(10_000_000) // ₦100,000

	rules := []SplitRuleSpec{
		{RuleID: "r1", RuleName: "Rent", RuleType: "fixed", FixedAmountKobo: 6_000_000, Priority: 1, CreatedAt: now},
		{RuleID: "r2", RuleName: "Car", RuleType: "fixed", FixedAmountKobo: 7_000_000, Priority: 2, CreatedAt: now.Add(time.Second)},
		{RuleID: "r3", RuleName: "Data", RuleType: "fixed", FixedAmountKobo: 2_500_000, Priority: 3, CreatedAt: now.Add(2 * time.Second)},
	}

	plan := CalculateSplitPlan(salary, salary, rules)

	if plan.Items[0].Status != "allocated" || plan.Items[0].AllocatedKobo != 6_000_000 {
		t.Fatalf("expected r1 allocated, got %+v", plan.Items[0])
	}
	if plan.Items[1].Status != "skipped" || plan.Items[1].AllocatedKobo != 0 {
		t.Fatalf("expected r2 skipped without partial payout, got %+v", plan.Items[1])
	}
	if plan.Items[2].Status != "allocated" || plan.Items[2].AllocatedKobo != 2_500_000 {
		t.Fatalf("expected r3 to still execute and allocate 2500000, got %+v", plan.Items[2])
	}
	if plan.RemainderKobo != 1_500_000 {
		t.Fatalf("expected remainder 1500000, got %d", plan.RemainderKobo)
	}
}

func TestCalculateSplitPlan_EqualPriorityTieBreakAndRounding(t *testing.T) {
	t0 := time.Now().UTC()
	t1 := t0.Add(time.Minute)
	salary := int64(101) // 101 kobo to test integer floor rounding

	rules := []SplitRuleSpec{
		{RuleID: "later", RuleName: "Later", RuleType: "percentage", PercentageBps: 3333, Priority: 1, CreatedAt: t1},
		{RuleID: "earlier", RuleName: "Earlier", RuleType: "percentage", PercentageBps: 3333, Priority: 1, CreatedAt: t0},
	}

	plan := CalculateSplitPlan(salary, salary, rules)

	if plan.Items[0].RuleID != "earlier" {
		t.Fatalf("expected earlier created rule first on priority tie, got %s", plan.Items[0].RuleID)
	}
	if plan.TotalAllocatedKobo+plan.RemainderKobo != salary {
		t.Fatalf("conservation invariant failed: allocated %d + remainder %d != %d", plan.TotalAllocatedKobo, plan.RemainderKobo, salary)
	}
}
