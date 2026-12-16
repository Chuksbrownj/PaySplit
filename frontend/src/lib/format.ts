export function formatNaira(kobo: number | undefined | null): string {
  const safe = Number.isFinite(kobo) ? Math.trunc(kobo ?? 0) : 0;
  const sign = safe < 0 ? '-' : '';
  const abs = Math.abs(safe);
  const naira = Math.floor(abs / 100);
  const rem = String(abs % 100).padStart(2, '0');
  return `${sign}₦${naira.toLocaleString('en-NG')}.${rem}`;
}

// Convert Naira text input into integer minor units without floating-point drift.
export function nairaToKobo(raw: string): number | null {
  const cleaned = raw.replace(/[,₦\s]/g, '');
  if (!/^\d+(\.\d{1,2})?$/.test(cleaned)) {
    return null;
  }
  const [whole, frac = ''] = cleaned.split('.');
  const kobo = Number(whole) * 100 + Number(frac.padEnd(2, '0'));
  return Number.isSafeInteger(kobo) && kobo > 0 ? kobo : null;
}

// Format currency text input with thousand commas while typing.
export function formatMoneyInput(raw: string): string {
  const cleaned = raw.replace(/[^\d.]/g, '');
  if (!cleaned) return '';
  const dotIdx = cleaned.indexOf('.');
  const wholeRaw = (dotIdx >= 0 ? cleaned.slice(0, dotIdx) : cleaned).replace(/^0+(?=\d)/, '');
  const formattedWhole = wholeRaw ? wholeRaw.replace(/\B(?=(\d{3})+(?!\d))/g, ',') : '0';
  if (dotIdx < 0) return formattedWhole;
  const fracRaw = cleaned.slice(dotIdx + 1).replace(/\./g, '').slice(0, 2);
  return `${formattedWhole}.${fracRaw}`;
}

// Pad formatted money input to two decimal places on blur.
export function finalizeMoneyInput(raw: string): string {
  const formatted = formatMoneyInput(raw);
  if (!formatted) return '';
  const [whole, frac = ''] = formatted.split('.');
  return `${whole}.${frac.padEnd(2, '0')}`;
}

// Format stored kobo integer for pre-filling money inputs.
export function koboToMoneyInput(kobo: number | undefined | null): string {
  if (!kobo) return '';
  const naira = Math.floor(Math.abs(kobo) / 100);
  const rem = String(Math.abs(kobo) % 100).padStart(2, '0');
  return `${naira.toLocaleString('en-NG')}.${rem}`;
}

export function formatBps(bps: number | undefined | null): string {
  if (!bps) return '0%';
  const pct = bps / 100;
  return Number.isInteger(pct) ? `${pct}%` : `${pct.toFixed(2)}%`;
}

export function formatDate(iso: string | undefined | null): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString('en-NG', {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  });
}

export function formatDateTime(iso: string | undefined | null): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('en-NG', {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function formatCategoryLabel(raw: string): string {
  return raw
    .replace(/_/g, ' ')
    .toLowerCase()
    .replace(/\b\w/g, (c) => c.toUpperCase());
}

// Identify inflows to the user's primary salary account vs outflows.
export function isCreditTransaction(category: string): boolean {
  return category === 'SALARY_PAYIN' || category === 'REVERSAL' || category === 'WALLET_TO_SALARY';
}

export function formatSignedNaira(kobo: number | undefined | null, category: string): string {
  const prefix = isCreditTransaction(category) ? '+' : '-';
  return `${prefix}${formatNaira(Math.abs(kobo ?? 0))}`;
}
