package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrUserIneligibleForPayIn = errors.New("selected user must be KYC-approved with a provisioned salary account")
)

type AdminOverview struct {
	TotalUsers              int   `json:"total_users"`
	VerifiedUsers           int   `json:"verified_users"`
	UnverifiedUsers         int   `json:"unverified_users"`
	TotalConfirmedSalaryKobo int64 `json:"total_confirmed_salary_kobo"`
	TotalTestSalaryKobo     int64 `json:"total_test_salary_kobo"`
}

type AdminUserListItem struct {
	ID                  string  `json:"id"`
	Email               string  `json:"email"`
	FirstName           string  `json:"first_name"`
	LastName            string  `json:"last_name"`
	CountryCode         string  `json:"country_code"`
	KycStatus           string  `json:"kyc_status"`
	HasSalaryAccount    bool    `json:"has_salary_account"`
	SalaryAccountNumber *string `json:"salary_account_number,omitempty"`
	EligibleForPayIn    bool    `json:"eligible_for_pay_in"`
	IneligibleReason    string  `json:"ineligible_reason,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
}

type AdminSalaryTxItem struct {
	ID                string    `json:"id"`
	UserID            string    `json:"user_id"`
	UserEmail         string    `json:"user_email"`
	UserName          string    `json:"user_name"`
	AmountKobo        int64     `json:"amount_kobo"`
	ProviderReference string    `json:"provider_reference"`
	Status            string    `json:"status"`
	IsTestRun         bool      `json:"is_test_run"`
	PayCycleID        *string   `json:"pay_cycle_id,omitempty"`
	SplitStatus       *string   `json:"split_status,omitempty"`
	AdminEmail        *string   `json:"admin_email,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}

type AdminUserDetail struct {
	Profile        UserProfile      `json:"profile"`
	SalaryAccount  *SalaryAccount   `json:"salary_account"`
	Wallets        []Wallet         `json:"wallets"`
	Beneficiaries  []Beneficiary    `json:"beneficiaries"`
	SplitRules     []SplitRule      `json:"split_rules"`
	SplitHistory   []SplitExecution `json:"split_history"`
}

type AdminService struct {
	pool   *pgxpool.Pool
	auth   *AuthService
	kyc    *KycService
	dest   *DestinationService
	rules  *RuleService
	ledger *LedgerService
}

func NewAdminService(pool *pgxpool.Pool, auth *AuthService, kyc *KycService, dest *DestinationService, rules *RuleService, ledger *LedgerService) *AdminService {
	return &AdminService{pool: pool, auth: auth, kyc: kyc, dest: dest, rules: rules, ledger: ledger}
}

func (s *AdminService) GetOverview(ctx context.Context) (AdminOverview, error) {
	var ov AdminOverview
	err := s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE role = 'user'),
			COUNT(*) FILTER (WHERE role = 'user' AND kyc_status = 'approved'),
			COUNT(*) FILTER (WHERE role = 'user' AND kyc_status != 'approved')
		FROM public.profiles
	`).Scan(&ov.TotalUsers, &ov.VerifiedUsers, &ov.UnverifiedUsers)
	if err != nil {
		return AdminOverview{}, err
	}

	_ = s.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(amount_kobo) FILTER (WHERE status = 'confirmed' AND is_test_run = FALSE), 0)::BIGINT,
			COALESCE(SUM(amount_kobo) FILTER (WHERE status = 'confirmed' AND is_test_run = TRUE), 0)::BIGINT
		FROM public.salary_deposits
	`).Scan(&ov.TotalConfirmedSalaryKobo, &ov.TotalTestSalaryKobo)

	return ov, nil
}

func (s *AdminService) ListUsers(ctx context.Context, search string) ([]AdminUserListItem, error) {
	query := `
		SELECT p.id, p.email, p.first_name, p.last_name, p.country_code, p.kyc_status,
		       a.virtual_account_number, p.created_at
		FROM public.profiles p
		LEFT JOIN public.accounts a ON a.user_id = p.id AND a.account_type = 'collection' AND a.is_archived = FALSE
		WHERE p.role = 'user'
	`
	args := []any{}
	if strings.TrimSpace(search) != "" {
		query += ` AND (p.email ILIKE $1 OR p.first_name ILIKE $1 OR p.last_name ILIKE $1)`
		args = append(args, "%"+strings.TrimSpace(search)+"%")
	}
	query += ` ORDER BY p.created_at DESC LIMIT 100`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]AdminUserListItem, 0)
	for rows.Next() {
		var u AdminUserListItem
		if err := rows.Scan(&u.ID, &u.Email, &u.FirstName, &u.LastName, &u.CountryCode, &u.KycStatus, &u.SalaryAccountNumber, &u.CreatedAt); err != nil {
			return nil, err
		}
		u.HasSalaryAccount = u.SalaryAccountNumber != nil && *u.SalaryAccountNumber != ""
		if u.KycStatus != "approved" {
			u.IneligibleReason = "KYC verification not approved (" + u.KycStatus + ")"
		} else if !u.HasSalaryAccount {
			u.IneligibleReason = "Dedicated salary account not provisioned yet"
		} else {
			u.EligibleForPayIn = true
		}
		list = append(list, u)
	}
	return list, rows.Err()
}

func (s *AdminService) GetUserDetail(ctx context.Context, targetUserID string) (AdminUserDetail, error) {
	profile, err := s.auth.GetProfileByID(ctx, targetUserID)
	if err != nil {
		return AdminUserDetail{}, err
	}
	overview, _ := s.kyc.GetOverview(ctx, targetUserID)
	wallets, _ := s.dest.ListWallets(ctx, targetUserID)
	bens, _ := s.dest.ListBeneficiaries(ctx, targetUserID)
	rules, _ := s.rules.ListRules(ctx, targetUserID, "all")
	splits, _ := s.ledger.ListSplitExecutions(ctx, targetUserID, 30)

	return AdminUserDetail{
		Profile:       profile,
		SalaryAccount: overview.SalaryAccount,
		Wallets:       wallets,
		Beneficiaries: bens,
		SplitRules:    rules,
		SplitHistory:  splits,
	}, nil
}

func (s *AdminService) ListSalaryTransactions(ctx context.Context, search, status string, testRunsOnly bool) ([]AdminSalaryTxItem, error) {
	query := `
		SELECT sd.id, sd.user_id, p.email, p.first_name || ' ' || p.last_name,
		       sd.amount_kobo, sd.provider_reference, sd.status, sd.is_test_run,
		       sd.pay_cycle_id, pc.status, adm.email, sd.created_at
		FROM public.salary_deposits sd
		JOIN public.profiles p ON p.id = sd.user_id
		LEFT JOIN public.pay_cycles pc ON pc.id = sd.pay_cycle_id
		LEFT JOIN public.profiles adm ON adm.id = sd.initiated_by_admin_id
		WHERE 1=1
	`
	args := []any{}
	idx := 1
	if testRunsOnly {
		query += ` AND sd.is_test_run = TRUE`
	}
	if status != "" && status != "all" {
		query += fmt.Sprintf(` AND sd.status = $%d`, idx)
		args = append(args, status)
		idx++
	}
	if strings.TrimSpace(search) != "" {
		query += fmt.Sprintf(` AND (p.email ILIKE $%d OR p.first_name ILIKE $%d OR p.last_name ILIKE $%d OR sd.provider_reference ILIKE $%d)`, idx, idx, idx, idx)
		args = append(args, "%"+strings.TrimSpace(search)+"%")
		idx++
	}
	query += ` ORDER BY sd.created_at DESC LIMIT 100`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]AdminSalaryTxItem, 0)
	for rows.Next() {
		var item AdminSalaryTxItem
		if err := rows.Scan(&item.ID, &item.UserID, &item.UserEmail, &item.UserName,
			&item.AmountKobo, &item.ProviderReference, &item.Status, &item.IsTestRun,
			&item.PayCycleID, &item.SplitStatus, &item.AdminEmail, &item.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (s *AdminService) InitiateTestPayIn(ctx context.Context, adminID, targetUserID string, amountKobo int64) (SplitExecution, error) {
	if amountKobo <= 0 {
		return SplitExecution{}, errors.New("salary amount must be greater than zero")
	}

	overview, err := s.kyc.GetOverview(ctx, targetUserID)
	if err != nil {
		return SplitExecution{}, err
	}
	if overview.KycStatus != "approved" || overview.SalaryAccount == nil {
		return SplitExecution{}, ErrUserIneligibleForPayIn
	}

	providerRef := "adm_payin_" + uuid.NewString()
	execResult, err := s.ledger.RecordSalaryPayInAndSplit(ctx, targetUserID, amountKobo, providerRef, "admin_test", &adminID, true)
	if err != nil {
		return SplitExecution{}, err
	}

	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id, metadata)
		VALUES ($1, 'ADMIN_TEST_PAYIN', 'pay_cycle', $2, $3)
	`, adminID, execResult.ID, fmt.Sprintf(`{"target_user_id":%q,"amount_kobo":%d,"provider_reference":%q}`, targetUserID, amountKobo, providerRef))

	return execResult, nil
}

type AdminAuditLogItem struct {
	ID         string    `json:"id"`
	UserID     *string   `json:"user_id,omitempty"`
	ActorEmail string    `json:"actor_email"`
	ActorName  string    `json:"actor_name"`
	ActorRole  string    `json:"actor_role"`
	Action     string    `json:"action"`
	EntityType string    `json:"entity_type"`
	EntityID   string    `json:"entity_id"`
	Metadata   string    `json:"metadata"`
	CreatedAt  time.Time `json:"created_at"`
}

func (s *AdminService) GetAdminRun(ctx context.Context, cycleID string) (SplitExecution, error) {
	var userID string
	err := s.pool.QueryRow(ctx, `SELECT user_id FROM public.pay_cycles WHERE id = $1`, cycleID).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return SplitExecution{}, ErrCycleNotFound
	}
	if err != nil {
		return SplitExecution{}, err
	}
	return s.ledger.GetSplitExecution(ctx, userID, cycleID)
}

// List recent platform audit log entries with optional search filtering.
func (s *AdminService) ListAuditLogs(ctx context.Context, search string) ([]AdminAuditLogItem, error) {
	query := `
		SELECT al.id::TEXT, al.user_id::TEXT,
		       COALESCE(p.email, 'system'),
		       COALESCE(NULLIF(TRIM(p.first_name || ' ' || p.last_name), ''), 'System'),
		       COALESCE(p.role, 'system'),
		       al.action,
		       COALESCE(al.entity_type, ''),
		       COALESCE(al.entity_id::TEXT, ''),
		       COALESCE(al.metadata::TEXT, ''),
		       al.created_at
		FROM public.audit_logs al
		LEFT JOIN public.profiles p ON p.id = al.user_id
		WHERE 1=1
	`
	args := []any{}
	if strings.TrimSpace(search) != "" {
		query += ` AND (al.action ILIKE $1 OR COALESCE(p.email, '') ILIKE $1 OR COALESCE(al.entity_type, '') ILIKE $1)`
		args = append(args, "%"+strings.TrimSpace(search)+"%")
	}
	query += ` ORDER BY al.created_at DESC LIMIT 150`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]AdminAuditLogItem, 0)
	for rows.Next() {
		var it AdminAuditLogItem
		if err := rows.Scan(
			&it.ID, &it.UserID, &it.ActorEmail, &it.ActorName, &it.ActorRole,
			&it.Action, &it.EntityType, &it.EntityID, &it.Metadata, &it.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}
