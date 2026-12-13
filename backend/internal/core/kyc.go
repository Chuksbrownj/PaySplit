package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	"paysplit-backend/internal/ports"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrPhoneRequiredForKYC = errors.New("please complete your country and phone number setup before verification")
	ErrKycNotApproved      = errors.New("identity verification must be approved before provisioning a salary account")
	ErrNoKycRecord         = errors.New("no verification session found to refresh")
)

type VerificationResolver interface {
	VerificationForCountry(countryCode string) ports.VerificationProvider
}

type PaymentResolver interface {
	PaymentForCountry(countryCode string) ports.PaymentProvider
}

type SalaryAccount struct {
	ID                   string `json:"id"`
	Label                string `json:"label"`
	Currency             string `json:"currency"`
	VirtualAccountNumber string `json:"virtual_account_number"`
	VirtualBankName      string `json:"virtual_bank_name"`
	BalanceKobo          int64  `json:"balance_kobo"`
}

type KycRecordView struct {
	ID                string `json:"id"`
	Provider          string `json:"provider"`
	ProviderReference string `json:"provider_reference"`
	IDType            string `json:"id_type"`
	IDLast4           string `json:"id_last4"`
	LivenessPassed    bool   `json:"liveness_passed"`
	Status            string `json:"status"`
	HostedURL         string `json:"hosted_url,omitempty"`
	NextStep          string `json:"next_step,omitempty"`
	RejectionReason   string `json:"rejection_reason,omitempty"`
}

type KycOverview struct {
	KycStatus     string         `json:"kyc_status"`
	CountryCode   string         `json:"country_code"`
	LatestRecord  *KycRecordView `json:"latest_record"`
	SalaryAccount *SalaryAccount `json:"salary_account"`
}

type KycService struct {
	pool     *pgxpool.Pool
	auth     *AuthService
	verifiers VerificationResolver
	payments PaymentResolver
	emails   ports.EmailProvider
}

func NewKycService(
	pool *pgxpool.Pool,
	auth *AuthService,
	verifiers VerificationResolver,
	payments PaymentResolver,
	emails ports.EmailProvider,
) *KycService {
	return &KycService{
		pool:      pool,
		auth:      auth,
		verifiers: verifiers,
		payments:  payments,
		emails:    emails,
	}
}

func (s *KycService) SubmitKYC(ctx context.Context, userID string, idType, idNumber, selfieBase64, dob, address string) (KycOverview, error) {
	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return KycOverview{}, err
	}
	if profile.PhoneNumber == nil || strings.TrimSpace(*profile.PhoneNumber) == "" {
		return KycOverview{}, ErrPhoneRequiredForKYC
	}
	if profile.KycStatus == string(ports.KycStatusApproved) {
		_, _ = s.EnsureSalaryAccount(ctx, userID)
		return s.GetOverview(ctx, userID)
	}

	if strings.ToUpper(profile.CountryCode) != "NG" && strings.TrimSpace(idType) == "" {
		idType = "PASSPORT"
	}

	provider := s.verifiers.VerificationForCountry(profile.CountryCode)
	result, err := provider.StartKYC(ctx, ports.KycSubmissionInput{
		UserID:       profile.ID,
		CountryCode:  profile.CountryCode,
		FirstName:    profile.FirstName,
		LastName:     profile.LastName,
		Email:        profile.Email,
		PhoneNumber:  *profile.PhoneNumber,
		IDType:       strings.ToUpper(strings.TrimSpace(idType)),
		IDNumber:     strings.TrimSpace(idNumber),
		SelfieBase64: selfieBase64,
		DateOfBirth:  dob,
		Address:      address,
	})
	if err != nil {
		return KycOverview{}, err
	}

	// Keep only the last 4 characters for PII hygiene (never store raw NIN/BVN).
	idLast4 := "DOC"
	trimmedID := strings.TrimSpace(idNumber)
	if len(trimmedID) >= 4 {
		idLast4 = trimmedID[len(trimmedID)-4:]
	} else if len(trimmedID) > 0 {
		idLast4 = trimmedID
	}

	storedIDType := strings.ToUpper(strings.TrimSpace(idType))
	if storedIDType == "" {
		storedIDType = "IDENTITY"
	}

	metaBytes, _ := json.Marshal(map[string]string{
		"hosted_url": result.HostedURL,
		"next_step":  result.NextStep,
	})

	_, err = s.pool.Exec(ctx, `
		INSERT INTO public.kyc_verifications (
			user_id, provider, provider_reference, id_type, id_last4,
			liveness_passed, status, rejection_reason, metadata
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, profile.ID, result.ProviderName, nullableString(result.ProviderReference),
		storedIDType, idLast4, result.LivenessPassed, string(result.Status),
		nullableString(result.RejectionReason), metaBytes)
	if err != nil {
		return KycOverview{}, fmt.Errorf("failed to store verification attempt: %w", err)
	}

	if err := s.applyStatusUpdate(ctx, profile, result); err != nil {
		return KycOverview{}, err
	}

	return s.GetOverview(ctx, userID)
}

func (s *KycService) SyncKYCStatus(ctx context.Context, userID string) (KycOverview, error) {
	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return KycOverview{}, err
	}

	if profile.KycStatus == string(ports.KycStatusApproved) {
		_, _ = s.EnsureSalaryAccount(ctx, userID)
		return s.GetOverview(ctx, userID)
	}

	var kycID, providerName string
	var providerRef *string
	err = s.pool.QueryRow(ctx, `
		SELECT id, provider, provider_reference
		FROM public.kyc_verifications
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, userID).Scan(&kycID, &providerName, &providerRef)
	if errors.Is(err, pgx.ErrNoRows) {
		return KycOverview{}, ErrNoKycRecord
	}
	if err != nil {
		return KycOverview{}, err
	}
	if providerRef == nil || *providerRef == "" {
		return s.GetOverview(ctx, userID)
	}

	provider := s.verifiers.VerificationForCountry(profile.CountryCode)
	result, err := provider.GetStatus(ctx, *providerRef)
	if err != nil {
		return KycOverview{}, err
	}

	metaBytes, _ := json.Marshal(map[string]string{
		"hosted_url": result.HostedURL,
		"next_step":  result.NextStep,
	})

	_, err = s.pool.Exec(ctx, `
		UPDATE public.kyc_verifications
		SET status = $1, liveness_passed = $2, rejection_reason = $3, metadata = $4, updated_at = NOW()
		WHERE id = $5
	`, string(result.Status), result.LivenessPassed, nullableString(result.RejectionReason), metaBytes, kycID)
	if err != nil {
		return KycOverview{}, err
	}

	if err := s.applyStatusUpdate(ctx, profile, result); err != nil {
		return KycOverview{}, err
	}

	return s.GetOverview(ctx, userID)
}

func (s *KycService) HandleProviderStatusUpdate(ctx context.Context, providerName, providerRef string, status ports.NormalizedKycStatus, reason string) error {
	var kycID, userID string
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id
		FROM public.kyc_verifications
		WHERE provider = $1 AND provider_reference = $2
	`, providerName, providerRef).Scan(&kycID, &userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE public.kyc_verifications
		SET status = $1, liveness_passed = $2, rejection_reason = $3, updated_at = NOW()
		WHERE id = $4
	`, string(status), status == ports.KycStatusApproved, nullableString(reason), kycID)
	if err != nil {
		return err
	}

	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return err
	}

	return s.applyStatusUpdate(ctx, profile, ports.KycProviderResult{
		ProviderName:      providerName,
		ProviderReference: providerRef,
		Status:            status,
		LivenessPassed:    status == ports.KycStatusApproved,
		RejectionReason:   reason,
	})
}

func (s *KycService) EnsureSalaryAccount(ctx context.Context, userID string) (SalaryAccount, error) {
	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return SalaryAccount{}, err
	}
	if profile.KycStatus != string(ports.KycStatusApproved) {
		return SalaryAccount{}, ErrKycNotApproved
	}

	existing, err := s.getSalaryAccount(ctx, userID)
	if err == nil && existing != nil {
		return *existing, nil
	}

	// Ensure user has an internal clearing account for balanced double-entry journals.
	var clearingCount int
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM public.accounts WHERE user_id = $1 AND account_type = 'clearing'`, userID).Scan(&clearingCount)
	if clearingCount == 0 {
		_, err = s.pool.Exec(ctx, `
			INSERT INTO public.accounts (user_id, account_type, label, category, currency)
			VALUES ($1, 'clearing', 'System Settlement Clearing', 'Other', 'NGN')
		`, userID)
		if err != nil {
			return SalaryAccount{}, fmt.Errorf("failed to create clearing account: %w", err)
		}
	}

	phone := ""
	if profile.PhoneNumber != nil {
		phone = *profile.PhoneNumber
	}

	paymentProvider := s.payments.PaymentForCountry(profile.CountryCode)
	dva, err := paymentProvider.ProvisionVirtualAccount(ctx, profile.Email, profile.FirstName, profile.LastName, phone)
	if err != nil {
		return SalaryAccount{}, err
	}

	var accountID string
	err = s.pool.QueryRow(ctx, `
		INSERT INTO public.accounts (
			user_id, account_type, label, category, currency,
			virtual_account_number, virtual_bank_name, provider_customer_code
		)
		VALUES ($1, 'collection', 'Dedicated Salary Account', 'Salary', 'NGN', $2, $3, $4)
		RETURNING id
	`, userID, dva.AccountNumber, dva.BankName, dva.CustomerCode).Scan(&accountID)
	if err != nil {
		return SalaryAccount{}, fmt.Errorf("failed to store virtual salary account: %w", err)
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id, metadata)
		VALUES ($1, 'SALARY_ACCOUNT_PROVISIONED', 'account', $2, $3)
	`, userID, accountID, fmt.Sprintf(`{"bank":%q,"provider":%q}`, dva.BankName, dva.ProviderName))

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.notifications (user_id, title, message, type)
		VALUES ($1, 'Salary account ready', $2, 'kyc')
	`, userID, fmt.Sprintf("Your dedicated salary account (%s - %s) is now active.", dva.BankName, dva.AccountNumber))

	return SalaryAccount{
		ID:                   accountID,
		Label:                "Dedicated Salary Account",
		Currency:             "NGN",
		VirtualAccountNumber: dva.AccountNumber,
		VirtualBankName:      dva.BankName,
		BalanceKobo:          0,
	}, nil
}

func (s *KycService) GetOverview(ctx context.Context, userID string) (KycOverview, error) {
	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return KycOverview{}, err
	}

	overview := KycOverview{
		KycStatus:   profile.KycStatus,
		CountryCode: profile.CountryCode,
	}

	var rec KycRecordView
	var provRef, rejReason *string
	var metaRaw []byte
	err = s.pool.QueryRow(ctx, `
		SELECT id, provider, provider_reference, id_type, id_last4,
		       liveness_passed, status, rejection_reason, metadata
		FROM public.kyc_verifications
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, userID).Scan(
		&rec.ID, &rec.Provider, &provRef, &rec.IDType, &rec.IDLast4,
		&rec.LivenessPassed, &rec.Status, &rejReason, &metaRaw,
	)
	if err == nil {
		if provRef != nil {
			rec.ProviderReference = *provRef
		}
		if rejReason != nil {
			rec.RejectionReason = *rejReason
		}
		var meta map[string]string
		if len(metaRaw) > 0 {
			_ = json.Unmarshal(metaRaw, &meta)
			rec.HostedURL = meta["hosted_url"]
			rec.NextStep = meta["next_step"]
		}
		overview.LatestRecord = &rec
	}

	acct, err := s.getSalaryAccount(ctx, userID)
	if err == nil && acct != nil {
		overview.SalaryAccount = acct
	}

	return overview, nil
}

func (s *KycService) getSalaryAccount(ctx context.Context, userID string) (*SalaryAccount, error) {
	var acct SalaryAccount
	var num, bank *string
	err := s.pool.QueryRow(ctx, `
		SELECT account_id, label, currency, virtual_account_number, virtual_bank_name, balance_kobo
		FROM public.account_balances
		WHERE user_id = $1 AND account_type = 'collection'
		LIMIT 1
	`, userID).Scan(&acct.ID, &acct.Label, &acct.Currency, &num, &bank, &acct.BalanceKobo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if num != nil {
		acct.VirtualAccountNumber = *num
	}
	if bank != nil {
		acct.VirtualBankName = *bank
	}
	return &acct, nil
}

func (s *KycService) applyStatusUpdate(ctx context.Context, profile UserProfile, result ports.KycProviderResult) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE public.profiles SET kyc_status = $1, updated_at = NOW() WHERE id = $2
	`, string(result.Status), profile.ID)
	if err != nil {
		return err
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id, metadata)
		VALUES ($1, 'KYC_STATUS_UPDATED', 'kyc_verification', $2, $3)
	`, profile.ID, result.ProviderReference, fmt.Sprintf(`{"provider":%q,"status":%q}`, result.ProviderName, result.Status))

	if result.Status == ports.KycStatusApproved {
		if _, err := s.EnsureSalaryAccount(ctx, profile.ID); err != nil {
			log.Printf("Salary account provisioning deferred for %s: %v", profile.ID, err)
		}
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO public.notifications (user_id, title, message, type)
			VALUES ($1, 'Identity verified', 'Your KYC verification was approved. Financial features are now unlocked.', 'kyc')
		`, profile.ID)
		if s.emails != nil {
			_ = s.emails.SendEmail(ctx, profile.Email, "PaySplit KYC Approved",
				fmt.Sprintf("<p>Hi %s,</p><p>Your identity verification has been approved. Your dedicated salary account is ready on your dashboard.</p>", profile.FirstName))
		}
	} else if result.Status == ports.KycStatusRejected {
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO public.notifications (user_id, title, message, type)
			VALUES ($1, 'Identity verification needs attention', $2, 'kyc')
		`, profile.ID, fmt.Sprintf("Your KYC check was not approved: %s", result.RejectionReason))
		if s.emails != nil {
			_ = s.emails.SendEmail(ctx, profile.Email, "PaySplit KYC Update",
				fmt.Sprintf("<p>Hi %s,</p><p>Your verification could not be approved: %s</p>", profile.FirstName, result.RejectionReason))
		}
	}

	return nil
}

func nullableString(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	v := strings.TrimSpace(s)
	return &v
}
