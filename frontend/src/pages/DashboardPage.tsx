import { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ArrowRight, Calendar, Copy, Play, ShieldAlert, Wallet } from 'lucide-react';
import { AppLayout } from '../components/Layout';
import { AlertBanner, Card, EmptyState, LoadingState, StatusBadge, SubPageView } from '../components/UI';
import { useAuth } from '../context/AuthContext';
import { apiRequest } from '../lib/api';
import { formatCategoryLabel, formatDate, formatNaira, formatSignedNaira, isCreditTransaction } from '../lib/format';
import type { DashboardSummary, SplitExecution, SplitPlan } from '../types/api';

export function DashboardPage() {
  const { user } = useAuth();
  const navigate = useNavigate();
  const [data, setData] = useState<DashboardSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [copied, setCopied] = useState(false);

  const [previewOpen, setPreviewOpen] = useState(false);
  const [previewPlan, setPreviewPlan] = useState<SplitPlan | null>(null);
  const [running, setRunning] = useState(false);
  const [runResult, setRunResult] = useState<SplitExecution | null>(null);

  const loadDashboard = async () => {
    try {
      const res = await apiRequest<DashboardSummary>('/api/dashboard');
      setData(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to load dashboard');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadDashboard();
  }, []);

  const openRunPreview = async () => {
    setError('');
    setRunResult(null);
    try {
      const res = await apiRequest<{ preview: SplitPlan }>('/api/splits/preview');
      setPreviewPlan(res.preview);
      setPreviewOpen(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to preview split');
    }
  };

  const confirmRunNow = async () => {
    setRunning(true);
    setError('');
    try {
      const idemKey = crypto.randomUUID();
      const res = await apiRequest<{ execution: SplitExecution }>('/api/splits/run-now', {
        method: 'POST',
        headers: { 'Idempotency-Key': idemKey },
      });
      setRunResult(res.execution);
      await loadDashboard();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Manual split failed');
      setPreviewOpen(false);
    } finally {
      setRunning(false);
    }
  };

  const copyAccount = () => {
    if (!data?.salary_account) return;
    void navigator.clipboard.writeText(data.salary_account.virtual_account_number);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  if (loading) {
    return (
      <AppLayout title="Dashboard">
        <LoadingState message="Loading your financial overview..." />
      </AppLayout>
    );
  }

  const kycApproved = user?.kyc_status === 'approved';

  if (previewOpen) {
    return (
      <AppLayout title="Manual Split">
        <div className="space-y-4">
          {error && <AlertBanner variant="error" message={error} />}
          <SubPageView
            title="Review & Confirm Manual Split"
            backLabel="Back to Dashboard"
            onBack={() => setPreviewOpen(false)}
          >
            {runResult ? (
              <div className="space-y-4">
                <AlertBanner variant="success" title="Split Completed" message={`Status: ${runResult.status}. Allocated ${formatNaira(runResult.total_allocated_kobo)}.`} />
                <div className="space-y-2">
                  {runResult.allocations?.map((a) => (
                    <div key={a.id} className="flex items-center justify-between rounded-xl border border-[#E4E4E4] p-3 text-sm">
                      <div>
                        <p className="font-semibold">{a.rule_name} → {a.destination_label}</p>
                        {a.skip_or_fail_reason && <p className="text-xs text-[#C65948]">{a.skip_or_fail_reason}</p>}
                      </div>
                      <div className="text-right">
                        <p className="font-semibold">{formatNaira(a.allocated_amount_kobo)}</p>
                        <StatusBadge status={a.status} />
                      </div>
                    </div>
                  ))}
                </div>
                <button
                  type="button"
                  onClick={() => setPreviewOpen(false)}
                  className="w-full rounded-xl bg-[#171918] py-2.5 text-sm font-semibold text-white"
                >
                  Done
                </button>
              </div>
            ) : previewPlan ? (
              <div className="space-y-4">
                <div className="rounded-xl bg-[#FAF9F6] p-4 text-sm">
                  <div className="flex justify-between">
                    <span className="text-[#555653]">Available Salary Balance</span>
                    <strong>{formatNaira(previewPlan.available_before_kobo)}</strong>
                  </div>
                  <div className="mt-1 flex justify-between">
                    <span className="text-[#555653]">Total To Allocate</span>
                    <strong className="text-[#0F9523]">{formatNaira(previewPlan.total_allocated_kobo)}</strong>
                  </div>
                  <div className="mt-1 flex justify-between">
                    <span className="text-[#555653]">Remaining in Salary Account</span>
                    <strong>{formatNaira(previewPlan.remainder_kobo)}</strong>
                  </div>
                </div>
                <div className="space-y-2">
                  {previewPlan.items.map((item) => (
                    <div key={item.rule_id} className="flex items-center justify-between rounded-xl border border-[#E4E4E4] p-3 text-xs">
                      <div>
                        <p className="font-semibold text-[#171918]">P{item.priority} · {item.rule_name}</p>
                        <p className="text-[#727A90]">{item.destination_label}</p>
                        {item.skip_reason && <p className="mt-0.5 text-[#C65948]">{item.skip_reason}</p>}
                      </div>
                      <div className="text-right">
                        <p className="font-bold text-[#171918]">{formatNaira(item.allocated_amount_kobo)}</p>
                        <StatusBadge status={item.status} />
                      </div>
                    </div>
                  ))}
                </div>
                <button
                  type="button"
                  disabled={running || previewPlan.items.length === 0}
                  onClick={confirmRunNow}
                  className="w-full rounded-xl bg-[#33A7F5] py-2.5 text-sm font-semibold text-white hover:bg-[#2393df] disabled:opacity-60"
                >
                  {running ? 'Executing Split...' : 'Confirm & Execute Split'}
                </button>
              </div>
            ) : null}
          </SubPageView>
        </div>
      </AppLayout>
    );
  }

  return (
    <AppLayout title="Dashboard">
      <div className="space-y-6">
        {error && <AlertBanner variant="error" message={error} />}

        {!kycApproved && (
          <AlertBanner
            variant="warning"
            title="Complete Onboarding to Unlock Financial Actions"
            message={`Your KYC status is currently "${user?.kyc_status?.replace(/_/g, ' ')}". You can draft Wallets, Beneficiaries, and Split Rules now, but salary collection and transfers remain locked until verification is approved.`}
            action={
              <Link
                to="/kyc"
                className="inline-flex items-center gap-1.5 rounded-xl bg-[#171918] px-4 py-2 text-xs font-semibold text-white hover:bg-black"
              >
                <ShieldAlert className="h-3.5 w-3.5" /> Complete Verification
              </Link>
            }
          />
        )}

        {data?.salary_awaited && (
          <AlertBanner
            variant="info"
            title="Expected Salary Date Reached"
            message="Your expected salary date has arrived, but no confirmed salary deposit has been received yet. Splits start automatically once salary lands."
          />
        )}

        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-xl font-bold text-[#171918]">
              Welcome back, {user?.first_name}
            </h2>
            <p className="text-sm text-[#555653]">
              Track your dedicated salary account, purpose wallets, and automated splits.
            </p>
          </div>
          {data?.can_run_now && (
            <button
              type="button"
              onClick={openRunPreview}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[#33A7F5] px-4 py-2.5 text-sm font-semibold text-white shadow-sm hover:bg-[#2393df]"
            >
              <Play className="h-4 w-4" /> Run Split Now
            </button>
          )}
        </div>

        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <Card onClick={() => navigate(kycApproved ? '/settings' : '/kyc')}>
            <p className="text-xs font-medium text-[#727A90]">Salary Account Balance</p>
            <p className="mt-2 text-2xl font-bold text-[#171918]">
              {formatNaira(data?.remaining_salary_kobo)}
            </p>
            {data?.salary_account ? (
              <div className="mt-3 flex items-center justify-between rounded-xl bg-[#EAF6FF] px-3 py-2 text-xs text-[#17415D]">
                <span className="truncate font-mono font-semibold">
                  {data.salary_account.virtual_account_number} · {data.salary_account.virtual_bank_name}
                </span>
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    copyAccount();
                  }}
                  aria-label="Copy salary account number"
                  className="ml-2 shrink-0 font-semibold hover:underline"
                >
                  {copied ? 'Copied' : <Copy className="h-3.5 w-3.5" />}
                </button>
              </div>
            ) : (
              <p className="mt-3 text-xs text-[#727A90]">
                {kycApproved ? 'Account provisioning pending.' : 'Verify KYC to receive a salary account.'}
              </p>
            )}
          </Card>

          <Card onClick={() => navigate('/transactions?category=SALARY_PAYIN')}>
            <p className="text-xs font-medium text-[#727A90]">Confirmed Salary Received</p>
            <p className="mt-2 text-2xl font-bold text-[#171918]">
              {formatNaira(data?.total_salary_received_kobo)}
            </p>
            <p className="mt-3 text-xs text-[#555653]">
              Total Allocated: <strong>{formatNaira(data?.total_allocated_kobo)}</strong>
            </p>
          </Card>

          <Card onClick={() => navigate('/destinations?tab=wallets')}>
            <p className="text-xs font-medium text-[#727A90]">Total in Wallets</p>
            <p className="mt-2 text-2xl font-bold text-[#171918]">
              {formatNaira(data?.total_wallet_balance_kobo)}
            </p>
            <p className="mt-3 text-xs text-[#555653]">
              {data?.wallets?.length || 0} active purpose wallet(s)
            </p>
          </Card>

          <Card onClick={() => navigate('/settings')}>
            <p className="text-xs font-medium text-[#727A90]">Expected Next Salary & Split</p>
            <div className="mt-2 flex items-center gap-2">
              <Calendar className="h-5 w-5 text-[#33A7F5]" />
              <p className="text-xl font-bold text-[#171918]">
                {formatDate(data?.next_expected_salary_date)}
              </p>
            </div>
            <p className="mt-3 text-xs text-[#727A90]">
              Estimate only · splits run on confirmed pay-in
            </p>
          </Card>
        </div>

        <div className="grid gap-6 lg:grid-cols-12">
          <div className="space-y-6 lg:col-span-7">
            <Card>
              <div className="mb-4 flex items-center justify-between">
                <h3 className="text-base font-semibold text-[#171918]">Wallets</h3>
                <Link to="/destinations?tab=wallets" className="inline-flex items-center gap-1 text-xs font-semibold text-[#33A7F5] hover:underline">
                  Manage Wallets <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
              {!data?.wallets?.length ? (
                <EmptyState
                  title="No Wallets created yet"
                  description="Create purpose wallets like Rent, Emergency, or Savings to allocate part of your salary automatically."
                  icon={<Wallet className="h-5 w-5" />}
                  action={
                    <Link to="/destinations?tab=wallets" className="rounded-xl bg-[#33A7F5] px-4 py-2 text-xs font-semibold text-white">
                      Create Wallet
                    </Link>
                  }
                />
              ) : (
                <div className="grid gap-3 sm:grid-cols-2">
                  {data.wallets.map((w) => (
                    <button
                      key={w.id}
                      type="button"
                      onClick={() => navigate(`/destinations?tab=wallets&walletId=${w.id}`)}
                      className="w-full rounded-xl border border-[#E4E4E4] bg-[#FAF9F6] p-4 text-left transition hover:border-[#33A7F5] hover:bg-white hover:shadow-sm"
                    >
                      <div className="flex items-center justify-between">
                        <span className="text-sm font-semibold text-[#171918]">{w.name}</span>
                        <span className="rounded-full bg-white px-2 py-0.5 text-[11px] font-medium text-[#555653]">
                          {w.category}
                        </span>
                      </div>
                      <p className="mt-2 text-lg font-bold text-[#171918]">{formatNaira(w.balance_kobo)}</p>
                      {w.target_amount_kobo ? (
                        <div className="mt-2">
                          <div className="flex justify-between text-[11px] text-[#727A90]">
                            <span>Target: {formatNaira(w.target_amount_kobo)}</span>
                            <span>{w.progress_percent ?? 0}%</span>
                          </div>
                          <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-[#E4E4E4]">
                            <div
                              className="h-full rounded-full bg-[#33A7F5]"
                              style={{ width: `${Math.min(w.progress_percent ?? 0, 100)}%` }}
                            />
                          </div>
                        </div>
                      ) : (
                        <p className="mt-2 text-[11px] text-[#727A90]">No target set</p>
                      )}
                    </button>
                  ))}
                </div>
              )}
            </Card>

            <Card>
              <div className="mb-4 flex items-center justify-between">
                <h3 className="text-base font-semibold text-[#171918]">Recent Split Executions</h3>
                <Link to="/split-rules" className="inline-flex items-center gap-1 text-xs font-semibold text-[#33A7F5] hover:underline">
                  View Split History <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
              {!data?.recent_splits?.length ? (
                <p className="py-8 text-center text-sm text-[#727A90]">
                  No salary splits have run yet. Once salary arrives (or you run a split manually), breakdowns appear here.
                </p>
              ) : (
                <div className="space-y-3">
                  {data.recent_splits.map((s) => (
                    <button
                      key={s.id}
                      type="button"
                      onClick={() => navigate(`/split-rules?executionId=${s.id}`)}
                      className="flex w-full items-center justify-between rounded-xl border border-[#E4E4E4] px-4 py-3 text-left text-sm transition hover:border-[#33A7F5] hover:bg-[#FAF9F6]"
                    >
                      <div>
                        <p className="font-semibold text-[#171918]">
                          {s.trigger_type === 'manual_run_now' ? 'Manual Split' : 'Salary Split'} · {formatNaira(s.total_income_kobo)}
                        </p>
                        <p className="text-xs text-[#727A90]">
                          Allocated {formatNaira(s.total_allocated_kobo)} · Remainder {formatNaira(s.remainder_kobo)} · {formatDate(s.created_at)}
                        </p>
                      </div>
                      <StatusBadge status={s.status} />
                    </button>
                  ))}
                </div>
              )}
            </Card>
          </div>

          <div className="lg:col-span-5">
            <Card>
              <div className="mb-4 flex items-center justify-between">
                <h3 className="text-base font-semibold text-[#171918]">Recent Transactions</h3>
                <Link to="/transactions" className="inline-flex items-center gap-1 text-xs font-semibold text-[#33A7F5] hover:underline">
                  View All <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
              {!data?.recent_transactions?.length ? (
                <p className="py-10 text-center text-sm text-[#727A90]">
                  Activities will be displayed here once money enters or moves across your accounts.
                </p>
              ) : (
                <div className="space-y-2">
                  {data.recent_transactions.map((tx) => (
                    <button
                      key={tx.id}
                      type="button"
                      onClick={() => navigate(`/transactions?txId=${tx.id}`)}
                      className="flex w-full items-center justify-between rounded-xl px-2.5 py-2 text-left transition hover:bg-[#FAF9F6]"
                    >
                      <div className="min-w-0 pr-3">
                        <p className="truncate text-sm font-medium text-[#171918]">{tx.destination_label}</p>
                        <p className="truncate text-xs text-[#727A90]">
                          {formatCategoryLabel(tx.category)} · {formatDate(tx.created_at)}
                        </p>
                      </div>
                      <div className="text-right">
                        <p className={`text-sm font-semibold whitespace-nowrap ${isCreditTransaction(tx.category) ? 'text-[#0F9523]' : 'text-[#C65948]'}`}>
                          {formatSignedNaira(tx.amount_kobo, tx.category)}
                        </p>
                        <StatusBadge status={tx.status} />
                      </div>
                    </button>
                  ))}
                </div>
              )}
            </Card>
          </div>
        </div>
      </div>
    </AppLayout>
  );
}
