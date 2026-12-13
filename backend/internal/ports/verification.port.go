package ports

import "context"

// NormalizedKycStatus maps any regional provider status to one internal state.
type NormalizedKycStatus string

const (
	KycStatusUnverified            NormalizedKycStatus = "unverified"
	KycStatusInProgress            NormalizedKycStatus = "in_progress"
	KycStatusPending               NormalizedKycStatus = "pending"
	KycStatusInReview              NormalizedKycStatus = "in_review"
	KycStatusActionRequired        NormalizedKycStatus = "action_required"
	KycStatusApproved              NormalizedKycStatus = "approved"
	KycStatusRejected              NormalizedKycStatus = "rejected"
	KycStatusReverificationRequired NormalizedKycStatus = "reverification_required"
)

// KycSubmissionInput holds normalized identity details submitted by a user.
type KycSubmissionInput struct {
	UserID       string
	CountryCode  string
	FirstName    string
	LastName     string
	Email        string
	PhoneNumber  string
	IDType       string
	IDNumber     string
	SelfieBase64 string
	DateOfBirth  string
	Address      string
}

// KycProviderResult is the normalized response from any KYC provider.
type KycProviderResult struct {
	ProviderName      string                `json:"provider_name"`
	ProviderReference string                `json:"provider_reference"`
	Status            NormalizedKycStatus `json:"status"`
	LivenessPassed    bool                  `json:"liveness_passed"`
	HostedURL         string                `json:"hosted_url,omitempty"`
	NextStep          string                `json:"next_step,omitempty"`
	RejectionReason   string                `json:"rejection_reason,omitempty"`
}

// VerificationProvider defines the vendor-neutral KYC port required by Appendix B.
type VerificationProvider interface {
	ProviderName() string
	StartKYC(ctx context.Context, input KycSubmissionInput) (KycProviderResult, error)
	GetStatus(ctx context.Context, providerReference string) (KycProviderResult, error)
}
