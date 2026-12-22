import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { api } from './api';

export type Me = { user: any; roles: string[]; isAdmin: boolean; isAuditor: boolean };

type AuthState = {
  me: Me | null;
  loading: boolean;
  site: { siteName: string; logo: string };
  refresh: () => Promise<void>;
  login: (username: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
};

const Ctx = createContext<AuthState>(null as any);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [me, setMe] = useState<Me | null>(null);
  const [loading, setLoading] = useState(true);
  const [site, setSite] = useState({ siteName: 'VibeAtrium', logo: '' });

  const refresh = useCallback(async () => {
    try {
      const s = await api('/public/site');
      setSite(s);
    } catch { /* ignore */ }
    try {
      const m = await api<Me>('/me');
      setMe(m);
    } catch {
      setMe(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { refresh(); }, [refresh]);

  const login = async (username: string, password: string) => {
    await api('/auth/login', { body: { username, password } });
    await refresh();
  };

  const logout = async () => {
    try { await api('/auth/logout', { method: 'POST', body: {} }); } catch { /* ignore */ }
    setMe(null);
  };

  return <Ctx.Provider value={{ me, loading, site, refresh, login, logout }}>{children}</Ctx.Provider>;
}

export function useAuth() { return useContext(Ctx); }
