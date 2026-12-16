import React, { useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowRightLeft, Building2, Pencil, Plus, Trash2, Users, Wallet as WalletIcon } from 'lucide-react';
import { AppLayout } from '../components/Layout';
import { AlertBanner, Card, EmptyState, LoadingState, StatusBadge, SubPageView } from '../components/UI';
import { apiRequest } from '../lib/api';
import { finalizeMoneyInput, formatBps, formatDate, formatMoneyInput, formatNaira, koboToMoneyInput, nairaToKobo } from '../lib/format';
import type { Beneficiary, Wallet } from '../types/api';

const WALLET_CATEGORIES = ['Savings', 'Emergency', 'Rent', 'Bills', 'Education', 'Travel', 'Investment', 'Other'];
const BENEFICIARY_CATEGORIES = ['Family', 'Personal', 'Rent', 'Utilities', 'Education', 'Bills', 'Other'];

export function DestinationsPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const tab: 'wallets' | 'beneficiaries' =
    searchParams.get('tab') === 'beneficiaries' ? 'beneficiaries' : 'wallets';
  const setTab = (next: 'wallets' | 'beneficiaries') => setSearchParams({ tab: next });
  const [wallets, setWallets] = useState<Wallet[]>([]);
  const [beneficiaries, setBeneficiaries] = useState<Beneficiary[]>([]);
  const [banks, setBanks] = useState<Array<{ name: string; code: string }>>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');

  const [walletModalOpen, setWalletModalOpen] = useState(false);
  const [wForm, setWForm] = useState({ name: '', category: 'Savings', customCategory: '', target: '', description: '' });
  const [selectedWallet, setSelectedWallet] = useState<Wallet | null>(null);
  const [editingWallet, setEditingWallet] = useState(false);
  const [editWForm, setEditWForm] = useState({ name: '', category: 'Savings', customCategory: '', target: '', description: '' });
  const [moveAmount, setMoveAmount] = useState('');
  const [confirmMoveKobo, setConfirmMoveKobo] = useState<number | null>(null);
  const [movingFunds, setMovingFunds] = useState(false);

  const [benModalOpen, setBenModalOpen] = useState(false);
  const [bForm, setBForm] = useState({
    name: '',
    category: 'Family',
    customCategory: '',
    bank_code: '',
    bank_name: '',
    account_number: '',
    account_name: '',
    narration: '',
  });
  const [resolvingBank, setResolvingBank] = useState(false);
  const [resolveError, setResolveError] = useState('');
  const [selectedBeneficiary, setSelectedBeneficiary] = useState<Beneficiary | null>(null);
  const [editingBeneficiary, setEditingBeneficiary] = useState(false);
  const [editBForm, setEditBForm] = useState({
    name: '',
    category: 'Family',
    customCategory: '',
    narration: '',
  });

  const loadAll = async () => {
    try {
      const [wRes, bRes] = await Promise.all([
        apiRequest<{ wallets: Wallet[] }>('/api/wallets'),
        apiRequest<{ beneficiaries: Beneficiary[] }>('/api/beneficiaries'),
      ]);
      setWallets(wRes.wallets || []);
      setBeneficiaries(bRes.beneficiaries || []);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load destinations');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadAll();
    apiRequest<{ banks: Array<{ name: string; code: string }> }>('/api/banks')
      .then((res) => setBanks(res.banks || []))
      .catch(() => {});
  }, []);

  const handleSaveWallet = async (goToRule: boolean) => {
    setError('');
    setSuccess('');
    const finalCategory = wForm.category === 'Other' ? wForm.customCategory.trim() : wForm.category;
    if (!finalCategory) {
      setError('Enter a custom category title.');
      return;
    }
    let targetKobo: number | null = null;
    if (wForm.target.trim()) {
      targetKobo = nairaToKobo(wForm.target);
      if (!targetKobo) {
        setError('Target amount must be a positive number.');
        return;
      }
    }
    try {
      const res = await apiRequest<{ wallet: Wallet }>('/api/wallets', {
        method: 'POST',
        body: JSON.stringify({
          name: wForm.name,
          category: finalCategory,
          target_amount_kobo: targetKobo,
          description: wForm.description || null,
        }),
      });
      setWalletModalOpen(false);
      setWForm({ name: '', category: 'Savings', customCategory: '', target: '', description: '' });
      await loadAll();
      if (goToRule) {
        navigate(`/split-rules?destType=wallet&destId=${res.wallet.id}`);
      } else {
        setSuccess(`Wallet "${res.wallet.name}" created.`);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create wallet');
    }
  };

  const openEditWallet = (w: Wallet) => {
    const isPreset = WALLET_CATEGORIES.includes(w.category) && w.category !== 'Other';
    setEditWForm({
      name: w.name,
      category: isPreset ? w.category : 'Other',
      customCategory: isPreset ? '' : w.category === 'Other' ? '' : w.category,
      target: koboToMoneyInput(w.target_amount_kobo),
      description: w.description || '',
    });
    setEditingWallet(true);
  };

  const handleUpdateWallet = async (e: React.FormEvent, clearTarget = false) => {
    e.preventDefault();
    if (!selectedWallet) return;
    setError('');
    setSuccess('');
    const finalCategory = editWForm.category === 'Other' ? editWForm.customCategory.trim() : editWForm.category;
    if (!finalCategory) {
      setError('Enter a custom category title.');
      return;
    }
    let targetKobo: number | null = null;
    if (!clearTarget && editWForm.target.trim()) {
      targetKobo = nairaToKobo(editWForm.target);
      if (!targetKobo) {
        setError('Target amount must be a positive number.');
        return;
      }
    }
    try {
      const res = await apiRequest<{ wallet: Wallet }>(`/api/wallets/${selectedWallet.id}`, {
        method: 'PUT',
        body: JSON.stringify({
          name: editWForm.name,
          category: finalCategory,
          target_amount_kobo: targetKobo,
          clear_target: clearTarget || !editWForm.target.trim(),
          description: editWForm.description || null,
        }),
      });
      setSelectedWallet(res.wallet);
      setEditingWallet(false);
      await loadAll();
      setSuccess('Wallet updated.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update wallet');
    }
  };

  const handleRequestMove = (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedWallet) return;
    const kobo = nairaToKobo(moveAmount);
    if (!kobo) {
      setError('Enter a valid positive amount.');
      return;
    }
    if (kobo > selectedWallet.balance_kobo) {
      setError('Amount exceeds available wallet balance.');
      return;
    }
    setError('');
    setConfirmMoveKobo(kobo);
  };

  const handleConfirmMove = async () => {
    if (!selectedWallet || !confirmMoveKobo) return;
    setError('');
    setMovingFunds(true);
    try {
      await apiRequest(`/api/wallets/${selectedWallet.id}/move-to-salary`, {
        method: 'POST',
        headers: { 'Idempotency-Key': crypto.randomUUID() },
        body: JSON.stringify({ amount_kobo: confirmMoveKobo }),
      });
      setMoveAmount('');
      setConfirmMoveKobo(null);
      const detail = await apiRequest<{ wallet: Wallet }>(`/api/wallets/${selectedWallet.id}`);
      setSelectedWallet(detail.wallet);
      await loadAll();
      setSuccess('Funds moved back to your salary account.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Transfer to salary account failed');
    } finally {
      setMovingFunds(false);
    }
  };

  const handleDeleteWallet = async (id: string) => {
    setError('');
    try {
      await apiRequest(`/api/wallets/${id}`, { method: 'DELETE' });
      setSelectedWallet(null);
      await loadAll();
      setSuccess('Wallet deleted.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete wallet');
    }
  };

  // Auto-lookup account name once bank and 10-digit number are entered.
  useEffect(() => {
    if (!benModalOpen || !bForm.bank_code || bForm.account_number.length !== 10) {
      setResolveError('');
      return;
    }
    let cancelled = false;
    setResolvingBank(true);
    setResolveError('');
    apiRequest<{ account_name: string }>('/api/banks/resolve', {
      method: 'POST',
      body: JSON.stringify({ bank_code: bForm.bank_code, account_number: bForm.account_number }),
    })
      .then((res) => {
        if (!cancelled) {
          setBForm((f) => ({ ...f, account_name: res.account_name }));
        }
      })
      .catch((err) => {
        if (!cancelled) {
          setBForm((f) => ({ ...f, account_name: '' }));
          setResolveError(err instanceof Error ? err.message : 'Could not verify bank account');
        }
      })
      .finally(() => {
        if (!cancelled) setResolvingBank(false);
      });
    return () => {
      cancelled = true;
    };
  }, [benModalOpen, bForm.bank_code, bForm.account_number]);

  const handleSaveBeneficiary = async (goToRule: boolean) => {
    setError('');
    setSuccess('');
    const finalCategory = bForm.category === 'Other' ? bForm.customCategory.trim() : bForm.category;
    if (!finalCategory) {
      setError('Enter a custom category title.');
      return;
    }
    try {
      const res = await apiRequest<{ beneficiary: Beneficiary }>('/api/beneficiaries', {
        method: 'POST',
        body: JSON.stringify({
          name: bForm.name,
          category: finalCategory,
          bank_code: bForm.bank_code,
          bank_name: bForm.bank_name,
          account_number: bForm.account_number,
          account_name: bForm.account_name,
          narration: bForm.narration,
        }),
      });
      setBenModalOpen(false);
      setBForm({ name: '', category: 'Family', customCategory: '', bank_code: '', bank_name: '', account_number: '', account_name: '', narration: '' });
      await loadAll();
      if (goToRule) {
        navigate(`/split-rules?destType=beneficiary&destId=${res.beneficiary.id}`);
      } else {
        setSuccess(`Beneficiary "${res.beneficiary.name}" saved.`);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save beneficiary');
    }
  };

  const openEditBeneficiary = (b: Beneficiary) => {
    const isPreset = BENEFICIARY_CATEGORIES.includes(b.category) && b.category !== 'Other';
    setEditBForm({
      name: b.name,
      category: isPreset ? b.category : 'Other',
      customCategory: isPreset ? '' : b.category === 'Other' ? '' : b.category,
      narration: b.narration || '',
    });
    setEditingBeneficiary(true);
  };

  const handleUpdateBeneficiary = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedBeneficiary) return;
    setError('');
    setSuccess('');
    const finalCategory = editBForm.category === 'Other' ? editBForm.customCategory.trim() : editBForm.category;
    if (!finalCategory) {
      setError('Enter a custom category title.');
      return;
    }
    try {
      const res = await apiRequest<{ beneficiary: Beneficiary }>(`/api/beneficiaries/${selectedBeneficiary.id}`, {
        method: 'PUT',
        body: JSON.stringify({
          name: editBForm.name,
          category: finalCategory,
          narration: editBForm.narration,
        }),
      });
      setSelectedBeneficiary(res.beneficiary);
      setEditingBeneficiary(false);
      await loadAll();
      setSuccess('Beneficiary updated.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update beneficiary');
    }
  };

  const handleDeleteBeneficiary = async (id: string) => {
    setError('');
    try {
      await apiRequest(`/api/beneficiaries/${id}`, { method: 'DELETE' });
      setSelectedBeneficiary(null);
      await loadAll();
      setSuccess('Beneficiary removed (historical records preserved).');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not remove beneficiary');
    }
  };

  useEffect(() => {
    setWalletModalOpen(false);
    setSelectedWallet(null);
    setBenModalOpen(false);
    setSelectedBeneficiary(null);
  }, [tab]);

  // Open a wallet or beneficiary directly when linked via query params.
  useEffect(() => {
    const walletId = searchParams.get('walletId');
    if (walletId) {
      apiRequest<{ wallet: Wallet }>(`/api/wallets/${walletId}`)
        .then((res) => setSelectedWallet(res.wallet))
        .catch(() => {});
      setSearchParams({ tab: 'wallets' });
    }
  }, [searchParams, setSearchParams]);

  if (loading) {
    return (
      <AppLayout title={tab === 'wallets' ? 'Wallets' : 'Beneficiaries'}>
        <LoadingState message={`Loading ${tab === 'wallets' ? 'Wallets' : 'Beneficiaries'}...`} />
      </AppLayout>
    );
  }

  if (walletModalOpen) {
    return (
      <AppLayout title="Create New Wallet">
        <div className="space-y-4">
          {error && <AlertBanner variant="error" message={error} />}
          <SubPageView
            title="Create New Wallet"
            backLabel="Back to Wallets"
            onBack={() => setWalletModalOpen(false)}
          >
            <div className="space-y-4">
              <div>
                <label htmlFor="w-name" className="mb-1 block text-xs font-medium">Wallet Name *</label>
                <input
                  id="w-name"
                  required
                  placeholder="e.g. Emergency Buffer"
                  value={wForm.name}
                  onChange={(e) => setWForm({ ...wForm, name: e.target.value })}
                  className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm"
                />
              </div>
              <div>
                <label htmlFor="w-cat" className="mb-1 block text-xs font-medium">Category *</label>
                <select
                  id="w-cat"
                  value={wForm.category}
                  onChange={(e) => setWForm({ ...wForm, category: e.target.value })}
                  className="w-full rounded-xl border border-[#D0D5DD] bg-white px-3.5 py-2.5 text-sm"
                >
                  {WALLET_CATEGORIES.map((c) => <option key={c} value={c}>{c}</option>)}
                </select>
              </div>
              {wForm.category === 'Other' && (
                <div>
                  <label htmlFor="w-custom-cat" className="mb-1 block text-xs font-medium">Custom Category Title *</label>
                  <input
                    id="w-custom-cat"
                    required
                    maxLength={40}
                    placeholder="e.g. Car Maintenance"
                    value={wForm.customCategory}
                    onChange={(e) => setWForm({ ...wForm, customCategory: e.target.value })}
                    className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm"
                  />
                </div>
              )}
              <div>
                <label htmlFor="w-target" className="mb-1 block text-xs font-medium">Optional Target Amount (₦)</label>
                <input
                  id="w-target"
                  inputMode="decimal"
                  placeholder="e.g. 500,000.00"
                  value={wForm.target}
                  onChange={(e) => setWForm({ ...wForm, target: formatMoneyInput(e.target.value) })}
                  onBlur={(e) => setWForm({ ...wForm, target: finalizeMoneyInput(e.target.value) })}
                  className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm"
                />
                <p className="mt-1 text-[11px] text-[#727A90]">Informational progress tracking only — funds are never locked.</p>
              </div>
              <div>
                <label htmlFor="w-desc" className="mb-1 block text-xs font-medium">Description (optional)</label>
                <input
                  id="w-desc"
                  value={wForm.description}
                  onChange={(e) => setWForm({ ...wForm, description: e.target.value })}
                  className="w-full rounded-xl border border-[#D0D5DD] px-3.5 py-2.5 text-sm"
                />
              </div>
              <div className="flex flex-col gap-2 pt-2 sm:flex-row">
                <button
                  type="button"
                  onClick={() => void handleSaveWallet(false)}
                  className="flex-1 rounded-xl border border-[#D0D5DD] py-2.5 text-sm font-semibold text-[#171918]"
                >
                  Save Wallet
                </button>
                <button
                  type="button"
                  onClick={() => void handleSaveWallet(true)}
                  className="flex-1 rounded-xl bg-[#33A7F5] py-2.5 text-sm font-semibold text-white"
                >
                  Save & Create Split Rule
                </button>
              </div>
            </div>
          </SubPageView>
        </div>
      </AppLayout>
    );
  }

  if (selectedWallet) {
    return (
      <AppLayout title={selectedWallet.name}>
        <div className="space-y-4">
          {error && <AlertBanner variant="error" message={error} />}
          {success && <AlertBanner variant="success" message={success} />}
          <SubPageView
            title={`${selectedWallet.name} · ${selectedWallet.category}`}
            backLabel="Back to Wallets"
            onBack={() => {
              setSelectedWallet(null);
              setEditingWallet(false);
              setMoveAmount('');
              setConfirmMoveKobo(null);
            }}
          >
            <div className="space-y-4">
              <div className="rounded-xl bg-[#FAF9F6] p-4 text-sm">
                <div className="flex justify-between">
                  <span className="text-[#555653]">Available Balance</span>
                  <strong className="text-lg">{formatNaira(selectedWallet.balance_kobo)}</strong>
                </div>
                {selectedWallet.target_amount_kobo && (
                  <div className="mt-3">
                    <div className="flex justify-between text-xs text-[#727A90]">
                      <span>Target: {formatNaira(selectedWallet.target_amount_kobo)}</span>
                      <span>{selectedWallet.progress_percent ?? 0}%</span>
                    </div>
                    <div className="mt-1.5 h-2 overflow-hidden rounded-full bg-[#E4E4E4]">
                      <div
                        className="h-full rounded-full bg-[#33A7F5]"
                        style={{ width: `${Math.min(selectedWallet.progress_percent ?? 0, 100)}%` }}
                      />
                    </div>
                  </div>
                )}
                <div className="mt-3 flex justify-between text-xs text-[#727A90]">
                  <span>Total Allocated</span>
                  <span>{formatNaira(selectedWallet.total_allocated_kobo)}</span>
                </div>
                <div className="mt-1 flex justify-between text-xs text-[#727A90]">
                  <span>Total Moved to Salary Account</span>
                  <span>{formatNaira(selectedWallet.total_moved_back_kobo)}</span>
                </div>
              </div>

              <div className="rounded-xl border border-[#E4E4E4] p-4 text-sm">
                <p className="font-semibold text-[#171918]">Linked Split Rule</p>
                {selectedWallet.linked_rule ? (
                  <div className="mt-2 flex items-center justify-between">
                    <div>
                      <p className="font-medium">{selectedWallet.linked_rule.name}</p>
                      <p className="text-xs text-[#727A90]">
                        Priority {selectedWallet.linked_rule.priority} ·{' '}
                        {selectedWallet.linked_rule.rule_type === 'fixed'
                          ? formatNaira(selectedWallet.linked_rule.fixed_amount_kobo)
                          : formatBps(selectedWallet.linked_rule.percentage_bps)}
                      </p>
                    </div>
                    <button
                      type="button"
                      onClick={() => navigate(`/split-rules?editRuleId=${selectedWallet.linked_rule?.id}`)}
                      className="rounded-lg bg-[#EAF6FF] px-3 py-1.5 text-xs font-semibold text-[#17415D]"
                    >
                      Reconfigure Rule
                    </button>
                  </div>
                ) : (
                  <div className="mt-2 flex items-center justify-between">
                    <span className="text-xs text-[#727A90]">No split rule linked yet.</span>
                    <button
                      type="button"
                      onClick={() => navigate(`/split-rules?destType=wallet&destId=${selectedWallet.id}`)}
                      className="rounded-lg bg-[#33A7F5] px-3 py-1.5 text-xs font-semibold text-white"
                    >
                      Create Split Rule
                    </button>
                  </div>
                )}
              </div>

              <div className="rounded-xl border border-[#E4E4E4] p-4 text-sm">
                <div className="flex items-center justify-between">
                  <p className="font-semibold text-[#171918]">Wallet Details & Target</p>
                  <button
                    type="button"
                    onClick={() => (editingWallet ? setEditingWallet(false) : openEditWallet(selectedWallet))}
                    className="inline-flex items-center gap-1 rounded-lg border border-[#E4E4E4] px-2.5 py-1 text-xs font-semibold text-[#555653] hover:bg-[#FAF9F6]"
                  >
                    <Pencil className="h-3 w-3" /> {editingWallet ? 'Cancel' : 'Edit'}
                  </button>
                </div>
                {editingWallet ? (
                  <form onSubmit={(e) => void handleUpdateWallet(e)} className="mt-3 space-y-3">
                    <div className="grid grid-cols-2 gap-3">
                      <div>
                        <label htmlFor="ew-name" className="mb-1 block text-xs font-medium">Wallet Name *</label>
                        <input
                          id="ew-name"
                          required
                          value={editWForm.name}
                          onChange={(e) => setEditWForm({ ...editWForm, name: e.target.value })}
                          className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
                        />
                      </div>
                      <div>
                        <label htmlFor="ew-cat" className="mb-1 block text-xs font-medium">Category *</label>
                        <select
                          id="ew-cat"
                          value={editWForm.category}
                          onChange={(e) => setEditWForm({ ...editWForm, category: e.target.value })}
                          className="w-full rounded-xl border border-[#D0D5DD] bg-white px-3 py-2 text-sm"
                        >
                          {WALLET_CATEGORIES.map((c) => <option key={c} value={c}>{c}</option>)}
                        </select>
                      </div>
                    </div>
                    {editWForm.category === 'Other' && (
                      <div>
                        <label htmlFor="ew-custom-cat" className="mb-1 block text-xs font-medium">Custom Category Title *</label>
                        <input
                          id="ew-custom-cat"
                          required
                          maxLength={40}
                          placeholder="e.g. Car Maintenance"
                          value={editWForm.customCategory}
                          onChange={(e) => setEditWForm({ ...editWForm, customCategory: e.target.value })}
                          className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
                        />
                      </div>
                    )}
                    <div>
                      <label htmlFor="ew-target" className="mb-1 block text-xs font-medium">Target Amount (₦, leave blank to remove)</label>
                      <input
                        id="ew-target"
                        inputMode="decimal"
                        placeholder="e.g. 500,000.00"
                        value={editWForm.target}
                        onChange={(e) => setEditWForm({ ...editWForm, target: formatMoneyInput(e.target.value) })}
                        onBlur={(e) => setEditWForm({ ...editWForm, target: finalizeMoneyInput(e.target.value) })}
                        className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
                      />
                    </div>
                    <div className="flex flex-wrap gap-2">
                      <button type="submit" className="rounded-xl bg-[#33A7F5] px-4 py-2 text-xs font-semibold text-white">
                        Save Changes
                      </button>
                      {selectedWallet.target_amount_kobo && (
                        <button
                          type="button"
                          onClick={(e) => void handleUpdateWallet(e, true)}
                          className="rounded-xl border border-[#D0D5DD] px-3.5 py-2 text-xs font-semibold text-[#555653]"
                        >
                          Remove Target
                        </button>
                      )}
                    </div>
                  </form>
                ) : (
                  <p className="mt-1.5 text-xs text-[#727A90]">
                    {selectedWallet.target_amount_kobo
                      ? `Target: ${formatNaira(selectedWallet.target_amount_kobo)} (informational only — funds are never locked)`
                      : 'No savings target set.'}
                  </p>
                )}
              </div>

              {selectedWallet.balance_kobo > 0 && (
                <div className="rounded-xl border border-[#E4E4E4] p-4">
                  {confirmMoveKobo ? (
                    <div className="space-y-3 text-xs">
                      <p className="text-sm font-semibold text-[#171918]">Confirm Move to Salary Account</p>
                      <div className="space-y-1.5 rounded-xl bg-[#FAF9F6] p-3">
                        <div className="flex justify-between"><span className="text-[#727A90]">Source Wallet</span><strong>{selectedWallet.name}</strong></div>
                        <div className="flex justify-between"><span className="text-[#727A90]">Destination</span><strong>Dedicated Salary Account</strong></div>
                        <div className="flex justify-between"><span className="text-[#727A90]">Amount</span><strong>{formatNaira(confirmMoveKobo)}</strong></div>
                        <div className="flex justify-between"><span className="text-[#727A90]">Fee</span><strong>₦0.00</strong></div>
                      </div>
                      <div className="flex gap-2">
                        <button
                          type="button"
                          onClick={() => setConfirmMoveKobo(null)}
                          className="rounded-xl border border-[#D0D5DD] px-4 py-2 font-semibold"
                        >
                          Back
                        </button>
                        <button
                          type="button"
                          disabled={movingFunds}
                          onClick={() => void handleConfirmMove()}
                          className="flex-1 rounded-xl bg-[#33A7F5] py-2 font-semibold text-white disabled:opacity-60"
                        >
                          {movingFunds ? 'Moving...' : 'Confirm Move'}
                        </button>
                      </div>
                    </div>
                  ) : (
                    <form onSubmit={handleRequestMove} className="space-y-2">
                      <label htmlFor="move-amt" className="flex items-center gap-1.5 text-xs font-semibold text-[#171918]">
                        <ArrowRightLeft className="h-3.5 w-3.5 text-[#33A7F5]" /> Move to Salary Account (₦)
                      </label>
                      <div className="flex gap-2">
                        <input
                          id="move-amt"
                          inputMode="decimal"
                          placeholder="e.g. 50,000.00"
                          value={moveAmount}
                          onChange={(e) => setMoveAmount(formatMoneyInput(e.target.value))}
                          onBlur={(e) => setMoveAmount(finalizeMoneyInput(e.target.value))}
                          className="flex-1 rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
                        />
                        <button type="submit" className="rounded-xl bg-[#171918] px-4 py-2 text-xs font-semibold text-white">
                          Review Move
                        </button>
                      </div>
                    </form>
                  )}
                </div>
              )}

              <button
                type="button"
                onClick={() => void handleDeleteWallet(selectedWallet.id)}
                className="inline-flex items-center gap-1.5 text-xs font-semibold text-[#C65948] hover:underline"
              >
                <Trash2 className="h-3.5 w-3.5" /> Delete Wallet (only allowed when balance is ₦0.00)
              </button>
            </div>
          </SubPageView>
        </div>
      </AppLayout>
    );
  }

  if (benModalOpen) {
    return (
      <AppLayout title="Add Beneficiary">
        <div className="space-y-4">
          {error && <AlertBanner variant="error" message={error} />}
          <SubPageView
            title="Add Beneficiary"
            backLabel="Back to Beneficiaries"
            onBack={() => setBenModalOpen(false)}
          >
            <div className="space-y-4">
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label htmlFor="b-name" className="mb-1 block text-xs font-medium">Beneficiary Name *</label>
                  <input
                    id="b-name"
                    required
                    placeholder="e.g. Mother"
                    value={bForm.name}
                    onChange={(e) => setBForm({ ...bForm, name: e.target.value })}
                    className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label htmlFor="b-cat" className="mb-1 block text-xs font-medium">Category *</label>
                  <select
                    id="b-cat"
                    value={bForm.category}
                    onChange={(e) => setBForm({ ...bForm, category: e.target.value })}
                    className="w-full rounded-xl border border-[#D0D5DD] bg-white px-3 py-2 text-sm"
                  >
                    {BENEFICIARY_CATEGORIES.map((c) => <option key={c} value={c}>{c}</option>)}
                  </select>
                </div>
              </div>
              {bForm.category === 'Other' && (
                <div>
                  <label htmlFor="b-custom-cat" className="mb-1 block text-xs font-medium">Custom Category Title *</label>
                  <input
                    id="b-custom-cat"
                    required
                    maxLength={40}
                    placeholder="e.g. Personal Savings, Charity, Landlord"
                    value={bForm.customCategory}
                    onChange={(e) => setBForm({ ...bForm, customCategory: e.target.value })}
                    className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
                  />
                </div>
              )}
              <div>
                <label htmlFor="b-bank" className="mb-1 block text-xs font-medium">Bank *</label>
                <select
                  id="b-bank"
                  value={bForm.bank_code}
                  onChange={(e) => {
                    const chosen = banks.find((b) => b.code === e.target.value);
                    setBForm({ ...bForm, bank_code: e.target.value, bank_name: chosen?.name || '', account_name: '' });
                  }}
                  className="w-full rounded-xl border border-[#D0D5DD] bg-white px-3 py-2 text-sm"
                >
                  <option value="">Select Nigerian bank...</option>
                  {banks.map((b) => (
                    <option key={`${b.code}-${b.name}`} value={b.code}>{b.name}</option>
                  ))}
                </select>
              </div>
              <div>
                <label htmlFor="b-acct" className="mb-1 block text-xs font-medium">10-digit Account Number *</label>
                <input
                  id="b-acct"
                  maxLength={10}
                  placeholder="Enter 10-digit account number"
                  value={bForm.account_number}
                  onChange={(e) => setBForm({ ...bForm, account_number: e.target.value.replace(/\D/g, ''), account_name: '' })}
                  className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2 font-mono text-sm"
                />
                {resolvingBank && (
                  <p className="mt-1.5 text-xs text-[#727A90]">Looking up account name...</p>
                )}
              </div>
              {resolveError && <AlertBanner variant="error" message={resolveError} />}
              {bForm.account_name && (
                <AlertBanner variant="success" title="Account Name" message={bForm.account_name} />
              )}
              <div>
                <label htmlFor="b-narr" className="mb-1 block text-xs font-medium">Default Narration (optional)</label>
                <input
                  id="b-narr"
                  value={bForm.narration}
                  onChange={(e) => setBForm({ ...bForm, narration: e.target.value })}
                  className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
                />
              </div>
              <div className="flex flex-col gap-2 pt-2 sm:flex-row">
                <button
                  type="button"
                  disabled={
                    resolvingBank ||
                    !bForm.account_name ||
                    !bForm.name.trim() ||
                    (bForm.category === 'Other' && !bForm.customCategory.trim())
                  }
                  onClick={() => void handleSaveBeneficiary(false)}
                  className="flex-1 rounded-xl border border-[#D0D5DD] py-2.5 text-sm font-semibold text-[#171918] disabled:opacity-50"
                >
                  Save Beneficiary
                </button>
                <button
                  type="button"
                  disabled={
                    resolvingBank ||
                    !bForm.account_name ||
                    !bForm.name.trim() ||
                    (bForm.category === 'Other' && !bForm.customCategory.trim())
                  }
                  onClick={() => void handleSaveBeneficiary(true)}
                  className="flex-1 rounded-xl bg-[#33A7F5] py-2.5 text-sm font-semibold text-white disabled:opacity-50"
                >
                  Save & Create Split Rule
                </button>
              </div>
            </div>
          </SubPageView>
        </div>
      </AppLayout>
    );
  }

  if (selectedBeneficiary) {
    return (
      <AppLayout title={selectedBeneficiary.name}>
        <div className="space-y-4">
          {error && <AlertBanner variant="error" message={error} />}
          {success && <AlertBanner variant="success" message={success} />}
          <SubPageView
            title={selectedBeneficiary.name}
            backLabel="Back to Beneficiaries"
            onBack={() => {
              setSelectedBeneficiary(null);
              setEditingBeneficiary(false);
            }}
          >
            <div className="space-y-4 text-sm">
              <div className="rounded-xl bg-[#FAF9F6] p-4 space-y-1.5">
                <p><strong>Bank:</strong> {selectedBeneficiary.bank_name}</p>
                <p><strong>Account Number:</strong> {selectedBeneficiary.account_number_masked}</p>
                <p><strong>Account Name:</strong> {selectedBeneficiary.account_name}</p>
                <p><strong>Category:</strong> {selectedBeneficiary.category}</p>
                {selectedBeneficiary.narration && <p><strong>Narration:</strong> {selectedBeneficiary.narration}</p>}
              </div>

              <div className="rounded-xl border border-[#E4E4E4] p-4">
                <div className="flex items-center justify-between">
                  <p className="font-semibold text-[#171918]">Beneficiary Details</p>
                  <button
                    type="button"
                    onClick={() => (editingBeneficiary ? setEditingBeneficiary(false) : openEditBeneficiary(selectedBeneficiary))}
                    className="inline-flex items-center gap-1 rounded-lg border border-[#E4E4E4] px-2.5 py-1 text-xs font-semibold text-[#555653] hover:bg-[#FAF9F6]"
                  >
                    <Pencil className="h-3 w-3" /> {editingBeneficiary ? 'Cancel' : 'Edit'}
                  </button>
                </div>
                {editingBeneficiary ? (
                  <form onSubmit={(e) => void handleUpdateBeneficiary(e)} className="mt-3 space-y-3">
                    <div className="grid grid-cols-2 gap-3">
                      <div>
                        <label htmlFor="eb-name" className="mb-1 block text-xs font-medium">Beneficiary Name *</label>
                        <input
                          id="eb-name"
                          required
                          value={editBForm.name}
                          onChange={(e) => setEditBForm({ ...editBForm, name: e.target.value })}
                          className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
                        />
                      </div>
                      <div>
                        <label htmlFor="eb-cat" className="mb-1 block text-xs font-medium">Category *</label>
                        <select
                          id="eb-cat"
                          value={editBForm.category}
                          onChange={(e) => setEditBForm({ ...editBForm, category: e.target.value })}
                          className="w-full rounded-xl border border-[#D0D5DD] bg-white px-3 py-2 text-sm"
                        >
                          {BENEFICIARY_CATEGORIES.map((c) => <option key={c} value={c}>{c}</option>)}
                        </select>
                      </div>
                    </div>
                    {editBForm.category === 'Other' && (
                      <div>
                        <label htmlFor="eb-custom-cat" className="mb-1 block text-xs font-medium">Custom Category Title *</label>
                        <input
                          id="eb-custom-cat"
                          required
                          maxLength={40}
                          placeholder="e.g. Charity, Landlord"
                          value={editBForm.customCategory}
                          onChange={(e) => setEditBForm({ ...editBForm, customCategory: e.target.value })}
                          className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
                        />
                      </div>
                    )}
                    <div>
                      <label htmlFor="eb-narr" className="mb-1 block text-xs font-medium">Default Narration (optional)</label>
                      <input
                        id="eb-narr"
                        value={editBForm.narration}
                        onChange={(e) => setEditBForm({ ...editBForm, narration: e.target.value })}
                        className="w-full rounded-xl border border-[#D0D5DD] px-3 py-2 text-sm"
                      />
                    </div>
                    <button type="submit" className="rounded-xl bg-[#33A7F5] px-4 py-2 text-xs font-semibold text-white">
                      Save Changes
                    </button>
                  </form>
                ) : (
                  <p className="mt-1.5 text-xs text-[#727A90]">
                    Update nickname, category, or default transfer narration anytime.
                  </p>
                )}
              </div>

              <div className="rounded-xl border border-[#E4E4E4] p-4">
                <p className="font-semibold text-[#171918]">Linked Split Rule</p>
                {selectedBeneficiary.linked_rule ? (
                  <div className="mt-2 flex items-center justify-between">
                    <div>
                      <p className="font-medium">{selectedBeneficiary.linked_rule.name}</p>
                      <p className="text-xs text-[#727A90]">
                        Priority {selectedBeneficiary.linked_rule.priority} ·{' '}
                        {selectedBeneficiary.linked_rule.rule_type === 'fixed'
                          ? formatNaira(selectedBeneficiary.linked_rule.fixed_amount_kobo)
                          : formatBps(selectedBeneficiary.linked_rule.percentage_bps)}
                      </p>
                    </div>
                    <button
                      type="button"
                      onClick={() => navigate(`/split-rules?editRuleId=${selectedBeneficiary.linked_rule?.id}`)}
                      className="rounded-lg bg-[#EAF6FF] px-3 py-1.5 text-xs font-semibold text-[#17415D]"
                    >
                      Reconfigure Rule
                    </button>
                  </div>
                ) : (
                  <div className="mt-2 flex items-center justify-between">
                    <span className="text-xs text-[#727A90]">No split rule linked yet.</span>
                    <button
                      type="button"
                      onClick={() => navigate(`/split-rules?destType=beneficiary&destId=${selectedBeneficiary.id}`)}
                      className="rounded-lg bg-[#33A7F5] px-3 py-1.5 text-xs font-semibold text-white"
                    >
                      Create Split Rule
                    </button>
                  </div>
                )}
              </div>

              <button
                type="button"
                onClick={() => void handleDeleteBeneficiary(selectedBeneficiary.id)}
                className="inline-flex items-center gap-1.5 text-xs font-semibold text-[#C65948] hover:underline"
              >
                <Trash2 className="h-3.5 w-3.5" /> Remove Beneficiary
              </button>
            </div>
          </SubPageView>
        </div>
      </AppLayout>
    );
  }

  return (
    <AppLayout title="Destinations">
      <div className="space-y-6">
        {error && <AlertBanner variant="error" message={error} />}
        {success && <AlertBanner variant="success" message={success} />}

        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="inline-flex rounded-xl border border-[#E4E4E4] bg-white p-1">
            <button
              type="button"
              onClick={() => setTab('wallets')}
              className={`rounded-lg px-4 py-2 text-sm font-medium transition ${
                tab === 'wallets' ? 'bg-[#EAF6FF] text-[#17415D] font-semibold' : 'text-[#555653]'
              }`}
            >
              Wallet ({wallets.length})
            </button>
            <button
              type="button"
              onClick={() => setTab('beneficiaries')}
              className={`rounded-lg px-4 py-2 text-sm font-medium transition ${
                tab === 'beneficiaries' ? 'bg-[#EAF6FF] text-[#17415D] font-semibold' : 'text-[#555653]'
              }`}
            >
              Beneficiary ({beneficiaries.length})
            </button>
          </div>

          <button
            type="button"
            onClick={() => (tab === 'wallets' ? setWalletModalOpen(true) : setBenModalOpen(true))}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[#33A7F5] px-4 py-2.5 text-sm font-semibold text-white hover:bg-[#2393df]"
          >
            <Plus className="h-4 w-4" /> {tab === 'wallets' ? 'Create Wallet' : 'Add Beneficiary'}
          </button>
        </div>

        {tab === 'wallets' ? (
          wallets.length === 0 ? (
            <EmptyState
              title="No Wallets created yet"
              description="Create a purpose wallet (Savings, Emergency, Rent, Bills) and optionally set a target amount."
              icon={<WalletIcon className="h-5 w-5" />}
            />
          ) : (
            <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
              {wallets.map((w) => (
                <Card
                  key={w.id}
                  onClick={async () => {
                    const res = await apiRequest<{ wallet: Wallet }>(`/api/wallets/${w.id}`);
                    setSelectedWallet(res.wallet);
                  }}
                  className="flex flex-col justify-between"
                >
                  <div>
                    <div className="flex items-center justify-between">
                      <span className="rounded-full bg-[#FAF9F6] px-2.5 py-0.5 text-xs font-medium text-[#555653]">
                        {w.category}
                      </span>
                      {w.linked_rule && <StatusBadge status={w.linked_rule.status} />}
                    </div>
                    <h3 className="mt-3 text-lg font-bold text-[#171918]">{w.name}</h3>
                    <p className="mt-1 text-2xl font-bold text-[#171918]">{formatNaira(w.balance_kobo)}</p>
                    {w.target_amount_kobo ? (
                      <div className="mt-3">
                        <div className="flex justify-between text-xs text-[#727A90]">
                          <span>Target: {formatNaira(w.target_amount_kobo)}</span>
                          <span>{w.progress_percent ?? 0}%</span>
                        </div>
                        <div className="mt-1.5 h-2 overflow-hidden rounded-full bg-[#E4E4E4]">
                          <div
                            className="h-full rounded-full bg-[#33A7F5]"
                            style={{ width: `${Math.min(w.progress_percent ?? 0, 100)}%` }}
                          />
                        </div>
                      </div>
                    ) : (
                      <p className="mt-2 text-xs text-[#727A90]">No savings target set</p>
                    )}
                  </div>

                  <div className="mt-5 flex items-center justify-between border-t border-[#F1F1F1] pt-3 text-xs">
                    <span className="text-[#727A90]">Created {formatDate(w.created_at)}</span>
                    <span className="font-semibold text-[#33A7F5]">View wallet →</span>
                  </div>
                </Card>
              ))}
            </div>
          )
        ) : beneficiaries.length === 0 ? (
          <EmptyState
            title="No Beneficiaries saved yet"
            description="Save external recipients (family, rent, utilities) with verified bank accounts to automate payouts."
            icon={<Users className="h-5 w-5" />}
          />
        ) : (
          <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
            {beneficiaries.map((b) => (
              <Card key={b.id} onClick={() => setSelectedBeneficiary(b)} className="flex flex-col justify-between">
                <div>
                  <div className="flex items-center justify-between">
                    <span className="rounded-full bg-[#FAF9F6] px-2.5 py-0.5 text-xs font-medium text-[#555653]">
                      {b.category}
                    </span>
                    {b.linked_rule && <StatusBadge status={b.linked_rule.status} />}
                  </div>
                  <h3 className="mt-3 text-lg font-bold text-[#171918]">{b.name}</h3>
                  <p className="mt-1 flex items-center gap-1.5 text-sm text-[#555653]">
                    <Building2 className="h-4 w-4" /> {b.bank_name}
                  </p>
                  <p className="mt-1 font-mono text-xs text-[#727A90]">
                    {b.account_number_masked} · {b.account_name}
                  </p>
                </div>
                <div className="mt-5 flex items-center justify-between border-t border-[#F1F1F1] pt-3 text-xs">
                  <span className="text-[#727A90]">Added {formatDate(b.created_at)}</span>
                  <span className="font-semibold text-[#33A7F5]">View details →</span>
                </div>
              </Card>
            ))}
          </div>
        )}
      </div>
    </AppLayout>
  );
}
