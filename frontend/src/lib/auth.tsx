import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { api, ApiError, clearToken, getToken, setToken } from './api';
import type { SystemStatus, User } from './types';

interface AuthContextValue {
  user: User | null;
  status: SystemStatus | null;
  statusError: string | null;
  booting: boolean;
  loginSuccess: (token: string, user: User) => void;
  logout: () => void;
  refreshStatus: () => Promise<void>;
  refreshSite: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [status, setStatus] = useState<SystemStatus | null>(null);
  const [statusError, setStatusError] = useState<string | null>(null);
  const [booting, setBooting] = useState(true);

  const refreshStatus = useCallback(async () => {
    try {
      const s = await api.system.status();
      setStatus(s);
      setStatusError(null);
    } catch (err) {
      setStatusError(err instanceof Error ? err.message : '无法连接服务');
    }
  }, []);

  useEffect(() => {
    let alive = true;
    const boot = async () => {
      const token = getToken();
      const tasks: Promise<void>[] = [refreshStatus()];
      if (token) {
        tasks.push(
          (async () => {
            try {
              const me = await api.auth.me();
              if (alive) setUser(me);
            } catch (err) {
              if (err instanceof ApiError && err.status === 401) clearToken();
              if (alive) setUser(null);
            }
          })(),
        );
      }
      await Promise.all(tasks);
      if (alive) setBooting(false);
    };
    void boot();
    return () => {
      alive = false;
    };
  }, [refreshStatus]);

  useEffect(() => {
    const onUnauthorized = () => setUser(null);
    window.addEventListener('polaris:unauthorized', onUnauthorized);
    return () => window.removeEventListener('polaris:unauthorized', onUnauthorized);
  }, []);

  const loginSuccess = useCallback((token: string, nextUser: User) => {
    setToken(token);
    setUser(nextUser);
  }, []);

  const logout = useCallback(() => {
    clearToken();
    setUser(null);
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      user,
      status,
      statusError,
      // eslint-disable-next-line @typescript-eslint/no-unused-vars
      booting,
      loginSuccess,
      logout,
      refreshStatus,
      refreshSite: refreshStatus,
    }),
    [user, status, statusError, booting, loginSuccess, logout, refreshStatus],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth 必须在 AuthProvider 内使用');
  return ctx;
}
