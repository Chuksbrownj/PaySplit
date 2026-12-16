package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"paysplit-backend/internal/ports"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInsufficientFunds     = errors.New("insufficient available funds for this operation")
	ErrSalaryAccountMissing  = errors.New("dedicated salary collection account has not been provisioned")
	ErrTransferNotFound      = errors.New("transfer not found")
	ErrCycleNotFound         = errors.New("split execution not found")
	ErrInvalidWebhookSig     = errors.New("invalid webhook signature")
)

type AllocationOutcome struct {
	ID                 string  `json:"id"`
	RuleID             *string `json:"rule_id,omitempty"`
	RuleName           string  `json:"rule_name"`
	DestinationType    string  `json:"destination_type"`
	DestinationLabel   string  `json:"destination_label"`
	Priority           int     `json:"priority"`
	RequestedKobo      int64   `json:"requested_amount_kobo"`
	AllocatedKobo      int64   `json:"allocated_amount_kobo"`
	Status             string  `json:"status"`
	SkipOrFailReason   string  `json:"skip_or_fail_reason,omitempty"`
	TransferID         *string `json:"transfer_id,omitempty"`
}

type SplitExecution struct {
	ID                  string              `json:"id"`
	UserID              string              `json:"user_id"`
	CycleKey            string              `json:"cycle_key"`
	TriggerType         string              `json:"trigger_type"`
	ProviderReference   *string             `json:"provider_reference,omitempty"`
	TotalIncomeKobo     int64               `json:"total_income_kobo"`
	TotalAllocatedKobo  int64               `json:"total_allocated_kobo"`
	TotalWalletKobo     int64               `json:"total_wallet_kobo"`
	TotalBeneficiaryKobo int64              `json:"total_beneficiary_kobo"`
	RemainderKobo       int64               `json:"remainder_kobo"`
	Status              string              `json:"status"`
	IsTestRun           bool                `json:"is_test_run"`
	CreatedAt           time.Time           `json:"created_at"`
	Allocations         []AllocationOutcome `json:"allocations,omitempty"`
}

type pendingTransferDispatch struct {
	TransferID    string
	AllocationID  string
	RuleName      string
	BeneficiaryID string
	RecipientCode string
	Beneficiary   string
	AmountKobo    int64
	Narration     string
	Idempotency   string
}

type LedgerService struct {
	pool     *pgxpool.Pool
	auth     *AuthService
	payments PaymentResolver
	emails   ports.EmailProvider
}

func NewLedgerService(pool *pgxpool.Pool, auth *AuthService, payments PaymentResolver, emails ports.EmailProvider) *LedgerService {
	return &LedgerService{pool: pool, auth: auth, payments: payments, emails: emails}
}

func FormatNaira(kobo int64) string {
	sign := ""
	if kobo < 0 {
		sign = "-"
		kobo = -kobo
	}
	naira := kobo / 100
	rem := kobo % 100
	s := fmt.Sprintf("%d", naira)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	return fmt.Sprintf("%s₦%s.%02d", sign, strings.Join(parts, ","), rem)
}

func (s *LedgerService) PreviewRunNow(ctx context.Context, userID string) (SplitPlan, error) {
	var collectionID string
	var balanceKobo int64
	err := s.pool.QueryRow(ctx, `
		SELECT account_id, balance_kobo
		FROM public.account_balances
		WHERE user_id = $1 AND account_type = 'collection' AND is_archived = FALSE
		LIMIT 1
	`, userID).Scan(&collectionID, &balanceKobo)
	if errors.Is(err, pgx.ErrNoRows) {
		return SplitPlan{}, ErrSalaryAccountMissing
	}
	if err != nil {
		return SplitPlan{}, err
	}

	rules, err := s.loadActiveRuleSpecs(ctx, s.pool, userID)
	if err != nil {
		return SplitPlan{}, err
	}
	return CalculateSplitPlan(balanceKobo, balanceKobo, rules), nil
}

func (s *LedgerService) ExecuteRunNow(ctx context.Context, userID, idempotencyKey string) (SplitExecution, error) {
	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return SplitExecution{}, err
	}
	if profile.KycStatus != "approved" {
		return SplitExecution{}, ErrKycNotApproved
	}

	if strings.TrimSpace(idempotencyKey) == "" {
		idempotencyKey = uuid.NewString()
	}
	cycleKey := "manual-" + strings.TrimSpace(idempotencyKey)

	var existingID string
	err = s.pool.QueryRow(ctx, `SELECT id FROM public.pay_cycles WHERE user_id = $1 AND cycle_key = $2`, userID, cycleKey).Scan(&existingID)
	if err == nil {
		return s.GetSplitExecution(ctx, userID, existingID)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SplitExecution{}, err
	}
	defer tx.Rollback(ctx)

	collectionID, clearingID, availableKobo, err := s.lockCollectionAndClearing(ctx, tx, userID)
	if err != nil {
		return SplitExecution{}, err
	}
	if availableKobo <= 0 {
		return SplitExecution{}, ErrInsufficientFunds
	}

	cycleID, dispatches, err := s.executeSplitTx(ctx, tx, profile, collectionID, clearingID, availableKobo, availableKobo, cycleKey, "manual", "", nil, false)
	if err != nil {
		return SplitExecution{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return SplitExecution{}, err
	}

	s.dispatchExternalTransfers(ctx, profile, cycleID, dispatches)
	return s.GetSplitExecution(ctx, userID, cycleID)
}

// RecordSalaryPayInAndSplit credits confirmed salary and executes active rules idempotently.
func (s *LedgerService) RecordSalaryPayInAndSplit(
	ctx context.Context,
	userID string,
	amountKobo int64,
	providerRef string,
	triggerType string,
	adminID *string,
	isTestRun bool,
) (SplitExecution, error) {
	if amountKobo <= 0 {
		return SplitExecution{}, errors.New("salary amount must be greater than zero")
	}

	var existingCycleID *string
	err := s.pool.QueryRow(ctx, `
		SELECT pay_cycle_id FROM public.salary_deposits WHERE provider_reference = $1
	`, providerRef).Scan(&existingCycleID)
	if err == nil && existingCycleID != nil {
		return s.GetSplitExecution(ctx, userID, *existingCycleID)
	}

	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return SplitExecution{}, err
	}
	if profile.KycStatus != "approved" {
		return SplitExecution{}, ErrKycNotApproved
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SplitExecution{}, err
	}
	defer tx.Rollback(ctx)

	collectionID, clearingID, prevBalance, err := s.lockCollectionAndClearing(ctx, tx, userID)
	if err != nil {
		return SplitExecution{}, err
	}

	var depositID string
	err = tx.QueryRow(ctx, `
		INSERT INTO public.salary_deposits (
			user_id, account_id, amount_kobo, currency, provider, provider_reference,
			status, initiated_by_admin_id, is_test_run
		)
		VALUES ($1, $2, $3, 'NGN', 'paystack', $4, 'confirmed', $5, $6)
		RETURNING id
	`, userID, collectionID, amountKobo, providerRef, adminID, isTestRun).Scan(&depositID)
	if err != nil {
		return SplitExecution{}, fmt.Errorf("failed to record salary deposit: %w", err)
	}

	payInJournal := uuid.NewString()
	desc := "Confirmed salary deposit"
	if isTestRun {
		desc = "Confirmed salary deposit (Admin Sandbox Test)"
	}
	if err := insertBalancedJournalTx(ctx, tx, payInJournal, userID, clearingID, collectionID, amountKobo, "SALARY_PAYIN", providerRef, desc, nil, nil, nil); err != nil {
		return SplitExecution{}, err
	}

	newAvailable := prevBalance + amountKobo
	cycleKey := "payin-" + providerRef
	cycleID, dispatches, err := s.executeSplitTx(ctx, tx, profile, collectionID, clearingID, amountKobo, newAvailable, cycleKey, triggerType, providerRef, adminID, isTestRun)
	if err != nil {
		return SplitExecution{}, err
	}

	_, err = tx.Exec(ctx, `UPDATE public.salary_deposits SET pay_cycle_id = $1 WHERE id = $2`, cycleID, depositID)
	if err != nil {
		return SplitExecution{}, err
	}

	_, _ = tx.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id, metadata)
		VALUES ($1, 'SALARY_PAYIN_RECORDED', 'salary_deposit', $2, $3)
	`, userID, depositID, fmt.Sprintf(`{"amount_kobo":%d,"reference":%q,"test_run":%t}`, amountKobo, providerRef, isTestRun))

	_, _ = tx.Exec(ctx, `
		INSERT INTO public.notifications (user_id, title, message, type)
		VALUES ($1, 'Salary received', $2, 'split')
	`, userID, fmt.Sprintf("Confirmed deposit of %s into your salary account. Automatic split initiated.", FormatNaira(amountKobo)))

	if err := tx.Commit(ctx); err != nil {
		return SplitExecution{}, err
	}

	if s.emails != nil && profile.NotificationPreferences.EmailSalaryReceived {
		_ = s.emails.SendEmail(ctx, profile.Email, "Salary Received in PaySplit",
			fmt.Sprintf("<p>Hi %s,</p><p>We confirmed an incoming salary payment of <strong>%s</strong> (ref: %s). Your active split rules are being processed.</p>", profile.FirstName, FormatNaira(amountKobo), providerRef))
	}

	s.dispatchExternalTransfers(ctx, profile, cycleID, dispatches)
	return s.GetSplitExecution(ctx, userID, cycleID)
}

func (s *LedgerService) MoveWalletToSalary(ctx context.Context, userID, walletID string, amountKobo int64, idempotencyKey string) (int64, int64, error) {
	if amountKobo <= 0 {
		return 0, 0, errors.New("amount must be greater than zero")
	}
	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return 0, 0, err
	}
	if profile.KycStatus != "approved" {
		return 0, 0, ErrKycNotApproved
	}

	if strings.TrimSpace(idempotencyKey) == "" {
		idempotencyKey = uuid.NewString()
	}
	ref := "w2s_" + strings.TrimSpace(idempotencyKey)

	var dupCount int
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM public.ledger_entries WHERE user_id = $1 AND reference = $2`, userID, ref).Scan(&dupCount)
	if dupCount > 0 {
		return s.getWalletAndSalaryBalances(ctx, userID, walletID)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback(ctx)

	var lockedWalletID, walletLabel string
	err = tx.QueryRow(ctx, `
		SELECT id, label FROM public.accounts
		WHERE id = $1 AND user_id = $2 AND account_type = 'wallet' AND is_archived = FALSE
		FOR UPDATE
	`, walletID, userID).Scan(&lockedWalletID, &walletLabel)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, ErrWalletNotFound
	}
	if err != nil {
		return 0, 0, err
	}

	var walletBalance int64
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN entry_type = 'CREDIT' THEN amount_kobo ELSE -amount_kobo END), 0)::BIGINT
		FROM public.ledger_entries
		WHERE account_id = $1
	`, walletID).Scan(&walletBalance)
	if err != nil {
		return 0, 0, err
	}
	if amountKobo > walletBalance {
		return 0, 0, ErrInsufficientFunds
	}

	collectionID, _, _, err := s.lockCollectionAndClearing(ctx, tx, userID)
	if err != nil {
		return 0, 0, err
	}

	journalID := uuid.NewString()
	desc := fmt.Sprintf("Moved from %s back to Salary Account", walletLabel)
	if err := insertBalancedJournalTx(ctx, tx, journalID, userID, walletID, collectionID, amountKobo, "WALLET_TO_SALARY", ref, desc, nil, nil, nil); err != nil {
		return 0, 0, err
	}

	_, _ = tx.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id, metadata)
		VALUES ($1, 'WALLET_TO_SALARY_MOVE', 'account', $2, $3)
	`, userID, walletID, fmt.Sprintf(`{"amount_kobo":%d,"reference":%q}`, amountKobo, ref))

	if err := tx.Commit(ctx); err != nil {
		return 0, 0, err
	}

	return s.getWalletAndSalaryBalances(ctx, userID, walletID)
}

func (s *LedgerService) ReconcileOrRetryTransfer(ctx context.Context, userID, transferID string, retryIfFailed bool) (string, error) {
	var currentStatus, benID, idempotencyKey string
	var providerRef *string
	var amountKobo int64
	var cycleID *string
	var retryCount int
	var recCode *string
	var benName string
	var narration *string

	err := s.pool.QueryRow(ctx, `
		SELECT t.status, t.beneficiary_id, t.idempotency_key, t.provider_reference, t.amount_kobo,
		       t.pay_cycle_id, t.retry_count, b.provider_recipient_code, b.name, b.narration
		FROM public.transfers t
		JOIN public.beneficiaries b ON b.id = t.beneficiary_id
		WHERE t.id = $1 AND t.user_id = $2
	`, transferID, userID).Scan(&currentStatus, &benID, &idempotencyKey, &providerRef, &amountKobo, &cycleID, &retryCount, &recCode, &benName, &narration)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrTransferNotFound
	}
	if err != nil {
		return "", err
	}

	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return "", err
	}
	payProvider := s.payments.PaymentForCountry(profile.CountryCode)

	// Reconcile uncertain/pending provider state before ever attempting a retry (FR-28).
	if currentStatus == "pending" || currentStatus == "retrying" {
		refToCheck := idempotencyKey
		if providerRef != nil && *providerRef != "" {
			refToCheck = *providerRef
		}
		res, err := payProvider.VerifyTransfer(ctx, refToCheck)
		if err == nil {
			if res.Status == ports.TransferStatusSuccess {
				if err := s.markTransferSucceeded(ctx, transferID); err != nil {
					return "", err
				}
				return "success", nil
			}
			if res.Status == ports.TransferStatusFailed {
				if err := s.markTransferFailedAndReverse(ctx, userID, transferID, res.FailureReason); err != nil {
					return "", err
				}
				currentStatus = "failed"
			} else {
				_, _ = s.pool.Exec(ctx, `UPDATE public.transfers SET last_reconciled_at = NOW(), updated_at = NOW() WHERE id = $1`, transferID)
				return currentStatus, nil
			}
		}
	}

	if currentStatus == "success" || !retryIfFailed {
		return currentStatus, nil
	}

	if recCode == nil || *recCode == "" {
		return "", errors.New("beneficiary has no valid payout recipient code")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	collectionID, clearingID, availableKobo, err := s.lockCollectionAndClearing(ctx, tx, userID)
	if err != nil {
		return "", err
	}
	if availableKobo < amountKobo {
		return "", ErrInsufficientFunds
	}

	newRetry := retryCount + 1
	attemptRef := fmt.Sprintf("%s_r%d", idempotencyKey, newRetry)

	_, err = tx.Exec(ctx, `
		UPDATE public.transfers
		SET status = 'retrying', retry_count = $1, failure_reason = NULL, updated_at = NOW()
		WHERE id = $2
	`, newRetry, transferID)
	if err != nil {
		return "", err
	}

	journalID := uuid.NewString()
	desc := fmt.Sprintf("Retry #%d payout to %s", newRetry, benName)
	if err := insertBalancedJournalTx(ctx, tx, journalID, userID, collectionID, clearingID, amountKobo, "BENEFICIARY_PAYOUT", attemptRef, desc, cycleID, &transferID, &benID); err != nil {
		return "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", err
	}

	reason := "PaySplit Salary Disbursement"
	if narration != nil && *narration != "" {
		reason = *narration
	}

	res, _ := payProvider.InitiateTransfer(ctx, ports.TransferRequest{
		AmountKobo:           amountKobo,
		Currency:             "NGN",
		RecipientCode:        *recCode,
		Reason:               reason,
		IdempotencyReference: attemptRef,
	})

	switch res.Status {
	case ports.TransferStatusSuccess:
		_ = s.markTransferSucceeded(ctx, transferID)
		return "success", nil
	case ports.TransferStatusFailed:
		_ = s.markTransferFailedAndReverse(ctx, userID, transferID, res.FailureReason)
		return "failed", nil
	default:
		_, _ = s.pool.Exec(ctx, `UPDATE public.transfers SET status = 'pending', provider_reference = $1, updated_at = NOW() WHERE id = $2`, res.ProviderReference, transferID)
		return "pending", nil
	}
}

func (s *LedgerService) HandlePaystackWebhook(ctx context.Context, rawBody []byte, signature string) error {
	payProvider := s.payments.PaymentForCountry("NG")
	if !payProvider.VerifyWebhookSignature(rawBody, signature) {
		return ErrInvalidWebhookSig
	}

	var event struct {
		Event string `json:"event"`
		Data  struct {
			Reference     string `json:"reference"`
			Amount        int64  `json:"amount"`
			Status        string `json:"status"`
			GatewayResp   string `json:"gateway_response"`
			Customer      struct {
				CustomerCode string `json:"customer_code"`
				Email        string `json:"email"`
			} `json:"customer"`
			Metadata struct {
				ReceiverAccountNumber string `json:"receiver_account_number"`
			} `json:"metadata"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawBody, &event); err != nil {
		return err
	}

	switch event.Event {
	case "charge.success":
		if event.Data.Amount <= 0 || event.Data.Reference == "" {
			return nil
		}
		var userID string
		if event.Data.Metadata.ReceiverAccountNumber != "" {
			_ = s.pool.QueryRow(ctx, `
				SELECT user_id FROM public.accounts WHERE virtual_account_number = $1 AND account_type = 'collection' LIMIT 1
			`, event.Data.Metadata.ReceiverAccountNumber).Scan(&userID)
		}
		if userID == "" && event.Data.Customer.CustomerCode != "" {
			_ = s.pool.QueryRow(ctx, `
				SELECT user_id FROM public.accounts WHERE provider_customer_code = $1 AND account_type = 'collection' LIMIT 1
			`, event.Data.Customer.CustomerCode).Scan(&userID)
		}
		if userID == "" && event.Data.Customer.Email != "" {
			_ = s.pool.QueryRow(ctx, `SELECT id FROM public.profiles WHERE email = $1`, strings.ToLower(event.Data.Customer.Email)).Scan(&userID)
		}
		if userID == "" {
			log.Printf("Paystack charge.success ignored: unknown user for ref %s", event.Data.Reference)
			return nil
		}
		_, err := s.RecordSalaryPayInAndSplit(ctx, userID, event.Data.Amount, event.Data.Reference, "webhook_payin", nil, false)
		return err

	case "transfer.success":
		var transferID string
		err := s.pool.QueryRow(ctx, `
			SELECT id FROM public.transfers WHERE provider_reference = $1 OR idempotency_key = $1 LIMIT 1
		`, event.Data.Reference).Scan(&transferID)
		if err == nil {
			return s.markTransferSucceeded(ctx, transferID)
		}

	case "transfer.failed", "transfer.reversed":
		var transferID, userID string
		err := s.pool.QueryRow(ctx, `
			SELECT id, user_id FROM public.transfers WHERE provider_reference = $1 OR idempotency_key = $1 LIMIT 1
		`, event.Data.Reference).Scan(&transferID, &userID)
		if err == nil {
			reason := event.Data.GatewayResp
			if reason == "" {
				reason = "Transfer " + event.Event + " reported by payment provider"
			}
			return s.markTransferFailedAndReverse(ctx, userID, transferID, reason)
		}
	}

	return nil
}

func (s *LedgerService) ReconcilePendingAndNotifyUpcoming(ctx context.Context) (int, int, int, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id FROM public.transfers WHERE status IN ('pending', 'retrying') LIMIT 50
	`)
	if err != nil {
		return 0, 0, 0, err
	}
	type pair struct{ id, userID string }
	var pending []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.id, &p.userID); err == nil {
			pending = append(pending, p)
		}
	}
	rows.Close()

	reconciled := 0
	for _, p := range pending {
		if _, err := s.ReconcileOrRetryTransfer(ctx, p.userID, p.id, false); err == nil {
			reconciled++
		}
	}

	// Notify users whose expected salary day is tomorrow without triggering any payout.
	nowUTC := time.Now().UTC()
	tomorrow := nowUTC.AddDate(0, 0, 1)
	lastDay := time.Date(tomorrow.Year(), tomorrow.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := tomorrow.Day()

	uRows, err := s.pool.Query(ctx, `
		SELECT id, email, first_name, pay_day_of_month
		FROM public.profiles
		WHERE kyc_status = 'approved'
		  AND (pay_day_of_month = $1 OR ($1 = $2 AND pay_day_of_month > $2))
	`, day, lastDay)
	reminded := 0
	if err == nil {
		for uRows.Next() {
			var uid, email, firstName string
			var payDay int
			if err := uRows.Scan(&uid, &email, &firstName, &payDay); err == nil {
				_, _ = s.pool.Exec(ctx, `
					INSERT INTO public.notifications (user_id, title, message, type)
					VALUES ($1, 'Upcoming expected salary', 'Your expected salary date is tomorrow. Active split rules will run automatically once funds arrive.', 'split')
				`, uid)
				if s.emails != nil {
					_ = s.emails.SendEmail(ctx, email, "Upcoming Expected Salary Reminder — PaySplit",
						fmt.Sprintf("<p>Hi %s,</p><p>Your expected salary date (day %d) is tomorrow. Once your salary lands in your dedicated PaySplit account, your active split rules will execute automatically.</p>", firstName, payDay))
				}
				reminded++
			}
		}
		uRows.Close()
	}

	statementsSent, _ := s.SendMonthlyStatements(ctx, nowUTC)
	return reconciled, reminded, statementsSent, nil
}

// Email previous month's PDF Statement of Account on the 1st of each month.
func (s *LedgerService) SendMonthlyStatements(ctx context.Context, now time.Time) (int, error) {
	utcNow := now.UTC()
	if utcNow.Day() != 1 {
		return 0, nil
	}

	prevStart := time.Date(utcNow.Year(), utcNow.Month()-1, 1, 0, 0, 0, 0, time.UTC)
	prevEnd := time.Date(utcNow.Year(), utcNow.Month(), 1, 0, 0, 0, 0, time.UTC).Add(-time.Nanosecond)
	monthKey := prevStart.Format("2006-01")
	monthLabel := prevStart.Format("January 2006")

	rows, err := s.pool.Query(ctx, `
		SELECT id, email, first_name
		FROM public.profiles
		WHERE role = 'user'
		  AND email_verified = TRUE
		  AND COALESCE((notification_preferences->>'email_monthly_summary')::BOOLEAN, TRUE) = TRUE
		  AND COALESCE(last_statement_month, '') <> $1
	`, monthKey)
	if err != nil {
		return 0, err
	}
	type targetUser struct{ id, email, firstName string }
	var recipients []targetUser
	for rows.Next() {
		var u targetUser
		if err := rows.Scan(&u.id, &u.email, &u.firstName); err == nil {
			recipients = append(recipients, u)
		}
	}
	rows.Close()

	sent := 0
	for _, u := range recipients {
		pdfBytes, _, err := s.GenerateStatementPDF(ctx, u.id, &prevStart, &prevEnd)
		if err != nil {
			continue
		}
		filename := fmt.Sprintf("paysplit-statement-%s.pdf", monthKey)
		subject := fmt.Sprintf("Your PaySplit Statement of Account — %s", monthLabel)
		body := fmt.Sprintf(
			`<div style="font-family:Inter,Arial,sans-serif;color:#171918;line-height:1.6">`+
				`<h2 style="margin:0 0 8px">Hi %s,</h2>`+
				`<p>Your official PaySplit <strong>Statement of Account for %s</strong> is attached as a PDF.</p>`+
				`<p style="color:#555653;font-size:13px">You can also download CSV or PDF statements for any custom date range anytime under <strong>Transactions &amp; Statements</strong>.</p>`+
				`</div>`,
			u.firstName, monthLabel,
		)
		if s.emails != nil {
			_ = s.emails.SendEmailWithAttachments(ctx, u.email, subject, body, []ports.EmailAttachment{
				{Filename: filename, Content: pdfBytes, ContentType: "application/pdf"},
			})
		}
		_, _ = s.pool.Exec(ctx, `UPDATE public.profiles SET last_statement_month = $1 WHERE id = $2`, monthKey, u.id)
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO public.notifications (user_id, title, message, type)
			VALUES ($1, $2, $3, 'split')
		`, u.id, "Monthly statement sent", fmt.Sprintf("Your %s Statement of Account PDF has been emailed to %s.", monthLabel, u.email))
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id, metadata)
			VALUES ($1, 'MONTHLY_STATEMENT_SENT', 'profile', $1, $2)
		`, u.id, fmt.Sprintf(`{"month":%q}`, monthKey))
		sent++
	}
	return sent, nil
}

func (s *LedgerService) executeSplitTx(
	ctx context.Context,
	tx pgx.Tx,
	profile UserProfile,
	collectionID string,
	clearingID string,
	originalSalaryKobo int64,
	availableFundsKobo int64,
	cycleKey string,
	triggerType string,
	providerRef string,
	adminID *string,
	isTestRun bool,
) (string, []pendingTransferDispatch, error) {
	rules, err := s.loadActiveRuleSpecs(ctx, tx, profile.ID)
	if err != nil {
		return "", nil, err
	}

	plan := CalculateSplitPlan(originalSalaryKobo, availableFundsKobo, rules)

	var cycleID string
	err = tx.QueryRow(ctx, `
		INSERT INTO public.pay_cycles (
			user_id, cycle_key, trigger_type, total_income_kobo, total_allocated_kobo,
			remainder_kobo, status, provider_reference, initiated_by_admin_id, is_test_run
		)
		VALUES ($1, $2, $3, $4, $5, $6, 'processing', $7, $8, $9)
		RETURNING id
	`, profile.ID, cycleKey, triggerType, originalSalaryKobo, plan.TotalAllocatedKobo,
		plan.RemainderKobo, nullableString(providerRef), adminID, isTestRun).Scan(&cycleID)
	if err != nil {
		return "", nil, fmt.Errorf("failed to create pay cycle: %w", err)
	}

	ruleMap := make(map[string]SplitRuleSpec, len(rules))
	for _, r := range rules {
		ruleMap[r.RuleID] = r
	}

	var dispatches []pendingTransferDispatch
	successCount := 0
	skippedCount := 0
	pendingCount := 0

	for _, item := range plan.Items {
		spec := ruleMap[item.RuleID]
		if item.Status == "skipped" {
			skippedCount++
			_, err = tx.Exec(ctx, `
				INSERT INTO public.pay_cycle_allocations (
					pay_cycle_id, split_rule_id, rule_name_snapshot, destination_type,
					destination_label_snapshot, priority, requested_amount_kobo, allocated_amount_kobo,
					status, skip_or_fail_reason
				)
				VALUES ($1, $2, $3, $4, $5, $6, $7, 0, 'skipped', $8)
			`, cycleID, item.RuleID, item.RuleName, item.DestinationType, item.DestinationLabel,
				item.Priority, item.RequestedKobo, item.SkipReason)
			if err != nil {
				return "", nil, err
			}
			continue
		}

		if item.DestinationType == "wallet" {
			journalID := uuid.NewString()
			ref := fmt.Sprintf("wsplit_%s_%s", cycleID[:8], item.RuleID[:8])
			desc := fmt.Sprintf("Auto-split to %s (%s)", item.DestinationLabel, item.RuleName)
			if err := insertBalancedJournalTx(ctx, tx, journalID, profile.ID, collectionID, item.DestinationID, item.AllocatedKobo, "WALLET_SPLIT", ref, desc, &cycleID, nil, nil); err != nil {
				return "", nil, err
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO public.pay_cycle_allocations (
					pay_cycle_id, split_rule_id, rule_name_snapshot, destination_type,
					destination_label_snapshot, priority, requested_amount_kobo, allocated_amount_kobo, status
				)
				VALUES ($1, $2, $3, 'wallet', $4, $5, $6, $7, 'success')
			`, cycleID, item.RuleID, item.RuleName, item.DestinationLabel, item.Priority, item.RequestedKobo, item.AllocatedKobo)
			if err != nil {
				return "", nil, err
			}
			successCount++
		} else {
			var recCode, benName *string
			var narration *string
			err = tx.QueryRow(ctx, `
				SELECT provider_recipient_code, name, narration FROM public.beneficiaries WHERE id = $1
			`, spec.DestinationID).Scan(&recCode, &benName, &narration)
			if err != nil {
				return "", nil, err
			}

			idemKey := fmt.Sprintf("trf_%s_%s", cycleID, item.RuleID)
			var transferID string
			err = tx.QueryRow(ctx, `
				INSERT INTO public.transfers (
					user_id, pay_cycle_id, beneficiary_id, amount_kobo, currency, idempotency_key, status
				)
				VALUES ($1, $2, $3, $4, 'NGN', $5, 'pending')
				RETURNING id
			`, profile.ID, cycleID, spec.DestinationID, item.AllocatedKobo, idemKey).Scan(&transferID)
			if err != nil {
				return "", nil, err
			}

			journalID := uuid.NewString()
			desc := fmt.Sprintf("Payout to %s (%s)", item.DestinationLabel, item.RuleName)
			if err := insertBalancedJournalTx(ctx, tx, journalID, profile.ID, collectionID, clearingID, item.AllocatedKobo, "BENEFICIARY_PAYOUT", idemKey, desc, &cycleID, &transferID, &spec.DestinationID); err != nil {
				return "", nil, err
			}

			var allocID string
			err = tx.QueryRow(ctx, `
				INSERT INTO public.pay_cycle_allocations (
					pay_cycle_id, split_rule_id, rule_name_snapshot, destination_type,
					destination_label_snapshot, priority, requested_amount_kobo, allocated_amount_kobo,
					status, transfer_id
				)
				VALUES ($1, $2, $3, 'beneficiary', $4, $5, $6, $7, 'pending', $8)
				RETURNING id
			`, cycleID, item.RuleID, item.RuleName, item.DestinationLabel, item.Priority, item.RequestedKobo, item.AllocatedKobo, transferID).Scan(&allocID)
			if err != nil {
				return "", nil, err
			}

			rCode := ""
			if recCode != nil {
				rCode = *recCode
			}
			narr := fmt.Sprintf("PaySplit: %s", item.RuleName)
			if narration != nil && *narration != "" {
				narr = *narration
			}

			dispatches = append(dispatches, pendingTransferDispatch{
				TransferID:    transferID,
				AllocationID:  allocID,
				RuleName:      item.RuleName,
				BeneficiaryID: spec.DestinationID,
				RecipientCode: rCode,
				Beneficiary:   item.DestinationLabel,
				AmountKobo:    item.AllocatedKobo,
				Narration:     narr,
				Idempotency:   idemKey,
			})
			pendingCount++
		}
	}

	cycleStatus := "completed"
	if pendingCount > 0 {
		cycleStatus = "processing"
	} else if skippedCount > 0 && successCount > 0 {
		cycleStatus = "partial"
	} else if skippedCount > 0 && successCount == 0 {
		cycleStatus = "failed"
	}

	_, err = tx.Exec(ctx, `UPDATE public.pay_cycles SET status = $1 WHERE id = $2`, cycleStatus, cycleID)
	if err != nil {
		return "", nil, err
	}

	_, _ = tx.Exec(ctx, `
		INSERT INTO public.audit_logs (user_id, action, entity_type, entity_id, metadata)
		VALUES ($1, 'SPLIT_EXECUTED', 'pay_cycle', $2, $3)
	`, profile.ID, cycleID, fmt.Sprintf(`{"trigger":%q,"allocated_kobo":%d,"remainder_kobo":%d}`, triggerType, plan.TotalAllocatedKobo, plan.RemainderKobo))

	return cycleID, dispatches, nil
}

func (s *LedgerService) dispatchExternalTransfers(ctx context.Context, profile UserProfile, cycleID string, dispatches []pendingTransferDispatch) {
	if len(dispatches) == 0 {
		s.refreshPayCycleStatus(ctx, cycleID)
		s.notifySplitOutcome(ctx, profile, cycleID)
		return
	}

	payProvider := s.payments.PaymentForCountry(profile.CountryCode)
	for _, d := range dispatches {
		if d.RecipientCode == "" {
			_ = s.markTransferFailedAndReverse(ctx, profile.ID, d.TransferID, "Missing payout recipient configuration")
			continue
		}

		res, _ := payProvider.InitiateTransfer(ctx, ports.TransferRequest{
			AmountKobo:           d.AmountKobo,
			Currency:             "NGN",
			RecipientCode:        d.RecipientCode,
			Reason:               d.Narration,
			IdempotencyReference: d.Idempotency,
		})

		switch res.Status {
		case ports.TransferStatusSuccess:
			_, _ = s.pool.Exec(ctx, `UPDATE public.transfers SET provider_reference = $1 WHERE id = $2`, res.ProviderReference, d.TransferID)
			_ = s.markTransferSucceeded(ctx, d.TransferID)
			if s.emails != nil && profile.NotificationPreferences.EmailSplitReceipt {
				_ = s.emails.SendEmail(ctx, profile.Email, "PaySplit Transfer Receipt",
					fmt.Sprintf("<p>Hi %s,</p><p>Disbursement of <strong>%s</strong> to <strong>%s</strong> (%s) succeeded. Ref: %s</p>", profile.FirstName, FormatNaira(d.AmountKobo), d.Beneficiary, d.RuleName, d.Idempotency))
			}

		case ports.TransferStatusFailed:
			_ = s.markTransferFailedAndReverse(ctx, profile.ID, d.TransferID, res.FailureReason)
			if s.emails != nil && profile.NotificationPreferences.EmailTransferFailed {
				_ = s.emails.SendEmail(ctx, profile.Email, "PaySplit Transfer Failed Alert",
					fmt.Sprintf("<p>Hi %s,</p><p>Your transfer of <strong>%s</strong> to <strong>%s</strong> failed (%s). The funds have been safely restored to your salary account.</p>", profile.FirstName, FormatNaira(d.AmountKobo), d.Beneficiary, res.FailureReason))
			}

		default:
			_, _ = s.pool.Exec(ctx, `
				UPDATE public.transfers SET status = 'pending', provider_reference = $1, updated_at = NOW() WHERE id = $2
			`, res.ProviderReference, d.TransferID)
		}
	}

	s.refreshPayCycleStatus(ctx, cycleID)
	s.notifySplitOutcome(ctx, profile, cycleID)
}

// Send in-app and email summary after a full or partial split executes.
func (s *LedgerService) notifySplitOutcome(ctx context.Context, profile UserProfile, cycleID string) {
	ex, err := s.GetSplitExecution(ctx, profile.ID, cycleID)
	if err != nil {
		return
	}

	skippedCount := 0
	var rowsHTML strings.Builder
	for _, a := range ex.Allocations {
		if a.Status == "skipped" {
			skippedCount++
		}
		note := ""
		if a.SkipOrFailReason != "" {
			note = fmt.Sprintf(" <span style=\"color:#C65948\">(%s)</span>", a.SkipOrFailReason)
		}
		rowsHTML.WriteString(fmt.Sprintf(
			`<tr><td style="padding:8px;border-bottom:1px solid #e5e7eb">P%d &middot; %s &rarr; %s</td><td style="padding:8px;border-bottom:1px solid #e5e7eb;text-align:right"><strong>%s</strong></td><td style="padding:8px;border-bottom:1px solid #e5e7eb;text-transform:capitalize">%s%s</td></tr>`,
			a.Priority, a.RuleName, a.DestinationLabel, FormatNaira(a.AllocatedKobo), a.Status, note,
		))
	}

	statusLabel := "Completed"
	if ex.Status == "partial" {
		statusLabel = "Partially Completed"
	} else if ex.Status == "failed" {
		statusLabel = "Failed"
	} else if ex.Status == "processing" {
		statusLabel = "Processing"
	}

	inAppMsg := fmt.Sprintf("Split %s: %s allocated from %s, with %s remaining in your salary account.",
		strings.ToLower(statusLabel), FormatNaira(ex.TotalAllocatedKobo), FormatNaira(ex.TotalIncomeKobo), FormatNaira(ex.RemainderKobo))
	if skippedCount > 0 {
		inAppMsg += fmt.Sprintf(" %d rule(s) skipped due to insufficient funds.", skippedCount)
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO public.notifications (user_id, title, message, type)
		VALUES ($1, $2, $3, 'split')
	`, profile.ID, "Split "+statusLabel, inAppMsg)

	if s.emails == nil || !profile.NotificationPreferences.EmailSplitReceipt {
		return
	}

	subject := fmt.Sprintf("PaySplit Receipt: Split %s (%s)", statusLabel, FormatNaira(ex.TotalAllocatedKobo))
	htmlBody := fmt.Sprintf(
		`<div style="font-family:Inter,Arial,sans-serif;color:#171918;max-width:600px">`+
			`<h2 style="margin:0 0 8px">Hi %s,</h2>`+
			`<p>Your PaySplit run is <strong>%s</strong>.</p>`+
			`<p style="background:#f8fafc;padding:12px 14px;border-radius:10px;border:1px solid #e2e8f0">`+
			`<strong>Salary / Pool:</strong> %s<br/>`+
			`<strong>Total Allocated:</strong> %s<br/>`+
			`<strong>Remaining in Salary Account:</strong> %s`+
			`</p>`+
			`<table style="width:100%%;border-collapse:collapse;font-size:13px;margin-top:12px">`+
			`<thead><tr style="background:#0f172a;color:#ffffff"><th style="padding:8px;text-align:left">Rule &amp; Destination</th><th style="padding:8px;text-align:right">Allocated</th><th style="padding:8px;text-align:left">Status</th></tr></thead>`+
			`<tbody>%s</tbody>`+
			`</table>`+
			`<p style="color:#64748b;font-size:12px;margin-top:16px">Sign in to PaySplit anytime to download PDF receipts or CSV/PDF statements.</p>`+
			`</div>`,
		profile.FirstName, statusLabel,
		FormatNaira(ex.TotalIncomeKobo), FormatNaira(ex.TotalAllocatedKobo), FormatNaira(ex.RemainderKobo),
		rowsHTML.String(),
	)
	_ = s.emails.SendEmail(ctx, profile.Email, subject, htmlBody)
}

func (s *LedgerService) markTransferSucceeded(ctx context.Context, transferID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE public.transfers SET status = 'success', last_reconciled_at = NOW(), updated_at = NOW() WHERE id = $1
	`, transferID)
	if err != nil {
		return err
	}
	_, _ = s.pool.Exec(ctx, `UPDATE public.pay_cycle_allocations SET status = 'success', skip_or_fail_reason = NULL WHERE transfer_id = $1`, transferID)
	_, _ = s.pool.Exec(ctx, `UPDATE public.ledger_entries SET status = 'success' WHERE transfer_id = $1`, transferID)

	var cycleID *string
	if err := s.pool.QueryRow(ctx, `SELECT pay_cycle_id FROM public.transfers WHERE id = $1`, transferID).Scan(&cycleID); err == nil && cycleID != nil {
		s.refreshPayCycleStatus(ctx, *cycleID)
	}
	return nil
}

func (s *LedgerService) markTransferFailedAndReverse(ctx context.Context, userID, transferID, reason string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status string
	var amountKobo int64
	var benID string
	var cycleID *string
	err = tx.QueryRow(ctx, `
		SELECT status, amount_kobo, beneficiary_id, pay_cycle_id
		FROM public.transfers WHERE id = $1 FOR UPDATE
	`, transferID).Scan(&status, &amountKobo, &benID, &cycleID)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		UPDATE public.transfers SET status = 'failed', failure_reason = $1, last_reconciled_at = NOW(), updated_at = NOW() WHERE id = $2
	`, reason, transferID)
	if err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `UPDATE public.pay_cycle_allocations SET status = 'failed', skip_or_fail_reason = $1 WHERE transfer_id = $2`, reason, transferID)
	_, _ = tx.Exec(ctx, `UPDATE public.ledger_entries SET status = 'reversed' WHERE transfer_id = $1 AND category = 'BENEFICIARY_PAYOUT'`, transferID)

	// Append reversal journal idempotently rather than mutating historical rows (FR-27).
	revRef := "rev_" + transferID
	var existingRev int
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM public.ledger_entries WHERE reference = $1`, revRef).Scan(&existingRev)
	if existingRev == 0 {
		collectionID, clearingID, _, err := s.lockCollectionAndClearing(ctx, tx, userID)
		if err != nil {
			return err
		}
		if err := insertBalancedJournalTx(ctx, tx, uuid.NewString(), userID, clearingID, collectionID, amountKobo, "REVERSAL", revRef, "Reversal of failed beneficiary transfer", cycleID, &transferID, &benID); err != nil {
			return err
		}
	}

	_, _ = tx.Exec(ctx, `
		INSERT INTO public.notifications (user_id, title, message, type)
		VALUES ($1, 'Transfer failed — funds restored', $2, 'transfer')
	`, userID, fmt.Sprintf("A payout of %s failed (%s). Funds were returned to your salary account.", FormatNaira(amountKobo), reason))

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	if cycleID != nil {
		s.refreshPayCycleStatus(ctx, *cycleID)
	}
	return nil
}

func (s *LedgerService) refreshPayCycleStatus(ctx context.Context, cycleID string) {
	var total, succ, pend, fail, skip int
	err := s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE status = 'success'),
			COUNT(*) FILTER (WHERE status = 'pending'),
			COUNT(*) FILTER (WHERE status = 'failed'),
			COUNT(*) FILTER (WHERE status = 'skipped')
		FROM public.pay_cycle_allocations
		WHERE pay_cycle_id = $1
	`, cycleID).Scan(&total, &succ, &pend, &fail, &skip)
	if err != nil {
		return
	}

	newStatus := "completed"
	if pend > 0 {
		newStatus = "processing"
	} else if total == 0 {
		newStatus = "completed"
	} else if succ == total {
		newStatus = "completed"
	} else if succ > 0 && (fail > 0 || skip > 0) {
		newStatus = "partial"
	} else if succ == 0 && (fail > 0 || skip > 0) {
		newStatus = "failed"
	}

	var totalAllocated int64
	_ = s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(allocated_amount_kobo), 0)::BIGINT
		FROM public.pay_cycle_allocations
		WHERE pay_cycle_id = $1 AND status IN ('success', 'pending')
	`, cycleID).Scan(&totalAllocated)

	_, _ = s.pool.Exec(ctx, `
		UPDATE public.pay_cycles
		SET status = $1, total_allocated_kobo = $2, remainder_kobo = GREATEST(total_income_kobo - $2, 0)
		WHERE id = $3
	`, newStatus, totalAllocated, cycleID)
}

type queryRunner interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (s *LedgerService) loadActiveRuleSpecs(ctx context.Context, runner queryRunner, userID string) ([]SplitRuleSpec, error) {
	rows, err := runner.Query(ctx, `
		SELECT sr.id, sr.name, sr.destination_type,
		       COALESCE(sr.target_account_id::TEXT, sr.beneficiary_id::TEXT),
		       COALESCE(a.label, b.name, 'Destination'),
		       sr.rule_type, COALESCE(sr.fixed_amount_kobo, 0), COALESCE(sr.percentage_bps, 0),
		       sr.priority, sr.created_at
		FROM public.split_rules sr
		LEFT JOIN public.accounts a ON a.id = sr.target_account_id
		LEFT JOIN public.beneficiaries b ON b.id = sr.beneficiary_id
		WHERE sr.user_id = $1 AND sr.status = 'active'
		ORDER BY sr.priority ASC, sr.created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var specs []SplitRuleSpec
	for rows.Next() {
		var sp SplitRuleSpec
		if err := rows.Scan(&sp.RuleID, &sp.RuleName, &sp.DestinationType, &sp.DestinationID, &sp.DestinationLabel, &sp.RuleType, &sp.FixedAmountKobo, &sp.PercentageBps, &sp.Priority, &sp.CreatedAt); err != nil {
			return nil, err
		}
		specs = append(specs, sp)
	}
	return specs, rows.Err()
}

func (s *LedgerService) lockCollectionAndClearing(ctx context.Context, tx pgx.Tx, userID string) (string, string, int64, error) {
	var collectionID, clearingID string
	err := tx.QueryRow(ctx, `
		SELECT id FROM public.accounts
		WHERE user_id = $1 AND account_type = 'collection' AND is_archived = FALSE
		LIMIT 1 FOR UPDATE
	`, userID).Scan(&collectionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", 0, ErrSalaryAccountMissing
	}
	if err != nil {
		return "", "", 0, err
	}

	err = tx.QueryRow(ctx, `
		SELECT id FROM public.accounts WHERE user_id = $1 AND account_type = 'clearing' LIMIT 1
	`, userID).Scan(&clearingID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			INSERT INTO public.accounts (user_id, account_type, label, category, currency)
			VALUES ($1, 'clearing', 'System Settlement Clearing', 'Other', 'NGN') RETURNING id
		`, userID).Scan(&clearingID)
	}
	if err != nil {
		return "", "", 0, err
	}

	var availableKobo int64
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN entry_type = 'CREDIT' THEN amount_kobo ELSE -amount_kobo END), 0)::BIGINT
		FROM public.ledger_entries WHERE account_id = $1
	`, collectionID).Scan(&availableKobo)
	return collectionID, clearingID, availableKobo, err
}

func (s *LedgerService) getWalletAndSalaryBalances(ctx context.Context, userID, walletID string) (int64, int64, error) {
	var walletBal, salaryBal int64
	_ = s.pool.QueryRow(ctx, `SELECT balance_kobo FROM public.account_balances WHERE account_id = $1 AND user_id = $2`, walletID, userID).Scan(&walletBal)
	_ = s.pool.QueryRow(ctx, `SELECT balance_kobo FROM public.account_balances WHERE user_id = $1 AND account_type = 'collection' AND is_archived = FALSE LIMIT 1`, userID).Scan(&salaryBal)
	return walletBal, salaryBal, nil
}

// insertBalancedJournalTx writes matching DEBIT and CREDIT rows in the immutable ledger.
func insertBalancedJournalTx(
	ctx context.Context,
	tx pgx.Tx,
	journalID string,
	userID string,
	debitAccountID string,
	creditAccountID string,
	amountKobo int64,
	category string,
	reference string,
	description string,
	cycleID *string,
	transferID *string,
	beneficiaryID *string,
) error {
	status := "success"
	if category == "BENEFICIARY_PAYOUT" {
		status = "pending"
	}

	q := `
		INSERT INTO public.ledger_entries (
			journal_id, account_id, user_id, entry_type, amount_kobo, currency,
			category, reference, description, status, pay_cycle_id, transfer_id, beneficiary_id, created_at
		)
		VALUES ($1, $2, $3, $4, $5, 'NGN', $6, $7, $8, $9, $10, $11, $12, clock_timestamp())
	`
	if _, err := tx.Exec(ctx, q, journalID, debitAccountID, userID, "DEBIT", amountKobo, category, reference, description, status, cycleID, transferID, beneficiaryID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, q, journalID, creditAccountID, userID, "CREDIT", amountKobo, category, reference, description, status, cycleID, transferID, beneficiaryID); err != nil {
		return err
	}
	return nil
}
