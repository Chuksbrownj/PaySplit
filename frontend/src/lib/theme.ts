const THEME_KEY = 'paysplit_theme';

export type ThemeMode = 'light' | 'dark';

export function getStoredTheme(): ThemeMode {
  if (typeof window === 'undefined') return 'light';
  return localStorage.getItem(THEME_KEY) === 'dark' ? 'dark' : 'light';
}

// Apply dark or light mode class to the document root.
export function applyTheme(mode: ThemeMode): void {
  if (typeof document === 'undefined') return;
  document.documentElement.classList.toggle('dark', mode === 'dark');
  localStorage.setItem(THEME_KEY, mode);
}

export function initTheme(): void {
  applyTheme(getStoredTheme());
}
