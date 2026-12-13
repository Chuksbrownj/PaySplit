package core

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"paysplit-backend/internal/ports"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrWalletNotFound       = errors.New("wallet not found")
	ErrWalletHasBalance     = errors.New("cannot delete a wallet with a non-zero balance")
	ErrBeneficiaryNotFound  = errors.New("beneficiary not found")
	ErrInvalidCategory      = errors.New("invalid category selected")
	ErrInvalidAccountNumber = errors.New("account number must be 10 digits")
)

var (
	nubanRegex = regexp.MustCompile(`^\d{10}$`)

	validWalletCategories = map[string]bool{
		"Savings": true, "Emergency": true, "Rent": true, "Bills": true,
		"Education": true, "Travel": true, "Investment": true, "Other": true,
	}
	validBeneficiaryCategories = map[string]bool{
		"Family": true, "Personal": true, "Rent": true, "Utilities": true,
		"Education": true, "Bills": true, "Other": true,
	}
)

type LinkedRuleSummary struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	RuleType        string `json:"rule_type"`
	FixedAmountKobo *int64 `json:"fixed_amount_kobo,omitempty"`
	PercentageBps   *int   `json:"percentage_bps,omitempty"`
	Priority        int    `json:"priority"`
	Status          string `json:"status"`
}

type Wallet struct {
	ID                   string             `json:"id"`
	UserID               string             `json:"user_id"`
	Name                 string             `json:"name"`
	Category             string             `json:"category"`
	TargetAmountKobo     *int64             `json:"target_amount_kobo,omitempty"`
	Description          *string            `json:"description,omitempty"`
	Currency             string             `json:"currency"`
	BalanceKobo          int64              `json:"balance_kobo"`
	ProgressPercent      *float64           `json:"progress_percent,omitempty"`
	TotalAllocatedKobo   int64              `json:"total_allocated_kobo"`
	TotalMovedBackKobo   int64              `json:"total_moved_back_kobo"`
	LinkedRule           *LinkedRuleSummary `json:"linked_rule,omitempty"`
	CreatedAt            time.Time          `json:"created_at"`
}

type Beneficiary struct {
	ID                  string             `json:"id"`
	UserID              string             `json:"user_id"`
	Name                string             `json:"name"`
	Category            string             `json:"category"`
	BankCode            string             `json:"bank_code"`
	BankName            string             `json:"bank_name"`
	AccountNumberMasked string             `json:"account_number_masked"`
	AccountName         string             `json:"account_name"`
	Narration           *string            `json:"narration,omitempty"`
	LinkedRule          *LinkedRuleSummary `json:"linked_rule,omitempty"`
	CreatedAt           time.Time          `json:"created_at"`
}

type DestinationService struct {
	pool     *pgxpool.Pool
	auth     *AuthService
	payments PaymentResolver
}

func NewDestinationService(pool *pgxpool.Pool, auth *AuthService, payments PaymentResolver) *DestinationService {
	return &DestinationService{pool: pool, auth: auth, payments: payments}
}

func MaskAccountNumber(num string) string {
	trimmed := strings.TrimSpace(num)
	if len(trimmed) <= 4 {
		return trimmed
	}
	return strings.Repeat("*", len(trimmed)-4) + trimmed[len(trimmed)-4:]
}

func computeProgress(balanceKobo int64, target *int64) *float64 {
	if target == nil || *target <= 0 {
		return nil
	}
	pct := float64(balanceKobo) * 100.0 / float64(*target)
	if pct > 100 {
		pct = 100
	}
	rounded := float64(int64(pct*100)) / 100
	return &rounded
}

func (s *DestinationService) CreateWallet(ctx context.Context, userID, name, category string, targetKobo *int64, description *string) (Wallet, error) {
	if strings.TrimSpace(name) == "" {
		return Wallet{}, errors.New("wallet name is required")
	}
	if !validWalletCategories[category] {
		return Wallet{}, ErrInvalidCategory
	}
	if targetKobo != nil && *targetKobo <= 0 {
		return Wallet{}, errors.New("target amount must be greater than zero")
	}

	var id string
	var createdAt time.Time
	err := s.pool.QueryRow(ctx, `
		INSERT INTO public.accounts (user_id, account_type, label, category, target_amount_kobo, description, currency)
		VALUES ($1, 'wallet', $2, $3, $4, $5, 'NGN')
		RETURNING id, created_at
	`, userID, strings.TrimSpace(name), category, targetKobo, cleanOpt(description)).Scan(&id, &createdAt)
	if err != nil {
		return Wallet{}, fmt.Errorf("failed to create wallet: %w", err)
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id)
		VALUES ($1, 'WALLET_CREATED', 'account', $2)
	`, userID, id)

	return s.GetWallet(ctx, userID, id)
}

func (s *DestinationService) ListWallets(ctx context.Context, userID string) ([]Wallet, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT ab.account_id, ab.user_id, ab.label, ab.category, ab.target_amount_kobo,
		       ab.description, ab.currency, ab.balance_kobo, ab.created_at,
		       sr.id, sr.name, sr.rule_type, sr.fixed_amount_kobo, sr.percentage_bps, sr.priority, sr.status
		FROM public.account_balances ab
		LEFT JOIN public.split_rules sr ON sr.target_account_id = ab.account_id
		WHERE ab.user_id = $1 AND ab.account_type = 'wallet' AND ab.is_archived = FALSE
		ORDER BY ab.created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	wallets := make([]Wallet, 0)
	for rows.Next() {
		w, err := scanWalletRow(rows)
		if err != nil {
			return nil, err
		}
		wallets = append(wallets, w)
	}
	return wallets, rows.Err()
}

func (s *DestinationService) GetWallet(ctx context.Context, userID, walletID string) (Wallet, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT ab.account_id, ab.user_id, ab.label, ab.category, ab.target_amount_kobo,
		       ab.description, ab.currency, ab.balance_kobo, ab.created_at,
		       sr.id, sr.name, sr.rule_type, sr.fixed_amount_kobo, sr.percentage_bps, sr.priority, sr.status
		FROM public.account_balances ab
		LEFT JOIN public.split_rules sr ON sr.target_account_id = ab.account_id
		WHERE ab.account_id = $1 AND ab.user_id = $2 AND ab.account_type = 'wallet' AND ab.is_archived = FALSE
	`, walletID, userID)

	w, err := scanWalletRow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Wallet{}, ErrWalletNotFound
	}
	if err != nil {
		return Wallet{}, err
	}

	_ = s.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN entry_type = 'CREDIT' THEN amount_kobo ELSE 0 END), 0)::BIGINT,
			COALESCE(SUM(CASE WHEN entry_type = 'DEBIT' AND category = 'WALLET_TO_SALARY' THEN amount_kobo ELSE 0 END), 0)::BIGINT
		FROM public.ledger_entries
		WHERE account_id = $1 AND user_id = $2
	`, walletID, userID).Scan(&w.TotalAllocatedKobo, &w.TotalMovedBackKobo)

	return w, nil
}

func (s *DestinationService) UpdateWallet(ctx context.Context, userID, walletID string, name, category *string, targetKobo *int64, clearTarget bool, description *string) (Wallet, error) {
	current, err := s.GetWallet(ctx, userID, walletID)
	if err != nil {
		return Wallet{}, err
	}

	newName := current.Name
	if name != nil && strings.TrimSpace(*name) != "" {
		newName = strings.TrimSpace(*name)
	}
	newCategory := current.Category
	if category != nil {
		if !validWalletCategories[*category] {
			return Wallet{}, ErrInvalidCategory
		}
		newCategory = *category
	}

	newTarget := current.TargetAmountKobo
	if clearTarget {
		newTarget = nil
	} else if targetKobo != nil {
		if *targetKobo <= 0 {
			return Wallet{}, errors.New("target amount must be greater than zero")
		}
		newTarget = targetKobo
	}

	newDesc := current.Description
	if description != nil {
		newDesc = cleanOpt(description)
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE public.accounts
		SET label = $1, category = $2, target_amount_kobo = $3, description = $4
		WHERE id = $5 AND user_id = $6 AND account_type = 'wallet'
	`, newName, newCategory, newTarget, newDesc, walletID, userID)
	if err != nil {
		return Wallet{}, err
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id)
		VALUES ($1, 'WALLET_UPDATED', 'account', $2)
	`, userID, walletID)

	return s.GetWallet(ctx, userID, walletID)
}

func (s *DestinationService) DeleteWallet(ctx context.Context, userID, walletID string) error {
	w, err := s.GetWallet(ctx, userID, walletID)
	if err != nil {
		return err
	}
	if w.BalanceKobo > 0 {
		return ErrWalletHasBalance
	}

	// Archive wallet and delete linked rule so historical ledger rows stay valid.
	_, _ = s.pool.Exec(ctx, `DELETE FROM public.split_rules WHERE target_account_id = $1 AND user_id = $2`, walletID, userID)
	_, err = s.pool.Exec(ctx, `
		UPDATE public.accounts SET is_archived = TRUE
		WHERE id = $1 AND user_id = $2 AND account_type = 'wallet'
	`, walletID, userID)
	if err != nil {
		return err
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id)
		VALUES ($1, 'WALLET_DELETED', 'account', $2)
	`, userID, walletID)
	return nil
}

func (s *DestinationService) ListBanks(ctx context.Context, userID string) ([]ports.BankInfo, error) {
	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.payments.PaymentForCountry(profile.CountryCode).ListBanks(ctx)
}

func (s *DestinationService) ResolveBankAccount(ctx context.Context, userID, accountNumber, bankCode string) (ports.BankAccountResolution, error) {
	if !nubanRegex.MatchString(strings.TrimSpace(accountNumber)) {
		return ports.BankAccountResolution{}, ErrInvalidAccountNumber
	}
	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return ports.BankAccountResolution{}, err
	}
	return s.payments.PaymentForCountry(profile.CountryCode).ResolveBankAccount(ctx, strings.TrimSpace(accountNumber), strings.TrimSpace(bankCode))
}

func (s *DestinationService) CreateBeneficiary(ctx context.Context, userID, name, category, bankCode, bankName, accountNumber, accountName string, narration *string) (Beneficiary, error) {
	if strings.TrimSpace(name) == "" {
		return Beneficiary{}, errors.New("beneficiary name is required")
	}
	if !validBeneficiaryCategories[category] {
		return Beneficiary{}, ErrInvalidCategory
	}
	cleanAccNum := strings.TrimSpace(accountNumber)
	if !nubanRegex.MatchString(cleanAccNum) {
		return Beneficiary{}, ErrInvalidAccountNumber
	}
	if strings.TrimSpace(bankCode) == "" || strings.TrimSpace(bankName) == "" {
		return Beneficiary{}, errors.New("bank name and code are required")
	}

	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return Beneficiary{}, err
	}
	payProvider := s.payments.PaymentForCountry(profile.CountryCode)

	resolvedName := strings.TrimSpace(accountName)
	if resolvedName == "" {
		res, err := payProvider.ResolveBankAccount(ctx, cleanAccNum, strings.TrimSpace(bankCode))
		if err != nil {
			return Beneficiary{}, err
		}
		resolvedName = res.AccountName
	}

	recipientCode, err := payProvider.CreateTransferRecipient(ctx, resolvedName, cleanAccNum, strings.TrimSpace(bankCode))
	if err != nil {
		return Beneficiary{}, fmt.Errorf("failed to register payout recipient: %w", err)
	}

	var id string
	err = s.pool.QueryRow(ctx, `
		INSERT INTO public.beneficiaries (
			user_id, name, category, bank_code, bank_name,
			account_number, account_name, narration, provider_recipient_code
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id
	`, userID, strings.TrimSpace(name), category, strings.TrimSpace(bankCode), strings.TrimSpace(bankName),
		cleanAccNum, resolvedName, cleanOpt(narration), recipientCode).Scan(&id)
	if err != nil {
		return Beneficiary{}, fmt.Errorf("failed to save beneficiary: %w", err)
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id)
		VALUES ($1, 'BENEFICIARY_CREATED', 'beneficiary', $2)
	`, userID, id)

	return s.GetBeneficiary(ctx, userID, id)
}

func (s *DestinationService) ListBeneficiaries(ctx context.Context, userID string) ([]Beneficiary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT b.id, b.user_id, b.name, b.category, b.bank_code, b.bank_name,
		       b.account_number, b.account_name, b.narration, b.created_at,
		       sr.id, sr.name, sr.rule_type, sr.fixed_amount_kobo, sr.percentage_bps, sr.priority, sr.status
		FROM public.beneficiaries b
		LEFT JOIN public.split_rules sr ON sr.beneficiary_id = b.id
		WHERE b.user_id = $1 AND b.is_archived = FALSE
		ORDER BY b.created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]Beneficiary, 0)
	for rows.Next() {
		b, err := scanBeneficiaryRow(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, b)
	}
	return list, rows.Err()
}

func (s *DestinationService) GetBeneficiary(ctx context.Context, userID, beneficiaryID string) (Beneficiary, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT b.id, b.user_id, b.name, b.category, b.bank_code, b.bank_name,
		       b.account_number, b.account_name, b.narration, b.created_at,
		       sr.id, sr.name, sr.rule_type, sr.fixed_amount_kobo, sr.percentage_bps, sr.priority, sr.status
		FROM public.beneficiaries b
		LEFT JOIN public.split_rules sr ON sr.beneficiary_id = b.id
		WHERE b.id = $1 AND b.user_id = $2 AND b.is_archived = FALSE
	`, beneficiaryID, userID)

	b, err := scanBeneficiaryRow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Beneficiary{}, ErrBeneficiaryNotFound
	}
	return b, err
}

func (s *DestinationService) UpdateBeneficiary(ctx context.Context, userID, beneficiaryID string, name, category, bankCode, bankName, accountNumber, narration *string) (Beneficiary, error) {
	var curName, curCat, curBankCode, curBankName, curAccNum, curAccName string
	var curNarration *string
	var curRecCode *string
	err := s.pool.QueryRow(ctx, `
		SELECT name, category, bank_code, bank_name, account_number, account_name, narration, provider_recipient_code
		FROM public.beneficiaries
		WHERE id = $1 AND user_id = $2 AND is_archived = FALSE
	`, beneficiaryID, userID).Scan(&curName, &curCat, &curBankCode, &curBankName, &curAccNum, &curAccName, &curNarration, &curRecCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return Beneficiary{}, ErrBeneficiaryNotFound
	}
	if err != nil {
		return Beneficiary{}, err
	}

	if name != nil && strings.TrimSpace(*name) != "" {
		curName = strings.TrimSpace(*name)
	}
	if category != nil {
		if !validBeneficiaryCategories[*category] {
			return Beneficiary{}, ErrInvalidCategory
		}
		curCat = *category
	}
	if narration != nil {
		curNarration = cleanOpt(narration)
	}

	bankChanged := (bankCode != nil && strings.TrimSpace(*bankCode) != curBankCode) ||
		(accountNumber != nil && strings.TrimSpace(*accountNumber) != curAccNum)

	if bankCode != nil && strings.TrimSpace(*bankCode) != "" {
		curBankCode = strings.TrimSpace(*bankCode)
	}
	if bankName != nil && strings.TrimSpace(*bankName) != "" {
		curBankName = strings.TrimSpace(*bankName)
	}
	if accountNumber != nil && strings.TrimSpace(*accountNumber) != "" {
		curAccNum = strings.TrimSpace(*accountNumber)
		if !nubanRegex.MatchString(curAccNum) {
			return Beneficiary{}, ErrInvalidAccountNumber
		}
	}

	if bankChanged {
		profile, err := s.auth.GetProfileByID(ctx, userID)
		if err != nil {
			return Beneficiary{}, err
		}
		payProvider := s.payments.PaymentForCountry(profile.CountryCode)
		res, err := payProvider.ResolveBankAccount(ctx, curAccNum, curBankCode)
		if err != nil {
			return Beneficiary{}, err
		}
		recCode, err := payProvider.CreateTransferRecipient(ctx, res.AccountName, curAccNum, curBankCode)
		if err != nil {
			return Beneficiary{}, err
		}
		curAccName = res.AccountName
		curRecCode = &recCode
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE public.beneficiaries
		SET name = $1, category = $2, bank_code = $3, bank_name = $4,
		    account_number = $5, account_name = $6, narration = $7, provider_recipient_code = $8
		WHERE id = $9 AND user_id = $10
	`, curName, curCat, curBankCode, curBankName, curAccNum, curAccName, curNarration, curRecCode, beneficiaryID, userID)
	if err != nil {
		return Beneficiary{}, err
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id)
		VALUES ($1, 'BENEFICIARY_UPDATED', 'beneficiary', $2)
	`, userID, beneficiaryID)

	return s.GetBeneficiary(ctx, userID, beneficiaryID)
}

func (s *DestinationService) DeleteBeneficiary(ctx context.Context, userID, beneficiaryID string) error {
	var pendingCount int
	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM public.transfers
		WHERE beneficiary_id = $1 AND user_id = $2 AND status IN ('pending', 'retrying')
	`, beneficiaryID, userID).Scan(&pendingCount)
	if pendingCount > 0 {
		return errors.New("cannot remove a beneficiary with pending transfers")
	}

	// Archive beneficiary and remove its split rule while preserving historical transfers.
	_, _ = s.pool.Exec(ctx, `DELETE FROM public.split_rules WHERE beneficiary_id = $1 AND user_id = $2`, beneficiaryID, userID)
	tag, err := s.pool.Exec(ctx, `
		UPDATE public.beneficiaries SET is_archived = TRUE
		WHERE id = $1 AND user_id = $2 AND is_archived = FALSE
	`, beneficiaryID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrBeneficiaryNotFound
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id)
		VALUES ($1, 'BENEFICIARY_DELETED', 'beneficiary', $2)
	`, userID, beneficiaryID)
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanWalletRow(row rowScanner) (Wallet, error) {
	var w Wallet
	var rID, rName, rType, rStatus *string
	var rFixed *int64
	var rPct, rPrio *int

	err := row.Scan(
		&w.ID, &w.UserID, &w.Name, &w.Category, &w.TargetAmountKobo,
		&w.Description, &w.Currency, &w.BalanceKobo, &w.CreatedAt,
		&rID, &rName, &rType, &rFixed, &rPct, &rPrio, &rStatus,
	)
	if err != nil {
		return Wallet{}, err
	}
	w.ProgressPercent = computeProgress(w.BalanceKobo, w.TargetAmountKobo)
	if rID != nil {
		w.LinkedRule = &LinkedRuleSummary{
			ID:              *rID,
			Name:            *rName,
			RuleType:        *rType,
			FixedAmountKobo: rFixed,
			PercentageBps:   rPct,
			Priority:        *rPrio,
			Status:          *rStatus,
		}
	}
	return w, nil
}

func scanBeneficiaryRow(row rowScanner) (Beneficiary, error) {
	var b Beneficiary
	var rawAccNum string
	var rID, rName, rType, rStatus *string
	var rFixed *int64
	var rPct, rPrio *int

	err := row.Scan(
		&b.ID, &b.UserID, &b.Name, &b.Category, &b.BankCode, &b.BankName,
		&rawAccNum, &b.AccountName, &b.Narration, &b.CreatedAt,
		&rID, &rName, &rType, &rFixed, &rPct, &rPrio, &rStatus,
	)
	if err != nil {
		return Beneficiary{}, err
	}
	b.AccountNumberMasked = MaskAccountNumber(rawAccNum)
	if rID != nil {
		b.LinkedRule = &LinkedRuleSummary{
			ID:              *rID,
			Name:            *rName,
			RuleType:        *rType,
			FixedAmountKobo: rFixed,
			PercentageBps:   rPct,
			Priority:        *rPrio,
			Status:          *rStatus,
		}
	}
	return b, nil
}

func cleanOpt(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	if t == "" {
		return nil
	}
	return &t
}
