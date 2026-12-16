package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

type DashboardSummary struct {
	SalaryAccount        *SalaryAccount    `json:"salary_account"`
	TotalSalaryReceived  int64             `json:"total_salary_received_kobo"`
	TotalAllocatedKobo   int64             `json:"total_allocated_kobo"`
	TotalWalletBalance   int64             `json:"total_wallet_balance_kobo"`
	RemainingSalaryKobo  int64             `json:"remaining_salary_kobo"`
	NextExpectedSalary   string            `json:"next_expected_salary_date"`
	NextExpectedSplit    string            `json:"next_expected_split_date"`
	SalaryAwaited        bool              `json:"salary_awaited"`
	CanRunNow            bool              `json:"can_run_now"`
	Wallets              []Wallet          `json:"wallets"`
	RecentSplits         []SplitExecution  `json:"recent_splits"`
	RecentTransactions   []TransactionView `json:"recent_transactions"`
	UnreadNotifications  int               `json:"unread_notifications"`
}

type TransactionView struct {
	ID                string    `json:"id"`
	JournalID         string    `json:"journal_id"`
	Reference         string    `json:"reference"`
	Description       string    `json:"description"`
	Category          string    `json:"category"`
	SourceLabel       string    `json:"source_label"`
	DestinationLabel  string    `json:"destination_label"`
	AmountKobo        int64     `json:"amount_kobo"`
	Currency          string    `json:"currency"`
	Status            string    `json:"status"`
	PayCycleID        *string   `json:"pay_cycle_id,omitempty"`
	TransferID        *string   `json:"transfer_id,omitempty"`
	ProviderReference *string   `json:"provider_reference,omitempty"`
	FailureReason     *string   `json:"failure_reason,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}

type TxFilter struct {
	Category      string
	Status        string
	DestinationID string
	Search        string
	From          *time.Time
	To            *time.Time
	Limit         int
	Offset        int
}

type NotificationItem struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	Type      string    `json:"type"`
	IsRead    bool      `json:"is_read"`
	CreatedAt time.Time `json:"created_at"`
}

func ComputeNextExpectedDate(payDay int, now time.Time) (time.Time, bool) {
	if payDay < 1 {
		payDay = 1
	}
	if payDay > 31 {
		payDay = 31
	}

	clamp := func(year int, month time.Month, day int) time.Time {
		lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, now.Location()).Day()
		if day > lastDay {
			day = lastDay
		}
		return time.Date(year, month, day, 9, 0, 0, 0, now.Location())
	}

	thisMonth := clamp(now.Year(), now.Month(), payDay)
	if now.Day() <= thisMonth.Day() {
		return thisMonth, now.Day() == thisMonth.Day()
	}
	nextMonth := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, now.Location())
	return clamp(nextMonth.Year(), nextMonth.Month(), payDay), false
}

func (s *LedgerService) GetDashboard(ctx context.Context, userID string, destSvc *DestinationService, kycSvc *KycService) (DashboardSummary, error) {
	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return DashboardSummary{}, err
	}

	loc, err := time.LoadLocation(profile.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	nextDate, isToday := ComputeNextExpectedDate(profile.PayDayOfMonth, now)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)

	var (
		overview          KycOverview
		wallets           []Wallet
		totalSalary       int64
		totalAllocated    int64
		depositsThisMonth int
		activeRuleCount   int
		unreadCount       int
		splits            []SplitExecution
		txs               []TransactionView
		wg                sync.WaitGroup
	)

	// Fetch independent dashboard sections concurrently to cut round-trip latency.
	wg.Add(5)
	go func() {
		defer wg.Done()
		overview, _ = kycSvc.GetOverview(ctx, userID)
	}()
	go func() {
		defer wg.Done()
		wallets, _ = destSvc.ListWallets(ctx, userID)
	}()
	go func() {
		defer wg.Done()
		_ = s.pool.QueryRow(ctx, `
			SELECT
				COALESCE((SELECT SUM(amount_kobo) FROM public.salary_deposits WHERE user_id = $1 AND status = 'confirmed'), 0)::BIGINT,
				COALESCE((SELECT SUM(total_allocated_kobo) FROM public.pay_cycles WHERE user_id = $1), 0)::BIGINT,
				(SELECT COUNT(*) FROM public.salary_deposits WHERE user_id = $1 AND status = 'confirmed' AND created_at >= $2)::INT,
				(SELECT COUNT(*) FROM public.split_rules WHERE user_id = $1 AND status = 'active')::INT,
				(SELECT COUNT(*) FROM public.notifications WHERE user_id = $1 AND is_read = FALSE)::INT
		`, userID, monthStart).Scan(&totalSalary, &totalAllocated, &depositsThisMonth, &activeRuleCount, &unreadCount)
	}()
	go func() {
		defer wg.Done()
		splits, _ = s.ListSplitExecutions(ctx, userID, 5)
	}()
	go func() {
		defer wg.Done()
		txs, _, _ = s.ListTransactions(ctx, userID, TxFilter{Limit: 8})
	}()
	wg.Wait()

	var totalWalletBal int64
	for _, w := range wallets {
		totalWalletBal += w.BalanceKobo
	}

	var remainingSalary int64
	if overview.SalaryAccount != nil {
		remainingSalary = overview.SalaryAccount.BalanceKobo
	}

	salaryAwaited := (now.Day() >= nextDate.Day() || isToday) && depositsThisMonth == 0

	return DashboardSummary{
		SalaryAccount:       overview.SalaryAccount,
		TotalSalaryReceived: totalSalary,
		TotalAllocatedKobo:  totalAllocated,
		TotalWalletBalance:  totalWalletBal,
		RemainingSalaryKobo: remainingSalary,
		NextExpectedSalary:  nextDate.Format("2006-01-02"),
		NextExpectedSplit:   nextDate.Format("2006-01-02"),
		SalaryAwaited:       salaryAwaited,
		CanRunNow:           profile.KycStatus == "approved" && remainingSalary > 0 && activeRuleCount > 0,
		Wallets:             wallets,
		RecentSplits:        splits,
		RecentTransactions:  txs,
		UnreadNotifications: unreadCount,
	}, nil
}

func (s *LedgerService) ListSplitExecutions(ctx context.Context, userID string, limit int) ([]SplitExecution, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.pool.Query(ctx, `
		SELECT pc.id, pc.user_id, pc.cycle_key, pc.trigger_type, pc.provider_reference,
		       pc.total_income_kobo, pc.total_allocated_kobo, pc.remainder_kobo,
		       pc.status, pc.is_test_run, pc.created_at,
		       COALESCE(SUM(CASE WHEN pca.destination_type = 'wallet' AND pca.status = 'success' THEN pca.allocated_amount_kobo ELSE 0 END), 0)::BIGINT,
		       COALESCE(SUM(CASE WHEN pca.destination_type = 'beneficiary' AND pca.status IN ('success','pending') THEN pca.allocated_amount_kobo ELSE 0 END), 0)::BIGINT
		FROM public.pay_cycles pc
		LEFT JOIN public.pay_cycle_allocations pca ON pca.pay_cycle_id = pc.id
		WHERE pc.user_id = $1
		GROUP BY pc.id
		ORDER BY pc.created_at DESC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]SplitExecution, 0)
	for rows.Next() {
		var ex SplitExecution
		if err := rows.Scan(&ex.ID, &ex.UserID, &ex.CycleKey, &ex.TriggerType, &ex.ProviderReference,
			&ex.TotalIncomeKobo, &ex.TotalAllocatedKobo, &ex.RemainderKobo, &ex.Status, &ex.IsTestRun,
			&ex.CreatedAt, &ex.TotalWalletKobo, &ex.TotalBeneficiaryKobo); err != nil {
			return nil, err
		}
		list = append(list, ex)
	}
	return list, rows.Err()
}

func (s *LedgerService) GetSplitExecution(ctx context.Context, userID, cycleID string) (SplitExecution, error) {
	var ex SplitExecution
	err := s.pool.QueryRow(ctx, `
		SELECT pc.id, pc.user_id, pc.cycle_key, pc.trigger_type, pc.provider_reference,
		       pc.total_income_kobo, pc.total_allocated_kobo, pc.remainder_kobo,
		       pc.status, pc.is_test_run, pc.created_at,
		       COALESCE(SUM(CASE WHEN pca.destination_type = 'wallet' AND pca.status = 'success' THEN pca.allocated_amount_kobo ELSE 0 END), 0)::BIGINT,
		       COALESCE(SUM(CASE WHEN pca.destination_type = 'beneficiary' AND pca.status IN ('success','pending') THEN pca.allocated_amount_kobo ELSE 0 END), 0)::BIGINT
		FROM public.pay_cycles pc
		LEFT JOIN public.pay_cycle_allocations pca ON pca.pay_cycle_id = pc.id
		WHERE pc.id = $1 AND pc.user_id = $2
		GROUP BY pc.id
	`, cycleID, userID).Scan(&ex.ID, &ex.UserID, &ex.CycleKey, &ex.TriggerType, &ex.ProviderReference,
		&ex.TotalIncomeKobo, &ex.TotalAllocatedKobo, &ex.RemainderKobo, &ex.Status, &ex.IsTestRun,
		&ex.CreatedAt, &ex.TotalWalletKobo, &ex.TotalBeneficiaryKobo)
	if errors.Is(err, pgx.ErrNoRows) {
		return SplitExecution{}, ErrCycleNotFound
	}
	if err != nil {
		return SplitExecution{}, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, split_rule_id, rule_name_snapshot, destination_type, destination_label_snapshot,
		       priority, requested_amount_kobo, allocated_amount_kobo, status, COALESCE(skip_or_fail_reason, ''), transfer_id
		FROM public.pay_cycle_allocations
		WHERE pay_cycle_id = $1
		ORDER BY priority ASC, created_at ASC
	`, cycleID)
	if err != nil {
		return SplitExecution{}, err
	}
	defer rows.Close()

	ex.Allocations = make([]AllocationOutcome, 0)
	for rows.Next() {
		var a AllocationOutcome
		if err := rows.Scan(&a.ID, &a.RuleID, &a.RuleName, &a.DestinationType, &a.DestinationLabel,
			&a.Priority, &a.RequestedKobo, &a.AllocatedKobo, &a.Status, &a.SkipOrFailReason, &a.TransferID); err != nil {
			return SplitExecution{}, err
		}
		ex.Allocations = append(ex.Allocations, a)
	}
	return ex, rows.Err()
}

func (s *LedgerService) ListTransactions(ctx context.Context, userID string, f TxFilter) ([]TransactionView, int, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 25
	}

	baseWhere := ` WHERE d.user_id = $1 AND d.entry_type = 'DEBIT' `
	args := []any{userID}
	idx := 2

	if f.Category != "" && f.Category != "all" {
		baseWhere += fmt.Sprintf(` AND d.category = $%d `, idx)
		args = append(args, f.Category)
		idx++
	}
	if f.Status != "" && f.Status != "all" {
		baseWhere += fmt.Sprintf(` AND (CASE WHEN d.category = 'REVERSAL' THEN 'reversed' ELSE COALESCE(t.status, d.status) END) = $%d `, idx)
		args = append(args, f.Status)
		idx++
	}
	if f.DestinationID != "" {
		baseWhere += fmt.Sprintf(` AND (c.account_id::TEXT = $%d OR d.account_id::TEXT = $%d OR d.beneficiary_id::TEXT = $%d) `, idx, idx, idx)
		args = append(args, f.DestinationID)
		idx++
	}
	if f.Search != "" {
		baseWhere += fmt.Sprintf(` AND (d.reference ILIKE $%d OR d.description ILIKE $%d OR COALESCE(b.name, '') ILIKE $%d) `, idx, idx, idx)
		args = append(args, "%"+strings.TrimSpace(f.Search)+"%")
		idx++
	}
	if f.From != nil {
		baseWhere += fmt.Sprintf(` AND d.created_at >= $%d `, idx)
		args = append(args, *f.From)
		idx++
	}
	if f.To != nil {
		baseWhere += fmt.Sprintf(` AND d.created_at <= $%d `, idx)
		args = append(args, *f.To)
		idx++
	}

	fromClause := `
		FROM public.ledger_entries d
		JOIN public.ledger_entries c ON c.journal_id = d.journal_id AND c.entry_type = 'CREDIT'
		JOIN public.accounts da ON da.id = d.account_id
		JOIN public.accounts ca ON ca.id = c.account_id
		LEFT JOIN public.transfers t ON t.id = d.transfer_id
		LEFT JOIN public.beneficiaries b ON b.id = d.beneficiary_id
	`

	var total int
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) `+fromClause+baseWhere, args...).Scan(&total)

	query := `
		SELECT d.id, d.journal_id, d.reference, COALESCE(d.description, ''), d.category,
		       CASE
		           WHEN d.category = 'REVERSAL' AND d.beneficiary_id IS NOT NULL THEN COALESCE(b.name || ' (' || b.bank_name || ')', 'Failed Payout')
		           WHEN d.category = 'REVERSAL' THEN 'Failed Payout'
		           WHEN da.account_type = 'clearing' THEN 'External Payroll'
		           ELSE da.label
		       END AS source_label,
		       CASE
		           WHEN d.category = 'REVERSAL' THEN ca.label
		           WHEN d.beneficiary_id IS NOT NULL THEN COALESCE(b.name || ' (' || b.bank_name || ')', ca.label)
		           WHEN ca.account_type = 'clearing' THEN 'External Payout'
		           ELSE ca.label
		       END AS destination_label,
		       d.amount_kobo, d.currency,
		       CASE WHEN d.category = 'REVERSAL' THEN 'reversed' ELSE COALESCE(t.status, d.status) END AS status,
		       d.pay_cycle_id, d.transfer_id, t.provider_reference, t.failure_reason, d.created_at
	` + fromClause + baseWhere + fmt.Sprintf(` ORDER BY d.created_at DESC, CASE d.category WHEN 'SALARY_PAYIN' THEN 1 WHEN 'WALLET_SPLIT' THEN 2 WHEN 'BENEFICIARY_PAYOUT' THEN 2 ELSE 3 END DESC, d.id DESC LIMIT $%d OFFSET $%d`, idx, idx+1)

	args = append(args, f.Limit, f.Offset)
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	list := make([]TransactionView, 0)
	for rows.Next() {
		var tv TransactionView
		if err := rows.Scan(&tv.ID, &tv.JournalID, &tv.Reference, &tv.Description, &tv.Category,
			&tv.SourceLabel, &tv.DestinationLabel, &tv.AmountKobo, &tv.Currency, &tv.Status,
			&tv.PayCycleID, &tv.TransferID, &tv.ProviderReference, &tv.FailureReason, &tv.CreatedAt); err != nil {
			return nil, 0, err
		}
		list = append(list, tv)
	}
	return list, total, rows.Err()
}

func (s *LedgerService) GetTransactionDetail(ctx context.Context, userID, txID string) (TransactionView, error) {
	var tv TransactionView
	err := s.pool.QueryRow(ctx, `
		SELECT d.id, d.journal_id, d.reference, COALESCE(d.description, ''), d.category,
		       CASE
		           WHEN d.category = 'REVERSAL' AND d.beneficiary_id IS NOT NULL THEN COALESCE(b.name || ' (' || b.bank_name || ')', 'Failed Payout')
		           WHEN d.category = 'REVERSAL' THEN 'Failed Payout'
		           WHEN da.account_type = 'clearing' THEN 'External Payroll'
		           ELSE da.label
		       END AS source_label,
		       CASE
		           WHEN d.category = 'REVERSAL' THEN ca.label
		           WHEN d.beneficiary_id IS NOT NULL THEN COALESCE(b.name || ' (' || b.bank_name || ')', ca.label)
		           WHEN ca.account_type = 'clearing' THEN 'External Payout'
		           ELSE ca.label
		       END AS destination_label,
		       d.amount_kobo, d.currency,
		       CASE WHEN d.category = 'REVERSAL' THEN 'reversed' ELSE COALESCE(t.status, d.status) END AS status,
		       d.pay_cycle_id, d.transfer_id, t.provider_reference, t.failure_reason, d.created_at
		FROM public.ledger_entries d
		JOIN public.ledger_entries c ON c.journal_id = d.journal_id AND c.entry_type = 'CREDIT'
		JOIN public.accounts da ON da.id = d.account_id
		JOIN public.accounts ca ON ca.id = c.account_id
		LEFT JOIN public.transfers t ON t.id = d.transfer_id
		LEFT JOIN public.beneficiaries b ON b.id = d.beneficiary_id
		WHERE (d.id::TEXT = $1 OR d.journal_id::TEXT = $1) AND d.user_id = $2 AND d.entry_type = 'DEBIT'
		LIMIT 1
	`, txID, userID).Scan(&tv.ID, &tv.JournalID, &tv.Reference, &tv.Description, &tv.Category,
		&tv.SourceLabel, &tv.DestinationLabel, &tv.AmountKobo, &tv.Currency, &tv.Status,
		&tv.PayCycleID, &tv.TransferID, &tv.ProviderReference, &tv.FailureReason, &tv.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return TransactionView{}, errors.New("transaction not found")
	}
	return tv, err
}

func (s *LedgerService) ListNotifications(ctx context.Context, userID string) ([]NotificationItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, title, message, type, is_read, created_at
		FROM public.notifications
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT 40
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]NotificationItem, 0)
	for rows.Next() {
		var n NotificationItem
		if err := rows.Scan(&n.ID, &n.Title, &n.Message, &n.Type, &n.IsRead, &n.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, n)
	}
	return items, rows.Err()
}

func (s *LedgerService) MarkNotificationRead(ctx context.Context, userID, notifID string) error {
	if notifID == "all" {
		_, err := s.pool.Exec(ctx, `UPDATE public.notifications SET is_read = TRUE WHERE user_id = $1`, userID)
		return err
	}
	_, err := s.pool.Exec(ctx, `UPDATE public.notifications SET is_read = TRUE WHERE id = $1 AND user_id = $2`, notifID, userID)
	return err
}

func (s *LedgerService) ExportUserData(ctx context.Context, userID string, destSvc *DestinationService, ruleSvc *RuleService) (map[string]any, error) {
	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	wallets, _ := destSvc.ListWallets(ctx, userID)
	beneficiaries, _ := destSvc.ListBeneficiaries(ctx, userID)
	rules, _ := ruleSvc.ListRules(ctx, userID, "all")
	txs, _, _ := s.ListTransactions(ctx, userID, TxFilter{Limit: 100})

	return map[string]any{
		"exported_at":   time.Now().UTC().Format(time.RFC3339),
		"profile":       profile,
		"wallets":       wallets,
		"beneficiaries": beneficiaries,
		"split_rules":   rules,
		"transactions":  txs,
	}, nil
}
