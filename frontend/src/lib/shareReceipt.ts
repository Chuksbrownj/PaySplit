import type { TransactionView } from '../types/api';
import { formatCategoryLabel, formatDateTime, formatSignedNaira, isCreditTransaction } from './format';

// Render a branded PaySplit transaction receipt to a crisp PNG Blob.
export async function renderReceiptImageBlob(tx: TransactionView, holderName: string): Promise<Blob> {
  const rows: Array<[string, string]> = [
    ['Account Holder', holderName || 'PaySplit User'],
    ['Transaction Reference', tx.reference],
    ['Transaction Type', formatCategoryLabel(tx.category)],
    ['Source', tx.source_label],
    ['Destination', tx.destination_label],
    ['Date & Time', formatDateTime(tx.created_at)],
  ];
  if (tx.provider_reference) {
    rows.push(['Provider Reference', tx.provider_reference]);
  }
  if (tx.failure_reason) {
    rows.push(['Reason', tx.failure_reason]);
  }

  const width = 900;
  const height = 470 + rows.length * 76 + 110;
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('Canvas not supported in this browser');

  ctx.fillStyle = '#FFFFFF';
  ctx.fillRect(0, 0, width, height);

  // Executive navy header with PaySplit blue accent stripe.
  ctx.fillStyle = '#0F172A';
  ctx.fillRect(0, 0, width, 165);
  ctx.fillStyle = '#33A7F5';
  ctx.fillRect(0, 165, width, 8);

  // Draw PaySplit circular blue mark with diagonal slash.
  ctx.beginPath();
  ctx.arc(82, 82, 26, 0, Math.PI * 2);
  ctx.fillStyle = '#33A7F5';
  ctx.fill();
  ctx.strokeStyle = '#FFFFFF';
  ctx.lineWidth = 5;
  ctx.lineCap = 'round';
  ctx.beginPath();
  ctx.moveTo(70, 94);
  ctx.lineTo(94, 70);
  ctx.stroke();

  ctx.fillStyle = '#FFFFFF';
  ctx.font = '700 40px Inter, system-ui, sans-serif';
  ctx.fillText('PaySplit', 124, 86);
  ctx.fillStyle = '#BAE6FD';
  ctx.font = '600 18px Inter, system-ui, sans-serif';
  ctx.fillText('OFFICIAL TRANSACTION RECEIPT', 124, 118);

  // Amount summary banner.
  ctx.fillStyle = '#F8FAFC';
  ctx.fillRect(56, 210, width - 112, 185);
  ctx.strokeStyle = '#E2E8F0';
  ctx.lineWidth = 2;
  ctx.strokeRect(56, 210, width - 112, 185);

  ctx.textAlign = 'center';
  ctx.fillStyle = '#64748B';
  ctx.font = '600 20px Inter, system-ui, sans-serif';
  ctx.fillText(formatCategoryLabel(tx.category), width / 2, 256);

  ctx.fillStyle = isCreditTransaction(tx.category) ? '#0F9523' : '#C65948';
  ctx.font = '700 52px Inter, system-ui, sans-serif';
  ctx.fillText(formatSignedNaira(tx.amount_kobo, tx.category), width / 2, 322);

  const statusText = tx.status.replace(/_/g, ' ').toUpperCase();
  ctx.fillStyle = tx.status === 'success' ? '#0F9523' : tx.status === 'failed' ? '#C65948' : '#17415D';
  ctx.font = '700 18px Inter, system-ui, sans-serif';
  ctx.fillText(`STATUS: ${statusText}`, width / 2, 366);

  // Key-value receipt rows.
  ctx.textAlign = 'left';
  let y = 450;
  for (const [label, value] of rows) {
    ctx.fillStyle = '#64748B';
    ctx.font = '600 20px Inter, system-ui, sans-serif';
    ctx.fillText(label, 56, y);

    ctx.textAlign = 'right';
    ctx.fillStyle = '#0F172A';
    ctx.font = '600 20px Inter, system-ui, sans-serif';
    const trimmed = value.length > 42 ? `${value.slice(0, 41)}…` : value;
    ctx.fillText(trimmed, width - 56, y);

    ctx.textAlign = 'left';
    ctx.strokeStyle = '#E2E8F0';
    ctx.lineWidth = 1.5;
    ctx.beginPath();
    ctx.moveTo(56, y + 24);
    ctx.lineTo(width - 56, y + 24);
    ctx.stroke();
    y += 76;
  }

  ctx.fillStyle = '#94A3B8';
  ctx.font = 'italic 17px Inter, system-ui, sans-serif';
  ctx.fillText('Generated from authoritative PaySplit double-entry ledger records.', 56, height - 48);

  return new Promise<Blob>((resolve, reject) => {
    canvas.toBlob((blob) => {
      if (blob) resolve(blob);
      else reject(new Error('Could not generate receipt image'));
    }, 'image/png');
  });
}

// Open native OS app share sheet when supported, else download the file.
export async function shareOrDownloadFile(
  file: File,
  title: string,
  text: string,
): Promise<'shared' | 'downloaded' | 'cancelled'> {
  if (typeof navigator !== 'undefined' && typeof navigator.share === 'function') {
    const canShareFiles = typeof navigator.canShare === 'function' && navigator.canShare({ files: [file] });
    if (canShareFiles) {
      try {
        await navigator.share({ title, text, files: [file] });
        return 'shared';
      } catch (err) {
        if (err instanceof DOMException && err.name === 'AbortError') {
          return 'cancelled';
        }
      }
    }
  }

  const url = URL.createObjectURL(file);
  const link = document.createElement('a');
  link.href = url;
  link.download = file.name;
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
  return 'downloaded';
}
