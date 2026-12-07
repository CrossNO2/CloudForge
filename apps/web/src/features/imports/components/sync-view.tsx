"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowRight, CheckCircle2 } from "lucide-react";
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
import { useLocale } from "@/lib/i18n/locale";
import { cn } from "@/lib/utils";

const STANDARD_MAPPINGS = [
  { source: "MSSV", target: "member_code", sample: "CF-2026-001" },
  { source: "Ho Ten", target: "full_name", sample: "Nguyen Van An" },
  { source: "Email", target: "email", sample: "an.nguyen@cloudforge.local" },
  { source: "SDT", target: "phone", sample: "0901234567" },
];

export function SyncView() {
  const { activeClubId, isClubWideAdmin } = useAuth();
  const { locale, t } = useLocale();
  const queryClient = useQueryClient();

  const [sourceName, setSourceName] = useState("Club Roster Sheet");
  const [sourceType, setSourceType] = useState<"CSV" | "EXCEL" | "GOOGLE_SHEETS">("CSV");
  const [externalResourceId, setExternalResourceId] = useState("");
  const [selectedSourceId, setSelectedSourceId] = useState("");
  const [sheetIdOverride, setSheetIdOverride] = useState("");
  const [sheetRange, setSheetRange] = useState("Sheet1!A1:Z1000");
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
          ...(sourceType === "GOOGLE_SHEETS" && externalResourceId.trim()
            ? { external_resource_id: externalResourceId.trim() }
            : {}),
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
      if (src.source_type === "GOOGLE_SHEETS" && src.external_resource_id) {
        setSheetIdOverride(src.external_resource_id);
      }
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

  const googleSheetPreviewMutation = useMutation({
    mutationFn: () => {
      if (!selectedSourceId) throw new Error("Select a Google Sheets data source first.");
      return apiRequest<SyncRunDetailView>(`/api/v1/clubs/${activeClubId}/sync/google-sheets/preview`, {
        method: "POST",
        body: JSON.stringify({
          data_source_id: selectedSourceId,
          ...(sheetIdOverride.trim() ? { spreadsheet_id: sheetIdOverride.trim() } : {}),
          sheet_range: sheetRange.trim() || "Sheet1!A1:Z1000",
        }),
      });
    },
    onSuccess: (detail) => {
      setPreview(detail);
      setMessage("Google Sheet preview generated. Review classifications & conflicts before confirming.");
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
      setMessage(
        locale === "vi"
          ? `Đã xác nhận đồng bộ: trạng thái ${detail.sync_run.status}.`
          : `Sync run confirmed: status ${detail.sync_run.status}.`,
      );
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
      <Card>
        <CardHeader>
          <CardTitle>{t("sync.restrictedTitle")}</CardTitle>
          <CardDescription>{t("sync.restrictedDesc")}</CardDescription>
        </CardHeader>
      </Card>
    );
  }

  const selectedSource = (sourcesQuery.data?.data ?? []).find((s) => s.id === selectedSourceId);
  const isGoogleSheetsSource = selectedSource?.source_type === "GOOGLE_SHEETS";
  const hasOpenConflicts = (preview?.conflicts ?? []).some((c) => c.resolution_status === "OPEN");
  const isCompleted = preview?.sync_run.status === "COMPLETED";
  const currentStep = isCompleted ? 4 : preview ? (hasOpenConflicts ? 3 : 4) : selectedSourceId ? 2 : 1;

  const steps = [
    { num: 1, label: t("sync.step1") },
    { num: 2, label: t("sync.step2") },
    { num: 3, label: t("sync.step3") },
    { num: 4, label: t("sync.step4") },
  ];

  return (
    <div className="space-y-5">
      <div className="border-b border-[var(--jb-border-subtle)] pb-4">
        <h1 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">{t("sync.title")}</h1>
        <p className="mt-0.5 text-xs text-[var(--jb-text-secondary)]">{t("sync.subtitle")}</p>
      </div>

      {/* Flatfile-inspired 4-Step Wizard Stepper */}
      <div className="grid grid-cols-2 gap-2 rounded-[8px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface)] p-3 sm:grid-cols-4">
        {steps.map((s) => {
          const done = isCompleted || currentStep > s.num;
          const active = !isCompleted && currentStep === s.num;
          return (
            <div
              key={s.num}
              className={cn(
                "flex items-center gap-2 rounded-[6px] px-2.5 py-2 text-xs font-medium",
                done
                  ? "bg-[var(--jb-success-bg)] text-[var(--jb-success-text)]"
                  : active
                    ? "bg-[var(--jb-accent-tint)] text-[var(--jb-accent)]"
                    : "text-[var(--jb-text-muted)]",
              )}
            >
              {done ? (
                <CheckCircle2 className="h-4 w-4 shrink-0" />
              ) : (
                <span className="flex h-4 w-4 shrink-0 items-center justify-center rounded-full border border-current font-mono text-[10px]">
                  {s.num}
                </span>
              )}
              <span className="truncate">{s.label}</span>
            </div>
          );
        })}
      </div>

      <FeedbackBanner message={message} onDismiss={() => setMessage(null)} />

      <div className="grid gap-5 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t("sync.sourceCardTitle")}</CardTitle>
            <CardDescription>{t("sync.sourceCardDesc")}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <div className="grid grid-cols-3 gap-3">
              <div className="col-span-2 space-y-1">
                <Label htmlFor="sync-source-name">{t("sync.sourceName")}</Label>
                <Input
                  id="sync-source-name"
                  value={sourceName}
                  onChange={(e) => setSourceName(e.target.value)}
                />
              </div>
              <div className="space-y-1">
                <Label htmlFor="sync-source-type">{t("sync.sourceType")}</Label>
                <Select
                  id="sync-source-type"
                  value={sourceType}
                  onChange={(e) => setSourceType(e.target.value as "CSV" | "EXCEL" | "GOOGLE_SHEETS")}
                >
                  <option value="CSV">CSV</option>
                  <option value="EXCEL">EXCEL</option>
                  <option value="GOOGLE_SHEETS">GOOGLE_SHEETS</option>
                </Select>
              </div>
            </div>
            {sourceType === "GOOGLE_SHEETS" && (
              <div className="space-y-1">
                <Label htmlFor="sync-external-sheet-id">Google Spreadsheet ID</Label>
                <Input
                  id="sync-external-sheet-id"
                  value={externalResourceId}
                  onChange={(e) => setExternalResourceId(e.target.value)}
                  placeholder="e.g. 1BxiMVs0XRA5nFMdKvBdBZjgmUUqptlbs74OgvE2upms"
                />
              </div>
            )}
            <Button onClick={() => createSourceMutation.mutate()} disabled={createSourceMutation.isPending}>
              {t("sync.createSource")}
            </Button>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t("sync.uploadCardTitle")}</CardTitle>
            <CardDescription>{t("sync.uploadCardDesc")}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <div className="space-y-1">
              <Label htmlFor="sync-source-select">{t("sync.selectSourceLabel")}</Label>
              <Select
                id="sync-source-select"
                aria-label="Select Data Source"
                value={selectedSourceId}
                onChange={(e) => {
                  const nextId = e.target.value;
                  setSelectedSourceId(nextId);
                  const found = (sourcesQuery.data?.data ?? []).find((s) => s.id === nextId);
                  if (found?.source_type === "GOOGLE_SHEETS") {
                    setSheetIdOverride(found.external_resource_id ?? "");
                  }
                }}
              >
                <option value="">{t("sync.selectSourcePlaceholder")}</option>
                {(sourcesQuery.data?.data ?? []).map((src) => (
                  <option key={src.id} value={src.id}>
                    {src.source_name} ({src.source_type})
                  </option>
                ))}
              </Select>
            </div>
            {isGoogleSheetsSource ? (
              <div className="space-y-3">
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div className="space-y-1">
                    <Label htmlFor="gsheet-id">Spreadsheet ID</Label>
                    <Input
                      id="gsheet-id"
                      value={sheetIdOverride}
                      onChange={(e) => setSheetIdOverride(e.target.value)}
                      placeholder="1BxiMVs0XRA5nFMdKvBd..."
                    />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="gsheet-range">Sheet Range (A1 notation)</Label>
                    <Input
                      id="gsheet-range"
                      value={sheetRange}
                      onChange={(e) => setSheetRange(e.target.value)}
                      placeholder="Sheet1!A1:Z1000"
                    />
                  </div>
                </div>
                <Button
                  onClick={() => googleSheetPreviewMutation.mutate()}
                  disabled={googleSheetPreviewMutation.isPending}
                >
                  {googleSheetPreviewMutation.isPending ? t("sync.analyzing") : "Fetch & Preview Google Sheet"}
                </Button>
              </div>
            ) : (
              <>
                <div className="space-y-1">
                  <Label htmlFor="sync-file-input">{t("sync.fileLabel")}</Label>
                  <Input
                    id="sync-file-input"
                    type="file"
                    accept=".csv,.xlsx"
                    onChange={(e) => setFile(e.target.files?.[0] ?? null)}
                  />
                </div>
                <Button onClick={() => previewMutation.mutate()} disabled={previewMutation.isPending}>
                  {previewMutation.isPending ? t("sync.analyzing") : t("sync.uploadPreviewBtn")}
                </Button>
              </>
            )}
          </CardContent>
        </Card>
      </div>

      {/* Flatfile-inspired Column Mapping Preview */}
      <Card>
        <CardHeader>
          <CardTitle>{t("sync.mappingTitle")}</CardTitle>
          <CardDescription>{t("sync.mappingDesc")}</CardDescription>
        </CardHeader>
        <CardContent className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {STANDARD_MAPPINGS.map((m) => (
            <div
              key={m.source}
              className="space-y-2 rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] p-3 text-xs"
            >
              <div className="flex items-center justify-between">
                <span className="font-mono font-semibold text-[var(--jb-text)]">{m.source}</span>
                <Badge variant="success">
                  <CheckCircle2 className="h-3 w-3" />
                  {t("sync.confirmedMapping")}
                </Badge>
              </div>
              <div className="flex items-center gap-1.5 font-mono text-[11px] text-[var(--jb-accent)]">
                <ArrowRight className="h-3 w-3" />
                <span>{m.target}</span>
              </div>
              <div className="truncate font-mono text-[11px] text-[var(--jb-text-muted)]">e.g. {m.sample}</div>
            </div>
          ))}
        </CardContent>
      </Card>

      {preview && (
        <Card>
          <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-3">
            <div>
              <CardTitle>
                {t("sync.previewTitle")} — {preview.sync_run.status}
              </CardTitle>
              <CardDescription className="font-mono">
                Read: {preview.sync_run.total_read} | New: {preview.sync_run.created_count} | Updated:{" "}
                {preview.sync_run.updated_count} | Conflicts: {preview.sync_run.conflict_count} | Errors:{" "}
                {preview.sync_run.error_count} | Missing: {preview.sync_run.missing_from_source_count ?? 0}
              </CardDescription>
            </div>
            {preview.sync_run.status === "PENDING" && (
              <div className="flex gap-2">
                <Button variant="outline" onClick={() => cancelMutation.mutate(preview.sync_run.id)}>
                  {t("sync.cancelRun")}
                </Button>
                <Button onClick={() => confirmMutation.mutate(preview.sync_run.id)}>
                  {t("sync.confirmSync")}
                </Button>
              </div>
            )}
          </CardHeader>
          <CardContent className="space-y-4">
            {(preview.conflicts ?? []).length > 0 && (
              <div className="space-y-2">
                <h4 className="text-xs font-semibold uppercase tracking-wider text-[var(--jb-warning-text)]">
                  {t("sync.conflictsHeading")}
                </h4>
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{t("sync.col.field")}</TableHead>
                      <TableHead>{t("sync.col.clubhub")}</TableHead>
                      <TableHead>{t("sync.col.source")}</TableHead>
                      <TableHead>{t("sync.col.status")}</TableHead>
                      <TableHead className="text-right">{t("sync.col.resolve")}</TableHead>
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
                        <TableCell className="space-x-1.5 text-right">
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
                                {t("sync.keepClubhub")}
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
                                {t("sync.useSource")}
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
          <CardTitle>{t("sync.recentRuns")}</CardTitle>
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
  );
}
