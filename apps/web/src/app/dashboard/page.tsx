"use client";

import React, { useMemo, useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { ArrowRight, Building2, CalendarDays, CheckSquare, Users } from "lucide-react";
import { AdminShell } from "@/components/layout/admin-shell";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { FeedbackBanner } from "@/components/ui/feedback-banner";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { apiRequest } from "@/lib/api/client";
import type { DashboardOverviewResponse } from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n/locale";
import { cn } from "@/lib/utils";

type ChartTab = "departments" | "uni" | "club";

export default function DashboardPage() {
  const { activeClubId, activeClub } = useAuth();
  const { t } = useLocale();
  const [chartTab, setChartTab] = useState<ChartTab>("departments");

  const { data, isLoading, error } = useQuery({
    queryKey: ["dashboard-overview", activeClubId],
    enabled: Boolean(activeClubId),
    queryFn: () => apiRequest<DashboardOverviewResponse>(`/api/v1/clubs/${activeClubId}/dashboard/overview`),
  });

  const chartBars = useMemo(() => {
    if (!data) return [];
    if (chartTab === "departments") {
      return data.department_breakdown.map((d) => ({
        label: d.department_name,
        count: d.member_count,
      }));
    }
    if (chartTab === "uni") {
      return data.university_cohorts.map((c) => ({
        label: c.code,
        count: c.member_count,
      }));
    }
    return data.club_cohorts.map((c) => ({
      label: c.code,
      count: c.member_count,
    }));
  }, [data, chartTab]);

  const maxBarValue = Math.max(1, ...chartBars.map((b) => b.count));
  const maxDeptCount = data
    ? Math.max(1, ...data.department_breakdown.map((d) => d.member_count))
    : 1;

  // SVG Donut math
  const ratePct = data ? Math.max(0, Math.min(100, data.attendance.attendance_rate * 100)) : 0;
  const radius = 50;
  const circumference = 2 * Math.PI * radius;
  const strokeDashoffset = circumference - (ratePct / 100) * circumference;

  return (
    <AdminShell>
      <div className="space-y-5">
        {/* Header */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--jb-border-subtle)] pb-4">
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">
                {t("dash.title")}
              </h1>
              {activeClub && (
                <Badge variant="default" className="font-mono">
                  {activeClub.code}
                </Badge>
              )}
            </div>
            <p className="mt-0.5 text-xs text-[var(--jb-text-secondary)]">{t("dash.subtitle")}</p>
          </div>
          <div className="flex items-center gap-2">
            {data?.scoped_department_id && (
              <Badge variant="warning" className="font-mono">
                Department Scoped: {data.scoped_department_id}
              </Badge>
            )}
            {data?.generated_at && (
              <span className="hidden font-mono text-[11px] text-[var(--jb-text-muted)] sm:inline">
                {t("dash.synced")} {new Date(data.generated_at).toLocaleTimeString()}
              </span>
            )}
          </div>
        </div>

        {!activeClubId && (
          <Card>
            <CardContent className="pt-4 text-xs text-[var(--jb-text-secondary)]">
              {t("dash.noClubNotice")}
            </CardContent>
          </Card>
        )}

        {error && (
          <FeedbackBanner
            tone="error"
            message={`Failed to load dashboard: ${(error as Error).message}`}
          />
        )}

        {isLoading && (
          <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
            {Array.from({ length: 4 }).map((_, i) => (
              <Card key={i}>
                <CardHeader>
                  <Skeleton className="h-3 w-24" />
                  <Skeleton className="mt-2 h-8 w-16" />
                </CardHeader>
                <CardContent>
                  <Skeleton className="h-4 w-32" />
                </CardContent>
              </Card>
            ))}
          </div>
        )}

        {data && (
          <>
            {/* Row 1: UBLOD-inspired 4 KPI cards with vivid rounded icon tiles */}
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              <Card>
                <CardContent className="p-4">
                  <div className="flex items-center gap-3.5">
                    <div
                      className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[10px] text-white shadow-xs"
                      style={{ backgroundColor: "var(--jb-tile-rose)" }}
                    >
                      <Users className="h-5 w-5" />
                    </div>
                    <div className="min-w-0 flex-1">
                      <div className="font-mono text-2xl font-bold tabular-nums leading-tight text-[var(--jb-text)]">
                        {data.members.total}
                      </div>
                      <div className="truncate text-xs text-[var(--jb-text-secondary)]">
                        {t("dash.kpi.members")}
                      </div>
                    </div>
                  </div>
                  <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-[var(--jb-border-subtle)] pt-2.5 text-[11px]">
                    <div className="flex flex-wrap gap-1.5">
                      <Badge variant="success">Active: {data.members.active}</Badge>
                      <Badge variant="secondary">Alumni: {data.members.alumni}</Badge>
                    </div>
                    <Link
                      href="/members"
                      className="inline-flex items-center gap-1 font-medium text-[var(--jb-accent)] hover:underline"
                    >
                      {t("dash.kpi.membersLink")} <ArrowRight className="h-3 w-3" />
                    </Link>
                  </div>
                </CardContent>
              </Card>

              <Card>
                <CardContent className="p-4">
                  <div className="flex items-center gap-3.5">
                    <div
                      className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[10px] text-white shadow-xs"
                      style={{ backgroundColor: "var(--jb-tile-amber)" }}
                    >
                      <Building2 className="h-5 w-5" />
                    </div>
                    <div className="min-w-0 flex-1">
                      <div className="font-mono text-2xl font-bold tabular-nums leading-tight text-[var(--jb-text)]">
                        {data.organization.active_departments} {t("dash.kpi.orgDepts")}
                      </div>
                      <div className="truncate text-xs text-[var(--jb-text-secondary)]">
                        {t("dash.kpi.org")}
                      </div>
                    </div>
                  </div>
                  <div className="mt-3 flex items-center justify-between gap-2 border-t border-[var(--jb-border-subtle)] pt-2.5 text-[11px] text-[var(--jb-text-secondary)]">
                    <span>
                      {data.organization.positions_count} {t("dash.kpi.orgPositions")}
                    </span>
                    <Link
                      href="/organization"
                      className="inline-flex items-center gap-1 font-medium text-[var(--jb-accent)] hover:underline"
                    >
                      {t("dash.kpi.orgLink")} <ArrowRight className="h-3 w-3" />
                    </Link>
                  </div>
                </CardContent>
              </Card>

              <Card>
                <CardContent className="p-4">
                  <div className="flex items-center gap-3.5">
                    <div
                      className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[10px] text-white shadow-xs"
                      style={{ backgroundColor: "var(--jb-tile-blue)" }}
                    >
                      <CalendarDays className="h-5 w-5" />
                    </div>
                    <div className="min-w-0 flex-1">
                      <div className="font-mono text-2xl font-bold tabular-nums leading-tight text-[var(--jb-text)]">
                        {data.events.total} {t("dash.kpi.eventsUnit")}
                      </div>
                      <div className="truncate text-xs text-[var(--jb-text-secondary)]">
                        {t("dash.kpi.events")}
                      </div>
                    </div>
                  </div>
                  <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-[var(--jb-border-subtle)] pt-2.5 text-[11px]">
                    <div className="flex flex-wrap gap-1.5">
                      <Badge variant="default">Published: {data.events.published}</Badge>
                      <Badge variant="secondary">Reg: {data.events.registered_participations}</Badge>
                    </div>
                    <Link
                      href="/events"
                      className="inline-flex items-center gap-1 font-medium text-[var(--jb-accent)] hover:underline"
                    >
                      {t("dash.kpi.eventsLink")} <ArrowRight className="h-3 w-3" />
                    </Link>
                  </div>
                </CardContent>
              </Card>

              <Card>
                <CardContent className="p-4">
                  <div className="flex items-center gap-3.5">
                    <div
                      className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[10px] text-white shadow-xs"
                      style={{ backgroundColor: "var(--jb-tile-green)" }}
                    >
                      <CheckSquare className="h-5 w-5" />
                    </div>
                    <div className="min-w-0 flex-1">
                      <div className="font-mono text-2xl font-bold tabular-nums leading-tight text-[var(--jb-text)]">
                        {ratePct.toFixed(1)}%
                      </div>
                      <div className="truncate text-xs text-[var(--jb-text-secondary)]">
                        {t("dash.kpi.attendance")}
                      </div>
                    </div>
                  </div>
                  <div className="mt-3 flex items-center justify-between gap-2 border-t border-[var(--jb-border-subtle)] pt-2.5 text-[11px] text-[var(--jb-text-secondary)]">
                    <span className="font-mono">
                      {data.attendance.present_count}P / {data.attendance.absent_count}A /{" "}
                      {data.attendance.excused_count}E
                    </span>
                    <Link
                      href="/attendance"
                      className="inline-flex items-center gap-1 font-medium text-[var(--jb-accent)] hover:underline"
                    >
                      {t("dash.kpi.attendanceLink")} <ArrowRight className="h-3 w-3" />
                    </Link>
                  </div>
                </CardContent>
              </Card>
            </div>

            {/* Row 2: UBLOD Vertical Pill Bar Chart (2/3) + Donut Ring (1/3) */}
            <div className="grid gap-4 lg:grid-cols-3">
              <Card className="lg:col-span-2">
                <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
                  <div>
                    <CardTitle>{t("dash.chart.title")}</CardTitle>
                    <CardDescription>{t("dash.chart.subtitle")}</CardDescription>
                  </div>
                  <div className="inline-flex rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] p-0.5 text-xs">
                    {(
                      [
                        { id: "departments", label: t("dash.chart.tabDepts") },
                        { id: "uni", label: t("dash.chart.tabUni") },
                        { id: "club", label: t("dash.chart.tabClub") },
                      ] as const
                    ).map((tab) => (
                      <button
                        key={tab.id}
                        type="button"
                        onClick={() => setChartTab(tab.id)}
                        className={cn(
                          "cursor-pointer rounded-[5px] px-2.5 py-1 text-xs font-medium transition-colors duration-150",
                          chartTab === tab.id
                            ? "bg-[var(--jb-surface)] text-[var(--jb-text)] shadow-xs"
                            : "text-[var(--jb-text-secondary)] hover:text-[var(--jb-text)]",
                        )}
                      >
                        {tab.label}
                      </button>
                    ))}
                  </div>
                </CardHeader>
                <CardContent>
                  {chartBars.length === 0 ? (
                    <div className="flex h-48 items-center justify-center rounded-[6px] border border-dashed border-[var(--jb-border-subtle)] text-xs text-[var(--jb-text-muted)]">
                      {t("dash.chart.empty")}
                    </div>
                  ) : (
                    <div className="flex h-52 items-end gap-4 rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] px-6 pt-8 pb-4">
                      {chartBars.map((bar) => {
                        const heightPct = Math.max(12, Math.round((bar.count / maxBarValue) * 100));
                        return (
                          <div
                            key={bar.label}
                            className="group flex flex-1 flex-col items-center justify-end gap-2 h-full"
                          >
                            <div className="relative flex w-full max-w-[52px] flex-1 items-end justify-center">
                              <div className="relative w-8 sm:w-10 rounded-t-full rounded-b-[6px] bg-[var(--jb-accent)]/20 transition-all duration-200 group-hover:bg-[var(--jb-accent)]/30 h-full flex items-end">
                                <div
                                  className="w-full rounded-t-full rounded-b-[6px] bg-[var(--jb-accent)] transition-all duration-300 group-hover:bg-[var(--jb-accent-hover)]"
                                  style={{ height: `${heightPct}%` }}
                                />
                              </div>
                              <span className="pointer-events-none absolute -top-6 rounded-[4px] border border-[var(--jb-border)] bg-[var(--jb-chrome)] px-1.5 py-0.5 font-mono text-[11px] font-semibold text-[var(--jb-text)] shadow-xs">
                                {bar.count}
                              </span>
                            </div>
                            <span
                              title={bar.label}
                              className="max-w-full truncate text-[11px] font-medium text-[var(--jb-text-secondary)]"
                            >
                              {bar.label}
                            </span>
                          </div>
                        );
                      })}
                    </div>
                  )}
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <CardTitle>{t("dash.donut.title")}</CardTitle>
                  <CardDescription>{t("dash.donut.subtitle")}</CardDescription>
                </CardHeader>
                <CardContent className="flex flex-col items-center justify-between gap-4">
                  <div className="relative flex h-36 w-36 items-center justify-center">
                    <svg className="h-36 w-36 -rotate-90" viewBox="0 0 120 120" aria-hidden="true">
                      <circle
                        cx="60"
                        cy="60"
                        r={radius}
                        fill="none"
                        stroke="var(--jb-surface-subtle)"
                        strokeWidth="12"
                      />
                      <circle
                        cx="60"
                        cy="60"
                        r={radius}
                        fill="none"
                        stroke="var(--jb-accent)"
                        strokeWidth="12"
                        strokeLinecap="round"
                        strokeDasharray={circumference}
                        strokeDashoffset={strokeDashoffset}
                      />
                    </svg>
                    <div className="absolute inset-0 flex flex-col items-center justify-center">
                      <span className="font-mono text-2xl font-bold tabular-nums text-[var(--jb-text)]">
                        {Math.round(ratePct)}%
                      </span>
                      <span className="text-[10px] font-medium uppercase tracking-wider text-[var(--jb-text-muted)]">
                        {t("dash.donut.present")}
                      </span>
                    </div>
                  </div>

                  <div className="grid w-full grid-cols-3 gap-2 border-t border-[var(--jb-border-subtle)] pt-3 text-center">
                    <div>
                      <div className="text-[10px] text-[var(--jb-text-muted)]">{t("dash.donut.present")}</div>
                      <div className="font-mono text-sm font-bold tabular-nums text-[var(--jb-success-text)]">
                        {data.attendance.present_count}
                      </div>
                    </div>
                    <div>
                      <div className="text-[10px] text-[var(--jb-text-muted)]">{t("dash.donut.absent")}</div>
                      <div className="font-mono text-sm font-bold tabular-nums text-[var(--jb-danger-text)]">
                        {data.attendance.absent_count}
                      </div>
                    </div>
                    <div>
                      <div className="text-[10px] text-[var(--jb-text-muted)]">{t("dash.donut.excused")}</div>
                      <div className="font-mono text-sm font-bold tabular-nums text-[var(--jb-warning-text)]">
                        {data.attendance.excused_count}
                      </div>
                    </div>
                  </div>
                </CardContent>
              </Card>
            </div>

            {/* Row 3: Department Breakdown Table + Cohort Distribution */}
            <div className="grid gap-4 lg:grid-cols-2">
              <Card>
                <CardHeader>
                  <CardTitle>{t("dash.deptTable.title")}</CardTitle>
                  <CardDescription>{t("dash.deptTable.subtitle")}</CardDescription>
                </CardHeader>
                <CardContent>
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>{t("dash.deptTable.colDept")}</TableHead>
                        <TableHead className="w-36">{t("dash.deptTable.colDist")}</TableHead>
                        <TableHead className="text-right">{t("dash.deptTable.colMembers")}</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {data.department_breakdown.length === 0 ? (
                        <TableRow>
                          <TableCell colSpan={3} className="text-center text-xs text-[var(--jb-text-secondary)]">
                            {t("dash.deptTable.empty")}
                          </TableCell>
                        </TableRow>
                      ) : (
                        data.department_breakdown.map((row, idx) => (
                          <TableRow key={row.department_id ?? `unassigned-${idx}`}>
                            <TableCell className="font-medium">{row.department_name}</TableCell>
                            <TableCell>
                              <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--jb-surface-subtle)]">
                                <div
                                  className="h-full rounded-full bg-[var(--jb-accent)]"
                                  style={{ width: `${Math.round((row.member_count / maxDeptCount) * 100)}%` }}
                                />
                              </div>
                            </TableCell>
                            <TableCell className="text-right font-mono tabular-nums font-semibold">
                              {row.member_count}
                            </TableCell>
                          </TableRow>
                        ))
                      )}
                    </TableBody>
                  </Table>
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <CardTitle>{t("dash.cohorts.title")}</CardTitle>
                  <CardDescription>{t("dash.cohorts.subtitle")}</CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  <div className="space-y-2">
                    <div className="text-[11px] font-semibold uppercase tracking-wider text-[var(--jb-text-muted)]">
                      {t("dash.cohorts.uniHeading")}
                    </div>
                    {data.university_cohorts.length === 0 ? (
                      <div className="text-xs text-[var(--jb-text-muted)]">{t("dash.cohorts.noUni")}</div>
                    ) : (
                      <div className="flex flex-wrap gap-2">
                        {data.university_cohorts.map((c) => (
                          <Badge key={c.code} variant="secondary" className="font-mono">
                            Uni {c.code} ({c.label}): {c.member_count}
                          </Badge>
                        ))}
                      </div>
                    )}
                  </div>

                  <div className="space-y-2 border-t border-[var(--jb-border-subtle)] pt-3">
                    <div className="text-[11px] font-semibold uppercase tracking-wider text-[var(--jb-text-muted)]">
                      {t("dash.cohorts.clubHeading")}
                    </div>
                    {data.club_cohorts.length === 0 ? (
                      <div className="text-xs text-[var(--jb-text-muted)]">{t("dash.cohorts.noClub")}</div>
                    ) : (
                      <div className="flex flex-wrap gap-2">
                        {data.club_cohorts.map((c) => (
                          <Badge key={c.code} variant="default" className="font-mono">
                            Club {c.code} ({c.label}): {c.member_count}
                          </Badge>
                        ))}
                      </div>
                    )}
                  </div>
                </CardContent>
              </Card>
            </div>
          </>
        )}
      </div>
    </AdminShell>
  );
}
