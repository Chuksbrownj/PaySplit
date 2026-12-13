package international

import (
	"testing"

	"paysplit-backend/internal/ports"
)

func TestNormalizePersonaStatus(t *testing.T) {
	cases := map[string]ports.NormalizedKycStatus{
		"approved":     ports.KycStatusApproved,
		"completed":    ports.KycStatusApproved,
		"needs_review": ports.KycStatusInReview,
		"pending":      ports.KycStatusPending,
		"declined":     ports.KycStatusRejected,
		"created":      ports.KycStatusInProgress,
	}

	for raw, expected := range cases {
		if got := NormalizePersonaStatus(raw); got != expected {
			t.Fatalf("for %q expected %q, got %q", raw, expected, got)
		}
	}
}
