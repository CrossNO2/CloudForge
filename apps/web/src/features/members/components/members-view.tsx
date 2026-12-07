"use client";

import React, { useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { ArrowUpRight, Download, Search, UserPlus } from "lucide-react";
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
import { useLocale } from "@/lib/i18n/locale";
import { cn } from "@/lib/utils";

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

function getInitials(name: string) {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "?";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return `${parts[0][0]}${parts[parts.length - 1][0]}`.toUpperCase();
}

export function MembersView({
  initialPage,
  initialClubId,
}: {
  initialPage?: MemberListPage | null;
  initialClubId?: string | null;
}) {
  const { activeClubId, isClubWideAdmin } = useAuth();
  const { t } = useLocale();
  const queryClient = useQueryClient();

  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [missingOnly, setMissingOnly] = useState(false);
  const [selectedMemberId, setSelectedMemberId] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<string | null>(null);

  const isDefaultQuery = !search.trim() && !statusFilter && !missingOnly;

  const membersQuery = useQuery({
    queryKey: ["members", activeClubId, search, statusFilter, missingOnly],
    enabled: Boolean(activeClubId),
    initialData:
      isDefaultQuery && initialPage && initialClubId && initialClubId === activeClubId
        ? initialPage
        : undefined,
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
      queryClient.invalidateQueries({ queryKey: ["dashboard-overview", activeClubId] });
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
      queryClient.invalidateQueries({ queryKey: ["dashboard-overview", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Transition failed"),
  });

  const selectedMember = (membersQuery.data?.data ?? []).find((m) => m.id === selectedMemberId) ?? null;

  const exportCsv = () => {
    const rows = membersQuery.data?.data ?? [];
    if (rows.length === 0) return;
    const esc = (val: string | undefined) => `"${(val ?? "").replace(/"/g, '""')}"`;
    const csv = [
      ["member_code", "full_name", "email", "phone", "status", "missing_from_source"].join(","),
      ...rows.map((m) =>
        [
          esc(m.member_code),
          esc(m.full_name),
          esc(m.email),
          esc(m.phone),
          esc(m.status),
          String(m.missing_from_source),
        ].join(","),
      ),
    ].join("\n");
    const blob = new Blob([`\uFEFF${csv}`], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "cloudforge-members.csv";
    a.click();
    URL.revokeObjectURL(url);
  };

  const quickTabs: Array<{ id: string; label: string; status: string; missing: boolean }> = [
    { id: "all", label: t("members.tab.all"), status: "", missing: false },
    { id: "ACTIVE", label: "ACTIVE", status: "ACTIVE", missing: false },
    { id: "ON_LEAVE", label: "ON_LEAVE", status: "ON_LEAVE", missing: false },
    { id: "ALUMNI", label: "ALUMNI", status: "ALUMNI", missing: false },
    { id: "INACTIVE", label: "INACTIVE", status: "INACTIVE", missing: false },
    { id: "missing", label: t("members.tab.missing"), status: "", missing: true },
  ];

  const activeTabId = missingOnly ? "missing" : statusFilter || "all";

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--jb-border-subtle)] pb-4">
        <div>
          <h1 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">{t("members.title")}</h1>
          <p className="mt-0.5 text-xs text-[var(--jb-text-secondary)]">{t("members.subtitle")}</p>
        </div>
        <Button
          variant="outline"
          size="sm"
          onClick={exportCsv}
          disabled={(membersQuery.data?.data ?? []).length === 0}
        >
          <Download className="h-3.5 w-3.5" />
          {t("members.exportCsv")}
        </Button>
      </div>

      <FeedbackBanner message={feedback} onDismiss={() => setFeedback(null)} />

      <div className="grid gap-5 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader className="pb-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <CardTitle>{t("members.dirTitle")}</CardTitle>
                <CardDescription>{t("members.dirDesc")}</CardDescription>
              </div>
              {membersQuery.data?.pagination && (
                <Badge variant="secondary" className="font-mono">
                  {membersQuery.data.pagination.total_items}
                </Badge>
              )}
            </div>

            {/* zooba-inspired Underlined Status Tabs */}
            <div className="mt-3 flex flex-wrap gap-1 border-b border-[var(--jb-border-subtle)]">
              {quickTabs.map((tab) => {
                const isActive = activeTabId === tab.id;
                return (
                  <button
                    key={tab.id}
                    type="button"
                    onClick={() => {
                      setStatusFilter(tab.status);
                      setMissingOnly(tab.missing);
                    }}
                    className={cn(
                      "cursor-pointer border-b-2 px-3 py-1.5 text-xs font-medium transition-colors duration-150",
                      isActive
                        ? "border-b-[var(--jb-accent)] text-[var(--jb-accent)]"
                        : "border-b-transparent text-[var(--jb-text-secondary)] hover:text-[var(--jb-text)]",
                    )}
                  >
                    {tab.label}
                  </button>
                );
              })}
            </div>
          </CardHeader>

          <CardContent className="space-y-4 pt-2">
            <div className="flex flex-wrap items-center gap-2.5">
              <div className="relative min-w-52 max-w-xs flex-1">
                <Search className="pointer-events-none absolute top-2.5 left-2.5 h-4 w-4 text-[var(--jb-text-muted)]" />
                <Input
                  aria-label="Search members"
                  placeholder={t("members.searchPlaceholder")}
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  className="pl-8"
                />
              </div>
              <Select
                aria-label="Filter by status"
                value={statusFilter}
                onChange={(e) => {
                  setStatusFilter(e.target.value);
                  setMissingOnly(false);
                }}
                className="w-40"
              >
                <option value="">{t("members.allStatuses")}</option>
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
                {t("members.missingLabel")}
              </label>
            </div>

            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("members.col.code")}</TableHead>
                  <TableHead>{t("members.col.name")}</TableHead>
                  <TableHead>{t("members.col.email")}</TableHead>
                  <TableHead>{t("members.col.status")}</TableHead>
                  <TableHead className="text-right">{t("members.col.actions")}</TableHead>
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
                      {t("members.empty")}
                    </TableCell>
                  </TableRow>
                ) : (
                  (membersQuery.data?.data ?? []).map((m) => (
                    <TableRow
                      key={m.id}
                      className={selectedMemberId === m.id ? "bg-[var(--jb-selection)]/40" : undefined}
                    >
                      <TableCell className="font-mono text-xs font-medium">{m.member_code}</TableCell>
                      <TableCell>
                        <div className="flex items-center gap-2.5">
                          <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-[var(--jb-accent-tint)] font-mono text-[11px] font-bold text-[var(--jb-accent)]">
                            {getInitials(m.full_name)}
                          </span>
                          <Link
                            href={`/members/${m.id}`}
                            className="font-medium text-[var(--jb-text)] hover:text-[var(--jb-accent)] hover:underline"
                          >
                            {m.full_name}
                          </Link>
                        </div>
                      </TableCell>
                      <TableCell className="text-xs text-[var(--jb-text-secondary)]">{m.email ?? "—"}</TableCell>
                      <TableCell>
                        <div className="flex flex-wrap gap-1">
                          <Badge variant={statusBadgeVariant(m.status)}>{m.status}</Badge>
                          {m.missing_from_source && <Badge variant="warning">{t("members.tab.missing")}</Badge>}
                        </div>
                      </TableCell>
                      <TableCell className="space-x-1 text-right whitespace-nowrap">
                        <Button variant="ghost" size="sm" onClick={() => setSelectedMemberId(m.id)}>
                          {t("members.historyBtn")}
                        </Button>
                        <Link
                          href={`/members/${m.id}`}
                          className="inline-flex h-7 items-center gap-1 rounded-[5px] border border-[var(--jb-border)] bg-[var(--jb-surface)] px-2 text-xs font-medium text-[var(--jb-text)] transition-colors hover:bg-[var(--jb-hover)]"
                        >
                          <span>{t("members.detailBtn")}</span>
                          <ArrowUpRight className="h-3 w-3" />
                        </Link>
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
                <CardTitle>{t("members.addTitle")}</CardTitle>
              </div>
              <CardDescription>{t("members.addDesc")}</CardDescription>
            </CardHeader>
            <CardContent>
              <form onSubmit={createForm.handleSubmit((v) => createMutation.mutate(v))} className="space-y-3">
                <div className="space-y-1">
                  <Label htmlFor="member_code">{t("members.form.code")}</Label>
                  <Input id="member_code" placeholder="CF001" {...createForm.register("member_code")} />
                  {createForm.formState.errors.member_code && (
                    <p role="alert" className="text-xs text-[var(--jb-danger-text)]">
                      {createForm.formState.errors.member_code.message}
                    </p>
                  )}
                </div>
                <div className="space-y-1">
                  <Label htmlFor="full_name">{t("members.form.fullName")}</Label>
                  <Input id="full_name" placeholder="Nguyen Van A" {...createForm.register("full_name")} />
                  {createForm.formState.errors.full_name && (
                    <p role="alert" className="text-xs text-[var(--jb-danger-text)]">
                      {createForm.formState.errors.full_name.message}
                    </p>
                  )}
                </div>
                <div className="space-y-1">
                  <Label htmlFor="member_email">{t("members.form.email")}</Label>
                  <Input id="member_email" placeholder="a@hau.edu.vn" {...createForm.register("email")} />
                  {createForm.formState.errors.email && (
                    <p role="alert" className="text-xs text-[var(--jb-danger-text)]">
                      {createForm.formState.errors.email.message}
                    </p>
                  )}
                </div>
                <div className="space-y-1">
                  <Label htmlFor="member_phone">{t("members.form.phone")}</Label>
                  <Input id="member_phone" placeholder="0901234567" {...createForm.register("phone")} />
                </div>
                <Button type="submit" className="w-full" disabled={createMutation.isPending}>
                  {createMutation.isPending ? t("members.form.creating") : t("members.form.create")}
                </Button>
              </form>
            </CardContent>
          </Card>

          {selectedMemberId && (
            <Card>
              <CardHeader>
                <CardTitle>{t("members.historyTitle")}</CardTitle>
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
                    <Label htmlFor="transition-status">{t("members.transitionLabel")}</Label>
                    <Select id="transition-status" {...transitionForm.register("to_status")}>
                      {(["ACTIVE", "SUSPENDED", "ON_LEAVE", "ALUMNI", "INACTIVE", "REJOINED"] as MemberStatus[]).map(
                        (st) => (
                          <option key={st} value={st}>
                            {st}
                          </option>
                        ),
                      )}
                    </Select>
                    <Input placeholder={t("members.reasonPlaceholder")} {...transitionForm.register("reason")} />
                    <Button type="submit" size="sm" className="w-full" disabled={transitionMutation.isPending}>
                      {t("members.updateStatus")}
                    </Button>
                  </form>
                )}

                <div className="max-h-52 space-y-2 overflow-y-auto">
                  {(historyQuery.data?.data ?? []).length === 0 ? (
                    <div className="text-xs text-[var(--jb-text-muted)]">{t("members.noHistory")}</div>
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
  );
}
