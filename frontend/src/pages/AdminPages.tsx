import React, { useEffect, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { ArrowRight, Play, Search } from 'lucide-react';
import { AppLayout } from '../components/Layout';
import { AlertBanner, Card, EmptyState, LoadingState, StatusBadge, SubPageView } from '../components/UI';
import { apiRequest } from '../lib/api';
import { finalizeMoneyInput, formatBps, formatDate, formatDateTime, formatMoneyInput, formatNaira, nairaToKobo } from '../lib/format';
import type { AdminAuditLogItem, AdminOverview, AdminSalaryTxItem, AdminUserDetail, AdminUserListItem, SplitExecution } from '../types/api';
import { SettingsPage } from './SettingsPage';

export function AdminOverviewPage() {
  const [overview, setOverview] = useState<AdminOverview | null>(null);
  const [users, setUsers] = useState<AdminUserListItem[]>([]);
  const [salaryTxs, setSalaryTxs] = useState<AdminSalaryTxItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    Promise.all([
      apiRequest<AdminOverview>('/api/admin/overview'),
      apiRequest<{ users: AdminUserListItem[] }>('/api/admin/users'),
      apiRequest<{ salary_transactions: AdminSalaryTxItem[] }>('/api/admin/salary-transactions'),
    ])
      .then(([ov, uRes, txRes]) => {
        setOverview(ov);
        setUsers((uRes.users || []).slice(0, 5));
        setSalaryTxs((txRes.salary_transactions || []).slice(0, 5));
      })
      .catch((err) => setError(err instanceof Error ? err.message : 'Failed to load admin overview'))
      .finally(() => setLoading(false));
  }, []);

  if (loading) {
    return (
      <AppLayout title="Admin Overview">
        <LoadingState message="Loading platform metrics..." />
      </AppLayout>
    );
  }

  return (
    <AppLayout title="Admin Overview">
      <div className="space-y-6">
        {error && <AlertBanner variant="error" message={error} />}

        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <Card>
            <p className="text-xs font-medium text-[#727A90]">Total Users</p>
            <p className="mt-2 text-3xl font-bold text-[#171918]">{overview?.total_users ?? 0}</p>
            <Link to="/admin/users" className="mt-3 inline-flex items-center gap-1 text-xs font-semibold text-[#33A7F5] hover:underline">
              Browse all <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          </Card>
          <Card>
            <p className="text-xs font-medium text-[#727A90]">Verified Users</p>
            <p className="mt-2 text-3xl font-bold text-[#0F9523]">{overview?.verified_users ?? 0}</p>
            <p className="mt-3 text-xs text-[#727A90]">Eligible for salary collection</p>
          </Card>
          <Card>
            <p className="text-xs font-medium text-[#727A90]">Unverified / Pending</p>
            <p className="mt-2 text-3xl font-bold text-[#C86609]">{overview?.unverified_users ?? 0}</p>
            <p className="mt-3 text-xs text-[#727A90]">Awaiting KYC completion</p>
          </Card>
          <Card>
            <p className="text-xs font-medium text-[#727A90]">Total Salary Paid</p>
            <p className="mt-2 text-2xl font-bold text-[#171918]">{formatNaira(overview?.total_confirmed_salary_kobo)}</p>
            <p className="mt-3 text-xs text-[#727A90]">
              Sandbox Test Runs: {formatNaira(overview?.total_test_salary_kobo)}
            </p>
          </Card>
        </div>

        <div className="grid gap-6 lg:grid-cols-2">
          <Card>
            <div className="mb-4 flex items-center justify-between">
              <h2 className="text-base font-semibold">Recent Users</h2>
              <Link to="/admin/users" className="text-xs font-semibold text-[#33A7F5] hover:underline">
                View Full List
              </Link>
            </div>
            {users.length === 0 ? (
              <p className="py-8 text-center text-sm text-[#727A90]">No registered customers yet.</p>
            ) : (
              <div className="space-y-3">
                {users.map((u) => (
                  <Link
                    key={u.id}
                    to={`/admin/users?userId=${u.id}`}
                    className="flex items-center justify-between border-b border-[#F1F1F1] pb-2.5 transition hover:opacity-80 last:border-0"
                  >
                    <div>
                      <p className="text-sm font-semibold">{u.first_name} {u.last_name}</p>
                      <p className="text-xs text-[#727A90]">{u.email} · Joined {formatDate(u.created_at)}</p>
                    </div>
                    <StatusBadge status={u.kyc_status} />
                  </Link>
                ))}
              </div>
            )}
          </Card>

          <Card>
            <div className="mb-4 flex items-center justify-between">
              <h2 className="text-base font-semibold">Recent Salary Payments</h2>
              <Link to="/admin/transactions" className="text-xs font-semibold text-[#33A7F5] hover:underline">
                View Full Ledger
              </Link>
            </div>
            {salaryTxs.length === 0 ? (
              <p className="py-8 text-center text-sm text-[#727A90]">No salary payments recorded yet.</p>
            ) : (
              <div className="space-y-3">
                {salaryTxs.map((tx) => (
                  <div key={tx.id} className="flex items-center justify-between border-b border-[#F1F1F1] pb-2.5 last:border-0">
                    <div>
                      <p className="text-sm font-semibold">{tx.user_name}</p>
                      <p className="font-mono text-xs text-[#727A90]">{tx.provider_reference}</p>
                    </div>
                    <div className="text-right">
                      <p className="text-sm font-bold">{formatNaira(tx.amount_kobo)}</p>
                      <StatusBadge status={tx.split_status || tx.status} />
                    </div>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </div>
      </div>
    </AppLayout>
  );
}

export function AdminUsersPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const [users, setUsers] = useState<AdminUserListItem[]>([]);
  const [search, setSearch] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [detail, setDetail] = useState<AdminUserDetail | null>(null);
  const [payInAmount, setPayInAmount] = useState('600,000.00');
  const [confirmPayInKobo, setConfirmPayInKobo] = useState<number | null>(null);
  const [payInRunning, setPayInRunning] = useState(false);
  const [payInResult, setPayInResult] = useState<SplitExecution | null>(null);

  const loadUsers = async (q = '') => {
    try {
      const res = await apiRequest<{ users: AdminUserListItem[] }>(`/api/admin/users?q=${encodeURIComponent(q)}`);
      setUsers(res.users || []);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load users');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadUsers();
  }, []);

  const openUserDetail = async (id: string) => {
    setError('');
    setPayInResult(null);
    setConfirmPayInKobo(null);
    setPayInAmount('600,000.00');
    try {
      const res = await apiRequest<AdminUserDetail>(`/api/admin/users/${id}`);
      setDetail(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load user details');
    }
  };

  useEffect(() => {
    const userId = searchParams.get('userId');
    if (userId) {
      void openUserDetail(userId);
      setSearchParams({});
    }
  }, [searchParams, setSearchParams]);

  const handleRequestPayIn = (e: React.FormEvent) => {
    e.preventDefault();
    if (!detail) return;
    const kobo = nairaToKobo(payInAmount);
    if (!kobo) {
      setError('Enter a valid positive Naira amount.');
      return;
    }
    setError('');
    setConfirmPayInKobo(kobo);
  };

  const handleConfirmPayIn = async () => {
    if (!detail || !confirmPayInKobo) return;
    setError('');
    setPayInRunning(true);
    try {
      const res = await apiRequest<{ execution: SplitExecution }>('/api/admin/pay-ins', {
        method: 'POST',
        body: JSON.stringify({ user_id: detail.profile.id, amount_kobo: confirmPayInKobo }),
      });
      setConfirmPayInKobo(null);
      await openUserDetail(detail.profile.id);
      setPayInResult(res.execution);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Test salary pay-in failed');
    } finally {
      setPayInRunning(false);
    }
  };

  if (detail) {
    return (
      <AppLayout title={`${detail.profile.first_name} ${detail.profile.last_name}`}>
        <div className="space-y-4">
          {error && <AlertBanner variant="error" message={error} />}
          <SubPageView
            title={`${detail.profile.first_name} ${detail.profile.last_name}`}
            backLabel="Back to Users"
            onBack={() => setDetail(null)}
          >
            <div className="space-y-4 text-sm">
              <div className="rounded-xl bg-[#FAF9F6] p-4 space-y-1">
                <div className="flex items-center justify-between">
                  <span className="font-semibold">{detail.profile.email}</span>
                  <StatusBadge status={detail.profile.kyc_status} />
                </div>
                <p className="text-xs text-[#727A90]">
                  Salary Account: {detail.salary_account ? `${detail.salary_account.virtual_account_number} (${detail.salary_account.virtual_bank_name}) · Bal: ${formatNaira(detail.salary_account.balance_kobo)}` : 'Not provisioned'}
                </p>
                <p className="text-xs text-[#727A90]">
                  Wallets: {detail.wallets.length} · Beneficiaries: {detail.beneficiaries.length} · Rules: {detail.split_rules.length}
                </p>
              </div>

              {detail.split_rules.length > 0 && (
                <div className="rounded-xl border border-[#E4E4E4] p-3">
                  <p className="mb-2 text-xs font-semibold text-[#727A90]">Configured Split Rules</p>
                  <div className="space-y-1.5 text-xs">
                    {detail.split_rules.map((r) => (
                      <div key={r.id} className="flex justify-between">
                        <span>P{r.priority} · {r.name} ({r.destination_label})</span>
                        <strong>
                          {r.rule_type === 'fixed' ? formatNaira(r.fixed_amount_kobo) : formatBps(r.percentage_bps)} · {r.status}
                        </strong>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {detail.wallets.length > 0 && (
                <div className="rounded-xl border border-[#E4E4E4] p-3">
                  <p className="mb-2 text-xs font-semibold text-[#727A90]">Wallets ({detail.wallets.length})</p>
                  <div className="space-y-2 text-xs">
                    {detail.wallets.map((w) => (
                      <div key={w.id} className="flex items-center justify-between border-b border-[#F1F1F1] pb-2 last:border-0 last:pb-0">
                        <div>
                          <p className="font-semibold text-[#171918]">{w.name} <span className="font-normal text-[#727A90]">· {w.category}</span></p>
                          <p className="text-[11px] text-[#727A90]">
                            {w.target_amount_kobo ? `Target: ${formatNaira(w.target_amount_kobo)} (${w.progress_percent ?? 0}%)` : 'No target'}
                            {w.linked_rule ? ` · Rule P${w.linked_rule.priority} (${w.linked_rule.status})` : ' · No linked rule'}
                          </p>
                        </div>
                        <strong>{formatNaira(w.balance_kobo)}</strong>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {detail.beneficiaries.length > 0 && (
                <div className="rounded-xl border border-[#E4E4E4] p-3">
                  <p className="mb-2 text-xs font-semibold text-[#727A90]">Beneficiaries ({detail.beneficiaries.length})</p>
                  <div className="space-y-2 text-xs">
                    {detail.beneficiaries.map((b) => (
                      <div key={b.id} className="flex items-center justify-between border-b border-[#F1F1F1] pb-2 last:border-0 last:pb-0">
                        <div>
                          <p className="font-semibold text-[#171918]">{b.name} <span className="font-normal text-[#727A90]">· {b.category}</span></p>
                          <p className="text-[11px] text-[#727A90]">
                            {b.bank_name} · {b.account_number_masked} ({b.account_name})
                          </p>
                        </div>
                        <span className="text-[11px] text-[#727A90]">
                          {b.linked_rule ? `P${b.linked_rule.priority} · ${b.linked_rule.status}` : 'No rule'}
                        </span>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {detail.profile.kyc_status === 'approved' && detail.salary_account ? (
                confirmPayInKobo ? (
                  <div className="space-y-3 rounded-xl border border-[#BAE2FD] bg-[#EAF6FF]/60 p-4 text-xs">
                    <p className="text-sm font-semibold text-[#17415D]">Confirm Sandbox Salary Pay-In</p>
                    <div className="space-y-1.5 rounded-xl bg-white p-3">
                      <div className="flex justify-between"><span className="text-[#727A90]">Recipient User</span><strong>{detail.profile.first_name} {detail.profile.last_name}</strong></div>
                      <div className="flex justify-between"><span className="text-[#727A90]">Salary Account</span><strong className="font-mono">{detail.salary_account.virtual_account_number}</strong></div>
                      <div className="flex justify-between"><span className="text-[#727A90]">Amount to Credit</span><strong>{formatNaira(confirmPayInKobo)}</strong></div>
                      <div className="flex justify-between"><span className="text-[#727A90]">Active Split Rules</span><strong>{detail.split_rules.filter((r) => r.status === 'active').length}</strong></div>
                      <div className="flex justify-between"><span className="text-[#727A90]">Environment</span><strong>Sandbox Test</strong></div>
                    </div>
                    <div className="flex gap-2">
                      <button
                        type="button"
                        disabled={payInRunning}
                        onClick={() => setConfirmPayInKobo(null)}
                        className="rounded-xl border border-[#D0D5DD] bg-white px-4 py-2 font-semibold text-[#171918] disabled:opacity-50"
                      >
                        Back
                      </button>
                      <button
                        type="button"
                        disabled={payInRunning}
                        onClick={() => void handleConfirmPayIn()}
                        className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl bg-[#33A7F5] py-2 font-semibold text-white disabled:opacity-60"
                      >
                        <Play className="h-3.5 w-3.5" /> {payInRunning ? 'Running Split...' : 'Confirm & Trigger Pay-In'}
                      </button>
                    </div>
                  </div>
                ) : (
                  <form onSubmit={handleRequestPayIn} className="space-y-3 rounded-xl border border-[#BAE2FD] bg-[#EAF6FF]/50 p-4">
                    <p className="text-xs font-semibold text-[#17415D]">Initiate Sandbox Salary Pay-In</p>
                    <div className="flex gap-2">
                      <input
                        aria-label="Test salary amount in Naira"
                        inputMode="decimal"
                        value={payInAmount}
                        onChange={(e) => setPayInAmount(formatMoneyInput(e.target.value))}
                        onBlur={(e) => setPayInAmount(finalizeMoneyInput(e.target.value))}
                        placeholder="600,000.00"
                        className="flex-1 rounded-xl border border-[#D0D5DD] bg-white px-3 py-2 text-sm"
                      />
                      <button
                        type="submit"
                        disabled={payInRunning}
                        className="inline-flex items-center gap-1.5 rounded-xl bg-[#33A7F5] px-4 py-2 text-xs font-semibold text-white"
                      >
                        <Play className="h-3.5 w-3.5" /> Review Pay-In
                      </button>
                    </div>
                  </form>
                )
              ) : (
                <AlertBanner
                  variant="warning"
                  message="This user is ineligible for test pay-ins until KYC is approved and a salary account is provisioned."
                />
              )}

              {payInResult && (
                <div className="space-y-2 rounded-xl border border-[#CBE5D1] bg-[#EEF5F0] p-4 text-xs">
                  <div className="flex justify-between font-semibold text-[#0F6E1B]">
                    <span>Test Run Result ({payInResult.status})</span>
                    <span>Allocated {formatNaira(payInResult.total_allocated_kobo)}</span>
                  </div>
                  {payInResult.allocations?.map((a) => (
                    <div key={a.id} className="space-y-0.5">
                      <div className="flex justify-between">
                        <span>P{a.priority} · {a.rule_name} → {a.destination_label}</span>
                        <span>{formatNaira(a.allocated_amount_kobo)} / {formatNaira(a.requested_amount_kobo)} ({a.status})</span>
                      </div>
                      {a.skip_or_fail_reason && (
                        <p className="text-[11px] text-[#C65948]">{a.skip_or_fail_reason}</p>
                      )}
                    </div>
                  ))}
                  <p className="pt-1 font-medium">Remainder in salary account: {formatNaira(payInResult.remainder_kobo)}</p>
                </div>
              )}

              {detail.split_history.length > 0 && (
                <div className="rounded-xl border border-[#E4E4E4] p-3">
                  <p className="mb-2 text-xs font-semibold text-[#727A90]">Split Execution History ({detail.split_history.length})</p>
                  <div className="space-y-2 text-xs">
                    {detail.split_history.map((ex) => (
                      <div key={ex.id} className="flex items-center justify-between border-b border-[#F1F1F1] pb-2 last:border-0 last:pb-0">
                        <div>
                          <p className="font-semibold text-[#171918]">
                            {formatNaira(ex.total_income_kobo)} · {ex.is_test_run ? 'Admin Test' : ex.trigger_type.replace(/_/g, ' ')}
                          </p>
                          <p className="text-[11px] text-[#727A90]">
                            Allocated {formatNaira(ex.total_allocated_kobo)} · Remainder {formatNaira(ex.remainder_kobo)} · {formatDateTime(ex.created_at)}
                          </p>
                        </div>
                        <StatusBadge status={ex.status} />
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>
          </SubPageView>
        </div>
      </AppLayout>
    );
  }

  return (
    <AppLayout title="Manage Users & Test Salary Pay-In">
      <div className="space-y-6">
        {error && <AlertBanner variant="error" message={error} />}

        <Card>
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
            <h2 className="text-base font-semibold">Registered Customers</h2>
            <div className="flex items-center gap-2">
              <div className="relative">
                <Search className="absolute left-3 top-2.5 h-4 w-4 text-[#727A90]" />
                <input
                  aria-label="Search users"
                  placeholder="Search by name or email..."
                  value={search}
                  onChange={(e) => {
                    setSearch(e.target.value);
                    void loadUsers(e.target.value);
                  }}
                  className="rounded-xl border border-[#D0D5DD] py-2 pl-9 pr-3.5 text-xs focus:border-[#33A7F5] focus:outline-none"
                />
              </div>
            </div>
          </div>

          {loading ? (
            <LoadingState message="Loading users..." />
          ) : users.length === 0 ? (
            <EmptyState title="No users found" description="Try clearing your search filter." />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead>
                  <tr className="border-b border-[#E4E4E4] text-xs text-[#727A90]">
                    <th className="py-2.5 pr-4">User</th>
                    <th className="py-2.5 pr-4">Country</th>
                    <th className="py-2.5 pr-4">KYC Status</th>
                    <th className="py-2.5 pr-4">Pay-In Eligibility</th>
                    <th className="py-2.5 text-right">Action</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F1F1]">
                  {users.map((u) => (
                    <tr key={u.id}>
                      <td className="py-3 pr-4">
                        <p className="font-semibold">{u.first_name} {u.last_name}</p>
                        <p className="text-xs text-[#727A90]">{u.email}</p>
                      </td>
                      <td className="py-3 pr-4 text-xs">{u.country_code}</td>
                      <td className="py-3 pr-4"><StatusBadge status={u.kyc_status} /></td>
                      <td className="py-3 pr-4 text-xs">
                        {u.eligible_for_pay_in ? (
                          <span className="font-semibold text-[#0F9523]">Eligible ({u.salary_account_number})</span>
                        ) : (
                          <span className="text-[#727A90]">{u.ineligible_reason}</span>
                        )}
                      </td>
                      <td className="py-3 text-right">
                        <button
                          type="button"
                          onClick={() => void openUserDetail(u.id)}
                          className={
                            u.eligible_for_pay_in
                              ? 'rounded-lg bg-[#EAF6FF] px-3 py-1.5 text-xs font-semibold text-[#17415D]'
                              : 'rounded-lg border border-[#E4E4E4] px-3 py-1.5 text-xs font-medium text-[#555653] hover:bg-[#FAF9F6]'
                          }
                        >
                          {u.eligible_for_pay_in ? 'Inspect / Pay-In' : 'Inspect'}
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      </div>
    </AppLayout>
  );
}

// Format audit action keys into readable badges and category styles.
function formatAuditAction(action: string): { label: string; cls: string; group: string } {
  const upper = action.toUpperCase();
  const labels: Record<string, string> = {
    ADMIN_TEST_PAYIN: 'Admin Test Pay-In',
    SALARY_PAYIN_RECORDED: 'Salary Deposit',
    SPLIT_EXECUTED: 'Split Executed',
    WALLET_TO_SALARY_MOVE: 'Wallet to Salary',
    WALLET_CREATED: 'Wallet Created',
    WALLET_UPDATED: 'Wallet Updated',
    WALLET_DELETED: 'Wallet Deleted',
    BENEFICIARY_CREATED: 'Beneficiary Added',
    BENEFICIARY_UPDATED: 'Beneficiary Updated',
    BENEFICIARY_DELETED: 'Beneficiary Removed',
    SPLIT_RULE_CREATED: 'Split Rule Created',
    SPLIT_RULE_UPDATED: 'Split Rule Updated',
    SPLIT_RULE_DELETED: 'Split Rule Deleted',
    USER_REGISTERED: 'Account Created',
    EMAIL_VERIFIED: 'Email Verified',
    USER_LOGGED_IN: 'Signed In',
    PASSWORD_CHANGED: 'Password Changed',
    PASSWORD_RESET_REQUESTED: 'Password Reset Requested',
    PASSWORD_RESET_COMPLETED: 'Password Reset Completed',
    PROFILE_UPDATED: 'Profile Updated',
    NOTIFICATION_PREFS_UPDATED: 'Notifications Updated',
    MONTHLY_STATEMENT_SENT: 'Monthly Statement Sent',
    KYC_SUBMITTED: 'KYC Submitted',
    KYC_APPROVED: 'KYC Approved',
    KYC_REJECTED: 'KYC Rejected',
    SALARY_ACCOUNT_PROVISIONED: 'Salary Account Issued',
  };
  const label =
    labels[upper] ||
    upper
      .replace(/_/g, ' ')
      .toLowerCase()
      .replace(/\b\w/g, (c) => c.toUpperCase());

  if (upper.startsWith('ADMIN_')) {
    return { label, cls: 'bg-[#EAF6FF] text-[#17415D] border-[#BAE2FD]', group: 'admin' };
  }
  if (upper.includes('DELETED') || upper.includes('REJECTED') || upper.includes('FAILED')) {
    return { label, cls: 'bg-[#F7EDED] text-[#C65948] border-[#ECCACA]', group: 'security' };
  }
  if (upper.includes('SALARY') || upper.includes('SPLIT_EXECUTED') || upper.includes('WALLET_TO_SALARY') || upper.includes('STATEMENT')) {
    return { label, cls: 'bg-[#EEF5F0] text-[#0F9523] border-[#CBE5D1]', group: 'money' };
  }
  if (upper.includes('RULE') || upper.includes('WALLET') || upper.includes('BENEFICIARY')) {
    return { label, cls: 'bg-[#F8FAFC] text-[#334155] border-[#E2E8F0]', group: 'destinations' };
  }
  return { label, cls: 'bg-[#FFF5EB] text-[#C86609] border-[#FED7AA]', group: 'security' };
}

function formatAuditEntity(raw: string): string {
  const map: Record<string, string> = {
    pay_cycle: 'Pay Cycle',
    salary_deposit: 'Salary Deposit',
    split_rule: 'Split Rule',
    account: 'Wallet / Account',
    beneficiary: 'Beneficiary',
    profile: 'User Profile',
    kyc_verification: 'Identity Check',
  };
  const key = raw.toLowerCase();
  return map[key] || raw.replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase()) || '—';
}

// Turn raw audit JSON metadata into clean readable summary tags.
function formatAuditDetails(raw: string): string[] {
  if (!raw || raw === '{}') return [];
  try {
    const obj = JSON.parse(raw) as Record<string, unknown>;
    const tags: string[] = [];
    if (typeof obj.amount_kobo === 'number') tags.push(`Amount: ${formatNaira(obj.amount_kobo)}`);
    if (typeof obj.allocated_kobo === 'number') tags.push(`Allocated: ${formatNaira(obj.allocated_kobo)}`);
    if (typeof obj.remainder_kobo === 'number') tags.push(`Remainder: ${formatNaira(obj.remainder_kobo)}`);
    if (obj.test_run === true || obj.trigger === 'admin_test') tags.push('Sandbox Test');
    if (typeof obj.month === 'string') tags.push(`Period: ${obj.month}`);
    if (typeof obj.status === 'string') tags.push(`Status: ${obj.status}`);
    if (typeof obj.provider === 'string') tags.push(`Provider: ${obj.provider}`);
    const ref = (obj.provider_reference || obj.reference) as string | undefined;
    if (typeof ref === 'string' && ref) {
      tags.push(`Ref: ${ref.length > 20 ? `${ref.slice(0, 18)}…` : ref}`);
    }
    return tags;
  } catch {
    return [];
  }
}

export function AdminTransactionsPage() {
  const [txs, setTxs] = useState<AdminSalaryTxItem[]>([]);
  const [auditLogs, setAuditLogs] = useState<AdminAuditLogItem[]>([]);
  const [view, setView] = useState<'all' | 'tests' | 'audit'>('all');
  const [search, setSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState('all');
  const [auditGroup, setAuditGroup] = useState('all');
  const [loading, setLoading] = useState(true);
  const [selectedRun, setSelectedRun] = useState<SplitExecution | null>(null);

  useEffect(() => {
    setLoading(true);
    if (view === 'audit') {
      apiRequest<{ audit_logs: AdminAuditLogItem[] }>('/api/admin/audit-logs')
        .then((res) => setAuditLogs(res.audit_logs || []))
        .finally(() => setLoading(false));
      return;
    }
    const path = view === 'tests' ? '/api/admin/pay-ins' : '/api/admin/salary-transactions';
    apiRequest<{ salary_transactions?: AdminSalaryTxItem[]; runs?: AdminSalaryTxItem[] }>(path)
      .then((res) => setTxs(res.salary_transactions || res.runs || []))
      .finally(() => setLoading(false));
  }, [view]);

  const filteredTxs = txs.filter((tx) => {
    const q = search.trim().toLowerCase();
    const matchSearch =
      !q ||
      tx.user_name.toLowerCase().includes(q) ||
      tx.user_email.toLowerCase().includes(q) ||
      tx.provider_reference.toLowerCase().includes(q);
    const effectiveStatus = (tx.split_status || tx.status || '').toLowerCase();
    const matchStatus = statusFilter === 'all' || effectiveStatus === statusFilter;
    return matchSearch && matchStatus;
  });

  const filteredAuditLogs = auditLogs.filter((log) => {
    const meta = formatAuditAction(log.action);
    if (auditGroup !== 'all' && meta.group !== auditGroup) return false;
    const q = search.trim().toLowerCase();
    if (!q) return true;
    return (
      log.action.toLowerCase().includes(q) ||
      meta.label.toLowerCase().includes(q) ||
      log.actor_email.toLowerCase().includes(q) ||
      log.actor_name.toLowerCase().includes(q) ||
      log.entity_type.toLowerCase().includes(q)
    );
  });

  const inspectRun = async (cycleId: string) => {
    const res = await apiRequest<{ execution: SplitExecution }>(`/api/admin/pay-ins/${cycleId}`);
    setSelectedRun(res.execution);
  };

  if (selectedRun) {
    return (
      <AppLayout title="Pay-In Split Breakdown">
        <SubPageView
          title="Pay-In Split Breakdown"
          backLabel="Back to Salary Ledger"
          onBack={() => setSelectedRun(null)}
        >
          <div className="space-y-3 text-sm">
            <div className="rounded-xl bg-[#FAF9F6] p-4 space-y-1">
              <p><strong>Submitted Salary:</strong> {formatNaira(selectedRun.total_income_kobo)}</p>
              <p><strong>Allocated:</strong> {formatNaira(selectedRun.total_allocated_kobo)}</p>
              <p><strong>Remaining:</strong> {formatNaira(selectedRun.remainder_kobo)}</p>
            </div>
            {selectedRun.allocations?.map((a) => (
              <div key={a.id} className="flex items-center justify-between rounded-xl border border-[#E4E4E4] p-3 text-xs">
                <div>
                  <p className="font-semibold">P{a.priority} · {a.rule_name} → {a.destination_label}</p>
                  <p className="text-[#727A90]">Requested: {formatNaira(a.requested_amount_kobo)}</p>
                  {a.skip_or_fail_reason && <p className="text-[#C65948]">{a.skip_or_fail_reason}</p>}
                </div>
                <div className="text-right">
                  <p className="font-bold">{formatNaira(a.allocated_amount_kobo)}</p>
                  <StatusBadge status={a.status} />
                </div>
              </div>
            ))}
          </div>
        </SubPageView>
      </AppLayout>
    );
  }

  return (
    <AppLayout title="Platform Ledger & Audit Logs">
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="inline-flex rounded-xl border border-[#E4E4E4] bg-white p-1">
            <button
              type="button"
              onClick={() => setView('all')}
              className={`rounded-lg px-4 py-2 text-xs font-semibold ${view === 'all' ? 'bg-[#EAF6FF] text-[#17415D]' : 'text-[#555653]'}`}
            >
              All Salary Payments
            </button>
            <button
              type="button"
              onClick={() => setView('tests')}
              className={`rounded-lg px-4 py-2 text-xs font-semibold ${view === 'tests' ? 'bg-[#EAF6FF] text-[#17415D]' : 'text-[#555653]'}`}
            >
              Admin Test Runs
            </button>
            <button
              type="button"
              onClick={() => setView('audit')}
              className={`rounded-lg px-4 py-2 text-xs font-semibold ${view === 'audit' ? 'bg-[#EAF6FF] text-[#17415D]' : 'text-[#555653]'}`}
            >
              Audit Logs
            </button>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <div className="relative">
              <Search className="absolute left-3 top-2.5 h-4 w-4 text-[#727A90]" />
              <input
                aria-label={view === 'audit' ? 'Search audit logs' : 'Search salary transactions'}
                placeholder={view === 'audit' ? 'Search action or actor...' : 'Search user or reference...'}
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                className="rounded-xl border border-[#D0D5DD] bg-white py-2 pl-9 pr-3.5 text-xs focus:border-[#33A7F5] focus:outline-none"
              />
            </div>
            {view === 'audit' ? (
              <select
                aria-label="Filter audit category"
                value={auditGroup}
                onChange={(e) => setAuditGroup(e.target.value)}
                className="rounded-xl border border-[#D0D5DD] bg-white px-3 py-2 text-xs"
              >
                <option value="all">All events</option>
                <option value="money">Money & Splits</option>
                <option value="admin">Admin Actions</option>
                <option value="destinations">Rules & Destinations</option>
                <option value="security">Security & KYC</option>
              </select>
            ) : (
              <select
                aria-label="Filter by split status"
                value={statusFilter}
                onChange={(e) => setStatusFilter(e.target.value)}
                className="rounded-xl border border-[#D0D5DD] bg-white px-3 py-2 text-xs"
              >
                <option value="all">All statuses</option>
                <option value="completed">Completed</option>
                <option value="partial">Partially Completed</option>
                <option value="pending">Pending</option>
                <option value="failed">Failed</option>
                <option value="confirmed">Confirmed</option>
              </select>
            )}
          </div>
        </div>

        <Card>
          {loading ? (
            <LoadingState message={view === 'audit' ? 'Loading audit logs...' : 'Loading salary ledger...'} />
          ) : view === 'audit' ? (
            filteredAuditLogs.length === 0 ? (
              <EmptyState
                title="No audit events found"
                description="Security, KYC, rule, and admin actions are recorded automatically."
              />
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-sm">
                  <thead>
                    <tr className="border-b border-[#E4E4E4] text-xs text-[#727A90]">
                      <th className="py-2.5 pr-4">Time</th>
                      <th className="py-2.5 pr-4">Actor</th>
                      <th className="py-2.5 pr-4">Event</th>
                      <th className="py-2.5 pr-4">Resource</th>
                      <th className="py-2.5">Summary</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#F1F1F1]">
                    {filteredAuditLogs.map((log) => {
                      const actionMeta = formatAuditAction(log.action);
                      const details = formatAuditDetails(log.metadata);
                      const isAdminActor = log.actor_role === 'admin';
                      return (
                        <tr key={log.id} className="transition hover:bg-[#FAF9F6]">
                          <td className="py-3.5 pr-4 text-xs text-[#727A90] whitespace-nowrap">
                            {formatDateTime(log.created_at)}
                          </td>
                          <td className="py-3.5 pr-4">
                            <div className="flex items-center gap-1.5">
                              <span className="text-xs font-semibold text-[#171918]">{log.actor_name}</span>
                              <span
                                className={`rounded-full px-1.5 py-0.5 text-[10px] font-semibold ${
                                  isAdminActor
                                    ? 'bg-[#EAF6FF] text-[#17415D]'
                                    : 'bg-[#F1F5F9] text-[#555653]'
                                }`}
                              >
                                {isAdminActor ? 'Admin' : 'User'}
                              </span>
                            </div>
                            <p className="mt-0.5 text-[11px] text-[#727A90]">{log.actor_email}</p>
                          </td>
                          <td className="py-3.5 pr-4 whitespace-nowrap">
                            <span className={`inline-flex items-center rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${actionMeta.cls}`}>
                              {actionMeta.label}
                            </span>
                          </td>
                          <td className="py-3.5 pr-4 text-xs font-medium text-[#555653] whitespace-nowrap">
                            {formatAuditEntity(log.entity_type)}
                          </td>
                          <td className="py-3.5">
                            {details.length > 0 ? (
                              <div className="flex flex-wrap gap-1.5">
                                {details.map((tag) => (
                                  <span
                                    key={tag}
                                    className="rounded-md bg-[#FAF9F6] border border-[#E4E4E4] px-2 py-0.5 text-[11px] font-medium text-[#555653]"
                                  >
                                    {tag}
                                  </span>
                                ))}
                              </div>
                            ) : (
                              <span className="text-xs text-[#727A90]">—</span>
                            )}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )
          ) : filteredTxs.length === 0 ? (
            <EmptyState
              title={txs.length > 0 ? 'No matching salary transactions' : view === 'tests' ? 'No admin test runs yet' : 'No salary transactions yet'}
              description={txs.length > 0 ? 'Try adjusting your search or status filter.' : 'Initiate a test salary pay-in from Manage Users to inspect end-to-end splits.'}
            />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead>
                  <tr className="border-b border-[#E4E4E4] text-xs text-[#727A90]">
                    <th className="py-2.5 pr-4">User</th>
                    <th className="py-2.5 pr-4">Reference</th>
                    <th className="py-2.5 pr-4">Environment</th>
                    <th className="py-2.5 pr-4">Date</th>
                    <th className="py-2.5 pr-4">Split Status</th>
                    <th className="py-2.5 pr-4 text-right">Amount</th>
                    <th className="py-2.5 text-right">Inspect</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F1F1]">
                  {filteredTxs.map((tx) => (
                    <tr key={tx.id}>
                      <td className="py-3 pr-4">
                        <p className="font-semibold">{tx.user_name}</p>
                        <p className="text-xs text-[#727A90]">{tx.user_email}</p>
                      </td>
                      <td className="py-3 pr-4 font-mono text-xs">{tx.provider_reference}</td>
                      <td className="py-3 pr-4 text-xs">{tx.is_test_run ? 'Admin Test' : 'Webhook Pay-In'}</td>
                      <td className="py-3 pr-4 text-xs text-[#727A90]">{formatDateTime(tx.created_at)}</td>
                      <td className="py-3 pr-4"><StatusBadge status={tx.split_status || tx.status} /></td>
                      <td className="py-3 pr-4 text-right font-bold">{formatNaira(tx.amount_kobo)}</td>
                      <td className="py-3 text-right">
                        {tx.pay_cycle_id && (
                          <button
                            type="button"
                            onClick={() => void inspectRun(tx.pay_cycle_id!)}
                            className="text-xs font-semibold text-[#33A7F5] hover:underline"
                          >
                            Breakdown
                          </button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      </div>
    </AppLayout>
  );
}

export function AdminSettingsPage() {
  return <SettingsPage />;
}
