import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { ApiError, apiRequest, TOKEN_KEY } from '../lib/api';
import type { UserProfile } from '../types/api';

const USER_CACHE_KEY = 'paysplit_user_cache';
const LAST_ACTIVITY_KEY = 'paysplit_last_activity';
export const LOGOUT_REASON_KEY = 'paysplit_logout_reason';
const IDLE_TIMEOUT_MS = 15 * 60 * 1000;

function isSessionExpiredByIdle(): boolean {
  try {
    const raw = localStorage.getItem(LAST_ACTIVITY_KEY);
    if (!raw) return false;
    return Date.now() - Number(raw) >= IDLE_TIMEOUT_MS;
  } catch {
    return false;
  }
}

function touchActivity(): void {
  try {
    localStorage.setItem(LAST_ACTIVITY_KEY, String(Date.now()));
  } catch {
    // Ignore storage errors in restricted browser modes.
  }
}

function readCachedUser(): UserProfile | null {
  try {
    if (!localStorage.getItem(TOKEN_KEY) || isSessionExpiredByIdle()) return null;
    const raw = sessionStorage.getItem(USER_CACHE_KEY);
    return raw ? (JSON.parse(raw) as UserProfile) : null;
  } catch {
    return null;
  }
}

function writeCachedUser(u: UserProfile | null): void {
  try {
    if (u) sessionStorage.setItem(USER_CACHE_KEY, JSON.stringify(u));
    else sessionStorage.removeItem(USER_CACHE_KEY);
  } catch {
    // Ignore storage quota or private-mode errors.
  }
}

interface AuthContextValue {
  user: UserProfile | null;
  token: string | null;
  loading: boolean;
  setSession: (token: string, user: UserProfile) => void;
  refreshProfile: () => Promise<UserProfile | null>;
  logout: () => void;
}

const AuthContext = createContext<AuthContextValue | undefined>(undefined);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [token, setToken] = useState<string | null>(() => {
    if (isSessionExpiredByIdle()) {
      localStorage.removeItem(TOKEN_KEY);
      localStorage.removeItem(LAST_ACTIVITY_KEY);
      return null;
    }
    return localStorage.getItem(TOKEN_KEY);
  });
  const [user, setUser] = useState<UserProfile | null>(() => readCachedUser());
  const [loading, setLoading] = useState<boolean>(
    () => Boolean(localStorage.getItem(TOKEN_KEY)) && !isSessionExpiredByIdle() && !readCachedUser(),
  );

  const logout = useCallback(() => {
    localStorage.removeItem(TOKEN_KEY);
    localStorage.removeItem(LAST_ACTIVITY_KEY);
    writeCachedUser(null);
    setToken(null);
    setUser(null);
  }, []);

  // Auto-sign out after 15 minutes of user inactivity across tabs.
  useEffect(() => {
    if (!token) return;
    touchActivity();
    let lastWritten = Date.now();

    const recordActivity = () => {
      const now = Date.now();
      if (now - lastWritten >= 15_000) {
        lastWritten = now;
        touchActivity();
      }
    };

    const checkIdle = () => {
      if (isSessionExpiredByIdle()) {
        try {
          sessionStorage.setItem(LOGOUT_REASON_KEY, 'You were signed out after 15 minutes of inactivity.');
        } catch {
          // Ignore storage errors.
        }
        logout();
      }
    };

    const events: Array<keyof WindowEventMap> = ['mousedown', 'keydown', 'touchstart', 'scroll', 'click'];
    events.forEach((ev) => window.addEventListener(ev, recordActivity, { passive: true }));
    document.addEventListener('visibilitychange', checkIdle);
    const timer = window.setInterval(checkIdle, 30_000);

    return () => {
      events.forEach((ev) => window.removeEventListener(ev, recordActivity));
      document.removeEventListener('visibilitychange', checkIdle);
      window.clearInterval(timer);
    };
  }, [token, logout]);

  const refreshProfile = useCallback(async () => {
    const stored = localStorage.getItem(TOKEN_KEY);
    if (!stored) {
      setLoading(false);
      return null;
    }
    try {
      const res = await apiRequest<{ user: UserProfile }>('/api/auth/me');
      setUser(res.user);
      writeCachedUser(res.user);
      return res.user;
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        logout();
      }
      return null;
    } finally {
      setLoading(false);
    }
  }, [logout]);

  useEffect(() => {
    void refreshProfile();
  }, [refreshProfile]);

  const setSession = useCallback((newToken: string, newUser: UserProfile) => {
    localStorage.setItem(TOKEN_KEY, newToken);
    touchActivity();
    writeCachedUser(newUser);
    try {
      sessionStorage.removeItem(LOGOUT_REASON_KEY);
    } catch {
      // Ignore storage errors.
    }
    setToken(newToken);
    setUser(newUser);
    setLoading(false);
  }, []);

  return (
    <AuthContext.Provider value={{ user, token, loading, setSession, refreshProfile, logout }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used inside AuthProvider');
  return ctx;
}
