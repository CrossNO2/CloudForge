"use client";

import React, { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { AdminShell } from "@/components/layout/admin-shell";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { apiRequest } from "@/lib/api/client";
import type { AuditLogPage } from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n/locale";

export default function AuditLogsPage() {
  const { activeClubId, canViewAuditLogs } = useAuth();
  const { t } = useLocale();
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
            <CardTitle>{t("audit.deniedTitle")}</CardTitle>
            <CardDescription>{t("audit.deniedDesc")}</CardDescription>
          </CardHeader>
        </Card>
      </AdminShell>
    );
  }

  return (
    <AdminShell>
      <div className="space-y-5">
        <div className="border-b border-[var(--jb-border-subtle)] pb-4">
          <h1 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">{t("audit.title")}</h1>
          <p className="mt-0.5 text-xs text-[var(--jb-text-secondary)]">{t("audit.subtitle")}</p>
        </div>

        <Card>
          <CardHeader>
            <CardTitle>{t("audit.streamTitle")}</CardTitle>
            <CardDescription>{t("audit.streamDesc")}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex flex-wrap gap-3">
              <Input
                aria-label="Filter by action"
                placeholder={t("audit.filterAction")}
                value={actionFilter}
                onChange={(e) => setActionFilter(e.target.value)}
                className="max-w-xs font-mono text-xs"
              />
              <Input
                aria-label="Filter by entity_type"
                placeholder={t("audit.filterEntity")}
                value={entityFilter}
                onChange={(e) => setEntityFilter(e.target.value)}
                className="max-w-xs font-mono text-xs"
              />
            </div>

            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("audit.col.service")}</TableHead>
                  <TableHead>{t("audit.col.action")}</TableHead>
                  <TableHead>{t("audit.col.entity")}</TableHead>
                  <TableHead>{t("audit.col.metadata")}</TableHead>
                  <TableHead>{t("audit.col.timestamp")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {logsQuery.isLoading ? (
                  Array.from({ length: 4 }).map((_, idx) => (
                    <TableRow key={idx}>
                      <TableCell colSpan={5}>
                        <Skeleton className="h-5 w-full" />
                      </TableCell>
                    </TableRow>
                  ))
                ) : (logsQuery.data?.data ?? []).length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={5} className="text-center text-xs text-[var(--jb-text-secondary)]">
                      {t("audit.empty")}
                    </TableCell>
                  </TableRow>
                ) : (
                  (logsQuery.data?.data ?? []).map((entry) => (
                    <TableRow key={entry.id}>
                      <TableCell>
                        <Badge variant="default" className="font-mono">
                          {entry.service_source}
                        </Badge>
                      </TableCell>
                      <TableCell className="font-mono text-xs font-semibold">{entry.action}</TableCell>
                      <TableCell className="font-mono text-xs text-[var(--jb-text-secondary)]">
                        {entry.entity_type}
                      </TableCell>
                      <TableCell className="max-w-md truncate font-mono text-xs text-[var(--jb-text-secondary)]">
                        {JSON.stringify(entry.metadata)}
                      </TableCell>
                      <TableCell className="whitespace-nowrap font-mono text-[11px] text-[var(--jb-text-muted)]">
                        {new Date(entry.created_at).toLocaleString()}
                      </TableCell>
                    </TableRow>
                  ))
                )}
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      </div>
    </AdminShell>
  );
}
