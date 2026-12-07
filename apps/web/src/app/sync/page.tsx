"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AdminShell } from "@/components/layout/admin-shell";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { FeedbackBanner } from "@/components/ui/feedback-banner";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ApiError, apiRequest, makeIdempotencyKey } from "@/lib/api/client";
import type { DataSourceView, SyncConflictView, SyncRunDetailView, SyncRunView } from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";

export default function SyncPage() {
  const { activeClubId, isClubWideAdmin } = useAuth();
  const queryClient = useQueryClient();

  const [sourceName, setSourceName] = useState("Club Roster Sheet");
  const [sourceType, setSourceType] = useState<"CSV" | "EXCEL">("CSV");
  const [selectedSourceId, setSelectedSourceId] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<SyncRunDetailView | null>(null);
  const [message, setMessage] = useState<string | null>(null);

  const sourcesQuery = useQuery({
    queryKey: ["sync-sources", activeClubId],
    enabled: Boolean(activeClubId && isClubWideAdmin),
    queryFn: () => apiRequest<{ data: DataSourceView[] }>(`/api/v1/clubs/${activeClubId}/sync/sources`),
  });

  const runsQuery = useQuery({
    queryKey: ["sync-runs", activeClubId],
    enabled: Boolean(activeClubId && isClubWideAdmin),
    queryFn: () => apiRequest<{ data: SyncRunView[] }>(`/api/v1/clubs/${activeClubId}/sync/runs`),
  });

  const createSourceMutation = useMutation({
    mutationFn: () =>
      apiRequest<DataSourceView>(`/api/v1/clubs/${activeClubId}/sync/sources`, {
        method: "POST",
        body: JSON.stringify({
          source_type: sourceType,
          source_name: sourceName,
          field_mappings: {
            MSSV: "member_code",
            "Ho Ten": "full_name",
            Email: "email",
            SDT: "phone",
          },
        }),
      }),
    onSuccess: (src) => {
      setSelectedSourceId(src.id);
      setMessage(`Data source "${src.source_name}" created.`);
      queryClient.invalidateQueries({ queryKey: ["sync-sources", activeClubId] });
    },
    onError: (err) => setMessage(err instanceof ApiError ? err.message : "Failed to create data source"),
  });

  const previewMutation = useMutation({
    mutationFn: () => {
      if (!file || !selectedSourceId) throw new Error("Select a data source and upload a CSV/XLSX file.");
      const formData = new FormData();
      formData.append("data_source_id", selectedSourceId);
      formData.append("file", file);
      return apiRequest<SyncRunDetailView>(`/api/v1/clubs/${activeClubId}/sync/imports/preview`, {
        method: "POST",
        body: formData,
      });
    },
    onSuccess: (detail) => {
      setPreview(detail);
      setMessage("Preview generated. Review classifications & conflicts before confirming.");
      queryClient.invalidateQueries({ queryKey: ["sync-runs", activeClubId] });
    },
    onError: (err) => setMessage(err instanceof ApiError ? err.message : (err as Error).message),
  });

  const resolveConflictMutation = useMutation({
    mutationFn: ({
      runId,
      conflictId,
      status,
    }: {
      runId: string;
      conflictId: string;
      status: "KEEP_CLUBHUB" | "USE_SOURCE" | "IGNORED";
    }) =>
      apiRequest<SyncConflictView>(
        `/api/v1/clubs/${activeClubId}/sync/runs/${runId}/conflicts/${conflictId}/resolve`,
        { method: "POST", body: JSON.stringify({ resolution_status: status }) },
      ),
    onSuccess: (updated) => {
      setPreview((prev) =>
        prev
          ? {
              ...prev,
              conflicts: prev.conflicts?.map((c) => (c.id === updated.id ? updated : c)),
            }
          : null,
      );
      setMessage(`Conflict ${updated.field_name} resolved as ${updated.resolution_status}.`);
    },
    onError: (err) => setMessage(err instanceof ApiError ? err.message : "Conflict resolution failed"),
  });

  const confirmMutation = useMutation({
    mutationFn: (runId: string) =>
      apiRequest<SyncRunDetailView>(`/api/v1/clubs/${activeClubId}/sync/runs/${runId}/confirm`, {
        method: "POST",
        idempotencyKey: makeIdempotencyKey("sync-confirm"),
      }),
    onSuccess: (detail) => {
      setPreview(detail);
      setMessage(`Sync run confirmed: status ${detail.sync_run.status}.`);
      queryClient.invalidateQueries({ queryKey: ["sync-runs", activeClubId] });
      queryClient.invalidateQueries({ queryKey: ["members", activeClubId] });
    },
    onError: (err) => setMessage(err instanceof ApiError ? err.message : "Confirm failed"),
  });

  const cancelMutation = useMutation({
    mutationFn: (runId: string) =>
      apiRequest<SyncRunView>(`/api/v1/clubs/${activeClubId}/sync/runs/${runId}/cancel`, { method: "POST" }),
    onSuccess: (run) => {
      setPreview(null);
      setMessage(`Sync run ${run.id} cancelled cleanly.`);
      queryClient.invalidateQueries({ queryKey: ["sync-runs", activeClubId] });
    },
  });

  if (!isClubWideAdmin) {
    return (
      <AdminShell>
        <Card>
          <CardHeader>
            <CardTitle>Restricted Area</CardTitle>
            <CardDescription>
              Only CLUB_ADMIN, BOARD_MEMBER, or SUPER_ADMIN can manage spreadsheet synchronization.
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
            Spreadsheet Import &amp; Synchronization
          </h1>
          <p className="mt-0.5 text-xs text-[var(--jb-text-secondary)]">
            Preview .csv / .xlsx uploads, resolve field conflicts explicitly, and apply non-destructive updates with Idempotency-Key.
          </p>
        </div>

        <FeedbackBanner message={message} onDismiss={() => setMessage(null)} />

        <div className="grid gap-5 lg:grid-cols-2">
          <Card>
            <CardHeader>
              <CardTitle>1. Data Source Configuration</CardTitle>
              <CardDescription>Register a CSV or Excel template with custom column mappings</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="grid grid-cols-3 gap-3">
                <div className="col-span-2 space-y-1">
                  <Label htmlFor="sync-source-name">Source Name</Label>
                  <Input
                    id="sync-source-name"
                    value={sourceName}
                    onChange={(e) => setSourceName(e.target.value)}
                  />
                </div>
                <div className="space-y-1">
                  <Label htmlFor="sync-source-type">Type</Label>
                  <Select
                    id="sync-source-type"
                    value={sourceType}
                    onChange={(e) => setSourceType(e.target.value as "CSV" | "EXCEL")}
                  >
                    <option value="CSV">CSV</option>
                    <option value="EXCEL">EXCEL</option>
                  </Select>
                </div>
              </div>
              <Button onClick={() => createSourceMutation.mutate()} disabled={createSourceMutation.isPending}>
                Create Source
              </Button>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>2. Upload &amp; Preview (.csv / .xlsx)</CardTitle>
              <CardDescription>Creates a PENDING run without modifying member records</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="space-y-1">
                <Label htmlFor="sync-source-select">Select Source</Label>
                <Select
                  id="sync-source-select"
                  aria-label="Select Data Source"
                  value={selectedSourceId}
                  onChange={(e) => setSelectedSourceId(e.target.value)}
                >
                  <option value="">Choose data source...</option>
                  {(sourcesQuery.data?.data ?? []).map((src) => (
                    <option key={src.id} value={src.id}>
                      {src.source_name} ({src.source_type})
                    </option>
                  ))}
                </Select>
              </div>
              <div className="space-y-1">
                <Label htmlFor="sync-file-input">Spreadsheet File</Label>
                <Input
                  id="sync-file-input"
                  type="file"
                  accept=".csv,.xlsx"
                  onChange={(e) => setFile(e.target.files?.[0] ?? null)}
                />
              </div>
              <Button onClick={() => previewMutation.mutate()} disabled={previewMutation.isPending}>
                {previewMutation.isPending ? "Analyzing..." : "Upload & Preview"}
              </Button>
            </CardContent>
          </Card>
        </div>

        {preview && (
          <Card>
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-3">
              <div>
                <CardTitle>Preview Summary — {preview.sync_run.status}</CardTitle>
                <CardDescription className="font-mono">
                  Read: {preview.sync_run.total_read} | New: {preview.sync_run.created_count} | Updated:{" "}
                  {preview.sync_run.updated_count} | Conflicts: {preview.sync_run.conflict_count} | Errors:{" "}
                  {preview.sync_run.error_count} | Missing: {preview.sync_run.missing_from_source_count ?? 0}
                </CardDescription>
              </div>
              {preview.sync_run.status === "PENDING" && (
                <div className="flex gap-2">
                  <Button variant="outline" onClick={() => cancelMutation.mutate(preview.sync_run.id)}>
                    Cancel Run
                  </Button>
                  <Button onClick={() => confirmMutation.mutate(preview.sync_run.id)}>
                    Confirm Sync
                  </Button>
                </div>
              )}
            </CardHeader>
            <CardContent className="space-y-4">
              {(preview.conflicts ?? []).length > 0 && (
                <div className="space-y-2">
                  <h4 className="text-xs font-semibold uppercase tracking-wider text-[var(--jb-warning-text)]">
                    Detected Conflicts
                  </h4>
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>Field</TableHead>
                        <TableHead>ClubHub Value</TableHead>
                        <TableHead>Source Value</TableHead>
                        <TableHead>Status</TableHead>
                        <TableHead className="text-right">Resolve</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {preview.conflicts!.map((cf) => (
                        <TableRow key={cf.id}>
                          <TableCell className="font-mono text-xs">{cf.field_name}</TableCell>
                          <TableCell className="font-mono text-xs">{cf.clubhub_value}</TableCell>
                          <TableCell className="font-mono text-xs">{cf.source_value}</TableCell>
                          <TableCell>
                            <Badge variant={cf.resolution_status === "OPEN" ? "warning" : "success"}>
                              {cf.resolution_status}
                            </Badge>
                          </TableCell>
                          <TableCell className="text-right space-x-1.5">
                            {cf.resolution_status === "OPEN" && (
                              <>
                                <Button
                                  size="sm"
                                  variant="outline"
                                  onClick={() =>
                                    resolveConflictMutation.mutate({
                                      runId: preview.sync_run.id,
                                      conflictId: cf.id,
                                      status: "KEEP_CLUBHUB",
                                    })
                                  }
                                >
                                  Keep ClubHub
                                </Button>
                                <Button
                                  size="sm"
                                  onClick={() =>
                                    resolveConflictMutation.mutate({
                                      runId: preview.sync_run.id,
                                      conflictId: cf.id,
                                      status: "USE_SOURCE",
                                    })
                                  }
                                >
                                  Use Source
                                </Button>
                              </>
                            )}
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </div>
              )}

              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Row</TableHead>
                    <TableHead>Classification</TableHead>
                    <TableHead>Payload / Note</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(preview.items ?? []).map((item) => (
                    <TableRow key={item.id}>
                      <TableCell className="font-mono text-xs">{item.row_number}</TableCell>
                      <TableCell>
                        <Badge
                          variant={
                            item.classification === "NEW" || item.classification === "UPDATED"
                              ? "success"
                              : item.classification === "CONFLICT"
                                ? "warning"
                                : "destructive"
                          }
                        >
                          {item.classification}
                        </Badge>
                      </TableCell>
                      <TableCell className="font-mono text-xs text-[var(--jb-text-secondary)]">
                        {item.error_message ?? JSON.stringify(item.raw_payload)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        )}

        <Card>
          <CardHeader>
            <CardTitle>Recent Sync Runs</CardTitle>
          </CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Status</TableHead>
                  <TableHead>Read</TableHead>
                  <TableHead>Created</TableHead>
                  <TableHead>Updated</TableHead>
                  <TableHead>Conflicts</TableHead>
                  <TableHead>Errors</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(runsQuery.data?.data ?? []).map((r) => (
                  <TableRow key={r.id}>
                    <TableCell>
                      <Badge variant={r.status === "COMPLETED" ? "success" : "secondary"}>{r.status}</Badge>
                    </TableCell>
                    <TableCell className="font-mono text-xs tabular-nums">{r.total_read}</TableCell>
                    <TableCell className="font-mono text-xs tabular-nums">{r.created_count}</TableCell>
                    <TableCell className="font-mono text-xs tabular-nums">{r.updated_count}</TableCell>
                    <TableCell className="font-mono text-xs tabular-nums">{r.conflict_count}</TableCell>
                    <TableCell className="font-mono text-xs tabular-nums">{r.error_count}</TableCell>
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
