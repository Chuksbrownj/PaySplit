import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { ApiError, apiRequest, TOKEN_KEY } from '../lib/api';
import type { UserProfile } from '../types/api';

const USER_CACHE_KEY = 'paysplit_user_cache';

function readCachedUser(): UserProfile | null {
  try {
    if (!localStorage.getItem(TOKEN_KEY)) return null;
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
  const [token, setToken] = useState<string | null>(() => localStorage.getItem(TOKEN_KEY));
  const [user, setUser] = useState<UserProfile | null>(() => readCachedUser());
  const [loading, setLoading] = useState<boolean>(
    () => Boolean(localStorage.getItem(TOKEN_KEY)) && !readCachedUser(),
  );

  const logout = useCallback(() => {
    localStorage.removeItem(TOKEN_KEY);
    writeCachedUser(null);
    setToken(null);
    setUser(null);
  }, []);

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
    writeCachedUser(newUser);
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
