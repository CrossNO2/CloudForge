"use client";

import React from "react";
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

export default function DashboardPage() {
  const { activeClubId, activeClub } = useAuth();

  const { data, isLoading, error } = useQuery({
    queryKey: ["dashboard-overview", activeClubId],
    enabled: Boolean(activeClubId),
    queryFn: () => apiRequest<DashboardOverviewResponse>(`/api/v1/clubs/${activeClubId}/dashboard/overview`),
  });

  const maxDeptCount = data
    ? Math.max(1, ...data.department_breakdown.map((d) => d.member_count))
    : 1;

  const attendanceTotal = data
    ? Math.max(1, data.attendance.present_count + data.attendance.absent_count + data.attendance.excused_count)
    : 1;

  return (
    <AdminShell>
      <div className="space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--jb-border-subtle)] pb-4">
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">
                Club Operations Dashboard
              </h1>
              {activeClub && (
                <Badge variant="default" className="font-mono">
                  {activeClub.code}
                </Badge>
              )}
            </div>
            <p className="mt-0.5 text-xs text-[var(--jb-text-secondary)]">
              Real-time PostgreSQL aggregations across members, organization, events, and attendance.
            </p>
          </div>
          <div className="flex items-center gap-2">
            {data?.scoped_department_id && (
              <Badge variant="warning" className="font-mono">
                Department Scoped: {data.scoped_department_id}
              </Badge>
            )}
            {data?.generated_at && (
              <span className="hidden font-mono text-[11px] text-[var(--jb-text-muted)] sm:inline">
                Synced {new Date(data.generated_at).toLocaleTimeString()}
              </span>
            )}
          </div>
        </div>

        {!activeClubId && (
          <Card>
            <CardContent className="pt-4 text-xs text-[var(--jb-text-secondary)]">
              No club_id bound to your current account roles. Use SUPER_ADMIN in Organization or Accounts to provision a club.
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
            <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
              <Card className="border-t-2 border-t-[var(--jb-accent)]">
                <CardHeader className="pb-2">
                  <div className="flex items-center justify-between">
                    <CardDescription>Total Members</CardDescription>
                    <Users className="h-4 w-4 text-[var(--jb-accent)]" />
                  </div>
                  <CardTitle className="font-mono text-2xl font-bold tabular-nums text-[var(--jb-text)]">
                    {data.members.total}
                  </CardTitle>
                </CardHeader>
                <CardContent className="flex flex-wrap items-center justify-between gap-2 text-xs">
                  <div className="flex flex-wrap gap-1.5">
                    <Badge variant="success">Active: {data.members.active}</Badge>
                    <Badge variant="secondary">Alumni: {data.members.alumni}</Badge>
                    {data.members.missing_from_source > 0 && (
                      <Badge variant="warning">Missing Sync: {data.members.missing_from_source}</Badge>
                    )}
                  </div>
                  <Link
                    href="/members"
                    className="inline-flex items-center gap-1 text-[11px] font-medium text-[var(--jb-accent)] hover:underline"
                  >
                    Directory <ArrowRight className="h-3 w-3" />
                  </Link>
                </CardContent>
              </Card>

              <Card className="border-t-2 border-t-[var(--jb-purple-text)]">
                <CardHeader className="pb-2">
                  <div className="flex items-center justify-between">
                    <CardDescription>Organization Structure</CardDescription>
                    <Building2 className="h-4 w-4 text-[var(--jb-purple-text)]" />
                  </div>
                  <CardTitle className="font-mono text-2xl font-bold tabular-nums text-[var(--jb-text)]">
                    {data.organization.active_departments} Depts
                  </CardTitle>
                </CardHeader>
                <CardContent className="flex items-center justify-between gap-2 text-xs text-[var(--jb-text-secondary)]">
                  <span>{data.organization.positions_count} defined positions</span>
                  <Link
                    href="/organization"
                    className="inline-flex items-center gap-1 text-[11px] font-medium text-[var(--jb-accent)] hover:underline"
                  >
                    Structure <ArrowRight className="h-3 w-3" />
                  </Link>
                </CardContent>
              </Card>

              <Card className="border-t-2 border-t-[var(--jb-warning-text)]">
                <CardHeader className="pb-2">
                  <div className="flex items-center justify-between">
                    <CardDescription>Events &amp; Registrations</CardDescription>
                    <CalendarDays className="h-4 w-4 text-[var(--jb-warning-text)]" />
                  </div>
                  <CardTitle className="font-mono text-2xl font-bold tabular-nums text-[var(--jb-text)]">
                    {data.events.total} Events
                  </CardTitle>
                </CardHeader>
                <CardContent className="flex flex-wrap items-center justify-between gap-2 text-xs">
                  <div className="flex flex-wrap gap-1.5">
                    <Badge variant="default">Published: {data.events.published}</Badge>
                    <Badge variant="secondary">Reg: {data.events.registered_participations}</Badge>
                  </div>
                  <Link
                    href="/events"
                    className="inline-flex items-center gap-1 text-[11px] font-medium text-[var(--jb-accent)] hover:underline"
                  >
                    Events <ArrowRight className="h-3 w-3" />
                  </Link>
                </CardContent>
              </Card>

              <Card className="border-t-2 border-t-[var(--jb-success-text)]">
                <CardHeader className="pb-2">
                  <div className="flex items-center justify-between">
                    <CardDescription>Attendance Rate</CardDescription>
                    <CheckSquare className="h-4 w-4 text-[var(--jb-success-text)]" />
                  </div>
                  <CardTitle className="font-mono text-2xl font-bold tabular-nums text-[var(--jb-text)]">
                    {(data.attendance.attendance_rate * 100).toFixed(1)}%
                  </CardTitle>
                </CardHeader>
                <CardContent className="space-y-2 text-[11px] text-[var(--jb-text-secondary)]">
                  <div
                    className="flex h-1.5 w-full overflow-hidden rounded-full bg-[var(--jb-surface-subtle)]"
                    aria-label="Attendance status breakdown"
                  >
                    <div
                      style={{ width: `${(data.attendance.present_count / attendanceTotal) * 100}%` }}
                      className="bg-[var(--jb-success-text)]"
                      title={`Present: ${data.attendance.present_count}`}
                    />
                    <div
                      style={{ width: `${(data.attendance.excused_count / attendanceTotal) * 100}%` }}
                      className="bg-[var(--jb-warning-text)]"
                      title={`Excused: ${data.attendance.excused_count}`}
                    />
                    <div
                      style={{ width: `${(data.attendance.absent_count / attendanceTotal) * 100}%` }}
                      className="bg-[var(--jb-danger-text)]"
                      title={`Absent: ${data.attendance.absent_count}`}
                    />
                  </div>
                  <div className="flex items-center justify-between">
                    <span className="font-mono">
                      {data.attendance.present_count}P / {data.attendance.absent_count}A /{" "}
                      {data.attendance.excused_count}E ({data.attendance.total_sessions}s)
                    </span>
                    <Link
                      href="/attendance"
                      className="inline-flex items-center gap-1 font-medium text-[var(--jb-accent)] hover:underline"
                    >
                      Roll Call <ArrowRight className="h-3 w-3" />
                    </Link>
                  </div>
                </CardContent>
              </Card>
            </div>

            <div className="grid gap-4 lg:grid-cols-2">
              <Card>
                <CardHeader>
                  <CardTitle>Department Breakdown</CardTitle>
                  <CardDescription>Active member allocation across club departments</CardDescription>
                </CardHeader>
                <CardContent>
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>Department</TableHead>
                        <TableHead className="w-36">Distribution</TableHead>
                        <TableHead className="text-right">Members</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {data.department_breakdown.length === 0 ? (
                        <TableRow>
                          <TableCell colSpan={3} className="text-center text-xs text-[var(--jb-text-secondary)]">
                            No members assigned yet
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
                  <CardTitle>Cohort Distribution</CardTitle>
                  <CardDescription>University &amp; Club generational cohorts</CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  <div className="space-y-2">
                    <div className="text-[11px] font-semibold uppercase tracking-wider text-[var(--jb-text-muted)]">
                      University Cohorts
                    </div>
                    {data.university_cohorts.length === 0 ? (
                      <div className="text-xs text-[var(--jb-text-muted)]">No university cohorts recorded</div>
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
                      Club Generations
                    </div>
                    {data.club_cohorts.length === 0 ? (
                      <div className="text-xs text-[var(--jb-text-muted)]">No club cohorts recorded</div>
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
