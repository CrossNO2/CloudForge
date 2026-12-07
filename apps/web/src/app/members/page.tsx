"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Search, UserPlus } from "lucide-react";
import { AdminShell } from "@/components/layout/admin-shell";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { FeedbackBanner } from "@/components/ui/feedback-banner";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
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

function statusBadgeVariant(status: MemberStatus) {
  switch (status) {
    case "ACTIVE":
    case "REJOINED":
      return "success" as const;
    case "ON_LEAVE":
      return "warning" as const;
    case "SUSPENDED":
      return "destructive" as const;
    default:
      return "secondary" as const;
  }
}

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

  const selectedMember = (membersQuery.data?.data ?? []).find((m) => m.id === selectedMemberId) ?? null;

  return (
    <AdminShell>
      <div className="space-y-5">
        <div className="border-b border-[var(--jb-border-subtle)] pb-4">
          <h1 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">Member Management</h1>
          <p className="mt-0.5 text-xs text-[var(--jb-text-secondary)]">
            Search club members, create profiles, inspect missing-from-source flags, and manage lifecycle history.
          </p>
        </div>

        <FeedbackBanner message={feedback} onDismiss={() => setFeedback(null)} />

        <div className="grid gap-5 lg:grid-cols-3">
          <Card className="lg:col-span-2">
            <CardHeader>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <CardTitle>Member Directory</CardTitle>
                  <CardDescription>Scoped automatically to your active club or department</CardDescription>
                </div>
                {membersQuery.data?.pagination && (
                  <Badge variant="secondary" className="font-mono">
                    {membersQuery.data.pagination.total_items} total
                  </Badge>
                )}
              </div>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="flex flex-wrap items-center gap-2.5">
                <div className="relative flex-1 min-w-52 max-w-xs">
                  <Search className="pointer-events-none absolute top-2.5 left-2.5 h-4 w-4 text-[var(--jb-text-muted)]" />
                  <Input
                    aria-label="Search members"
                    placeholder="Search member_code, full_name, email..."
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    className="pl-8"
                  />
                </div>
                <Select
                  aria-label="Filter by status"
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
                <label className="flex cursor-pointer items-center gap-2 rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] px-2.5 py-1.5 text-xs text-[var(--jb-text-secondary)]">
                  <input
                    type="checkbox"
                    checked={missingOnly}
                    onChange={(e) => setMissingOnly(e.target.checked)}
                    className="cursor-pointer accent-[var(--jb-accent)]"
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
                    Array.from({ length: 3 }).map((_, idx) => (
                      <TableRow key={idx}>
                        <TableCell colSpan={5}>
                          <Skeleton className="h-5 w-full" />
                        </TableCell>
                      </TableRow>
                    ))
                  ) : (membersQuery.data?.data ?? []).length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={5} className="text-center text-xs text-[var(--jb-text-secondary)]">
                        No matching members found
                      </TableCell>
                    </TableRow>
                  ) : (
                    (membersQuery.data?.data ?? []).map((m) => (
                      <TableRow
                        key={m.id}
                        className={selectedMemberId === m.id ? "bg-[var(--jb-selection)]/40" : undefined}
                      >
                        <TableCell className="font-mono text-xs font-medium">{m.member_code}</TableCell>
                        <TableCell className="font-medium">{m.full_name}</TableCell>
                        <TableCell className="text-xs text-[var(--jb-text-secondary)]">{m.email ?? "—"}</TableCell>
                        <TableCell>
                          <div className="flex flex-wrap gap-1">
                            <Badge variant={statusBadgeVariant(m.status)}>{m.status}</Badge>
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

          <div className="space-y-5">
            <Card>
              <CardHeader>
                <div className="flex items-center gap-2">
                  <UserPlus className="h-4 w-4 text-[var(--jb-accent)]" />
                  <CardTitle>Add Member</CardTitle>
                </div>
                <CardDescription>Validates unique member_code in club scope</CardDescription>
              </CardHeader>
              <CardContent>
                <form onSubmit={createForm.handleSubmit((v) => createMutation.mutate(v))} className="space-y-3">
                  <div className="space-y-1">
                    <Label htmlFor="member_code">Member Code</Label>
                    <Input id="member_code" placeholder="CF001" {...createForm.register("member_code")} />
                    {createForm.formState.errors.member_code && (
                      <p role="alert" className="text-xs text-[var(--jb-danger-text)]">
                        {createForm.formState.errors.member_code.message}
                      </p>
                    )}
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="full_name">Full Name</Label>
                    <Input id="full_name" placeholder="Nguyen Van A" {...createForm.register("full_name")} />
                    {createForm.formState.errors.full_name && (
                      <p role="alert" className="text-xs text-[var(--jb-danger-text)]">
                        {createForm.formState.errors.full_name.message}
                      </p>
                    )}
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="member_email">Email</Label>
                    <Input id="member_email" placeholder="a@hau.edu.vn" {...createForm.register("email")} />
                    {createForm.formState.errors.email && (
                      <p role="alert" className="text-xs text-[var(--jb-danger-text)]">
                        {createForm.formState.errors.email.message}
                      </p>
                    )}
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
                  <CardDescription className="font-mono text-xs">
                    {selectedMember ? `${selectedMember.member_code} — ${selectedMember.full_name}` : selectedMemberId}
                  </CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                  {isClubWideAdmin && (
                    <form
                      onSubmit={transitionForm.handleSubmit((v) => transitionMutation.mutate(v))}
                      className="space-y-2 border-b border-[var(--jb-border-subtle)] pb-4"
                    >
                      <Label htmlFor="transition-status">Transition Status</Label>
                      <Select id="transition-status" {...transitionForm.register("to_status")}>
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

                  <div className="space-y-2 max-h-52 overflow-y-auto">
                    {(historyQuery.data?.data ?? []).length === 0 ? (
                      <div className="text-xs text-[var(--jb-text-muted)]">No status transitions logged yet</div>
                    ) : (
                      (historyQuery.data?.data ?? []).map((h) => (
                        <div
                          key={h.id}
                          className="rounded-[5px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] p-2 text-xs"
                        >
                          <div className="font-mono font-semibold text-[var(--jb-text)]">
                            {h.from_status ?? "INIT"} → {h.to_status}
                          </div>
                          <div className="mt-0.5 text-[var(--jb-text-secondary)]">{h.reason}</div>
                        </div>
                      ))
                    )}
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
