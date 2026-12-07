"use client";

import React, { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  Building2,
  CalendarDays,
  CheckSquare,
  ChevronRight,
  FileSpreadsheet,
  LayoutDashboard,
  LogOut,
  Menu,
  Moon,
  ScrollText,
  ShieldCheck,
  Sun,
  Users,
  X,
} from "lucide-react";
import { useAuth } from "@/lib/auth/session";
import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Select } from "@/components/ui/select";
import { useTheme } from "@/components/ui/theme-provider";

interface NavItem {
  href: string;
  label: string;
  icon: React.ComponentType<{ className?: string }>;
  visible: boolean;
}

interface NavGroup {
  title: string;
  items: NavItem[];
}

export function AdminShell({ children }: { children: React.ReactNode }) {
  const {
    ready,
    isAuthenticated,
    account,
    roles,
    clubs,
    activeClub,
    activeClubId,
    availableClubIds,
    isSuperAdmin,
    isClubWideAdmin,
    canViewAuditLogs,
    setActiveClubId,
    logout,
  } = useAuth();
  const { theme, toggleTheme } = useTheme();
  const pathname = usePathname();
  const router = useRouter();
  const [mobileOpen, setMobileOpen] = useState(false);

  useEffect(() => {
    if (ready && !isAuthenticated) {
      router.replace("/login");
    }
  }, [ready, isAuthenticated, router]);

  useEffect(() => {
    setMobileOpen(false);
  }, [pathname]);

  if (!ready || !isAuthenticated) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--jb-canvas)] text-xs font-mono text-[var(--jb-text-secondary)]">
        Initializing ClubHub IDE Workspace...
      </div>
    );
  }

  const navGroups: NavGroup[] = [
    {
      title: "Operations",
      items: [
        { href: "/dashboard", label: "Dashboard", icon: LayoutDashboard, visible: true },
        { href: "/members", label: "Members", icon: Users, visible: true },
        { href: "/sync", label: "Spreadsheet Sync", icon: FileSpreadsheet, visible: isClubWideAdmin },
      ],
    },
    {
      title: "Structure",
      items: [
        { href: "/organization", label: "Organization", icon: Building2, visible: true },
        { href: "/events", label: "Events", icon: CalendarDays, visible: true },
        { href: "/attendance", label: "Attendance", icon: CheckSquare, visible: true },
      ],
    },
    {
      title: "Governance",
      items: [
        { href: "/audit-logs", label: "Audit Logs", icon: ScrollText, visible: canViewAuditLogs },
        { href: "/accounts", label: "Admin Accounts", icon: ShieldCheck, visible: canViewAuditLogs },
      ],
    },
  ];

  const allVisibleItems = navGroups.flatMap((g) => g.items.filter((i) => i.visible));
  const currentModule =
    allVisibleItems.find((i) => pathname === i.href || pathname.startsWith(`${i.href}/`))?.label ??
    "Workspace";

  const primaryRole = roles[0]?.role_code ?? "ADMIN";

  const formatClubOption = (id: string) => {
    const found = clubs.find((c) => c.id === id);
    return found ? `${found.code} — ${found.name}` : id;
  };

  const renderSidebarBody = () => (
    <div className="flex h-full flex-col">
      <nav className="flex-1 space-y-4 overflow-y-auto p-2.5" aria-label="Primary Navigation">
        {navGroups.map((group) => {
          const visibleItems = group.items.filter((item) => item.visible);
          if (visibleItems.length === 0) return null;
          return (
            <div key={group.title} className="space-y-1">
              <div className="px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider text-[var(--jb-text-muted)]">
                {group.title}
              </div>
              {visibleItems.map((item) => {
                const Icon = item.icon;
                const active = pathname === item.href || pathname.startsWith(`${item.href}/`);
                return (
                  <Link
                    key={item.href}
                    href={item.href}
                    className={cn(
                      "flex items-center gap-2.5 rounded-[5px] border-l-2 px-2.5 py-1.5 text-[13px] font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jb-accent)]",
                      active
                        ? "border-l-[var(--jb-accent)] bg-[var(--jb-selection)] text-[var(--jb-text)]"
                        : "border-l-transparent text-[var(--jb-text-secondary)] hover:bg-[var(--jb-hover)] hover:text-[var(--jb-text)]",
                    )}
                  >
                    <Icon className="h-4 w-4 shrink-0" />
                    <span className="truncate">{item.label}</span>
                  </Link>
                );
              })}
            </div>
          );
        })}
      </nav>

      <div className="border-t border-[var(--jb-border-subtle)] p-3 space-y-2.5">
        <div className="space-y-1 rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] p-2.5">
          <div className="truncate text-xs font-semibold text-[var(--jb-text)]">
            {account?.full_name}
          </div>
          <div className="truncate font-mono text-[11px] text-[var(--jb-text-secondary)]">
            {account?.email}
          </div>
          <div className="pt-1">
            <Badge variant={isSuperAdmin ? "purple" : "default"}>{primaryRole}</Badge>
          </div>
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
    </div>
  );

  return (
    <div className="flex min-h-screen flex-col bg-[var(--jb-canvas)] text-[var(--jb-text)]">
      {/* JetBrains Top Main Toolbar */}
      <header className="sticky top-0 z-30 flex h-11 shrink-0 items-center justify-between gap-3 border-b border-[var(--jb-border-subtle)] bg-[var(--jb-chrome)] px-3 sm:px-4">
        <div className="flex min-w-0 items-center gap-2.5">
          <button
            type="button"
            onClick={() => setMobileOpen(true)}
            aria-label="Open navigation"
            className="inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-[5px] border border-[var(--jb-border-subtle)] text-[var(--jb-text-secondary)] hover:bg-[var(--jb-hover)] hover:text-[var(--jb-text)] md:hidden"
          >
            <Menu className="h-4 w-4" />
          </button>

          <Link
            href="/dashboard"
            className="flex items-center gap-2 rounded-[5px] pr-1 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jb-accent)]"
          >
            <div className="flex h-6 w-6 shrink-0 items-center justify-center rounded-[5px] bg-gradient-to-br from-[#3574F0] via-[#6B5CE7] to-[#D946EF] font-mono text-[11px] font-bold text-white shadow-xs">
              CF
            </div>
            <span className="hidden text-xs font-semibold tracking-tight text-[var(--jb-text)] sm:inline">
              ClubHub
            </span>
          </Link>

          <ChevronRight className="hidden h-3.5 w-3.5 text-[var(--jb-text-muted)] sm:block" />

          {availableClubIds.length > 0 ? (
            <div className="flex items-center gap-1.5">
              <span className="sr-only">Club Scope:</span>
              <Select
                aria-label="Active Club"
                value={activeClubId}
                onChange={(e) => setActiveClubId(e.target.value)}
                className="h-7 max-w-[180px] sm:max-w-[260px] text-xs font-medium"
              >
                {availableClubIds.map((id) => (
                  <option key={id} value={id}>
                    {formatClubOption(id)}
                  </option>
                ))}
              </Select>
            </div>
          ) : (
            <span className="font-mono text-xs text-[var(--jb-text-muted)]">no-club-scope</span>
          )}

          <ChevronRight className="hidden h-3.5 w-3.5 text-[var(--jb-text-muted)] lg:block" />
          <span className="hidden font-mono text-xs text-[var(--jb-text-secondary)] lg:inline">
            {currentModule}
          </span>
        </div>

        <div className="flex items-center gap-2">
          <Badge variant={isSuperAdmin ? "purple" : "secondary"} className="hidden sm:inline-flex font-mono">
            {primaryRole}
          </Badge>
          <button
            type="button"
            onClick={toggleTheme}
            aria-label="Toggle color theme"
            title={theme === "dark" ? "Switch to JetBrains Light" : "Switch to JetBrains Dark"}
            className="inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-[5px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface)] text-[var(--jb-text-secondary)] transition-colors duration-150 hover:bg-[var(--jb-hover)] hover:text-[var(--jb-text)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jb-accent)]"
          >
            {theme === "dark" ? <Sun className="h-3.5 w-3.5" /> : <Moon className="h-3.5 w-3.5" />}
          </button>
        </div>
      </header>

      {/* Main Workspace Area: Left Tool Window + Editor/Content Canvas */}
      <div className="flex min-h-0 flex-1">
        {/* Desktop Tool-Window Sidebar */}
        <aside className="hidden w-60 shrink-0 border-r border-[var(--jb-border-subtle)] bg-[var(--jb-chrome)] md:block">
          {renderSidebarBody()}
        </aside>

        {/* Mobile Drawer */}
        {mobileOpen && (
          <div className="fixed inset-0 z-50 flex md:hidden">
            <div
              className="fixed inset-0 bg-black/60"
              aria-hidden="true"
              onClick={() => setMobileOpen(false)}
            />
            <aside className="relative z-10 flex w-64 max-w-[85vw] flex-col border-r border-[var(--jb-border)] bg-[var(--jb-chrome)] shadow-xl">
              <div className="flex h-11 items-center justify-between border-b border-[var(--jb-border-subtle)] px-3">
                <span className="text-xs font-semibold text-[var(--jb-text)]">ClubHub Navigation</span>
                <button
                  type="button"
                  onClick={() => setMobileOpen(false)}
                  aria-label="Close navigation"
                  className="inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-[5px] text-[var(--jb-text-secondary)] hover:bg-[var(--jb-hover)]"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
              {renderSidebarBody()}
            </aside>
          </div>
        )}

        <main className="min-w-0 flex-1 overflow-x-hidden p-4 sm:p-6">{children}</main>
      </div>

      {/* JetBrains Bottom IDE Status Bar */}
      <footer className="hidden h-7 shrink-0 items-center justify-between border-t border-[var(--jb-border-subtle)] bg-[var(--jb-chrome)] px-4 font-mono text-[11px] text-[var(--jb-text-muted)] sm:flex">
        <div className="flex items-center gap-3">
          <span className="inline-flex items-center gap-1.5 text-[var(--jb-text-secondary)]">
            <span className="h-2 w-2 rounded-full bg-[var(--jb-success-text)]" />
            BFF Ready
          </span>
          <span>·</span>
          <span>
            Club: <strong className="font-medium text-[var(--jb-text-secondary)]">{activeClub?.code ?? (activeClubId ? activeClubId.slice(0, 8) : "NONE")}</strong>
          </span>
          <span>·</span>
          <span>Theme: {theme === "dark" ? "New UI Dark" : "Light"}</span>
        </div>
        <div className="flex items-center gap-3">
          <span>CloudForge v3.0 · CLB Vẽ HAU</span>
          <span>·</span>
          <span className="text-[var(--jb-text-secondary)]">{pathname}</span>
        </div>
      </footer>
    </div>
  );
}
