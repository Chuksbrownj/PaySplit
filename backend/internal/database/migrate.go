package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Migrate runs idempotent DDL statements to keep the schema up to date.
func Migrate(pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	statements := []string{
		`ALTER TABLE public.profiles
			ADD COLUMN IF NOT EXISTS verification_code TEXT,
			ADD COLUMN IF NOT EXISTS verification_expires_at TIMESTAMPTZ,
			ADD COLUMN IF NOT EXISTS verification_last_sent_at TIMESTAMPTZ,
			ADD COLUMN IF NOT EXISTS reset_code TEXT,
			ADD COLUMN IF NOT EXISTS reset_expires_at TIMESTAMPTZ,
			ADD COLUMN IF NOT EXISTS notification_preferences JSONB NOT NULL DEFAULT '{"email_salary_received":true,"email_split_receipt":true,"email_transfer_failed":true,"email_monthly_summary":true}'::JSONB,
			ADD COLUMN IF NOT EXISTS last_statement_month TEXT,
			ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`,

		`ALTER TABLE public.profiles DROP CONSTRAINT IF EXISTS profiles_kyc_status_check`,
		`ALTER TABLE public.profiles ADD CONSTRAINT profiles_kyc_status_check
			CHECK (kyc_status IN ('unverified', 'in_progress', 'pending', 'in_review', 'action_required', 'approved', 'rejected', 'reverification_required'))`,

		`ALTER TABLE public.kyc_verifications DROP CONSTRAINT IF EXISTS kyc_verifications_status_check`,
		`ALTER TABLE public.kyc_verifications ADD CONSTRAINT kyc_verifications_status_check
			CHECK (status IN ('in_progress', 'pending', 'in_review', 'action_required', 'approved', 'rejected', 'reverification_required'))`,

		`ALTER TABLE public.kyc_verifications
			ADD COLUMN IF NOT EXISTS metadata JSONB NOT NULL DEFAULT '{}'::JSONB`,

		`ALTER TABLE public.accounts
			ADD COLUMN IF NOT EXISTS is_archived BOOLEAN NOT NULL DEFAULT FALSE`,

		`ALTER TABLE public.beneficiaries
			ADD COLUMN IF NOT EXISTS is_archived BOOLEAN NOT NULL DEFAULT FALSE`,

		`ALTER TABLE public.split_rules
			ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT TRUE`,

		`ALTER TABLE public.split_rules DROP CONSTRAINT IF EXISTS split_rules_priority_check`,
		`ALTER TABLE public.split_rules ADD CONSTRAINT split_rules_priority_check CHECK (priority >= 1)`,

		`ALTER TABLE public.pay_cycles
			ADD COLUMN IF NOT EXISTS provider_reference TEXT,
			ADD COLUMN IF NOT EXISTS initiated_by_admin_id UUID REFERENCES public.profiles(id),
			ADD COLUMN IF NOT EXISTS is_test_run BOOLEAN NOT NULL DEFAULT FALSE`,

		`ALTER TABLE public.transfers
			ADD COLUMN IF NOT EXISTS retry_count INT NOT NULL DEFAULT 0,
			ADD COLUMN IF NOT EXISTS last_reconciled_at TIMESTAMPTZ`,

		`ALTER TABLE public.ledger_entries
			ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'success' CHECK (status IN ('pending', 'success', 'failed', 'reversed')),
			ADD COLUMN IF NOT EXISTS pay_cycle_id UUID REFERENCES public.pay_cycles(id),
			ADD COLUMN IF NOT EXISTS transfer_id UUID REFERENCES public.transfers(id),
			ADD COLUMN IF NOT EXISTS beneficiary_id UUID REFERENCES public.beneficiaries(id)`,

		`CREATE TABLE IF NOT EXISTS public.salary_deposits (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id UUID NOT NULL REFERENCES public.profiles(id) ON DELETE CASCADE,
			account_id UUID NOT NULL REFERENCES public.accounts(id),
			amount_kobo BIGINT NOT NULL CHECK (amount_kobo > 0),
			currency TEXT NOT NULL DEFAULT 'NGN',
			provider TEXT NOT NULL DEFAULT 'paystack',
			provider_reference TEXT UNIQUE NOT NULL,
			status TEXT NOT NULL DEFAULT 'confirmed' CHECK (status IN ('pending', 'confirmed', 'failed')),
			pay_cycle_id UUID REFERENCES public.pay_cycles(id),
			initiated_by_admin_id UUID REFERENCES public.profiles(id),
			is_test_run BOOLEAN NOT NULL DEFAULT FALSE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,

		`DROP VIEW IF EXISTS public.account_balances`,
		`CREATE VIEW public.account_balances AS
		SELECT
			a.id AS account_id,
			a.user_id,
			a.account_type,
			a.label,
			a.category,
			a.target_amount_kobo,
			a.description,
			a.currency,
			a.virtual_account_number,
			a.virtual_bank_name,
			a.is_archived,
			a.created_at,
			COALESCE(SUM(CASE WHEN l.entry_type = 'CREDIT' THEN l.amount_kobo ELSE -l.amount_kobo END), 0)::BIGINT AS balance_kobo
		FROM public.accounts a
		LEFT JOIN public.ledger_entries l ON l.account_id = a.id
		GROUP BY a.id`,

		`CREATE INDEX IF NOT EXISTS idx_kyc_user_id ON public.kyc_verifications(user_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_accounts_user_id ON public.accounts(user_id, account_type) WHERE is_archived = FALSE`,
		`CREATE INDEX IF NOT EXISTS idx_beneficiaries_user_id ON public.beneficiaries(user_id) WHERE is_archived = FALSE`,
		`CREATE INDEX IF NOT EXISTS idx_split_rules_user_id ON public.split_rules(user_id, priority, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_salary_deposits_user_id ON public.salary_deposits(user_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_pay_cycles_user_id ON public.pay_cycles(user_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_ledger_entries_account_id ON public.ledger_entries(account_id)`,
		`CREATE INDEX IF NOT EXISTS idx_ledger_entries_user_id ON public.ledger_entries(user_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_transfers_status ON public.transfers(status, updated_at)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_logs_user_id ON public.audit_logs(user_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_notifications_user_id ON public.notifications(user_id, created_at DESC)`,
	}

	for i, stmt := range statements {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("migration statement %d failed: %w", i+1, err)
		}
	}

	return nil
}
