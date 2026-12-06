"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AdminShell } from "@/components/layout/admin-shell";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ApiError, apiRequest } from "@/lib/api/client";
import type { ClubView, DepartmentView, MemberOrganizationHistoryView, PositionView } from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";

export default function OrganizationPage() {
  const { activeClubId, isSuperAdmin, isClubWideAdmin } = useAuth();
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

  const historyQuery = useQuery({
    queryKey: ["org-history", activeClubId, targetMemberId],
    enabled: Boolean(activeClubId && targetMemberId.trim().length >= 32),
    queryFn: () =>
      apiRequest<MemberOrganizationHistoryView>(
        `/api/v1/clubs/${activeClubId}/members/${targetMemberId.trim()}/organization-history`,
      ),
  });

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
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Transfer failed"),
  });

  return (
    <AdminShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-white">Organization Management</h1>
          <p className="text-sm text-slate-400">
            Manage departments, position catalog, single-active-department transfers, and concurrent appointments.
          </p>
        </div>

        {feedback && (
          <div className="rounded-md border border-blue-500/30 bg-blue-500/10 px-4 py-2 text-sm text-blue-200">
            {feedback}
          </div>
        )}

        {isSuperAdmin && clubsQuery.data && (
          <Card>
            <CardHeader>
              <CardTitle>Registered Clubs (SUPER_ADMIN)</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-wrap gap-2">
              {clubsQuery.data.data.map((c) => (
                <Badge key={c.id} variant="default">
                  {c.code} — {c.name}
                </Badge>
              ))}
            </CardContent>
          </Card>
        )}

        <div className="grid gap-6 lg:grid-cols-2">
          <Card>
            <CardHeader>
              <CardTitle>Departments</CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
              {isClubWideAdmin && (
                <div className="flex gap-2">
                  <Input placeholder="Code (MYTHUAT)" value={deptCode} onChange={(e) => setDeptCode(e.target.value)} />
                  <Input placeholder="Name (Ban My Thuat)" value={deptName} onChange={(e) => setDeptName(e.target.value)} />
                  <Button onClick={() => createDeptMutation.mutate()}>Add</Button>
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
                      <TableCell className="font-mono text-xs">{d.code}</TableCell>
                      <TableCell>{d.name}</TableCell>
                      <TableCell>
                        <Badge variant="success">{d.status}</Badge>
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
                <div className="flex gap-2">
                  <Input placeholder="Code (DEPT_HEAD)" value={posCode} onChange={(e) => setPosCode(e.target.value)} />
                  <Input placeholder="Name" value={posName} onChange={(e) => setPosName(e.target.value)} />
                  <Select value={posScope} onChange={(e) => setPosScope(e.target.value as "CLUB" | "DEPARTMENT")} className="w-36">
                    <option value="CLUB">CLUB</option>
                    <option value="DEPARTMENT">DEPARTMENT</option>
                  </Select>
                  <Button onClick={() => createPosMutation.mutate()}>Add</Button>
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
                      <TableCell className="font-mono text-xs">{p.code}</TableCell>
                      <TableCell>{p.name}</TableCell>
                      <TableCell>
                        <Badge variant={p.scope === "CLUB" ? "default" : "secondary"}>{p.scope}</Badge>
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
            <CardDescription>Paste a member UUID to transfer departments atomically or view full history</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex flex-wrap gap-3 items-end">
              <div className="space-y-1 flex-1 min-w-64">
                <Label>Member ID (UUID)</Label>
                <Input placeholder="Member UUID..." value={targetMemberId} onChange={(e) => setTargetMemberId(e.target.value)} />
              </div>
              {isClubWideAdmin && (
                <>
                  <div className="space-y-1 w-64">
                    <Label>Target Department</Label>
                    <Select value={assignDeptId} onChange={(e) => setAssignDeptId(e.target.value)}>
                      <option value="">Choose department...</option>
                      {(deptsQuery.data?.data ?? []).map((d) => (
                        <option key={d.id} value={d.id}>
                          {d.name} ({d.code})
                        </option>
                      ))}
                    </Select>
                  </div>
                  <Button onClick={() => transferDeptMutation.mutate()} disabled={!assignDeptId || !targetMemberId}>
                    Assign / Transfer
                  </Button>
                </>
              )}
            </div>

            {historyQuery.data && (
              <div className="grid gap-4 md:grid-cols-2 text-xs">
                <div className="rounded-lg border border-slate-800 p-3 space-y-2">
                  <div className="font-semibold text-white">Department Assignments</div>
                  {historyQuery.data.department_assignments.map((a) => (
                    <div key={a.id} className="rounded bg-slate-950 p-2">
                      Dept: <span className="font-mono">{a.department_id}</span> —{" "}
                      {a.end_date ? "Closed" : "ACTIVE"}
                    </div>
                  ))}
                </div>
                <div className="rounded-lg border border-slate-800 p-3 space-y-2">
                  <div className="font-semibold text-white">Position Appointments</div>
                  {historyQuery.data.position_appointments.map((a) => (
                    <div key={a.id} className="rounded bg-slate-950 p-2">
                      {a.scope} Position <span className="font-mono">{a.position_id}</span> —{" "}
                      {a.end_date ? "Revoked" : "ACTIVE"}
                    </div>
                  ))}
                </div>
              </div>
            )}
          </CardContent>
        </Card>
      </div>
    </AdminShell>
  );
}
