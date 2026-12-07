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
  Languages,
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
import { useLocale } from "@/lib/i18n/locale";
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
    logoutAll,
  } = useAuth();
  const { theme, toggleTheme } = useTheme();
  const { locale, toggleLocale, t } = useLocale();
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
        {t("shell.initializing")}
      </div>
    );
  }

  const navGroups: NavGroup[] = [
    {
      title: t("nav.group.operations"),
      items: [
        { href: "/dashboard", label: t("nav.dashboard"), icon: LayoutDashboard, visible: true },
        { href: "/members", label: t("nav.members"), icon: Users, visible: true },
        { href: "/sync", label: t("nav.sync"), icon: FileSpreadsheet, visible: isClubWideAdmin },
      ],
    },
    {
      title: t("nav.group.structure"),
      items: [
        { href: "/organization", label: t("nav.organization"), icon: Building2, visible: true },
        { href: "/events", label: t("nav.events"), icon: CalendarDays, visible: true },
        { href: "/attendance", label: t("nav.attendance"), icon: CheckSquare, visible: true },
      ],
    },
    {
      title: t("nav.group.governance"),
      items: [
        { href: "/audit-logs", label: t("nav.auditLogs"), icon: ScrollText, visible: canViewAuditLogs },
        { href: "/accounts", label: t("nav.accounts"), icon: ShieldCheck, visible: canViewAuditLogs },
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
                      "flex items-center gap-2.5 rounded-[6px] border-l-2 px-2.5 py-2 text-[13px] font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jb-accent)]",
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
          {t("shell.signOut")}
        </Button>

        <Button
          variant="ghost"
          size="sm"
          className="w-full justify-start text-xs text-[var(--jb-text-secondary)]"
          onClick={async () => {
            await logoutAll();
            router.replace("/login");
          }}
        >
          <LogOut className="h-3.5 w-3.5" />
          {t("shell.signOutAll")}
        </Button>
      </div>
    </div>
  );

  return (
    <div className="flex min-h-screen flex-col bg-[var(--jb-canvas)] text-[var(--jb-text)]">
      {/* JetBrains + BordUp Top Main Toolbar */}
      <header className="sticky top-0 z-30 flex h-12 shrink-0 items-center justify-between gap-3 border-b border-[var(--jb-border-subtle)] bg-[var(--jb-chrome)] px-3 sm:px-4">
        <div className="flex min-w-0 items-center gap-2.5">
          <button
            type="button"
            onClick={() => setMobileOpen(true)}
            aria-label="Open navigation"
            className="inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-[6px] border border-[var(--jb-border-subtle)] text-[var(--jb-text-secondary)] hover:bg-[var(--jb-hover)] hover:text-[var(--jb-text)] md:hidden"
          >
            <Menu className="h-4 w-4" />
          </button>

          <Link
            href="/dashboard"
            className="flex items-center gap-2 rounded-[6px] pr-1 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jb-accent)]"
          >
            <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[6px] bg-gradient-to-br from-[#3574F0] via-[#6B5CE7] to-[#D946EF] font-mono text-[11px] font-bold text-white shadow-xs">
              CF
            </div>
            <span className="hidden text-xs font-bold tracking-tight text-[var(--jb-text)] sm:inline">
              ClubHub
            </span>
          </Link>

          <ChevronRight className="hidden h-3.5 w-3.5 text-[var(--jb-text-muted)] sm:block" />

          {availableClubIds.length > 0 ? (
            <div className="flex items-center gap-1.5">
              <span className="sr-only">{t("shell.clubScope")}:</span>
              <Select
                aria-label="Active Club"
                value={activeClubId}
                onChange={(e) => setActiveClubId(e.target.value)}
                className="h-8 max-w-[165px] sm:max-w-[260px] text-xs font-medium"
              >
                {availableClubIds.map((id) => (
                  <option key={id} value={id}>
                    {formatClubOption(id)}
                  </option>
                ))}
              </Select>
            </div>
          ) : (
            <span className="font-mono text-xs text-[var(--jb-text-muted)]">{t("shell.noClub")}</span>
          )}

          <ChevronRight className="hidden h-3.5 w-3.5 text-[var(--jb-text-muted)] lg:block" />
          <span className="hidden font-mono text-xs text-[var(--jb-text-secondary)] lg:inline">
            {currentModule}
          </span>
        </div>

        <div className="flex items-center gap-2">
          <Badge variant={isSuperAdmin ? "purple" : "secondary"} className="hidden xl:inline-flex font-mono">
            {primaryRole}
          </Badge>

          {/* Language Toggle Pill (VI / EN) */}
          <button
            type="button"
            onClick={toggleLocale}
            aria-label="Toggle language"
            title={locale === "vi" ? "Chuyển sang Tiếng Anh (EN)" : "Switch to Vietnamese (VI)"}
            className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface)] px-2.5 font-mono text-[11px] font-semibold text-[var(--jb-text)] transition-colors duration-150 hover:bg-[var(--jb-hover)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jb-accent)]"
          >
            <Languages className="h-3.5 w-3.5 text-[var(--jb-accent)]" />
            <span className={locale === "vi" ? "text-[var(--jb-accent)]" : "text-[var(--jb-text-muted)]"}>
              VI
            </span>
            <span className="text-[var(--jb-border)]">/</span>
            <span className={locale === "en" ? "text-[var(--jb-accent)]" : "text-[var(--jb-text-muted)]"}>
              EN
            </span>
          </button>

          {/* Theme Toggle Pill (Dark / Light) */}
          <button
            type="button"
            onClick={toggleTheme}
            aria-label="Toggle color theme"
            title={theme === "dark" ? "Switch to Light Mode" : "Switch to JetBrains Dark"}
            className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface)] px-2.5 text-xs font-medium text-[var(--jb-text)] transition-colors duration-150 hover:bg-[var(--jb-hover)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jb-accent)]"
          >
            {theme === "dark" ? (
              <>
                <Sun className="h-3.5 w-3.5 text-[var(--jb-warning-text)]" />
                <span className="hidden sm:inline">{t("shell.themeLight")}</span>
              </>
            ) : (
              <>
                <Moon className="h-3.5 w-3.5 text-[var(--jb-accent)]" />
                <span className="hidden sm:inline">{t("shell.themeDark")}</span>
              </>
            )}
          </button>
        </div>
      </header>

      {/* Main Workspace Area: Left Tool Window + Editor/Content Canvas */}
      <div className="flex min-h-0 flex-1">
        <aside className="hidden w-60 shrink-0 border-r border-[var(--jb-border-subtle)] bg-[var(--jb-chrome)] md:block">
          {renderSidebarBody()}
        </aside>

        {mobileOpen && (
          <div className="fixed inset-0 z-50 flex md:hidden">
            <div
              className="fixed inset-0 bg-black/60"
              aria-hidden="true"
              onClick={() => setMobileOpen(false)}
            />
            <aside className="relative z-10 flex w-64 max-w-[85vw] flex-col border-r border-[var(--jb-border)] bg-[var(--jb-chrome)] shadow-xl">
              <div className="flex h-12 items-center justify-between border-b border-[var(--jb-border-subtle)] px-3">
                <span className="text-xs font-semibold text-[var(--jb-text)]">{t("shell.navigation")}</span>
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

      {/* Bottom IDE Status Bar */}
      <footer className="hidden h-7 shrink-0 items-center justify-between border-t border-[var(--jb-border-subtle)] bg-[var(--jb-chrome)] px-4 font-mono text-[11px] text-[var(--jb-text-muted)] sm:flex">
        <div className="flex items-center gap-3">
          <span className="inline-flex items-center gap-1.5 text-[var(--jb-text-secondary)]">
            <span className="h-2 w-2 rounded-full bg-[var(--jb-success-text)]" />
            {t("shell.bffReady")}
          </span>
          <span>·</span>
          <span>
            {t("shell.clubLabel")}:{" "}
            <strong className="font-medium text-[var(--jb-text-secondary)]">
              {activeClub?.code ?? (activeClubId ? activeClubId.slice(0, 8) : "NONE")}
            </strong>
          </span>
          <span>·</span>
          <span>
            {t("shell.themeLabel")}: {theme === "dark" ? t("shell.themeDark") : t("shell.themeLight")} ·{" "}
            {locale.toUpperCase()}
          </span>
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
