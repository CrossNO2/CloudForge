"use client";

import React, { useEffect, useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { ArrowLeft, Building2, History, UserCog } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { FeedbackBanner } from "@/components/ui/feedback-banner";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError, apiRequest } from "@/lib/api/client";
import type {
  MemberOrganizationHistoryView,
  MemberStatus,
  MemberView,
  StatusHistoryView,
} from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n/locale";

const editMemberSchema = z.object({
  full_name: z.string().min(2, "Full name must be at least 2 characters").max(150),
  email: z.string().email("Invalid email").optional().or(z.literal("")),
  phone: z.string().max(30).optional().or(z.literal("")),
  gender: z.string().max(30).optional().or(z.literal("")),
  hometown: z.string().max(150).optional().or(z.literal("")),
});

type EditMemberValues = z.infer<typeof editMemberSchema>;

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

export function MemberDetailView({
  memberId,
  initialClubId,
  initialMember,
  initialHistory,
  initialOrgHistory,
}: {
  memberId: string;
  initialClubId?: string | null;
  initialMember?: MemberView | null;
  initialHistory?: StatusHistoryView[] | null;
  initialOrgHistory?: MemberOrganizationHistoryView | null;
}) {
  const { activeClubId, isClubWideAdmin } = useAuth();
  const { t } = useLocale();
  const queryClient = useQueryClient();
  const [feedback, setFeedback] = useState<string | null>(null);

  const clubMatches = Boolean(initialClubId && initialClubId === activeClubId);

  const memberQuery = useQuery({
    queryKey: ["member-detail", activeClubId, memberId],
    enabled: Boolean(activeClubId && memberId),
    initialData: clubMatches && initialMember ? initialMember : undefined,
    queryFn: () => apiRequest<MemberView>(`/api/v1/clubs/${activeClubId}/members/${memberId}`),
  });

  const historyQuery = useQuery({
    queryKey: ["member-history", activeClubId, memberId],
    enabled: Boolean(activeClubId && memberId),
    initialData: clubMatches && initialHistory ? { data: initialHistory } : undefined,
    queryFn: () =>
      apiRequest<{ data: StatusHistoryView[] }>(
        `/api/v1/clubs/${activeClubId}/members/${memberId}/status-history`,
      ),
  });

  const orgHistoryQuery = useQuery({
    queryKey: ["org-history", activeClubId, memberId],
    enabled: Boolean(activeClubId && memberId),
    initialData: clubMatches && initialOrgHistory ? initialOrgHistory : undefined,
    queryFn: () =>
      apiRequest<MemberOrganizationHistoryView>(
        `/api/v1/clubs/${activeClubId}/members/${memberId}/organization-history`,
      ),
  });

  const editForm = useForm<EditMemberValues>({
    resolver: zodResolver(editMemberSchema),
    defaultValues: {
      full_name: initialMember?.full_name ?? "",
      email: initialMember?.email ?? "",
      phone: initialMember?.phone ?? "",
      gender: initialMember?.gender ?? "",
      hometown: initialMember?.hometown ?? "",
    },
  });

  const transitionForm = useForm<TransitionValues>({
    resolver: zodResolver(transitionSchema),
    defaultValues: { to_status: "ACTIVE", reason: "" },
  });

  useEffect(() => {
    if (!memberQuery.data) return;
    editForm.reset({
      full_name: memberQuery.data.full_name,
      email: memberQuery.data.email ?? "",
      phone: memberQuery.data.phone ?? "",
      gender: memberQuery.data.gender ?? "",
      hometown: memberQuery.data.hometown ?? "",
    });
  }, [memberQuery.data, editForm]);

  const updateProfileMutation = useMutation({
    mutationFn: (values: EditMemberValues) =>
      apiRequest<MemberView>(`/api/v1/clubs/${activeClubId}/members/${memberId}`, {
        method: "PATCH",
        body: JSON.stringify({
          full_name: values.full_name,
          email: values.email || undefined,
          phone: values.phone || undefined,
          gender: values.gender || undefined,
          hometown: values.hometown || undefined,
        }),
      }),
    onSuccess: (updated) => {
      setFeedback(t("members.detail.saved"));
      queryClient.setQueryData(["member-detail", activeClubId, memberId], updated);
      queryClient.invalidateQueries({ queryKey: ["members", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Update failed"),
  });

  const transitionMutation = useMutation({
    mutationFn: (values: TransitionValues) =>
      apiRequest<MemberView>(`/api/v1/clubs/${activeClubId}/members/${memberId}/status`, {
        method: "POST",
        body: JSON.stringify(values),
      }),
    onSuccess: (updated) => {
      transitionForm.reset({ to_status: updated.status, reason: "" });
      setFeedback("Member status transitioned.");
      queryClient.setQueryData(["member-detail", activeClubId, memberId], updated);
      queryClient.invalidateQueries({ queryKey: ["member-history", activeClubId, memberId] });
      queryClient.invalidateQueries({ queryKey: ["members", activeClubId] });
      queryClient.invalidateQueries({ queryKey: ["dashboard-overview", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Transition failed"),
  });

  const member = memberQuery.data;

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--jb-border-subtle)] pb-4">
        <div className="space-y-1">
          <Link
            href="/members"
            className="inline-flex items-center gap-1.5 text-xs font-medium text-[var(--jb-accent)] hover:underline"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            <span>{t("members.detail.back")}</span>
          </Link>
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">
              {member ? member.full_name : t("members.detail.profileTitle")}
            </h1>
            {member && (
              <>
                <Badge variant="secondary" className="font-mono">
                  {member.member_code}
                </Badge>
                <Badge variant={statusBadgeVariant(member.status)}>{member.status}</Badge>
                {member.missing_from_source && (
                  <Badge variant="warning">{t("members.tab.missing")}</Badge>
                )}
              </>
            )}
          </div>
        </div>
      </div>

      <FeedbackBanner message={feedback} onDismiss={() => setFeedback(null)} />

      {memberQuery.isLoading ? (
        <Card>
          <CardContent className="space-y-3 pt-4">
            <Skeleton className="h-6 w-48" />
            <Skeleton className="h-24 w-full" />
          </CardContent>
        </Card>
      ) : !member ? (
        <Card>
          <CardContent className="pt-4 text-xs text-[var(--jb-text-secondary)]">
            {t("members.detail.notFound")}
          </CardContent>
        </Card>
      ) : (
        <div className="grid gap-5 lg:grid-cols-3">
          <div className="space-y-5 lg:col-span-2">
            <Card>
              <CardHeader>
                <div className="flex items-center gap-2">
                  <UserCog className="h-4 w-4 text-[var(--jb-accent)]" />
                  <CardTitle>{t("members.detail.profileTitle")}</CardTitle>
                </div>
                <CardDescription className="font-mono text-xs">{member.id}</CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                <div className="grid gap-3 rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] p-3 text-xs sm:grid-cols-2">
                  <div>
                    <div className="text-[var(--jb-text-muted)]">{t("members.form.code")}</div>
                    <div className="font-mono font-semibold text-[var(--jb-text)]">{member.member_code}</div>
                  </div>
                  <div>
                    <div className="text-[var(--jb-text-muted)]">{t("members.form.email")}</div>
                    <div className="text-[var(--jb-text)]">{member.email ?? "—"}</div>
                  </div>
                  <div>
                    <div className="text-[var(--jb-text-muted)]">{t("members.form.phone")}</div>
                    <div className="font-mono text-[var(--jb-text)]">{member.phone ?? "—"}</div>
                  </div>
                  <div>
                    <div className="text-[var(--jb-text-muted)]">{t("members.detail.gender")}</div>
                    <div className="text-[var(--jb-text)]">{member.gender ?? "—"}</div>
                  </div>
                  <div>
                    <div className="text-[var(--jb-text-muted)]">{t("members.detail.hometown")}</div>
                    <div className="text-[var(--jb-text)]">{member.hometown ?? "—"}</div>
                  </div>
                  <div>
                    <div className="text-[var(--jb-text-muted)]">{t("members.detail.dob")}</div>
                    <div className="font-mono text-[var(--jb-text)]">{member.date_of_birth ?? "—"}</div>
                  </div>
                  <div>
                    <div className="text-[var(--jb-text-muted)]">{t("members.detail.joinedAt")}</div>
                    <div className="font-mono text-[var(--jb-text)]">
                      {member.joined_at ? new Date(member.joined_at).toLocaleDateString() : "—"}
                    </div>
                  </div>
                </div>

                {isClubWideAdmin && (
                  <form
                    onSubmit={editForm.handleSubmit((v) => updateProfileMutation.mutate(v))}
                    className="space-y-3 border-t border-[var(--jb-border-subtle)] pt-4"
                  >
                    <div className="text-xs font-semibold text-[var(--jb-text)]">
                      {t("members.detail.editTitle")}
                    </div>
                    <div className="grid gap-3 sm:grid-cols-2">
                      <div className="space-y-1 sm:col-span-2">
                        <Label htmlFor="detail-full-name">{t("members.form.fullName")}</Label>
                        <Input id="detail-full-name" {...editForm.register("full_name")} />
                        {editForm.formState.errors.full_name && (
                          <p role="alert" className="text-xs text-[var(--jb-danger-text)]">
                            {editForm.formState.errors.full_name.message}
                          </p>
                        )}
                      </div>
                      <div className="space-y-1">
                        <Label htmlFor="detail-email">{t("members.form.email")}</Label>
                        <Input id="detail-email" {...editForm.register("email")} />
                      </div>
                      <div className="space-y-1">
                        <Label htmlFor="detail-phone">{t("members.form.phone")}</Label>
                        <Input id="detail-phone" {...editForm.register("phone")} />
                      </div>
                      <div className="space-y-1">
                        <Label htmlFor="detail-gender">{t("members.detail.gender")}</Label>
                        <Input id="detail-gender" {...editForm.register("gender")} />
                      </div>
                      <div className="space-y-1">
                        <Label htmlFor="detail-hometown">{t("members.detail.hometown")}</Label>
                        <Input id="detail-hometown" {...editForm.register("hometown")} />
                      </div>
                    </div>
                    <Button type="submit" disabled={updateProfileMutation.isPending}>
                      {updateProfileMutation.isPending
                        ? t("members.detail.saving")
                        : t("members.detail.saveProfile")}
                    </Button>
                  </form>
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <div className="flex items-center gap-2">
                  <Building2 className="h-4 w-4 text-[var(--jb-accent)]" />
                  <CardTitle>{t("members.detail.orgTitle")}</CardTitle>
                </div>
              </CardHeader>
              <CardContent className="grid gap-4 text-xs md:grid-cols-2">
                <div className="space-y-2 rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] p-3">
                  <div className="font-semibold text-[var(--jb-text)]">{t("org.deptAssignments")}</div>
                  {(orgHistoryQuery.data?.department_assignments ?? []).length === 0 ? (
                    <div className="text-[var(--jb-text-muted)]">{t("org.noAssignments")}</div>
                  ) : (
                    orgHistoryQuery.data!.department_assignments.map((a) => (
                      <div
                        key={a.id}
                        className="flex items-center justify-between rounded-[5px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface)] p-2"
                      >
                        <span className="font-mono">{a.department_id}</span>
                        <Badge variant={a.end_date ? "secondary" : "success"}>
                          {a.end_date ? "Closed" : "ACTIVE"}
                        </Badge>
                      </div>
                    ))
                  )}
                </div>
                <div className="space-y-2 rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] p-3">
                  <div className="font-semibold text-[var(--jb-text)]">{t("org.posAppointments")}</div>
                  {(orgHistoryQuery.data?.position_appointments ?? []).length === 0 ? (
                    <div className="text-[var(--jb-text-muted)]">{t("org.noAppointments")}</div>
                  ) : (
                    orgHistoryQuery.data!.position_appointments.map((a) => (
                      <div
                        key={a.id}
                        className="flex items-center justify-between rounded-[5px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface)] p-2"
                      >
                        <span className="font-mono">
                          {a.scope}: {a.position_id}
                        </span>
                        <Badge variant={a.end_date ? "secondary" : "success"}>
                          {a.end_date ? "Revoked" : "ACTIVE"}
                        </Badge>
                      </div>
                    ))
                  )}
                </div>
              </CardContent>
            </Card>
          </div>

          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <History className="h-4 w-4 text-[var(--jb-accent)]" />
                <CardTitle>{t("members.historyTitle")}</CardTitle>
              </div>
              <CardDescription className="font-mono text-xs">{member.member_code}</CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              {isClubWideAdmin && (
                <form
                  onSubmit={transitionForm.handleSubmit((v) => transitionMutation.mutate(v))}
                  className="space-y-2 border-b border-[var(--jb-border-subtle)] pb-4"
                >
                  <Label htmlFor="detail-transition-status">{t("members.transitionLabel")}</Label>
                  <Select id="detail-transition-status" {...transitionForm.register("to_status")}>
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

              <div className="max-h-72 space-y-2 overflow-y-auto">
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
        </div>
      )}
    </div>
  );
}
