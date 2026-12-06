"use client";

import React from "react";
import { useQuery } from "@tanstack/react-query";
import { AdminShell } from "@/components/layout/admin-shell";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { apiRequest } from "@/lib/api/client";
import type { DashboardOverviewResponse } from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";

export default function DashboardPage() {
  const { activeClubId } = useAuth();

  const { data, isLoading, error } = useQuery({
    queryKey: ["dashboard-overview", activeClubId],
    enabled: Boolean(activeClubId),
    queryFn: () => apiRequest<DashboardOverviewResponse>(`/api/v1/clubs/${activeClubId}/dashboard/overview`),
  });

  return (
    <AdminShell>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h1 className="text-2xl font-bold tracking-tight text-white">Club Operations Dashboard</h1>
            <p className="text-sm text-slate-400">
              Real-time PostgreSQL aggregations across members, organization, events, and attendance.
            </p>
          </div>
          {data?.scoped_department_id && (
            <Badge variant="warning">Department Scoped: {data.scoped_department_id}</Badge>
          )}
        </div>

        {!activeClubId && (
          <Card>
            <CardContent className="pt-5 text-sm text-slate-400">
              No club_id bound to your current account roles. Use SUPER_ADMIN in Organization or Accounts to provision a club.
            </CardContent>
          </Card>
        )}

        {isLoading && <p className="text-sm text-slate-400">Loading real-time statistics...</p>}
        {error && <p className="text-sm text-red-400">Failed to load dashboard: {(error as Error).message}</p>}

        {data && (
          <>
            <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
              <Card>
                <CardHeader>
                  <CardDescription>Total Members</CardDescription>
                  <CardTitle className="text-3xl font-bold text-white">{data.members.total}</CardTitle>
                </CardHeader>
                <CardContent className="text-xs text-slate-400 flex flex-wrap gap-2">
                  <Badge variant="success">Active: {data.members.active}</Badge>
                  <Badge variant="secondary">Alumni: {data.members.alumni}</Badge>
                  {data.members.missing_from_source > 0 && (
                    <Badge variant="warning">Missing Sync: {data.members.missing_from_source}</Badge>
                  )}
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <CardDescription>Organization Structure</CardDescription>
                  <CardTitle className="text-3xl font-bold text-white">
                    {data.organization.active_departments} Depts
                  </CardTitle>
                </CardHeader>
                <CardContent className="text-xs text-slate-400">
                  {data.organization.positions_count} defined leadership positions
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <CardDescription>Events &amp; Registrations</CardDescription>
                  <CardTitle className="text-3xl font-bold text-white">{data.events.total} Events</CardTitle>
                </CardHeader>
                <CardContent className="text-xs text-slate-400 flex flex-wrap gap-2">
                  <Badge variant="default">Published: {data.events.published}</Badge>
                  <Badge variant="secondary">Registrations: {data.events.registered_participations}</Badge>
                </CardContent>
              </Card>

              <Card>
                <CardHeader>
                  <CardDescription>Attendance Rate</CardDescription>
                  <CardTitle className="text-3xl font-bold text-white">
                    {(data.attendance.attendance_rate * 100).toFixed(1)}%
                  </CardTitle>
                </CardHeader>
                <CardContent className="text-xs text-slate-400">
                  {data.attendance.present_count} Present / {data.attendance.absent_count} Absent /{" "}
                  {data.attendance.excused_count} Excused ({data.attendance.total_sessions} sessions)
                </CardContent>
              </Card>
            </div>

            <div className="grid gap-6 lg:grid-cols-2">
              <Card>
                <CardHeader>
                  <CardTitle>Department Breakdown</CardTitle>
                  <CardDescription>Read-projection member counts per department</CardDescription>
                </CardHeader>
                <CardContent>
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>Department</TableHead>
                        <TableHead className="text-right">Members</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {data.department_breakdown.length === 0 ? (
                        <TableRow>
                          <TableCell colSpan={2} className="text-center text-slate-400">
                            No members assigned yet
                          </TableCell>
                        </TableRow>
                      ) : (
                        data.department_breakdown.map((row, idx) => (
                          <TableRow key={row.department_id ?? `unassigned-${idx}`}>
                            <TableCell className="font-medium text-white">{row.department_name}</TableCell>
                            <TableCell className="text-right">{row.member_count}</TableCell>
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
                  <div className="flex flex-wrap gap-2">
                    {data.university_cohorts.map((c) => (
                      <Badge key={c.code} variant="secondary">
                        Uni {c.code} ({c.label}): {c.member_count}
                      </Badge>
                    ))}
                  </div>
                  <div className="flex flex-wrap gap-2">
                    {data.club_cohorts.map((c) => (
                      <Badge key={c.code} variant="default">
                        Club {c.code} ({c.label}): {c.member_count}
                      </Badge>
                    ))}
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
