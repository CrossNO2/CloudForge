"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { AdminShell } from "@/components/layout/admin-shell";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ApiError, apiRequest } from "@/lib/api/client";
import type { MemberListPage, MemberStatus, MemberView, StatusHistoryView } from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";

const createMemberSchema = z.object({
  member_code: z.string().min(1, "Member code is required").max(50),
  full_name: z.string().min(2, "Full name must be at least 2 characters").max(150),
  email: z.string().email("Invalid email").optional().or(z.literal("")),
  phone: z.string().max(30).optional().or(z.literal("")),
});

type CreateMemberValues = z.infer<typeof createMemberSchema>;

const transitionSchema = z.object({
  to_status: z.enum(["ACTIVE", "SUSPENDED", "ON_LEAVE", "ALUMNI", "INACTIVE", "REJOINED"]),
  reason: z.string().min(2, "Transition reason is required"),
});

type TransitionValues = z.infer<typeof transitionSchema>;

export default function MembersPage() {
  const { activeClubId, isClubWideAdmin } = useAuth();
  const queryClient = useQueryClient();

  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [missingOnly, setMissingOnly] = useState(false);
  const [selectedMemberId, setSelectedMemberId] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<string | null>(null);

  const membersQuery = useQuery({
    queryKey: ["members", activeClubId, search, statusFilter, missingOnly],
    enabled: Boolean(activeClubId),
    queryFn: () => {
      const params = new URLSearchParams();
      if (search.trim()) params.set("q", search.trim());
      if (statusFilter) params.set("status", statusFilter);
      if (missingOnly) params.set("missing_from_source", "true");
      params.set("page", "1");
      params.set("page_size", "50");
      return apiRequest<MemberListPage>(`/api/v1/clubs/${activeClubId}/members?${params.toString()}`);
    },
  });

  const historyQuery = useQuery({
    queryKey: ["member-history", activeClubId, selectedMemberId],
    enabled: Boolean(activeClubId && selectedMemberId),
    queryFn: () =>
      apiRequest<{ data: StatusHistoryView[] }>(
        `/api/v1/clubs/${activeClubId}/members/${selectedMemberId}/status-history`,
      ),
  });

  const createForm = useForm<CreateMemberValues>({
    resolver: zodResolver(createMemberSchema),
  });

  const transitionForm = useForm<TransitionValues>({
    resolver: zodResolver(transitionSchema),
    defaultValues: { to_status: "ON_LEAVE", reason: "" },
  });

  const createMutation = useMutation({
    mutationFn: (values: CreateMemberValues) =>
      apiRequest<MemberView>(`/api/v1/clubs/${activeClubId}/members`, {
        method: "POST",
        body: JSON.stringify({
          member_code: values.member_code,
          full_name: values.full_name,
          email: values.email || undefined,
          phone: values.phone || undefined,
        }),
      }),
    onSuccess: () => {
      createForm.reset();
      setFeedback("Member created successfully.");
      queryClient.invalidateQueries({ queryKey: ["members", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Create failed"),
  });

  const transitionMutation = useMutation({
    mutationFn: (values: TransitionValues) =>
      apiRequest<MemberView>(`/api/v1/clubs/${activeClubId}/members/${selectedMemberId}/status`, {
        method: "POST",
        body: JSON.stringify(values),
      }),
    onSuccess: () => {
      transitionForm.reset({ to_status: "ACTIVE", reason: "" });
      setFeedback("Member status transitioned.");
      queryClient.invalidateQueries({ queryKey: ["members", activeClubId] });
      queryClient.invalidateQueries({ queryKey: ["member-history", activeClubId, selectedMemberId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Transition failed"),
  });

  return (
    <AdminShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-white">Member Management</h1>
          <p className="text-sm text-slate-400">
            Search club members, create profiles, inspect missing-from-source flags, and manage lifecycle history.
          </p>
        </div>

        {feedback && (
          <div className="rounded-md border border-blue-500/30 bg-blue-500/10 px-4 py-2 text-sm text-blue-200">
            {feedback}
          </div>
        )}

        <div className="grid gap-6 lg:grid-cols-3">
          <Card className="lg:col-span-2">
            <CardHeader>
              <CardTitle>Member Directory</CardTitle>
              <CardDescription>Scoped automatically to your club or department role</CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="flex flex-wrap gap-3">
                <Input
                  placeholder="Search member_code, full_name, email..."
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  className="max-w-xs"
                />
                <Select
                  value={statusFilter}
                  onChange={(e) => setStatusFilter(e.target.value)}
                  className="w-40"
                >
                  <option value="">All statuses</option>
                  {(["ACTIVE", "SUSPENDED", "ON_LEAVE", "ALUMNI", "INACTIVE", "REJOINED"] as MemberStatus[]).map(
                    (st) => (
                      <option key={st} value={st}>
                        {st}
                      </option>
                    ),
                  )}
                </Select>
                <label className="flex items-center gap-2 text-xs text-slate-300">
                  <input
                    type="checkbox"
                    checked={missingOnly}
                    onChange={(e) => setMissingOnly(e.target.checked)}
                  />
                  Missing from spreadsheet
                </label>
              </div>

              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Code</TableHead>
                    <TableHead>Full Name</TableHead>
                    <TableHead>Email</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead className="text-right">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {membersQuery.isLoading ? (
                    <TableRow>
                      <TableCell colSpan={5} className="text-center text-slate-400">
                        Loading members...
                      </TableCell>
                    </TableRow>
                  ) : (membersQuery.data?.data ?? []).length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={5} className="text-center text-slate-400">
                        No matching members found
                      </TableCell>
                    </TableRow>
                  ) : (
                    (membersQuery.data?.data ?? []).map((m) => (
                      <TableRow key={m.id}>
                        <TableCell className="font-mono text-xs text-white">{m.member_code}</TableCell>
                        <TableCell className="font-medium text-white">{m.full_name}</TableCell>
                        <TableCell className="text-slate-300">{m.email ?? "—"}</TableCell>
                        <TableCell>
                          <div className="flex flex-wrap gap-1">
                            <Badge variant={m.status === "ACTIVE" ? "success" : "secondary"}>{m.status}</Badge>
                            {m.missing_from_source && <Badge variant="warning">Missing Sync</Badge>}
                          </div>
                        </TableCell>
                        <TableCell className="text-right">
                          <Button variant="ghost" size="sm" onClick={() => setSelectedMemberId(m.id)}>
                            History / Status
                          </Button>
                        </TableCell>
                      </TableRow>
                    ))
                  )}
                </TableBody>
              </Table>
            </CardContent>
          </Card>

          <div className="space-y-6">
            <Card>
              <CardHeader>
                <CardTitle>Add Member</CardTitle>
                <CardDescription>Validates unique member_code in club scope</CardDescription>
              </CardHeader>
              <CardContent>
                <form onSubmit={createForm.handleSubmit((v) => createMutation.mutate(v))} className="space-y-3">
                  <div className="space-y-1">
                    <Label htmlFor="member_code">Member Code</Label>
                    <Input id="member_code" placeholder="CF001" {...createForm.register("member_code")} />
                    {createForm.formState.errors.member_code && (
                      <p className="text-xs text-red-400">{createForm.formState.errors.member_code.message}</p>
                    )}
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="full_name">Full Name</Label>
                    <Input id="full_name" placeholder="Nguyen Van A" {...createForm.register("full_name")} />
                    {createForm.formState.errors.full_name && (
                      <p className="text-xs text-red-400">{createForm.formState.errors.full_name.message}</p>
                    )}
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="member_email">Email</Label>
                    <Input id="member_email" placeholder="a@hau.edu.vn" {...createForm.register("email")} />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="member_phone">Phone</Label>
                    <Input id="member_phone" placeholder="0901234567" {...createForm.register("phone")} />
                  </div>
                  <Button type="submit" className="w-full" disabled={createMutation.isPending}>
                    {createMutation.isPending ? "Creating..." : "Create Member"}
                  </Button>
                </form>
              </CardContent>
            </Card>

            {selectedMemberId && (
              <Card>
                <CardHeader>
                  <CardTitle>Lifecycle Status &amp; History</CardTitle>
                  <CardDescription className="font-mono text-xs">{selectedMemberId}</CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  {isClubWideAdmin && (
                    <form
                      onSubmit={transitionForm.handleSubmit((v) => transitionMutation.mutate(v))}
                      className="space-y-2 border-b border-slate-800 pb-4"
                    >
                      <Label>Transition Status</Label>
                      <Select {...transitionForm.register("to_status")}>
                        {(["ACTIVE", "SUSPENDED", "ON_LEAVE", "ALUMNI", "INACTIVE", "REJOINED"] as MemberStatus[]).map(
                          (st) => (
                            <option key={st} value={st}>
                              {st}
                            </option>
                          ),
                        )}
                      </Select>
                      <Input placeholder="Mandatory reason" {...transitionForm.register("reason")} />
                      <Button type="submit" size="sm" className="w-full" disabled={transitionMutation.isPending}>
                        Update Status
                      </Button>
                    </form>
                  )}

                  <div className="space-y-2 max-h-48 overflow-auto">
                    {(historyQuery.data?.data ?? []).map((h) => (
                      <div key={h.id} className="rounded-md bg-slate-950 p-2 text-xs">
                        <div className="font-medium text-white">
                          {h.from_status ?? "INIT"} → {h.to_status}
                        </div>
                        <div className="text-slate-400">{h.reason}</div>
                      </div>
                    ))}
                  </div>
                </CardContent>
              </Card>
            )}
          </div>
        </div>
      </div>
    </AdminShell>
  );
}
