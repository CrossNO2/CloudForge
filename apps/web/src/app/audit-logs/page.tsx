"use client";

import React, { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { AdminShell } from "@/components/layout/admin-shell";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { apiRequest } from "@/lib/api/client";
import type { AuditLogPage } from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";

export default function AuditLogsPage() {
  const { activeClubId, canViewAuditLogs } = useAuth();
  const [actionFilter, setActionFilter] = useState("");
  const [entityFilter, setEntityFilter] = useState("");

  const logsQuery = useQuery({
    queryKey: ["audit-logs", activeClubId, actionFilter, entityFilter],
    enabled: Boolean(activeClubId && canViewAuditLogs),
    queryFn: () => {
      const params = new URLSearchParams({ page: "1", page_size: "50" });
      if (actionFilter.trim()) params.set("action", actionFilter.trim());
      if (entityFilter.trim()) params.set("entity_type", entityFilter.trim());
      return apiRequest<AuditLogPage>(`/api/v1/clubs/${activeClubId}/audit-logs?${params.toString()}`);
    },
  });

  if (!canViewAuditLogs) {
    return (
      <AdminShell>
        <Card>
          <CardHeader>
            <CardTitle>Access Denied</CardTitle>
            <CardDescription>Audit log inspection is restricted to SUPER_ADMIN and CLUB_ADMIN.</CardDescription>
          </CardHeader>
        </Card>
      </AdminShell>
    );
  }

  return (
    <AdminShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-white">Audit Logs &amp; Compliance Trail</h1>
          <p className="text-sm text-slate-400">
            Federated immutable logs across identity, member, organization, event, and attendance databases.
          </p>
        </div>

        <Card>
          <CardHeader>
            <CardTitle>Audit Events</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex flex-wrap gap-3">
              <Input
                placeholder="Filter by action (e.g. EVENT_PUBLISHED)"
                value={actionFilter}
                onChange={(e) => setActionFilter(e.target.value)}
                className="max-w-xs"
              />
              <Input
                placeholder="Filter by entity_type (e.g. member)"
                value={entityFilter}
                onChange={(e) => setEntityFilter(e.target.value)}
                className="max-w-xs"
              />
            </div>

            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Service</TableHead>
                  <TableHead>Action</TableHead>
                  <TableHead>Entity</TableHead>
                  <TableHead>Metadata</TableHead>
                  <TableHead>Timestamp</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(logsQuery.data?.data ?? []).map((entry) => (
                  <TableRow key={entry.id}>
                    <TableCell>
                      <Badge variant="default">{entry.service_source}</Badge>
                    </TableCell>
                    <TableCell className="font-mono text-xs text-white">{entry.action}</TableCell>
                    <TableCell className="text-xs text-slate-300">{entry.entity_type}</TableCell>
                    <TableCell className="font-mono text-xs text-slate-400">
                      {JSON.stringify(entry.metadata)}
                    </TableCell>
                    <TableCell className="text-xs text-slate-400">
                      {new Date(entry.created_at).toLocaleString()}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      </div>
    </AdminShell>
  );
}
