// Route Vercel requests through same-origin /api proxy to avoid CORS and ISP blocks.
const rawApiBase = (import.meta.env.VITE_API_URL as string | undefined) || '';
const isVercelHost = typeof window !== 'undefined' && window.location.hostname.endsWith('.vercel.app');
const API_BASE = isVercelHost ? '' : rawApiBase || 'http://localhost:8080';

export const TOKEN_KEY = 'paysplit_token';

export class ApiError extends Error {
  status: number;
  constructor(message: string, status: number) {
    super(message);
    this.status = status;
  }
}

export async function apiRequest<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  const token = localStorage.getItem(TOKEN_KEY);
  const headers = new Headers(options.headers || {});
  if (!headers.has('Content-Type') && options.body) {
    headers.set('Content-Type', 'application/json');
  }
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }

  const res = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers,
  });

  const text = await res.text();
  let data: Record<string, unknown> = {};
  if (text) {
    try {
      data = JSON.parse(text) as Record<string, unknown>;
    } catch {
      data = { error: text };
    }
  }

  if (!res.ok) {
    const message = (data.error as string) || `Request failed (${res.status})`;
    throw new ApiError(message, res.status);
  }

  return data as T;
}

export async function fetchProtectedBlob(path: string, fallbackName: string): Promise<{ blob: Blob; filename: string }> {
  const token = localStorage.getItem(TOKEN_KEY);
  const res = await fetch(`${API_BASE}${path}`, {
    headers: token ? { Authorization: `Bearer ${token}` } : {},
  });
  if (!res.ok) {
    throw new ApiError('Failed to fetch file', res.status);
  }
  const blob = await res.blob();
  const disposition = res.headers.get('Content-Disposition');
  const match = disposition?.match(/filename=([^;]+)/i);
  const filename = match ? match[1].replace(/"/g, '').trim() : fallbackName;
  return { blob, filename };
}

export async function downloadProtectedFile(path: string, fallbackName: string): Promise<void> {
  const { blob, filename } = await fetchProtectedBlob(path, fallbackName);
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}
