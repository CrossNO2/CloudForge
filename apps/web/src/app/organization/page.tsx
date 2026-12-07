"use client";

import React, { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AdminShell } from "@/components/layout/admin-shell";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { FeedbackBanner } from "@/components/ui/feedback-banner";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ApiError, apiRequest } from "@/lib/api/client";
import type {
  ClubView,
  DepartmentView,
  MemberListPage,
  MemberOrganizationHistoryView,
  PositionView,
} from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";
import { cn } from "@/lib/utils";

export default function OrganizationPage() {
  const { activeClubId, isSuperAdmin, isClubWideAdmin, setActiveClubId } = useAuth();
  const queryClient = useQueryClient();

  const [deptCode, setDeptCode] = useState("");
  const [deptName, setDeptName] = useState("");
  const [posCode, setPosCode] = useState("");
  const [posName, setPosName] = useState("");
  const [posScope, setPosScope] = useState<"CLUB" | "DEPARTMENT">("DEPARTMENT");
  const [targetMemberId, setTargetMemberId] = useState("");
  const [assignDeptId, setAssignDeptId] = useState("");
  const [feedback, setFeedback] = useState<string | null>(null);

  const clubsQuery = useQuery({
    queryKey: ["clubs"],
    enabled: isSuperAdmin,
    queryFn: () => apiRequest<{ data: ClubView[] }>("/api/v1/clubs"),
  });

  const deptsQuery = useQuery({
    queryKey: ["departments", activeClubId],
    enabled: Boolean(activeClubId),
    queryFn: () => apiRequest<{ data: DepartmentView[] }>(`/api/v1/clubs/${activeClubId}/departments`),
  });

  const positionsQuery = useQuery({
    queryKey: ["positions", activeClubId],
    enabled: Boolean(activeClubId),
    queryFn: () => apiRequest<{ data: PositionView[] }>(`/api/v1/clubs/${activeClubId}/positions`),
  });

  const membersQuery = useQuery({
    queryKey: ["org-members-picker", activeClubId],
    enabled: Boolean(activeClubId),
    queryFn: () => apiRequest<MemberListPage>(`/api/v1/clubs/${activeClubId}/members?page=1&page_size=100`),
  });

  const historyQuery = useQuery({
    queryKey: ["org-history", activeClubId, targetMemberId],
    enabled: Boolean(activeClubId && targetMemberId.trim().length >= 32),
    queryFn: () =>
      apiRequest<MemberOrganizationHistoryView>(
        `/api/v1/clubs/${activeClubId}/members/${targetMemberId.trim()}/organization-history`,
      ),
  });

  const deptById = useMemo(
    () => new Map((deptsQuery.data?.data ?? []).map((d) => [d.id, `${d.code} — ${d.name}`])),
    [deptsQuery.data],
  );
  const posById = useMemo(
    () => new Map((positionsQuery.data?.data ?? []).map((p) => [p.id, `${p.code} — ${p.name}`])),
    [positionsQuery.data],
  );

  const createDeptMutation = useMutation({
    mutationFn: () =>
      apiRequest<DepartmentView>(`/api/v1/clubs/${activeClubId}/departments`, {
        method: "POST",
        body: JSON.stringify({ code: deptCode, name: deptName }),
      }),
    onSuccess: () => {
      setDeptCode("");
      setDeptName("");
      setFeedback("Department created.");
      queryClient.invalidateQueries({ queryKey: ["departments", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Failed to create department"),
  });

  const createPosMutation = useMutation({
    mutationFn: () =>
      apiRequest<PositionView>(`/api/v1/clubs/${activeClubId}/positions`, {
        method: "POST",
        body: JSON.stringify({ code: posCode, name: posName, scope: posScope }),
      }),
    onSuccess: () => {
      setPosCode("");
      setPosName("");
      setFeedback("Position created.");
      queryClient.invalidateQueries({ queryKey: ["positions", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Failed to create position"),
  });

  const transferDeptMutation = useMutation({
    mutationFn: () =>
      apiRequest(`/api/v1/clubs/${activeClubId}/members/${targetMemberId.trim()}/department-assignment`, {
        method: "POST",
        body: JSON.stringify({ department_id: assignDeptId, note: "Admin UI assignment/transfer" }),
      }),
    onSuccess: () => {
      setFeedback("Member department assigned/transferred atomically.");
      queryClient.invalidateQueries({ queryKey: ["org-history", activeClubId, targetMemberId] });
      queryClient.invalidateQueries({ queryKey: ["dashboard-overview", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Transfer failed"),
  });

  return (
    <AdminShell>
      <div className="space-y-5">
        <div className="border-b border-[var(--jb-border-subtle)] pb-4">
          <h1 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">Organization Management</h1>
          <p className="mt-0.5 text-xs text-[var(--jb-text-secondary)]">
            Manage departments, position catalog, single-active-department transfers, and concurrent appointments.
          </p>
        </div>

        <FeedbackBanner message={feedback} onDismiss={() => setFeedback(null)} />

        {isSuperAdmin && clubsQuery.data && (
          <Card>
            <CardHeader>
              <CardTitle>Registered Clubs (SUPER_ADMIN)</CardTitle>
              <CardDescription>Click a club below to switch your active workspace context</CardDescription>
            </CardHeader>
            <CardContent className="flex flex-wrap gap-2">
              {clubsQuery.data.data.map((c) => {
                const isSelected = c.id === activeClubId;
                return (
                  <button
                    key={c.id}
                    type="button"
                    onClick={() => setActiveClubId(c.id)}
                    className={cn(
                      "inline-flex cursor-pointer items-center gap-2 rounded-[6px] border px-3 py-1.5 text-xs font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jb-accent)]",
                      isSelected
                        ? "border-[var(--jb-accent)] bg-[var(--jb-selection)] text-[var(--jb-text)]"
                        : "border-[var(--jb-border)] bg-[var(--jb-surface-subtle)] text-[var(--jb-text-secondary)] hover:bg-[var(--jb-hover)] hover:text-[var(--jb-text)]",
                    )}
                  >
                    <span className="font-mono font-semibold">{c.code}</span>
                    <span>— {c.name}</span>
                    {isSelected && <Badge variant="default">Active</Badge>}
                  </button>
                );
              })}
            </CardContent>
          </Card>
        )}

        <div className="grid gap-5 lg:grid-cols-2">
          <Card>
            <CardHeader>
              <CardTitle>Departments</CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
              {isClubWideAdmin && (
                <div className="flex flex-wrap gap-2 sm:flex-nowrap">
                  <Input placeholder="Code (MYTHUAT)" value={deptCode} onChange={(e) => setDeptCode(e.target.value)} />
                  <Input placeholder="Name (Ban My Thuat)" value={deptName} onChange={(e) => setDeptName(e.target.value)} />
                  <Button onClick={() => createDeptMutation.mutate()} disabled={!deptCode || !deptName}>
                    Add
                  </Button>
                </div>
              )}
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Code</TableHead>
                    <TableHead>Name</TableHead>
                    <TableHead>Status</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(deptsQuery.data?.data ?? []).map((d) => (
                    <TableRow key={d.id}>
                      <TableCell className="font-mono text-xs font-medium">{d.code}</TableCell>
                      <TableCell>{d.name}</TableCell>
                      <TableCell>
                        <Badge variant={d.status === "ACTIVE" ? "success" : "secondary"}>{d.status}</Badge>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Positions Catalog</CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
              {isClubWideAdmin && (
                <div className="flex flex-wrap gap-2 sm:flex-nowrap">
                  <Input placeholder="Code (DEPT_HEAD)" value={posCode} onChange={(e) => setPosCode(e.target.value)} />
                  <Input placeholder="Name" value={posName} onChange={(e) => setPosName(e.target.value)} />
                  <Select value={posScope} onChange={(e) => setPosScope(e.target.value as "CLUB" | "DEPARTMENT")} className="w-36">
                    <option value="CLUB">CLUB</option>
                    <option value="DEPARTMENT">DEPARTMENT</option>
                  </Select>
                  <Button onClick={() => createPosMutation.mutate()} disabled={!posCode || !posName}>
                    Add
                  </Button>
                </div>
              )}
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Code</TableHead>
                    <TableHead>Name</TableHead>
                    <TableHead>Scope</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(positionsQuery.data?.data ?? []).map((p) => (
                    <TableRow key={p.id}>
                      <TableCell className="font-mono text-xs font-medium">{p.code}</TableCell>
                      <TableCell>{p.name}</TableCell>
                      <TableCell>
                        <Badge variant={p.scope === "CLUB" ? "purple" : "secondary"}>{p.scope}</Badge>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        </div>

        <Card>
          <CardHeader>
            <CardTitle>Member Department Assignment &amp; Organization History</CardTitle>
            <CardDescription>Select a club member by code and name to transfer departments or inspect history</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex flex-wrap gap-3 items-end">
              <div className="space-y-1 flex-1 min-w-64">
                <Label htmlFor="org-member-picker">Member</Label>
                <Select
                  id="org-member-picker"
                  value={targetMemberId}
                  onChange={(e) => setTargetMemberId(e.target.value)}
                >
                  <option value="">Choose member...</option>
                  {(membersQuery.data?.data ?? []).map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.member_code} — {m.full_name} ({m.status})
                    </option>
                  ))}
                </Select>
              </div>
              {isClubWideAdmin && (
                <>
                  <div className="space-y-1 w-64">
                    <Label htmlFor="org-dept-picker">Target Department</Label>
                    <Select id="org-dept-picker" value={assignDeptId} onChange={(e) => setAssignDeptId(e.target.value)}>
                      <option value="">Choose department...</option>
                      {(deptsQuery.data?.data ?? []).map((d) => (
                        <option key={d.id} value={d.id}>
                          {d.name} ({d.code})
                        </option>
                      ))}
                    </Select>
                  </div>
                  <Button
                    onClick={() => transferDeptMutation.mutate()}
                    disabled={!assignDeptId || !targetMemberId || transferDeptMutation.isPending}
                  >
                    Assign / Transfer
                  </Button>
                </>
              )}
            </div>

            {historyQuery.data && (
              <div className="grid gap-4 md:grid-cols-2 text-xs">
                <div className="rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] p-3 space-y-2">
                  <div className="font-semibold text-[var(--jb-text)]">Department Assignments</div>
                  {historyQuery.data.department_assignments.length === 0 ? (
                    <div className="text-[var(--jb-text-muted)]">No department assignments recorded</div>
                  ) : (
                    historyQuery.data.department_assignments.map((a) => (
                      <div
                        key={a.id}
                        className="flex items-center justify-between rounded-[5px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface)] p-2"
                      >
                        <span className="font-medium">{deptById.get(a.department_id) ?? a.department_id}</span>
                        <Badge variant={a.end_date ? "secondary" : "success"}>
                          {a.end_date ? "Closed" : "ACTIVE"}
                        </Badge>
                      </div>
                    ))
                  )}
                </div>
                <div className="rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] p-3 space-y-2">
                  <div className="font-semibold text-[var(--jb-text)]">Position Appointments</div>
                  {historyQuery.data.position_appointments.length === 0 ? (
                    <div className="text-[var(--jb-text-muted)]">No position appointments recorded</div>
                  ) : (
                    historyQuery.data.position_appointments.map((a) => (
                      <div
                        key={a.id}
                        className="flex items-center justify-between rounded-[5px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface)] p-2"
                      >
                        <span className="font-medium">
                          {a.scope}: {posById.get(a.position_id) ?? a.position_id}
                        </span>
                        <Badge variant={a.end_date ? "secondary" : "success"}>
                          {a.end_date ? "Revoked" : "ACTIVE"}
                        </Badge>
                      </div>
                    ))
                  )}
                </div>
              </div>
            )}
          </CardContent>
        </Card>
      </div>
    </AdminShell>
  );
}
