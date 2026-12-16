export interface NotificationPreferences {
  email_salary_received: boolean;
  email_split_receipt: boolean;
  email_transfer_failed: boolean;
  email_monthly_summary: boolean;
}

export interface UserProfile {
  id: string;
  email: string;
  first_name: string;
  last_name: string;
  phone_number: string | null;
  country_code: string;
  role: 'user' | 'admin';
  email_verified: boolean;
  kyc_status:
    | 'unverified'
    | 'in_progress'
    | 'pending'
    | 'in_review'
    | 'action_required'
    | 'approved'
    | 'rejected'
    | 'reverification_required';
  pay_day_of_month: number;
  timezone: string;
  notification_preferences: NotificationPreferences;
  created_at: string;
}

export interface SalaryAccount {
  id: string;
  label: string;
  currency: string;
  virtual_account_number: string;
  virtual_bank_name: string;
  balance_kobo: number;
}

export interface KycRecordView {
  id: string;
  provider: string;
  provider_reference: string;
  id_type: string;
  id_last4: string;
  liveness_passed: boolean;
  status: string;
  hosted_url?: string;
  next_step?: string;
  rejection_reason?: string;
}

export interface KycOverview {
  kyc_status: string;
  country_code: string;
  latest_record: KycRecordView | null;
  salary_account: SalaryAccount | null;
}

export interface LinkedRuleSummary {
  id: string;
  name: string;
  rule_type: 'fixed' | 'percentage';
  fixed_amount_kobo?: number;
  percentage_bps?: number;
  priority: number;
  status: 'draft' | 'active' | 'paused';
}

export interface Wallet {
  id: string;
  user_id: string;
  name: string;
  category: string;
  target_amount_kobo?: number | null;
  description?: string | null;
  currency: string;
  balance_kobo: number;
  progress_percent?: number | null;
  total_allocated_kobo: number;
  total_moved_back_kobo: number;
  linked_rule?: LinkedRuleSummary | null;
  created_at: string;
}

export interface Beneficiary {
  id: string;
  user_id: string;
  name: string;
  category: string;
  bank_code: string;
  bank_name: string;
  account_number_masked: string;
  account_name: string;
  narration?: string | null;
  linked_rule?: LinkedRuleSummary | null;
  created_at: string;
}

export interface SplitRule {
  id: string;
  user_id: string;
  name: string;
  destination_type: 'wallet' | 'beneficiary';
  target_account_id?: string | null;
  beneficiary_id?: string | null;
  destination_label: string;
  destination_category: string;
  rule_type: 'fixed' | 'percentage';
  fixed_amount_kobo?: number | null;
  percentage_bps?: number | null;
  priority: number;
  status: 'draft' | 'active' | 'paused';
  is_active: boolean;
  created_at: string;
}

export interface AllocationDecision {
  rule_id: string;
  rule_name: string;
  destination_type: 'wallet' | 'beneficiary';
  destination_id: string;
  destination_label: string;
  priority: number;
  requested_amount_kobo: number;
  allocated_amount_kobo: number;
  status: 'allocated' | 'skipped';
  skip_reason?: string;
  remaining_after_kobo: number;
}

export interface SplitPlan {
  original_salary_kobo: number;
  available_before_kobo: number;
  total_allocated_kobo: number;
  remainder_kobo: number;
  items: AllocationDecision[];
}

export interface AllocationOutcome {
  id: string;
  rule_id?: string | null;
  rule_name: string;
  destination_type: 'wallet' | 'beneficiary';
  destination_label: string;
  priority: number;
  requested_amount_kobo: number;
  allocated_amount_kobo: number;
  status: 'success' | 'pending' | 'failed' | 'skipped';
  skip_or_fail_reason?: string;
  transfer_id?: string | null;
}

export interface SplitExecution {
  id: string;
  user_id: string;
  cycle_key: string;
  trigger_type: string;
  provider_reference?: string | null;
  total_income_kobo: number;
  total_allocated_kobo: number;
  total_wallet_kobo: number;
  total_beneficiary_kobo: number;
  remainder_kobo: number;
  status: 'processing' | 'completed' | 'partial' | 'failed';
  is_test_run: boolean;
  created_at: string;
  allocations?: AllocationOutcome[];
}

export interface TransactionView {
  id: string;
  journal_id: string;
  reference: string;
  description: string;
  category: string;
  source_label: string;
  destination_label: string;
  amount_kobo: number;
  currency: string;
  status: string;
  pay_cycle_id?: string | null;
  transfer_id?: string | null;
  provider_reference?: string | null;
  failure_reason?: string | null;
  created_at: string;
}

export interface NotificationItem {
  id: string;
  title: string;
  message: string;
  type: string;
  is_read: boolean;
  created_at: string;
}

export interface DashboardSummary {
  salary_account: SalaryAccount | null;
  total_salary_received_kobo: number;
  total_allocated_kobo: number;
  total_wallet_balance_kobo: number;
  remaining_salary_kobo: number;
  next_expected_salary_date: string;
  next_expected_split_date: string;
  salary_awaited: boolean;
  can_run_now: boolean;
  wallets: Wallet[];
  recent_splits: SplitExecution[];
  recent_transactions: TransactionView[];
  unread_notifications: number;
}

export interface AdminOverview {
  total_users: number;
  verified_users: number;
  unverified_users: number;
  total_confirmed_salary_kobo: number;
  total_test_salary_kobo: number;
}

export interface AdminUserListItem {
  id: string;
  email: string;
  first_name: string;
  last_name: string;
  country_code: string;
  kyc_status: string;
  has_salary_account: boolean;
  salary_account_number?: string | null;
  eligible_for_pay_in: boolean;
  ineligible_reason?: string;
  created_at: string;
}

export interface AdminSalaryTxItem {
  id: string;
  user_id: string;
  user_email: string;
  user_name: string;
  amount_kobo: number;
  provider_reference: string;
  status: string;
  is_test_run: boolean;
  pay_cycle_id?: string | null;
  split_status?: string | null;
  admin_email?: string | null;
  created_at: string;
}

export interface AdminUserDetail {
  profile: UserProfile;
  salary_account: SalaryAccount | null;
  wallets: Wallet[];
  beneficiaries: Beneficiary[];
  split_rules: SplitRule[];
  split_history: SplitExecution[];
}

export interface AdminAuditLogItem {
  id: string;
  user_id?: string | null;
  actor_email: string;
  actor_name: string;
  actor_role: string;
  action: string;
  entity_type: string;
  entity_id: string;
  metadata: string;
  created_at: string;
}
