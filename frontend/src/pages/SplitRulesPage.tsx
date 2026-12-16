import React, { useEffect, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { Calendar, Eye, Pause, Play, Plus, RefreshCw, RotateCcw, Sliders, Trash2 } from 'lucide-react';
import { AppLayout } from '../components/Layout';
import { AlertBanner, Card, EmptyState, LoadingState, StatusBadge, SubPageView } from '../components/UI';
import { useAuth } from '../context/AuthContext';
import { apiRequest } from '../lib/api';
import { finalizeMoneyInput, formatBps, formatDateTime, formatMoneyInput, formatNaira, koboToMoneyInput, nairaToKobo } from '../lib/format';
import type { Beneficiary, SplitExecution, SplitRule, Wallet } from '../types/api';

// Pick the lowest unused positive priority number.
function getNextAvailablePriority(allRules: SplitRule[], excludeRuleId?: string | null): string {
  const used = new Set(allRules.filter((r) => r.id !== excludeRuleId).map((r) => r.priority));
  let p = 1;
  while (used.has(p)) {
    p += 1;
  }
  return String(p);
}

// Compute next expected monthly split date with month-end clamping (FR-08).
function getNextExpectedSplitDate(payDay: number): string {
  const day = Math.min(Math.max(payDay || 25, 1), 31);
  const now = new Date();
  let year = now.getFullYear();
  let month = now.getMonth();
  const lastDayCurrent = new Date(year, month + 1, 0).getDate();
  const clampedCurrent = Math.min(day, lastDayCurrent);
  let target = new Date(year, month, clampedCurrent);
  if (target < new Date(year, month, now.getDate())) {
    month += 1;
    if (month > 11) {
      month = 0;
      year += 1;
    }
    const lastDayNext = new Date(year, month + 1, 0).getDate();
    target = new Date(year, month, Math.min(day, lastDayNext));
  }
  return target.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' });
}

export function SplitRulesPage() {
  const { user } = useAuth();
  const [searchParams, setSearchParams] = useSearchParams();
  const [rules, setRules] = useState<SplitRule[]>([]);
  const [wallets, setWallets] = useState<Wallet[]>([]);
  const [beneficiaries, setBeneficiaries] = useState<Beneficiary[]>([]);
  const [executions, setExecutions] = useState<SplitExecution[]>([]);
  const [statusFilter, setStatusFilter] = useState('all');
  const [search, setSearch] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');

  const [modalOpen, setModalOpen] = useState(false);
  const [reviewStep, setReviewStep] = useState(false);
  const [editingRuleId, setEditingRuleId] = useState<string | null>(null);
  const [form, setForm] = useState({
    name: '',
    destination_type: 'wallet' as 'wallet' | 'beneficiary',
    destination_id: '',
    rule_type: 'fixed' as 'fixed' | 'percentage',
    amount_naira: '',
    percentage: '',
    priority: '1',
    status: 'active' as 'draft' | 'active' | 'paused',
  });

  const [selectedExecution, setSelectedExecution] = useState<SplitExecution | null>(null);

  const loadAll = async () => {
    try {
      const [rRes, wRes, bRes, eRes] = await Promise.all([
        apiRequest<{ rules: SplitRule[] }>('/api/rules'),
        apiRequest<{ wallets: Wallet[] }>('/api/wallets'),
        apiRequest<{ beneficiaries: Beneficiary[] }>('/api/beneficiaries'),
        apiRequest<{ executions: SplitExecution[] }>('/api/splits'),
      ]);
      setRules(rRes.rules || []);
      setWallets(wRes.wallets || []);
      setBeneficiaries(bRes.beneficiaries || []);
      setExecutions(eRes.executions || []);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load split rules');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadAll();
  }, []);

  useEffect(() => {
    const destType = searchParams.get('destType');
    const destId = searchParams.get('destId');
    const editRuleId = searchParams.get('editRuleId');
    const executionId = searchParams.get('executionId');
    if (destType && destId) {
      setEditingRuleId(null);
      setReviewStep(false);
      setForm((f) => ({
        ...f,
        destination_type: destType === 'beneficiary' ? 'beneficiary' : 'wallet',
        destination_id: destId,
        priority: getNextAvailablePriority(rules),
        status: user?.kyc_status === 'approved' ? 'active' : 'draft',
      }));
      setModalOpen(true);
      setSearchParams({});
    } else if (editRuleId && rules.length > 0) {
      const target = rules.find((r) => r.id === editRuleId);
      if (target) {
        openEditModal(target);
        setSearchParams({});
      }
    } else if (executionId) {
      void openExecutionDetail(executionId);
      setSearchParams({});
    }
  }, [searchParams, rules, user?.kyc_status, setSearchParams]);

  const openEditModal = (rule: SplitRule) => {
    setEditingRuleId(rule.id);
    setReviewStep(false);
    const conflictExists = rules.some((r) => r.id !== rule.id && r.priority === rule.priority);
    setForm({
      name: rule.name,
      destination_type: rule.destination_type,
      destination_id: rule.target_account_id || rule.beneficiary_id || '',
      rule_type: rule.rule_type,
      amount_naira: koboToMoneyInput(rule.fixed_amount_kobo),
      percentage: rule.percentage_bps ? String(rule.percentage_bps / 100) : '',
      priority: conflictExists ? getNextAvailablePriority(rules, rule.id) : String(rule.priority),
      status: rule.status,
    });
    setModalOpen(true);
  };

  const handleReviewSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    const parsedPriority = Number(form.priority);
    if (!form.priority.trim() || !Number.isInteger(parsedPriority) || parsedPriority < 1) {
      setError('Priority must be a whole number of 1 or higher.');
      return;
    }
    const takenBy = usedPriorities.get(parsedPriority);
    if (takenBy) {
      setError(`Priority ${parsedPriority} is already used by "${takenBy}". Enter a different number.`);
      return;
    }
    if (form.rule_type === 'fixed' && !nairaToKobo(form.amount_naira)) {
      setError('Enter a valid positive fixed amount.');
      return;
    }
    if (form.rule_type === 'percentage') {
      const pct = Number(form.percentage);
      if (!Number.isFinite(pct) || pct <= 0 || pct > 100) {
        setError('Percentage must be between 0.01% and 100%.');
        return;
      }
    }
    setReviewStep(true);
  };

  const handleConfirmRule = async (activateStatus: 'active' | 'draft') => {
    setError('');
    setSuccess('');
    const fixedKobo = form.rule_type === 'fixed' ? nairaToKobo(form.amount_naira) : null;
    const pctBps = form.rule_type === 'percentage' ? Math.round(Number(form.percentage) * 100) : null;

    try {
      if (editingRuleId) {
        await apiRequest(`/api/rules/${editingRuleId}`, {
          method: 'PUT',
          body: JSON.stringify({
            name: form.name,
            rule_type: form.rule_type,
            fixed_amount_kobo: fixedKobo,
            percentage_bps: pctBps,
            priority: Number(form.priority),
            status: activateStatus,
          }),
        });
        setSuccess('Split rule updated.');
      } else {
        await apiRequest('/api/rules', {
          method: 'POST',
          body: JSON.stringify({
            name: form.name,
            destination_type: form.destination_type,
            destination_id: form.destination_id,
            rule_type: form.rule_type,
            fixed_amount_kobo: fixedKobo,
            percentage_bps: pctBps,
            priority: Number(form.priority),
            status: activateStatus,
          }),
        });
        setSuccess('Split rule saved.');
      }
      setModalOpen(false);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save split rule');
    }
  };

  const toggleStatus = async (rule: SplitRule) => {
    const nextStatus = rule.status === 'active' ? 'paused' : 'active';
    setError('');
    try {
      await apiRequest(`/api/rules/${rule.id}`, {
        method: 'PUT',
        body: JSON.stringify({ status: nextStatus }),
      });
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not update rule status');
    }
  };

  const deleteRule = async (id: string) => {
    setError('');
    try {
      await apiRequest(`/api/rules/${id}`, { method: 'DELETE' });
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete rule');
    }
  };

  const openExecutionDetail = async (id: string) => {
    try {
      const res = await apiRequest<{ execution: SplitExecution }>(`/api/splits/${id}`);
      setSelectedExecution(res.execution);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load execution detail');
    }
  };

  const handleTransferAction = async (transferId: string, action: 'reconcile' | 'retry') => {
    setError('');
    try {
      await apiRequest(`/api/transfers/${transferId}/${action}`, { method: 'POST' });
      if (selectedExecution) {
        await openExecutionDetail(selectedExecution.id);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Transfer action failed');
    }
  };

  if (loading) {
    return (
      <AppLayout title="Split Rules & Execution History">
        <LoadingState message="Loading split rules..." />
      </AppLayout>
    );
  }

  const filteredRules = rules.filter((r) => {
    const matchStatus = statusFilter === 'all' || r.status === statusFilter;
    const matchSearch =
      !search.trim() ||
      r.name.toLowerCase().includes(search.toLowerCase()) ||
      r.destination_label.toLowerCase().includes(search.toLowerCase());
    return matchStatus && matchSearch;
  });

  const usedPriorities = new Map<number, string>();
  for (const r of rules) {
    if (r.id !== editingRuleId && !usedPriorities.has(r.priority)) {
      usedPriorities.set(r.priority, r.name);
    }
  }

  const availableDestinations =
    form.destination_type === 'wallet'
      ? wallets.filter((w) => !w.linked_rule || w.id === form.destination_id)
      : beneficiaries.filter((b) => !b.linked_rule || b.id === form.destination_id);

  const parsedPriorityInput = Number(form.priority);
  const priorityTakenBy =
    form.priority.trim() && Number.isInteger(parsedPriorityInput) && parsedPriorityInput >= 1
      ? usedPriorities.get(parsedPriorityInput)
      : undefined;

  if (modalOpen) {
    return (
      <AppLayout title={editingRuleId ? 'Reconfigure Split Rule' : 'Create Split Rule'}>
        <div className="space-y-4">
          {error && <AlertBanner variant="error" message={error} />}
          <SubPageView
            title={editingRuleId ? 'Reconfigure Split Rule' : 'Create Split Rule'}
            backLabel="Back to Split Rules"
            onBack={() => setModalOpen(false)}
          >
            {!reviewStep ? (
              <form onSubmit={handleReviewSubmit} className="space-y-4">
                <div>
                  <label htmlFor="sr-name" className="mb-1 block text-xs font-medium">Rule Name *</label>
                  <input
                    id="sr-name"
                    required
                    placeholder="e.g. Monthly Emergency Savings"
                    value={form.name}
                    onChange={(e) => setForm({ ...form, name: e.target.value })}
                    className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm"
                  />
                </div>

                {!editingRuleId && (
                  <>
                    <div>
                      <span className="mb-1 block text-xs font-medium">Destination Type *</span>
                      <div className="grid grid-cols-2 gap-2">
                        {(['wallet', 'beneficiary'] as const).map((dt) => (
                          <button
                            key={dt}
                            type="button"
                            onClick={() => setForm({ ...form, destination_type: dt, destination_id: '' })}
                            className={`rounded-xl border py-2 text-xs font-semibold capitalize ${
                              form.destination_type === dt
                                ? 'border-[#33A7F5] bg-[#EAF6FF] text-[#17415D]'
                                : 'border-[#D0D5DD] bg-white text-[#555653]'
                            }`}
                          >
                            {dt}
                          </button>
                        ))}
                      </div>
                      <p className="mt-1 text-[11px] text-[#727A90]">
                        Choose either a Wallet or a Beneficiary for this rule.
                      </p>
                    </div>

                    <div>
                      <label htmlFor="sr-dest" className="mb-1 block text-xs font-medium">Destination *</label>
                      {availableDestinations.length === 0 ? (
                        <div className="rounded-xl border border-[#F5D6B5] bg-[#FFF8F1] p-3 text-xs text-[#9A4D09]">
                          No available {form.destination_type === 'wallet' ? 'wallets' : 'beneficiaries'} without a rule yet.{' '}
                          <Link
                            to={`/destinations?tab=${form.destination_type === 'beneficiary' ? 'beneficiaries' : 'wallets'}`}
                            onClick={() => setModalOpen(false)}
                            className="font-semibold text-[#17415D] underline"
                          >
                            Create one in {form.destination_type === 'beneficiary' ? 'Beneficiaries' : 'Wallets'} first
                          </Link>
                          .
                        </div>
                      ) : (
                        <select
                          id="sr-dest"
                          required
                          value={form.destination_id}
                          onChange={(e) => setForm({ ...form, destination_id: e.target.value })}
                          className="w-full rounded-xl border border-[#D0D5DD] bg-white px-3.5 py-2.5 text-sm"
                        >
                          <option value="">Choose a saved {form.destination_type}...</option>
                          {availableDestinations.map((d) => (
                            <option key={d.id} value={d.id}>{d.name}</option>
                          ))}
                        </select>
                      )}
                      <p className="mt-1 text-[11px] text-[#727A90]">
                        Each Wallet or Beneficiary can have at most one split rule.
                      </p>
                    </div>
                  </>
                )}

                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label htmlFor="sr-method" className="mb-1 block text-xs font-medium">Allocation Method *</label>
                    <select
                      id="sr-method"
                      value={form.rule_type}
                      onChange={(e) => setForm({ ...form, rule_type: e.target.value as 'fixed' | 'percentage' })}
                      className="w-full rounded-xl border border-[#D0D5DD] bg-white px-3 py-2.5 text-sm"
                    >
                      <option value="fixed">Fixed Amount (₦)</option>
                      <option value="percentage">Percentage (%)</option>
                    </select>
                  </div>
                  <div>
                    <label htmlFor="sr-prio" className="mb-1 block text-xs font-medium">Priority (1 = Highest) *</label>
                    <input
                      id="sr-prio"
                      type="text"
                      inputMode="numeric"
                      required
                      placeholder="e.g. 1"
                      value={form.priority}
                      onChange={(e) => setForm({ ...form, priority: e.target.value.replace(/\D/g, '') })}
                      className={`w-full rounded-xl border px-3 py-2.5 text-sm ${
                        priorityTakenBy ? 'border-[#C65948]' : 'border-[#D0D5DD]'
                      }`}
                    />
                    {priorityTakenBy ? (
                      <p className="mt-1 text-[11px] font-medium text-[#C65948]">
                        Priority {parsedPriorityInput} is already used by {priorityTakenBy}. Enter a different number.
                      </p>
                    ) : (
                      <p className="mt-1 text-[11px] text-[#727A90]">
                        Enter any unused number (1 runs first, higher numbers run later).
                      </p>
                    )}
                  </div>
                </div>

                {form.rule_type === 'fixed' ? (
                  <div key="sr-fixed-field">
                    <label htmlFor="sr-amt" className="mb-1 block text-xs font-medium">Fixed Amount (₦) *</label>
                    <input
                      key="sr-amt"
                      id="sr-amt"
                      inputMode="decimal"
                      required
                      placeholder="e.g. 100,000.00"
                      value={form.amount_naira}
                      onChange={(e) => setForm({ ...form, amount_naira: formatMoneyInput(e.target.value) })}
                      onBlur={(e) => setForm({ ...form, amount_naira: finalizeMoneyInput(e.target.value) })}
                      className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm"
                    />
                  </div>
                ) : (
                  <div key="sr-pct-field">
                    <label htmlFor="sr-pct" className="mb-1 block text-xs font-medium">Percentage of Original Salary (%) *</label>
                    <input
                      key="sr-pct"
                      id="sr-pct"
                      type="number"
                      step="0.01"
                      min="0.01"
                      max="100"
                      required
                      placeholder="e.g. 10"
                      value={form.percentage}
                      onChange={(e) => setForm({ ...form, percentage: e.target.value })}
                      className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm"
                    />
                    <p className="mt-1 text-[11px] text-[#727A90]">
                      Calculated from your full original salary before higher-priority rules run.
                    </p>
                  </div>
                )}

                <button
                  type="submit"
                  disabled={(!editingRuleId && availableDestinations.length === 0) || Boolean(priorityTakenBy)}
                  className="w-full rounded-xl bg-[#33A7F5] py-2.5 text-sm font-semibold text-white disabled:opacity-50"
                >
                  Review Rule
                </button>
              </form>
            ) : (
              <div className="space-y-4 text-sm">
                <div className="rounded-xl bg-[#FAF9F6] p-4 space-y-2">
                  <p><strong>Rule Name:</strong> {form.name}</p>
                  <p><strong>Allocation:</strong> {form.rule_type === 'fixed' ? formatNaira(nairaToKobo(form.amount_naira)) : `${form.percentage}% of original salary`}</p>
                  <p><strong>Priority:</strong> P{form.priority}</p>
                </div>
                {user?.kyc_status !== 'approved' && (
                  <AlertBanner variant="warning" message="Your KYC is not approved yet. Save as Draft now and activate once verified." />
                )}
                <div className="flex gap-2">
                  <button
                    type="button"
                    onClick={() => setReviewStep(false)}
                    className="rounded-xl border border-[#D0D5DD] px-4 py-2.5 text-xs font-semibold"
                  >
                    Back
                  </button>
                  <button
                    type="button"
                    onClick={() => void handleConfirmRule('draft')}
                    className="flex-1 rounded-xl border border-[#D0D5DD] py-2.5 text-xs font-semibold"
                  >
                    Save as Draft
                  </button>
                  {user?.kyc_status === 'approved' && (
                    <button
                      type="button"
                      onClick={() => void handleConfirmRule('active')}
                      className="flex-1 rounded-xl bg-[#33A7F5] py-2.5 text-xs font-semibold text-white"
                    >
                      Activate Rule
                    </button>
                  )}
                </div>
              </div>
            )}
          </SubPageView>
        </div>
      </AppLayout>
    );
  }

  if (selectedExecution) {
    return (
      <AppLayout title="Split Execution Breakdown">
        <div className="space-y-4">
          {error && <AlertBanner variant="error" message={error} />}
          <SubPageView
            title="Split Execution Breakdown"
            backLabel="Back to Split Rules"
            onBack={() => setSelectedExecution(null)}
          >
            <div className="space-y-4 text-sm">
              <div className="rounded-xl bg-[#FAF9F6] p-4 space-y-1.5">
                <div className="flex justify-between"><span>Salary / Pool</span><strong>{formatNaira(selectedExecution.total_income_kobo)}</strong></div>
                <div className="flex justify-between"><span>Total Allocated</span><strong>{formatNaira(selectedExecution.total_allocated_kobo)}</strong></div>
                <div className="flex justify-between"><span>Remaining in Salary Account</span><strong>{formatNaira(selectedExecution.remainder_kobo)}</strong></div>
                <div className="flex justify-between pt-1"><span>Overall Status</span><StatusBadge status={selectedExecution.status} /></div>
              </div>

              <div className="space-y-2">
                {selectedExecution.allocations?.map((a) => (
                  <div key={a.id} className="rounded-xl border border-[#E4E4E4] p-3">
                    <div className="flex items-center justify-between">
                      <div>
                        <p className="font-semibold">P{a.priority} · {a.rule_name}</p>
                        <p className="text-xs text-[#727A90]">{a.destination_label} ({a.destination_type})</p>
                      </div>
                      <div className="text-right">
                        <p className="font-bold">{formatNaira(a.allocated_amount_kobo)}</p>
                        <StatusBadge status={a.status} />
                      </div>
                    </div>
                    {a.skip_or_fail_reason && (
                      <p className="mt-2 text-xs text-[#C65948]">{a.skip_or_fail_reason}</p>
                    )}
                    {a.transfer_id && (a.status === 'pending' || a.status === 'failed') && (
                      <div className="mt-2 flex gap-2">
                        <button
                          type="button"
                          onClick={() => void handleTransferAction(a.transfer_id!, 'reconcile')}
                          className="inline-flex items-center gap-1 rounded-lg border border-[#E4E4E4] px-2.5 py-1 text-xs font-medium"
                        >
                          <RefreshCw className="h-3 w-3" /> Check Status
                        </button>
                        {a.status === 'failed' && (
                          <button
                            type="button"
                            onClick={() => void handleTransferAction(a.transfer_id!, 'retry')}
                            className="inline-flex items-center gap-1 rounded-lg bg-[#33A7F5] px-2.5 py-1 text-xs font-semibold text-white"
                          >
                            <RotateCcw className="h-3 w-3" /> Safe Retry
                          </button>
                        )}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            </div>
          </SubPageView>
        </div>
      </AppLayout>
    );
  }

  return (
    <AppLayout title="Split Rules & Execution History">
      <div className="space-y-6">
        {error && <AlertBanner variant="error" message={error} />}
        {success && <AlertBanner variant="success" message={success} />}

        <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[#BAE2FD] bg-[#EAF6FF] px-4 py-3 text-xs text-[#17415D]">
          <span className="inline-flex items-center gap-2 font-semibold">
            <Calendar className="h-4 w-4 text-[#33A7F5]" />
            Next Expected Split Date: {getNextExpectedSplitDate(user?.pay_day_of_month || 25)}
          </span>
          <span className="text-[11px]">
            Estimate only · runs automatically once salary arrives (editable in{' '}
            <Link to="/settings" className="font-semibold underline">
              Settings
            </Link>
            )
          </span>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex flex-wrap items-center gap-2">
            {['all', 'active', 'paused', 'draft'].map((st) => (
              <button
                key={st}
                type="button"
                onClick={() => setStatusFilter(st)}
                className={`rounded-xl border px-3.5 py-2 text-xs font-semibold capitalize ${
                  statusFilter === st
                    ? 'border-[#33A7F5] bg-[#EAF6FF] text-[#17415D]'
                    : 'border-[#E4E4E4] bg-white text-[#555653]'
                }`}
              >
                {st}
              </button>
            ))}
            <input
              aria-label="Search split rules"
              placeholder="Search rules or destination..."
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              className="rounded-xl border border-[#E4E4E4] bg-white px-3.5 py-2 text-xs focus:border-[#33A7F5] focus:outline-none"
            />
          </div>

          <button
            type="button"
            onClick={() => {
              setEditingRuleId(null);
              setReviewStep(false);
              setForm({
                name: '',
                destination_type: 'wallet',
                destination_id: '',
                rule_type: 'fixed',
                amount_naira: '',
                percentage: '',
                priority: getNextAvailablePriority(rules),
                status: user?.kyc_status === 'approved' ? 'active' : 'draft',
              });
              setModalOpen(true);
            }}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[#33A7F5] px-4 py-2.5 text-sm font-semibold text-white hover:bg-[#2393df]"
          >
            <Plus className="h-4 w-4" /> Add New Rule
          </button>
        </div>

        <Card>
          <h2 className="mb-4 text-base font-semibold text-[#171918]">Configured Split Rules (By Priority)</h2>
          {filteredRules.length === 0 ? (
            <EmptyState
              title="No split rules created"
              description="Create a fixed-amount or percentage rule for any Wallet or Beneficiary. Each destination can have one rule."
              icon={<Sliders className="h-5 w-5" />}
            />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead>
                  <tr className="border-b border-[#E4E4E4] text-xs text-[#727A90]">
                    <th className="py-2.5 pr-4">Priority</th>
                    <th className="py-2.5 pr-4">Rule Name</th>
                    <th className="py-2.5 pr-4">Destination</th>
                    <th className="py-2.5 pr-4">Allocation</th>
                    <th className="py-2.5 pr-4">Status</th>
                    <th className="py-2.5 text-right">Actions</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F1F1]">
                  {filteredRules.map((rule) => (
                    <tr
                      key={rule.id}
                      onClick={() => openEditModal(rule)}
                      className="cursor-pointer transition hover:bg-[#FAF9F6]"
                    >
                      <td className="py-3 pr-4 font-bold text-[#17415D]">P{rule.priority}</td>
                      <td className="py-3 pr-4 font-semibold text-[#171918]">{rule.name}</td>
                      <td className="py-3 pr-4 text-[#555653]">
                        {rule.destination_label} <span className="text-xs text-[#727A90]">({rule.destination_type})</span>
                      </td>
                      <td className="py-3 pr-4 font-semibold">
                        {rule.rule_type === 'fixed'
                          ? formatNaira(rule.fixed_amount_kobo)
                          : `${formatBps(rule.percentage_bps)} of salary`}
                      </td>
                      <td className="py-3 pr-4">
                        <StatusBadge status={rule.status} />
                      </td>
                      <td className="py-3 text-right">
                        <div className="inline-flex items-center gap-2" onClick={(e) => e.stopPropagation()}>
                          <button
                            type="button"
                            onClick={() => openEditModal(rule)}
                            className="rounded-lg border border-[#E4E4E4] px-2.5 py-1 text-xs font-medium hover:bg-white"
                          >
                            Edit
                          </button>
                          <button
                            type="button"
                            onClick={() => void toggleStatus(rule)}
                            aria-label={rule.status === 'active' ? 'Pause rule' : 'Resume rule'}
                            className="rounded-lg border border-[#E4E4E4] p-1.5 text-[#555653] hover:bg-white"
                          >
                            {rule.status === 'active' ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
                          </button>
                          <button
                            type="button"
                            onClick={() => void deleteRule(rule.id)}
                            aria-label="Delete rule"
                            className="rounded-lg border border-[#ECCACA] p-1.5 text-[#C65948] hover:bg-[#F7EDED]"
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        <Card>
          <h2 className="mb-4 text-base font-semibold text-[#171918]">Past Split Executions</h2>
          {executions.length === 0 ? (
            <p className="py-8 text-center text-sm text-[#727A90]">
              No split executions recorded yet.
            </p>
          ) : (
            <div className="space-y-3">
              {executions.map((ex) => (
                <button
                  key={ex.id}
                  type="button"
                  onClick={() => void openExecutionDetail(ex.id)}
                  className="flex w-full flex-wrap items-center justify-between gap-3 rounded-xl border border-[#E4E4E4] p-4 text-left text-sm transition hover:border-[#33A7F5] hover:bg-[#FAF9F6]"
                >
                  <div>
                    <p className="font-semibold text-[#171918]">
                      Salary Base: {formatNaira(ex.total_income_kobo)} · {ex.trigger_type.replace(/_/g, ' ')}
                    </p>
                    <p className="text-xs text-[#727A90]">
                      Wallets: {formatNaira(ex.total_wallet_kobo)} · Beneficiaries: {formatNaira(ex.total_beneficiary_kobo)} · Remainder: {formatNaira(ex.remainder_kobo)} · {formatDateTime(ex.created_at)}
                    </p>
                  </div>
                  <div className="flex items-center gap-3">
                    <StatusBadge status={ex.status} />
                    <span className="inline-flex items-center gap-1 rounded-lg bg-[#EAF6FF] px-3 py-1.5 text-xs font-semibold text-[#17415D]">
                      <Eye className="h-3.5 w-3.5" /> Breakdown
                    </span>
                  </div>
                </button>
              ))}
            </div>
          )}
        </Card>
      </div>
    </AppLayout>
  );
}
