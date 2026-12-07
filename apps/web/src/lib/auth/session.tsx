"use client";

import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { apiRequest, configureApiTokenStore } from "@/lib/api/client";
import type { AccountView, AuthResult, ClubView, RoleBinding } from "@/lib/api/types";

interface StoredAuth {
  accessToken: string;
  refreshToken: string;
  account: AccountView;
  roles: RoleBinding[];
  activeClubId?: string;
}

const STORAGE_KEY = "cloudforge_admin_session_v1";

interface AuthContextValue {
  ready: boolean;
  isAuthenticated: boolean;
  accessToken: string | null;
  account: AccountView | null;
  roles: RoleBinding[];
  clubs: ClubView[];
  activeClub: ClubView | null;
  activeClubId: string;
  availableClubIds: string[];
  isSuperAdmin: boolean;
  isClubWideAdmin: boolean;
  canViewAuditLogs: boolean;
  departmentLeaderDeptId: string | null;
  setActiveClubId: (clubId: string) => void;
  login: (email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [ready, setReady] = useState(false);
  const [session, setSession] = useState<StoredAuth | null>(null);
  const [discoveredClubs, setDiscoveredClubs] = useState<ClubView[]>([]);

  const persist = useCallback((next: StoredAuth | null) => {
    setSession(next);
    if (!next) {
      setDiscoveredClubs([]);
    }
    if (typeof window !== "undefined") {
      if (next) {
        window.localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
      } else {
        window.localStorage.removeItem(STORAGE_KEY);
      }
    }
  }, []);

  useEffect(() => {
    if (typeof window === "undefined") return;
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (raw) {
      try {
        setSession(JSON.parse(raw) as StoredAuth);
      } catch {
        window.localStorage.removeItem(STORAGE_KEY);
      }
    }
    setReady(true);
  }, []);

  useEffect(() => {
    configureApiTokenStore({
      getAccessToken: () => session?.accessToken ?? null,
      getRefreshToken: () => session?.refreshToken ?? null,
      onTokensRefreshed: (accessToken, refreshToken) => {
        setSession((prev) => {
          if (!prev) return null;
          const updated = { ...prev, accessToken, refreshToken };
          window.localStorage.setItem(STORAGE_KEY, JSON.stringify(updated));
          return updated;
        });
      },
      onUnauthorized: () => persist(null),
    });
  }, [session, persist]);

  const isSuperAdmin = useMemo(
    () => Boolean(session?.roles.some((r) => r.role_code === "SUPER_ADMIN" && !r.club_id)),
    [session],
  );

  // Discover all registered clubs automatically for SUPER_ADMIN so global login lands on a working club scope.
  useEffect(() => {
    if (!isSuperAdmin || !session?.accessToken) {
      setDiscoveredClubs([]);
      return;
    }

    let cancelled = false;
    apiRequest<{ data: ClubView[] }>("/api/v1/clubs")
      .then((res) => {
        if (cancelled) return;
        const list = res.data ?? [];
        setDiscoveredClubs(list);
        if (list.length > 0) {
          setSession((prev) => {
            if (!prev || prev.activeClubId) return prev;
            const updated = { ...prev, activeClubId: list[0].id };
            if (typeof window !== "undefined") {
              window.localStorage.setItem(STORAGE_KEY, JSON.stringify(updated));
            }
            return updated;
          });
        }
      })
      .catch(() => {
        // Silently ignore if organization-service is temporarily unavailable.
      });

    return () => {
      cancelled = true;
    };
  }, [isSuperAdmin, session?.accessToken]);

  const availableClubIds = useMemo(() => {
    if (!session) return [];
    const set = new Set<string>();
    for (const r of session.roles) {
      if (r.club_id) set.add(r.club_id);
    }
    for (const c of discoveredClubs) {
      set.add(c.id);
    }
    return Array.from(set);
  }, [session, discoveredClubs]);

  const activeClubId = session?.activeClubId || availableClubIds[0] || "";

  const activeClub = useMemo(
    () => discoveredClubs.find((c) => c.id === activeClubId) ?? null,
    [discoveredClubs, activeClubId],
  );

  const setActiveClubId = useCallback(
    (clubId: string) => {
      if (!session) return;
      persist({ ...session, activeClubId: clubId });
    },
    [session, persist],
  );

  const isClubWideAdmin = useMemo(() => {
    if (!session) return false;
    if (isSuperAdmin) return true;
    return session.roles.some(
      (r) => r.club_id === activeClubId && (r.role_code === "CLUB_ADMIN" || r.role_code === "BOARD_MEMBER"),
    );
  }, [session, activeClubId, isSuperAdmin]);

  const canViewAuditLogs = useMemo(() => {
    if (!session) return false;
    if (isSuperAdmin) return true;
    return session.roles.some((r) => r.club_id === activeClubId && r.role_code === "CLUB_ADMIN");
  }, [session, activeClubId, isSuperAdmin]);

  const departmentLeaderDeptId = useMemo(() => {
    if (!session || !activeClubId) return null;
    const match = session.roles.find(
      (r) => r.club_id === activeClubId && r.role_code === "DEPARTMENT_LEADER" && r.department_id,
    );
    return match?.department_id ?? null;
  }, [session, activeClubId]);

  const login = useCallback(
    async (email: string, password: string) => {
      const res = await apiRequest<AuthResult>("/api/v1/auth/login", {
        method: "POST",
        skipAuth: true,
        body: JSON.stringify({ email, password }),
      });
      const firstClub = res.roles.find((r) => r.club_id)?.club_id ?? "";
      persist({
        accessToken: res.access_token,
        refreshToken: res.refresh_token,
        account: res.account,
        roles: res.roles,
        activeClubId: firstClub,
      });
    },
    [persist],
  );

  const logout = useCallback(async () => {
    if (session?.refreshToken) {
      try {
        await apiRequest<void>("/api/v1/auth/logout", {
          method: "POST",
          body: JSON.stringify({ refresh_token: session.refreshToken }),
        });
      } catch {
        // Best-effort server revoke; local state is cleared regardless.
      }
    }
    persist(null);
  }, [session, persist]);

  const value: AuthContextValue = {
    ready,
    isAuthenticated: Boolean(session?.accessToken),
    accessToken: session?.accessToken ?? null,
    account: session?.account ?? null,
    roles: session?.roles ?? [],
    clubs: discoveredClubs,
    activeClub,
    activeClubId,
    availableClubIds,
    isSuperAdmin,
    isClubWideAdmin,
    canViewAuditLogs,
    departmentLeaderDeptId,
    setActiveClubId,
    login,
    logout,
  };

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside AuthProvider");
  return ctx;
}
