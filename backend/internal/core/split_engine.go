package core

import (
	"fmt"
	"sort"
	"time"
)

// SplitRuleSpec describes a single rule evaluated by the pure allocation engine.
type SplitRuleSpec struct {
	RuleID           string
	RuleName         string
	DestinationType  string
	DestinationID    string
	DestinationLabel string
	RuleType         string
	FixedAmountKobo  int64
	PercentageBps    int
	Priority         int
	CreatedAt        time.Time
}

// AllocationDecision records the deterministic outcome for one rule.
type AllocationDecision struct {
	RuleID             string `json:"rule_id"`
	RuleName           string `json:"rule_name"`
	DestinationType    string `json:"destination_type"`
	DestinationID      string `json:"destination_id"`
	DestinationLabel   string `json:"destination_label"`
	Priority           int    `json:"priority"`
	RequestedKobo      int64  `json:"requested_amount_kobo"`
	AllocatedKobo      int64  `json:"allocated_amount_kobo"`
	Status             string `json:"status"`
	SkipReason         string `json:"skip_reason,omitempty"`
	RemainingAfterKobo int64  `json:"remaining_after_kobo"`
}

// SplitPlan holds the complete deterministic allocation breakdown in minor units.
type SplitPlan struct {
	OriginalSalaryKobo  int64                `json:"original_salary_kobo"`
	AvailableBeforeKobo int64                `json:"available_before_kobo"`
	TotalAllocatedKobo  int64                `json:"total_allocated_kobo"`
	RemainderKobo       int64                `json:"remainder_kobo"`
	Items               []AllocationDecision `json:"items"`
}

// CalculateSplitPlan computes deterministic Kobo allocations using FR-15 and FR-19 rules.
func CalculateSplitPlan(originalSalaryKobo, availableFundsKobo int64, rules []SplitRuleSpec) SplitPlan {
	sorted := make([]SplitRuleSpec, len(rules))
	copy(sorted, rules)

	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Priority != sorted[j].Priority {
			return sorted[i].Priority < sorted[j].Priority
		}
		if !sorted[i].CreatedAt.Equal(sorted[j].CreatedAt) {
			return sorted[i].CreatedAt.Before(sorted[j].CreatedAt)
		}
		return sorted[i].RuleID < sorted[j].RuleID
	})

	remaining := availableFundsKobo
	if remaining < 0 {
		remaining = 0
	}

	var totalAllocated int64
	items := make([]AllocationDecision, 0, len(sorted))

	for _, rule := range sorted {
		var requested int64
		if rule.RuleType == "fixed" {
			requested = rule.FixedAmountKobo
		} else if rule.RuleType == "percentage" {
			// Percentage uses original confirmed salary before prior deductions (FR-15) and integer floor.
			requested = (originalSalaryKobo * int64(rule.PercentageBps)) / 10000
		}

		if requested <= 0 {
			items = append(items, AllocationDecision{
				RuleID:             rule.RuleID,
				RuleName:           rule.RuleName,
				DestinationType:    rule.DestinationType,
				DestinationID:      rule.DestinationID,
				DestinationLabel:   rule.DestinationLabel,
				Priority:           rule.Priority,
				RequestedKobo:      requested,
				AllocatedKobo:      0,
				Status:             "skipped",
				SkipReason:         "Skipped — Requested amount rounded to zero",
				RemainingAfterKobo: remaining,
			})
			continue
		}

		if requested <= remaining {
			remaining -= requested
			totalAllocated += requested
			items = append(items, AllocationDecision{
				RuleID:             rule.RuleID,
				RuleName:           rule.RuleName,
				DestinationType:    rule.DestinationType,
				DestinationID:      rule.DestinationID,
				DestinationLabel:   rule.DestinationLabel,
				Priority:           rule.Priority,
				RequestedKobo:      requested,
				AllocatedKobo:      requested,
				Status:             "allocated",
				RemainingAfterKobo: remaining,
			})
		} else {
			// Skip insufficient-funds rule without partial fulfillment and continue checking lower priorities (FR-19).
			items = append(items, AllocationDecision{
				RuleID:             rule.RuleID,
				RuleName:           rule.RuleName,
				DestinationType:    rule.DestinationType,
				DestinationID:      rule.DestinationID,
				DestinationLabel:   rule.DestinationLabel,
				Priority:           rule.Priority,
				RequestedKobo:      requested,
				AllocatedKobo:      0,
				Status:             "skipped",
				SkipReason:         fmt.Sprintf("Skipped — Insufficient Funds (requested %d kobo, available %d kobo)", requested, remaining),
				RemainingAfterKobo: remaining,
			})
		}
	}

	return SplitPlan{
		OriginalSalaryKobo:  originalSalaryKobo,
		AvailableBeforeKobo: availableFundsKobo,
		TotalAllocatedKobo:  totalAllocated,
		RemainderKobo:       remaining,
		Items:               items,
	}
}
