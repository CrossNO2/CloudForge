"use client";

import React, { useMemo, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { AdminShell } from "@/components/layout/admin-shell";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { FeedbackBanner } from "@/components/ui/feedback-banner";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { ApiError, apiRequest } from "@/lib/api/client";
import type { AccountView, DepartmentView, RoleBinding } from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";

const provisionSchema = z.object({
  email: z.string().email(),
  password: z.string().min(8, "Password must be at least 8 characters"),
  full_name: z.string().min(2),
  role_code: z.enum(["CLUB_ADMIN", "BOARD_MEMBER", "DEPARTMENT_LEADER"]),
  department_id: z.string().optional(),
});

type ProvisionValues = z.infer<typeof provisionSchema>;

export default function AccountsPage() {
  const { activeClubId, activeClub, canViewAuditLogs, isSuperAdmin, account, roles } = useAuth();
  const [feedback, setFeedback] = useState<string | null>(null);

  const deptsQuery = useQuery({
    queryKey: ["accounts-departments", activeClubId],
    enabled: Boolean(activeClubId && canViewAuditLogs),
    queryFn: () => apiRequest<{ data: DepartmentView[] }>(`/api/v1/clubs/${activeClubId}/departments`),
  });

  const deptById = useMemo(
    () => new Map((deptsQuery.data?.data ?? []).map((d) => [d.id, `${d.code} — ${d.name}`])),
    [deptsQuery.data],
  );

  const form = useForm<ProvisionValues>({
    resolver: zodResolver(provisionSchema),
    defaultValues: {
      email: "",
      password: "",
      full_name: "",
      role_code: "BOARD_MEMBER",
      department_id: "",
    },
  });

  const provisionMutation = useMutation({
    mutationFn: (v: ProvisionValues) => {
      if (isSuperAdmin && v.role_code === "CLUB_ADMIN") {
        return apiRequest<{ account: AccountView; role: RoleBinding }>("/api/v1/accounts", {
          method: "POST",
          body: JSON.stringify({
            email: v.email,
            password: v.password,
            full_name: v.full_name,
            role_code: v.role_code,
            club_id: activeClubId,
            department_id: v.department_id || null,
          }),
        });
      }
      return apiRequest<{ account: AccountView; role: RoleBinding }>(
        `/api/v1/clubs/${activeClubId}/admin-accounts`,
        {
          method: "POST",
          body: JSON.stringify({
            email: v.email,
            password: v.password,
            full_name: v.full_name,
            role_code: v.role_code,
            department_id: v.department_id || null,
          }),
        },
      );
    },
    onSuccess: (res) => {
      form.reset();
      setFeedback(`Admin account provisioned: ${res.account.email} (${res.role.role_code}).`);
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Provisioning failed"),
  });

  if (!canViewAuditLogs) {
    return (
      <AdminShell>
        <Card>
          <CardHeader>
            <CardTitle>Restricted Area</CardTitle>
            <CardDescription>
              Only SUPER_ADMIN and CLUB_ADMIN can provision administrative accounts.
            </CardDescription>
          </CardHeader>
        </Card>
      </AdminShell>
    );
  }

  return (
    <AdminShell>
      <div className="space-y-5">
        <div className="border-b border-[var(--jb-border-subtle)] pb-4">
          <h1 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">
            Account &amp; Permission Management
          </h1>
          <p className="mt-0.5 text-xs text-[var(--jb-text-secondary)]">
            Admin-only account provisioning (`BOARD_MEMBER`, `DEPARTMENT_LEADER`, `CLUB_ADMIN`). Public self-registration is disabled.
          </p>
        </div>

        <FeedbackBanner message={feedback} onDismiss={() => setFeedback(null)} />

        <div className="grid gap-5 lg:grid-cols-2">
          <Card>
            <CardHeader>
              <CardTitle>Provision Club Admin Account</CardTitle>
              <CardDescription>
                Scoped inside {activeClub ? `${activeClub.code} — ${activeClub.name}` : activeClubId || "active club"}
              </CardDescription>
            </CardHeader>
            <CardContent>
              <form onSubmit={form.handleSubmit((v) => provisionMutation.mutate(v))} className="space-y-3">
                <div className="space-y-1">
                  <Label htmlFor="acc-full-name">Full Name</Label>
                  <Input id="acc-full-name" placeholder="Nguyen Minh" {...form.register("full_name")} />
                </div>
                <div className="space-y-1">
                  <Label htmlFor="acc-email">Email</Label>
                  <Input id="acc-email" type="email" placeholder="board@clubhub.edu" {...form.register("email")} />
                </div>
                <div className="space-y-1">
                  <Label htmlFor="acc-password">Initial Password</Label>
                  <Input
                    id="acc-password"
                    type="password"
                    placeholder="Min 8 characters"
                    {...form.register("password")}
                  />
                </div>
                <div className="space-y-1">
                  <Label htmlFor="acc-role">Role</Label>
                  <Select id="acc-role" {...form.register("role_code")}>
                    {isSuperAdmin && <option value="CLUB_ADMIN">CLUB_ADMIN</option>}
                    <option value="BOARD_MEMBER">BOARD_MEMBER</option>
                    <option value="DEPARTMENT_LEADER">DEPARTMENT_LEADER</option>
                  </Select>
                </div>
                <div className="space-y-1">
                  <Label htmlFor="acc-dept">Department (Required for DEPARTMENT_LEADER)</Label>
                  <Select id="acc-dept" {...form.register("department_id")}>
                    <option value="">None / Club-wide role</option>
                    {(deptsQuery.data?.data ?? []).map((d) => (
                      <option key={d.id} value={d.id}>
                        {d.code} — {d.name}
                      </option>
                    ))}
                  </Select>
                </div>
                <Button type="submit" className="w-full" disabled={provisionMutation.isPending}>
                  Provision Admin Account
                </Button>
              </form>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Current Admin Session Bindings</CardTitle>
              <CardDescription className="font-mono">{account?.email}</CardDescription>
            </CardHeader>
            <CardContent className="space-y-2">
              {roles.map((r, idx) => (
                <div
                  key={r.assignment_id ?? idx}
                  className="flex items-center justify-between gap-2 rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] p-3 text-xs"
                >
                  <Badge variant={r.role_code === "SUPER_ADMIN" ? "purple" : "default"}>{r.role_code}</Badge>
                  <span className="truncate font-mono text-[var(--jb-text-secondary)]">
                    {r.club_id ?? "GLOBAL"}{" "}
                    {r.department_id ? ` / ${deptById.get(r.department_id) ?? r.department_id}` : ""}
                  </span>
                </div>
              ))}
            </CardContent>
          </Card>
        </div>
      </div>
    </AdminShell>
  );
}
