"use client";

import React, { useEffect } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  Building2,
  CalendarDays,
  CheckSquare,
  FileSpreadsheet,
  LayoutDashboard,
  LogOut,
  ScrollText,
  ShieldCheck,
  Users,
} from "lucide-react";
import { useAuth } from "@/lib/auth/session";
import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select } from "@/components/ui/select";

export function AdminShell({ children }: { children: React.ReactNode }) {
  const {
    ready,
    isAuthenticated,
    account,
    roles,
    activeClubId,
    availableClubIds,
    isClubWideAdmin,
    canViewAuditLogs,
    setActiveClubId,
    logout,
  } = useAuth();
  const pathname = usePathname();
  const router = useRouter();

  useEffect(() => {
    if (ready && !isAuthenticated) {
      router.replace("/login");
    }
  }, [ready, isAuthenticated, router]);

  if (!ready || !isAuthenticated) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-slate-950 text-sm text-slate-400">
        Loading ClubHub Admin Console...
      </div>
    );
  }

  const navItems = [
    { href: "/dashboard", label: "Dashboard", icon: LayoutDashboard, visible: true },
    { href: "/members", label: "Members", icon: Users, visible: true },
    { href: "/sync", label: "Spreadsheet Sync", icon: FileSpreadsheet, visible: isClubWideAdmin },
    { href: "/organization", label: "Organization", icon: Building2, visible: true },
    { href: "/events", label: "Events", icon: CalendarDays, visible: true },
    { href: "/attendance", label: "Attendance", icon: CheckSquare, visible: true },
    { href: "/audit-logs", label: "Audit Logs", icon: ScrollText, visible: canViewAuditLogs },
    { href: "/accounts", label: "Admin Accounts", icon: ShieldCheck, visible: canViewAuditLogs },
  ].filter((item) => item.visible);

  const primaryRole = roles[0]?.role_code ?? "ADMIN";

  return (
    <div className="flex min-h-screen bg-slate-950 text-slate-100">
      <aside className="flex w-64 shrink-0 flex-col border-r border-slate-800 bg-slate-900/70">
        <div className="flex h-16 items-center gap-2.5 border-b border-slate-800 px-5">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-blue-600 font-bold text-white">
            CF
          </div>
          <div>
            <div className="text-sm font-semibold tracking-tight text-white">ClubHub Admin</div>
            <div className="text-[11px] text-slate-400">CloudForge v3.0</div>
          </div>
        </div>

        <nav className="flex-1 space-y-1 p-3" aria-label="Primary Navigation">
          {navItems.map((item) => {
            const Icon = item.icon;
            const active = pathname === item.href || pathname.startsWith(`${item.href}/`);
            return (
              <Link
                key={item.href}
                href={item.href}
                className={cn(
                  "flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors",
                  active
                    ? "bg-blue-600/20 text-blue-300 border border-blue-500/30"
                    : "text-slate-300 hover:bg-slate-800/80 hover:text-white",
                )}
              >
                <Icon className="h-4 w-4 shrink-0" />
                <span>{item.label}</span>
              </Link>
            );
          })}
        </nav>

        <div className="border-t border-slate-800 p-4 space-y-3">
          <div className="space-y-1">
            <div className="text-xs font-medium text-white truncate">{account?.full_name}</div>
            <div className="text-[11px] text-slate-400 truncate">{account?.email}</div>
            <Badge variant="default" className="mt-1">
              {primaryRole}
            </Badge>
          </div>
          <Button
            variant="outline"
            size="sm"
            className="w-full justify-start"
            onClick={async () => {
              await logout();
              router.replace("/login");
            }}
          >
            <LogOut className="h-3.5 w-3.5" />
            Sign out
          </Button>
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-16 items-center justify-between border-b border-slate-800 bg-slate-900/40 px-6">
          <div className="text-sm text-slate-400">
            Admin-Only Management Portal — CLB Vẽ HAU &amp; CloudForge
          </div>
          <div className="flex items-center gap-3">
            {availableClubIds.length > 0 && (
              <div className="flex items-center gap-2">
                <span className="text-xs text-slate-400">Club Scope:</span>
                <Select
                  aria-label="Active Club"
                  value={activeClubId}
                  onChange={(e) => setActiveClubId(e.target.value)}
                  className="h-8 w-52 text-xs font-mono"
                >
                  {availableClubIds.map((id) => (
                    <option key={id} value={id}>
                      {id}
                    </option>
                  ))}
                </Select>
              </div>
            )}
          </div>
        </header>

        <main className="flex-1 p-6">{children}</main>
      </div>
    </div>
  );
}
