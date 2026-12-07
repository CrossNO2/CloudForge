"use client";

import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { apiRequest, configureUnauthorizedHandler } from "@/lib/api/client";
import type { AccountView, ClubView, RoleBinding } from "@/lib/api/types";

export interface BffSessionSnapshot {
  authenticated: boolean;
  account?: AccountView;
  roles?: RoleBinding[];
  activeClubId?: string;
}

interface ActiveSessionState {
  account: AccountView;
  roles: RoleBinding[];
  activeClubId: string;
}

interface AuthContextValue {
  ready: boolean;
  isAuthenticated: boolean;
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
  logoutAll: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

function toActiveSession(snap?: BffSessionSnapshot | null): ActiveSessionState | null {
  if (!snap?.authenticated || !snap.account || !snap.roles) return null;
  return {
    account: snap.account,
    roles: snap.roles,
    activeClubId: snap.activeClubId ?? snap.roles.find((r) => r.club_id)?.club_id ?? "",
  };
}

export function AuthProvider({
  children,
  initialSession,
}: {
  children: React.ReactNode;
  initialSession?: BffSessionSnapshot | null;
}) {
  const hasInitialSession = Boolean(initialSession?.authenticated && initialSession.account && initialSession.roles);
  const [ready, setReady] = useState(hasInitialSession);
  const [session, setSession] = useState<ActiveSessionState | null>(() => toActiveSession(initialSession));
  const [discoveredClubs, setDiscoveredClubs] = useState<ClubView[]>([]);

  const clearClientSession = useCallback(() => {
    setSession(null);
    setDiscoveredClubs([]);
  }, []);

  useEffect(() => {
    configureUnauthorizedHandler(() => {
      clearClientSession();
    });
  }, [clearClientSession]);

  useEffect(() => {
    if (hasInitialSession) {
      return;
    }
    let cancelled = false;
    apiRequest<BffSessionSnapshot>("/api/auth/session", { skipAuth: true })
      .then((snap) => {
        if (cancelled) return;
        setSession(toActiveSession(snap));
      })
      .catch(() => {
        if (!cancelled) setSession(null);
      })
      .finally(() => {
        if (!cancelled) setReady(true);
      });
    return () => {
      cancelled = true;
    };
  }, [hasInitialSession]);

  const isSuperAdmin = useMemo(
    () => Boolean(session?.roles.some((r) => r.role_code === "SUPER_ADMIN" && !r.club_id)),
    [session],
  );

  // Discover all registered clubs automatically for SUPER_ADMIN via BFF cookie session.
  useEffect(() => {
    if (!isSuperAdmin || !session) {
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
            return { ...prev, activeClubId: list[0].id };
          });
        }
      })
      .catch(() => {
        // Ignore transient unavailability cleanly.
      });

    return () => {
      cancelled = true;
    };
  }, [isSuperAdmin, session?.account.id]);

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
      setSession((prev) => (prev ? { ...prev, activeClubId: clubId } : null));
      apiRequest("/api/auth/session", {
        method: "PATCH",
        body: JSON.stringify({ activeClubId: clubId }),
      }).catch(() => {
        // Best-effort BFF preference sync.
      });
    },
    [],
  );

  const login = useCallback(async (email: string, password: string) => {
    const res = await apiRequest<BffSessionSnapshot>("/api/auth/login", {
      method: "POST",
      skipAuth: true,
      body: JSON.stringify({ email, password }),
    });
    if (res.authenticated && res.account && res.roles) {
      setSession({
        account: res.account,
        roles: res.roles,
        activeClubId: res.activeClubId ?? res.roles.find((r) => r.club_id)?.club_id ?? "",
      });
    }
  }, []);

  const logout = useCallback(async () => {
    try {
      await apiRequest<void>("/api/auth/logout", {
        method: "POST",
        skipAuth: true,
      });
    } catch {
      // Best-effort remote revoke; local React state cleared regardless.
    }
    clearClientSession();
  }, [clearClientSession]);

  const logoutAll = useCallback(async () => {
    try {
      await apiRequest<void>("/api/auth/logout-all", {
        method: "POST",
        skipAuth: true,
      });
    } catch {
      // Best-effort global revoke; local React state cleared regardless.
    }
    clearClientSession();
  }, [clearClientSession]);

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

  const value: AuthContextValue = {
    ready,
    isAuthenticated: Boolean(session),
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
    logoutAll,
  };

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside AuthProvider");
  return ctx;
}
