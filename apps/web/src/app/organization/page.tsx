"use client";

import React, { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Building2, GitFork, Users } from "lucide-react";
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
import { useLocale } from "@/lib/i18n/locale";
import { cn } from "@/lib/utils";

type OrgTab = "chart" | "manage" | "transfer";

const DEPT_PILL_COLORS = [
  "bg-[#3574F0] text-white",
  "bg-[#16a34a] text-white",
  "bg-[#7c3aed] text-white",
  "bg-[#d97706] text-white",
];

function getInitials(name: string) {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "?";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return `${parts[0][0]}${parts[parts.length - 1][0]}`.toUpperCase();
}

export default function OrganizationPage() {
  const { activeClubId, activeClub, isSuperAdmin, isClubWideAdmin, setActiveClubId } = useAuth();
  const { t } = useLocale();
  const queryClient = useQueryClient();

  const [orgTab, setOrgTab] = useState<OrgTab>("chart");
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

  const membersByDept = useMemo(() => {
    const grouped = new Map<string, typeof membersQuery.data extends infer T ? T extends { data: infer D } ? D : never : never>();
    for (const m of membersQuery.data?.data ?? []) {
      const key = m.current_department_id || "__unassigned__";
      const existing = grouped.get(key) ?? [];
      existing.push(m);
      grouped.set(key, existing);
    }
    return grouped;
  }, [membersQuery.data]);

  const unassignedMembers = membersByDept.get("__unassigned__") ?? [];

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
      queryClient.invalidateQueries({ queryKey: ["dashboard-overview", activeClubId] });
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
      queryClient.invalidateQueries({ queryKey: ["org-members-picker", activeClubId] });
      queryClient.invalidateQueries({ queryKey: ["dashboard-overview", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Transfer failed"),
  });

  return (
    <AdminShell>
      <div className="space-y-5">
        <div className="border-b border-[var(--jb-border-subtle)] pb-4">
          <h1 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">{t("org.title")}</h1>
          <p className="mt-0.5 text-xs text-[var(--jb-text-secondary)]">{t("org.subtitle")}</p>

          {/* BordUp-inspired sub-navigation underlined tabs */}
          <div className="mt-4 -mb-4 flex flex-wrap gap-1">
            {(
              [
                { id: "chart", label: t("org.tab.chart"), icon: GitFork },
                { id: "manage", label: t("org.tab.manage"), icon: Building2 },
                { id: "transfer", label: t("org.tab.transfer"), icon: Users },
              ] as const
            ).map((tab) => {
              const Icon = tab.icon;
              const active = orgTab === tab.id;
              return (
                <button
                  key={tab.id}
                  type="button"
                  onClick={() => setOrgTab(tab.id)}
                  className={cn(
                    "inline-flex cursor-pointer items-center gap-1.5 border-b-2 px-3 py-2 text-xs font-medium transition-colors duration-150",
                    active
                      ? "border-b-[var(--jb-accent)] text-[var(--jb-accent)]"
                      : "border-b-transparent text-[var(--jb-text-secondary)] hover:text-[var(--jb-text)]",
                  )}
                >
                  <Icon className="h-3.5 w-3.5" />
                  <span>{tab.label}</span>
                </button>
              );
            })}
          </div>
        </div>

        <FeedbackBanner message={feedback} onDismiss={() => setFeedback(null)} />

        {isSuperAdmin && clubsQuery.data && (
          <Card>
            <CardHeader>
              <CardTitle>{t("org.clubsTitle")}</CardTitle>
              <CardDescription>{t("org.clubsDesc")}</CardDescription>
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

        {/* TAB 1: BordUp-inspired Visual Dotted-Grid Organization Chart */}
        {orgTab === "chart" && (
          <Card>
            <CardHeader>
              <CardTitle>{t("org.chartTitle")}</CardTitle>
              <CardDescription>{t("org.chartDesc")}</CardDescription>
            </CardHeader>
            <CardContent>
              <div className="bg-dot-grid rounded-[8px] border border-[var(--jb-border-subtle)] p-6 overflow-x-auto">
                <div className="flex min-w-[600px] flex-col items-center">
                  {/* Root Club Card */}
                  <div className="flex items-center gap-3 rounded-[10px] border border-[var(--jb-border)] bg-[var(--jb-surface)] px-4 py-3 shadow-sm">
                    <div className="flex h-9 w-9 items-center justify-center rounded-[8px] bg-gradient-to-br from-[#3574F0] to-[#6B5CE7] font-mono text-xs font-bold text-white">
                      {activeClub?.code?.slice(0, 3) ?? "CF"}
                    </div>
                    <div>
                      <div className="text-sm font-bold text-[var(--jb-text)]">
                        {activeClub?.name ?? "Active Club"}
                      </div>
                      <div className="font-mono text-[11px] text-[var(--jb-text-secondary)]">
                        {activeClub?.code ?? activeClubId.slice(0, 8)} · {(membersQuery.data?.data ?? []).length}{" "}
                        members
                      </div>
                    </div>
                  </div>

                  {/* Vertical Stem + Horizontal Branch Rail */}
                  <div className="h-6 w-px bg-[var(--jb-border)]" />
                  <div className="h-px w-4/5 bg-[var(--jb-border)]" />

                  {/* Department Columns */}
                  <div className="grid w-full gap-5 pt-4 md:grid-cols-2 lg:grid-cols-3">
                    {(deptsQuery.data?.data ?? []).map((dept, idx) => {
                      const deptMembers = membersByDept.get(dept.id) ?? [];
                      const pillColor = DEPT_PILL_COLORS[idx % DEPT_PILL_COLORS.length];
                      return (
                        <div key={dept.id} className="flex flex-col items-center">
                          <div className="h-3 w-px bg-[var(--jb-border)] -mt-4 mb-1" />
                          <div
                            className={cn(
                              "w-full rounded-full px-3.5 py-1.5 text-center text-xs font-semibold shadow-xs",
                              pillColor,
                            )}
                          >
                            {dept.name} ({deptMembers.length})
                          </div>

                          <div className="mt-3 w-full space-y-2 border-l-2 border-[var(--jb-border)] pl-3">
                            {deptMembers.length === 0 ? (
                              <div className="rounded-[6px] border border-dashed border-[var(--jb-border)] bg-[var(--jb-surface)]/80 px-3 py-2 text-xs text-[var(--jb-text-muted)]">
                                {t("org.noMembersInDept")}
                              </div>
                            ) : (
                              deptMembers.map((m) => (
                                <button
                                  key={m.id}
                                  type="button"
                                  onClick={() => {
                                    setTargetMemberId(m.id);
                                    setOrgTab("transfer");
                                  }}
                                  className="flex w-full cursor-pointer items-center gap-2.5 rounded-[8px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface)] p-2.5 text-left shadow-xs transition-colors duration-150 hover:border-[var(--jb-accent)] hover:bg-[var(--jb-hover)]"
                                >
                                  <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-[var(--jb-accent-tint)] font-mono text-[11px] font-bold text-[var(--jb-accent)]">
                                    {getInitials(m.full_name)}
                                  </span>
                                  <div className="min-w-0 flex-1">
                                    <div className="truncate text-xs font-semibold text-[var(--jb-text)]">
                                      {m.full_name}
                                    </div>
                                    <div className="truncate font-mono text-[11px] text-[var(--jb-text-secondary)]">
                                      {m.member_code} · {m.status}
                                    </div>
                                  </div>
                                </button>
                              ))
                            )}
                          </div>
                        </div>
                      );
                    })}

                    {unassignedMembers.length > 0 && (
                      <div className="flex flex-col items-center">
                        <div className="h-3 w-px bg-[var(--jb-border)] -mt-4 mb-1" />
                        <div className="w-full rounded-full border border-[var(--jb-border)] bg-[var(--jb-chrome)] px-3.5 py-1.5 text-center text-xs font-semibold text-[var(--jb-text-secondary)]">
                          {t("org.unassigned")} ({unassignedMembers.length})
                        </div>
                        <div className="mt-3 w-full space-y-2 border-l-2 border-[var(--jb-border)] pl-3">
                          {unassignedMembers.map((m) => (
                            <button
                              key={m.id}
                              type="button"
                              onClick={() => {
                                setTargetMemberId(m.id);
                                setOrgTab("transfer");
                              }}
                              className="flex w-full cursor-pointer items-center gap-2.5 rounded-[8px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface)] p-2.5 text-left shadow-xs hover:border-[var(--jb-accent)]"
                            >
                              <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-[var(--jb-surface-subtle)] font-mono text-[11px] font-bold text-[var(--jb-text-secondary)]">
                                {getInitials(m.full_name)}
                              </span>
                              <div className="min-w-0 flex-1">
                                <div className="truncate text-xs font-semibold text-[var(--jb-text)]">
                                  {m.full_name}
                                </div>
                                <div className="truncate font-mono text-[11px] text-[var(--jb-text-secondary)]">
                                  {m.member_code}
                                </div>
                              </div>
                            </button>
                          ))}
                        </div>
                      </div>
                    )}
                  </div>
                </div>
              </div>
            </CardContent>
          </Card>
        )}

        {/* TAB 2: Departments & Positions */}
        {orgTab === "manage" && (
          <div className="grid gap-5 lg:grid-cols-2">
            <Card>
              <CardHeader>
                <CardTitle>{t("org.deptsTitle")}</CardTitle>
              </CardHeader>
              <CardContent className="space-y-4">
                {isClubWideAdmin && (
                  <div className="flex flex-wrap gap-2 sm:flex-nowrap">
                    <Input placeholder="Code (MYTHUAT)" value={deptCode} onChange={(e) => setDeptCode(e.target.value)} />
                    <Input placeholder="Name (Ban My Thuat)" value={deptName} onChange={(e) => setDeptName(e.target.value)} />
                    <Button onClick={() => createDeptMutation.mutate()} disabled={!deptCode || !deptName}>
                      {t("org.add")}
                    </Button>
                  </div>
                )}
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{t("org.col.code")}</TableHead>
                      <TableHead>{t("org.col.name")}</TableHead>
                      <TableHead>{t("org.col.status")}</TableHead>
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
                <CardTitle>{t("org.posTitle")}</CardTitle>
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
                      {t("org.add")}
                    </Button>
                  </div>
                )}
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{t("org.col.code")}</TableHead>
                      <TableHead>{t("org.col.name")}</TableHead>
                      <TableHead>{t("org.col.scope")}</TableHead>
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
        )}

        {/* TAB 3: Member Transfer & History */}
        {orgTab === "transfer" && (
          <Card>
            <CardHeader>
              <CardTitle>{t("org.transferTitle")}</CardTitle>
              <CardDescription>{t("org.transferDesc")}</CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="flex flex-wrap gap-3 items-end">
                <div className="space-y-1 flex-1 min-w-64">
                  <Label htmlFor="org-member-picker">{t("org.memberLabel")}</Label>
                  <Select
                    id="org-member-picker"
                    value={targetMemberId}
                    onChange={(e) => setTargetMemberId(e.target.value)}
                  >
                    <option value="">{t("org.chooseMember")}</option>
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
                      <Label htmlFor="org-dept-picker">{t("org.targetDeptLabel")}</Label>
                      <Select id="org-dept-picker" value={assignDeptId} onChange={(e) => setAssignDeptId(e.target.value)}>
                        <option value="">{t("org.chooseDept")}</option>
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
                      {t("org.transferBtn")}
                    </Button>
                  </>
                )}
              </div>

              {historyQuery.data && (
                <div className="grid gap-4 md:grid-cols-2 text-xs">
                  <div className="rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] p-3 space-y-2">
                    <div className="font-semibold text-[var(--jb-text)]">{t("org.deptAssignments")}</div>
                    {historyQuery.data.department_assignments.length === 0 ? (
                      <div className="text-[var(--jb-text-muted)]">{t("org.noAssignments")}</div>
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
                    <div className="font-semibold text-[var(--jb-text)]">{t("org.posAppointments")}</div>
                    {historyQuery.data.position_appointments.length === 0 ? (
                      <div className="text-[var(--jb-text-muted)]">{t("org.noAppointments")}</div>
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
        )}
      </div>
    </AdminShell>
  );
}
