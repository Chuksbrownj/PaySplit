package ports

import "context"

// NormalizedTransferStatus maps any payment provider status to one internal state.
type NormalizedTransferStatus string

const (
	TransferStatusPending  NormalizedTransferStatus = "pending"
	TransferStatusSuccess  NormalizedTransferStatus = "success"
	TransferStatusFailed   NormalizedTransferStatus = "failed"
	TransferStatusRetrying NormalizedTransferStatus = "retrying"
)

// VirtualAccountResult represents a provisioned dedicated salary collection account.
type VirtualAccountResult struct {
	ProviderName  string
	CustomerCode  string
	AccountNumber string
	AccountName   string
	BankName      string
}

// BankInfo represents a supported payout bank.
type BankInfo struct {
	Name string `json:"name"`
	Code string `json:"code"`
}

// BankAccountResolution holds verified beneficiary account lookup details.
type BankAccountResolution struct {
	AccountNumber string `json:"account_number"`
	AccountName   string `json:"account_name"`
	BankCode      string `json:"bank_code"`
}

// TransferRequest defines an idempotent external payout request in minor units.
type TransferRequest struct {
	AmountKobo           int64
	Currency             string
	RecipientCode        string
	Reason               string
	IdempotencyReference string
}

// TransferResult holds the normalized payout outcome from a payment provider.
type TransferResult struct {
	ProviderReference string
	Status            NormalizedTransferStatus
	FailureReason     string
}

// PaymentProvider defines the vendor-neutral payments port required by Appendix B.
type PaymentProvider interface {
	ProviderName() string
	ProvisionVirtualAccount(ctx context.Context, email, firstName, lastName, phone string) (VirtualAccountResult, error)
	ListBanks(ctx context.Context) ([]BankInfo, error)
	ResolveBankAccount(ctx context.Context, accountNumber, bankCode string) (BankAccountResolution, error)
	CreateTransferRecipient(ctx context.Context, name, accountNumber, bankCode string) (string, error)
	InitiateTransfer(ctx context.Context, req TransferRequest) (TransferResult, error)
	VerifyTransfer(ctx context.Context, reference string) (TransferResult, error)
	VerifyWebhookSignature(rawBody []byte, signatureHeader string) bool
}
