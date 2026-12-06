"use client";

import React, { useState } from "react";
import { useMutation } from "@tanstack/react-query";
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
import { ApiError, apiRequest } from "@/lib/api/client";
import type { AccountView, RoleBinding } from "@/lib/api/types";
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
  const { activeClubId, canViewAuditLogs, isSuperAdmin, account, roles } = useAuth();
  const [feedback, setFeedback] = useState<string | null>(null);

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
            <CardDescription>Only SUPER_ADMIN and CLUB_ADMIN can provision administrative accounts.</CardDescription>
          </CardHeader>
        </Card>
      </AdminShell>
    );
  }

  return (
    <AdminShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-white">Account &amp; Permission Management</h1>
          <p className="text-sm text-slate-400">
            Admin-only account provisioning (`BOARD_MEMBER`, `DEPARTMENT_LEADER`, `CLUB_ADMIN`). Public self-registration is disabled.
          </p>
        </div>

        {feedback && (
          <div className="rounded-md border border-blue-500/30 bg-blue-500/10 px-4 py-2 text-sm text-blue-200">
            {feedback}
          </div>
        )}

        <div className="grid gap-6 lg:grid-cols-2">
          <Card>
            <CardHeader>
              <CardTitle>Provision Club Admin Account</CardTitle>
              <CardDescription>Creates a login-enabled account scoped strictly inside active club</CardDescription>
            </CardHeader>
            <CardContent>
              <form onSubmit={form.handleSubmit((v) => provisionMutation.mutate(v))} className="space-y-3">
                <div className="space-y-1">
                  <Label>Full Name</Label>
                  <Input placeholder="Nguyen Minh" {...form.register("full_name")} />
                </div>
                <div className="space-y-1">
                  <Label>Email</Label>
                  <Input type="email" placeholder="board@clubhub.edu" {...form.register("email")} />
                </div>
                <div className="space-y-1">
                  <Label>Initial Password</Label>
                  <Input type="password" placeholder="Min 8 characters" {...form.register("password")} />
                </div>
                <div className="space-y-1">
                  <Label>Role</Label>
                  <Select {...form.register("role_code")}>
                    {isSuperAdmin && <option value="CLUB_ADMIN">CLUB_ADMIN</option>}
                    <option value="BOARD_MEMBER">BOARD_MEMBER</option>
                    <option value="DEPARTMENT_LEADER">DEPARTMENT_LEADER</option>
                  </Select>
                </div>
                <div className="space-y-1">
                  <Label>Department ID (Required for DEPARTMENT_LEADER)</Label>
                  <Input placeholder="Optional Department UUID" {...form.register("department_id")} />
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
              <CardDescription>{account?.email}</CardDescription>
            </CardHeader>
            <CardContent className="space-y-2">
              {roles.map((r, idx) => (
                <div key={r.assignment_id ?? idx} className="flex items-center justify-between rounded-md bg-slate-950 p-3 text-xs">
                  <Badge variant="default">{r.role_code}</Badge>
                  <span className="font-mono text-slate-400">
                    {r.club_id ?? "GLOBAL"} {r.department_id ? ` / ${r.department_id}` : ""}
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
