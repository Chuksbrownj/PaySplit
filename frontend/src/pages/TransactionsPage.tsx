import { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { ArrowLeftRight, Download, FileSpreadsheet, FileText, RefreshCw, RotateCcw } from 'lucide-react';
import { AppLayout } from '../components/Layout';
import { AlertBanner, Card, EmptyState, LoadingState, StatusBadge, SubPageView } from '../components/UI';
import { apiRequest, downloadProtectedFile } from '../lib/api';
import { formatCategoryLabel, formatDateTime, formatSignedNaira, isCreditTransaction } from '../lib/format';
import type { TransactionView } from '../types/api';

export function TransactionsPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const [transactions, setTransactions] = useState<TransactionView[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [search, setSearch] = useState('');
  const [category, setCategory] = useState(() => searchParams.get('category') || 'all');
  const [status, setStatus] = useState('all');
  const [fromDate, setFromDate] = useState('');
  const [toDate, setToDate] = useState('');

  const [selectedTx, setSelectedTx] = useState<TransactionView | null>(null);
  const [downloading, setDownloading] = useState(false);

  const loadTransactions = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const qs = new URLSearchParams();
      if (category !== 'all') qs.set('category', category);
      if (status !== 'all') qs.set('status', status);
      if (search.trim()) qs.set('q', search.trim());
      if (fromDate) qs.set('from', fromDate);
      if (toDate) qs.set('to', toDate);

      const res = await apiRequest<{ transactions: TransactionView[]; total: number }>(
        `/api/transactions?${qs.toString()}`,
      );
      setTransactions(res.transactions || []);
      setTotal(res.total || 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load transactions');
    } finally {
      setLoading(false);
    }
  }, [category, status, search, fromDate, toDate]);

  useEffect(() => {
    void loadTransactions();
  }, [loadTransactions]);

  // Open a transaction directly when linked from the dashboard.
  useEffect(() => {
    const txId = searchParams.get('txId');
    if (txId) {
      apiRequest<{ transaction: TransactionView }>(`/api/transactions/${txId}`)
        .then((res) => setSelectedTx(res.transaction))
        .catch(() => {});
      setSearchParams({});
    }
  }, [searchParams, setSearchParams]);

  const handleStatement = async (kind: 'csv' | 'pdf') => {
    setDownloading(true);
    setError('');
    try {
      const qs = new URLSearchParams();
      if (fromDate) qs.set('from', fromDate);
      if (toDate) qs.set('to', toDate);
      await downloadProtectedFile(`/api/statements/${kind}?${qs.toString()}`, `paysplit-statement.${kind}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not download statement');
    } finally {
      setDownloading(false);
    }
  };

  const handleReceipt = async (tx: TransactionView) => {
    setDownloading(true);
    setError('');
    try {
      await downloadProtectedFile(`/api/transactions/${tx.id}/receipt`, `paysplit-receipt-${tx.reference}.pdf`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not download receipt');
    } finally {
      setDownloading(false);
    }
  };

  const handleTransferAction = async (transferId: string, action: 'reconcile' | 'retry') => {
    setError('');
    try {
      await apiRequest(`/api/transfers/${transferId}/${action}`, { method: 'POST' });
      await loadTransactions();
      if (selectedTx) {
        const res = await apiRequest<{ transaction: TransactionView }>(`/api/transactions/${selectedTx.id}`);
        setSelectedTx(res.transaction);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Action failed');
    }
  };

  if (selectedTx) {
    return (
      <AppLayout title="Transaction Detail & Receipt">
        <div className="space-y-4">
          {error && <AlertBanner variant="error" message={error} />}
          <SubPageView
            title="Transaction Detail & Receipt"
            backLabel="Back to Transactions"
            onBack={() => setSelectedTx(null)}
          >
            <div className="space-y-4 text-sm">
              <div className="rounded-xl bg-[#FAF9F6] p-4 text-center">
                <p className="text-xs text-[#727A90]">{formatCategoryLabel(selectedTx.category)}</p>
                <p className={`mt-1 text-2xl font-bold ${isCreditTransaction(selectedTx.category) ? 'text-[#0F9523]' : 'text-[#C65948]'}`}>
                  {formatSignedNaira(selectedTx.amount_kobo, selectedTx.category)}
                </p>
                <div className="mt-2 flex justify-center">
                  <StatusBadge status={selectedTx.status} />
                </div>
              </div>

              <div className="space-y-2 rounded-xl border border-[#E4E4E4] p-4 text-xs">
                <div className="flex justify-between"><span className="text-[#727A90]">Reference</span><span className="font-mono">{selectedTx.reference}</span></div>
                <div className="flex justify-between"><span className="text-[#727A90]">Source</span><span>{selectedTx.source_label}</span></div>
                <div className="flex justify-between"><span className="text-[#727A90]">Destination</span><span>{selectedTx.destination_label}</span></div>
                <div className="flex justify-between"><span className="text-[#727A90]">Date</span><span>{formatDateTime(selectedTx.created_at)}</span></div>
                {selectedTx.provider_reference && (
                  <div className="flex justify-between"><span className="text-[#727A90]">Provider Ref</span><span className="font-mono">{selectedTx.provider_reference}</span></div>
                )}
                {selectedTx.failure_reason && (
                  <div className="pt-2 text-[#C65948]"><strong>Reason:</strong> {selectedTx.failure_reason}</div>
                )}
              </div>

              <div className="flex flex-wrap gap-2">
                {selectedTx.status === 'success' && (
                  <button
                    type="button"
                    disabled={downloading}
                    onClick={() => void handleReceipt(selectedTx)}
                    className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl bg-[#33A7F5] py-2.5 text-xs font-semibold text-white"
                  >
                    <Download className="h-4 w-4" /> Download PDF Receipt
                  </button>
                )}
                {selectedTx.category !== 'REVERSAL' && selectedTx.transfer_id && (selectedTx.status === 'pending' || selectedTx.status === 'failed') && (
                  <>
                    <button
                      type="button"
                      onClick={() => void handleTransferAction(selectedTx.transfer_id!, 'reconcile')}
                      className="inline-flex items-center gap-1 rounded-xl border border-[#D0D5DD] px-4 py-2.5 text-xs font-semibold"
                    >
                      <RefreshCw className="h-3.5 w-3.5" /> Reconcile
                    </button>
                    {selectedTx.status === 'failed' && (
                      <button
                        type="button"
                        onClick={() => void handleTransferAction(selectedTx.transfer_id!, 'retry')}
                        className="inline-flex items-center gap-1 rounded-xl bg-[#171918] px-4 py-2.5 text-xs font-semibold text-white"
                      >
                        <RotateCcw className="h-3.5 w-3.5" /> Safe Retry
                      </button>
                    )}
                  </>
                )}
              </div>
            </div>
          </SubPageView>
        </div>
      </AppLayout>
    );
  }

  return (
    <AppLayout title="Transactions & Statements">
      <div className="space-y-6">
        {error && <AlertBanner variant="error" message={error} />}

        <Card>
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="flex flex-wrap items-center gap-2.5">
              <input
                aria-label="Search reference or description"
                placeholder="Search reference or destination..."
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                className="rounded-xl border border-[#D0D5DD] px-3.5 py-2 text-xs focus:border-[#33A7F5] focus:outline-none"
              />
              <select
                aria-label="Filter by transaction type"
                value={category}
                onChange={(e) => setCategory(e.target.value)}
                className="rounded-xl border border-[#D0D5DD] bg-white px-3 py-2 text-xs"
              >
                <option value="all">All Types</option>
                <option value="SALARY_PAYIN">Salary Received</option>
                <option value="WALLET_SPLIT">Wallet Allocation</option>
                <option value="BENEFICIARY_PAYOUT">Beneficiary Transfer</option>
                <option value="WALLET_TO_SALARY">Wallet to Salary</option>
                <option value="REVERSAL">Reversal</option>
              </select>
              <select
                aria-label="Filter by status"
                value={status}
                onChange={(e) => setStatus(e.target.value)}
                className="rounded-xl border border-[#D0D5DD] bg-white px-3 py-2 text-xs"
              >
                <option value="all">All Statuses</option>
                <option value="success">Success</option>
                <option value="pending">Pending</option>
                <option value="failed">Failed</option>
                <option value="reversed">Reversed</option>
              </select>
              <input
                type="date"
                aria-label="From date"
                value={fromDate}
                onChange={(e) => setFromDate(e.target.value)}
                className="rounded-xl border border-[#D0D5DD] px-2.5 py-2 text-xs"
              />
              <input
                type="date"
                aria-label="To date"
                value={toDate}
                onChange={(e) => setToDate(e.target.value)}
                className="rounded-xl border border-[#D0D5DD] px-2.5 py-2 text-xs"
              />
            </div>

            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={downloading}
                onClick={() => void handleStatement('csv')}
                className="inline-flex items-center gap-1.5 rounded-xl border border-[#E4E4E4] bg-white px-3.5 py-2 text-xs font-semibold hover:bg-[#FAF9F6]"
              >
                <FileSpreadsheet className="h-3.5 w-3.5 text-[#0F9523]" /> Export CSV
              </button>
              <button
                type="button"
                disabled={downloading}
                onClick={() => void handleStatement('pdf')}
                className="inline-flex items-center gap-1.5 rounded-xl bg-[#171918] px-3.5 py-2 text-xs font-semibold text-white hover:bg-black"
              >
                <FileText className="h-3.5 w-3.5" /> Export PDF
              </button>
            </div>
          </div>
        </Card>

        <Card>
          {loading ? (
            <LoadingState message="Loading ledger transactions..." />
          ) : transactions.length === 0 ? (
            <EmptyState
              title="No transactions available"
              description="Once salary is received or allocated across your Wallets and Beneficiaries, every movement will appear here."
              icon={<ArrowLeftRight className="h-5 w-5" />}
            />
          ) : (
            <>
              <div className="hidden overflow-x-auto md:block">
                <table className="w-full text-left text-sm">
                  <thead>
                    <tr className="border-b border-[#E4E4E4] text-xs text-[#727A90]">
                      <th className="py-2.5 pr-4">Reference</th>
                      <th className="py-2.5 pr-4">Type</th>
                      <th className="py-2.5 pr-4">Source → Destination</th>
                      <th className="py-2.5 pr-4">Date</th>
                      <th className="py-2.5 pr-4">Status</th>
                      <th className="py-2.5 pr-4 text-right">Amount</th>
                      <th className="py-2.5 text-right">Action</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#F1F1F1]">
                    {transactions.map((tx) => (
                      <tr
                        key={tx.id}
                        onClick={() => setSelectedTx(tx)}
                        className="cursor-pointer transition hover:bg-[#FAF9F6]"
                      >
                        <td className="py-3 pr-4 font-mono text-xs text-[#555653]">{tx.reference}</td>
                        <td className="py-3 pr-4 text-xs font-medium">{formatCategoryLabel(tx.category)}</td>
                        <td className="py-3 pr-4">
                          <p className="font-medium text-[#171918]">{tx.destination_label}</p>
                          <p className="text-xs text-[#727A90]">From {tx.source_label}</p>
                        </td>
                        <td className="py-3 pr-4 text-xs text-[#727A90]">{formatDateTime(tx.created_at)}</td>
                        <td className="py-3 pr-4">
                          <StatusBadge status={tx.status} />
                        </td>
                        <td className={`py-3 pr-4 text-right font-semibold whitespace-nowrap ${isCreditTransaction(tx.category) ? 'text-[#0F9523]' : 'text-[#C65948]'}`}>
                          {formatSignedNaira(tx.amount_kobo, tx.category)}
                        </td>
                        <td className="py-3 text-right">
                          <span className="text-xs font-semibold text-[#33A7F5]">View →</span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              <div className="space-y-3 md:hidden">
                {transactions.map((tx) => (
                  <button
                    key={tx.id}
                    type="button"
                    onClick={() => setSelectedTx(tx)}
                    className="w-full rounded-xl border border-[#E4E4E4] p-3.5 text-left"
                  >
                    <div className="flex items-center justify-between">
                      <span className="text-sm font-semibold">{tx.destination_label}</span>
                      <span className={`font-bold ${isCreditTransaction(tx.category) ? 'text-[#0F9523]' : 'text-[#C65948]'}`}>
                        {formatSignedNaira(tx.amount_kobo, tx.category)}
                      </span>
                    </div>
                    <div className="mt-1 flex items-center justify-between text-xs text-[#727A90]">
                      <span>{formatCategoryLabel(tx.category)}</span>
                      <StatusBadge status={tx.status} />
                    </div>
                  </button>
                ))}
              </div>
              <p className="mt-4 text-xs text-[#727A90]">Showing {transactions.length} of {total} entries</p>
            </>
          )}
        </Card>
      </div>
    </AppLayout>
  );
}
