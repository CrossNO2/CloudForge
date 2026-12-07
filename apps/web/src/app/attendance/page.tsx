"use client";

import React, { useMemo, useState } from "react";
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
import { ApiError, apiRequest } from "@/lib/api/client";
import type { AttendanceSessionView, EventListPage, MemberListPage, SessionAttendanceView } from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n/locale";

export default function AttendancePage() {
  const { activeClubId, isClubWideAdmin } = useAuth();
  const { t } = useLocale();
  const queryClient = useQueryClient();

  const [selectedEventId, setSelectedEventId] = useState("");
  const [selectedSessionId, setSelectedSessionId] = useState("");
  const [sessionName, setSessionName] = useState("Morning Session");
  const [memberId, setMemberId] = useState("");
  const [status, setStatus] = useState<"PRESENT" | "ABSENT" | "EXCUSED">("PRESENT");
  const [correctionReason, setCorrectionReason] = useState("Updated via Admin Attendance Console");
  const [feedback, setFeedback] = useState<string | null>(null);

  const eventsQuery = useQuery({
    queryKey: ["events", activeClubId],
    enabled: Boolean(activeClubId),
    queryFn: () => apiRequest<EventListPage>(`/api/v1/clubs/${activeClubId}/events?page=1&page_size=20`),
  });

  const membersQuery = useQuery({
    queryKey: ["attendance-members-picker", activeClubId],
    enabled: Boolean(activeClubId),
    queryFn: () => apiRequest<MemberListPage>(`/api/v1/clubs/${activeClubId}/members?page=1&page_size=100`),
  });

  const sessionsQuery = useQuery({
    queryKey: ["attendance-sessions", activeClubId, selectedEventId],
    enabled: Boolean(activeClubId && selectedEventId),
    queryFn: () =>
      apiRequest<{ data: AttendanceSessionView[] }>(
        `/api/v1/clubs/${activeClubId}/events/${selectedEventId}/attendance-sessions`,
      ),
  });

  const recordsQuery = useQuery({
    queryKey: ["attendance-records", activeClubId, selectedEventId, selectedSessionId],
    enabled: Boolean(activeClubId && selectedEventId && selectedSessionId),
    queryFn: () =>
      apiRequest<SessionAttendanceView>(
        `/api/v1/clubs/${activeClubId}/events/${selectedEventId}/attendance-sessions/${selectedSessionId}/records`,
      ),
  });

  const memberById = useMemo(
    () => new Map((membersQuery.data?.data ?? []).map((m) => [m.id, m])),
    [membersQuery.data],
  );

  const recordById = useMemo(
    () => new Map((recordsQuery.data?.records ?? []).map((r) => [r.id, r])),
    [recordsQuery.data],
  );

  const createSessionMutation = useMutation({
    mutationFn: () => {
      const start = new Date(Date.now() + 3_600_000);
      const end = new Date(start.getTime() + 7_200_000);
      return apiRequest<AttendanceSessionView>(
        `/api/v1/clubs/${activeClubId}/events/${selectedEventId}/attendance-sessions`,
        {
          method: "POST",
          body: JSON.stringify({
            name: sessionName,
            session_type: "MORNING",
            starts_at: start.toISOString(),
            ends_at: end.toISOString(),
          }),
        },
      );
    },
    onSuccess: (s) => {
      setSelectedSessionId(s.id);
      setFeedback(`Session "${s.name}" created.`);
      queryClient.invalidateQueries({ queryKey: ["attendance-sessions", activeClubId, selectedEventId] });
      queryClient.invalidateQueries({ queryKey: ["dashboard-overview", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Create session failed"),
  });

  const sessionTransitionMutation = useMutation({
    mutationFn: ({ id, action }: { id: string; action: "open" | "close" }) =>
      apiRequest<AttendanceSessionView>(
        `/api/v1/clubs/${activeClubId}/events/${selectedEventId}/attendance-sessions/${id}/${action}`,
        { method: "POST" },
      ),
    onSuccess: (s) => {
      setFeedback(`Session is now ${s.status}.`);
      queryClient.invalidateQueries({ queryKey: ["attendance-sessions", activeClubId, selectedEventId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Session transition failed"),
  });

  const recordSingleMutation = useMutation({
    mutationFn: () =>
      apiRequest(
        `/api/v1/clubs/${activeClubId}/events/${selectedEventId}/attendance-sessions/${selectedSessionId}/records`,
        {
          method: "POST",
          body: JSON.stringify({ member_id: memberId.trim(), status }),
        },
      ),
    onSuccess: () => {
      setMemberId("");
      setFeedback("Attendance recorded.");
      queryClient.invalidateQueries({
        queryKey: ["attendance-records", activeClubId, selectedEventId, selectedSessionId],
      });
      queryClient.invalidateQueries({ queryKey: ["dashboard-overview", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Record failed"),
  });

  const bulkImportMutation = useMutation({
    mutationFn: () =>
      apiRequest<{ created_count: number; skipped_count: number }>(
        `/api/v1/clubs/${activeClubId}/events/${selectedEventId}/attendance-sessions/${selectedSessionId}/records/bulk`,
        {
          method: "POST",
          body: JSON.stringify({ import_from_event_participants: true, default_status: "PRESENT" }),
        },
      ),
    onSuccess: (res) => {
      setFeedback(`Bulk import complete: ${res.created_count} created, ${res.skipped_count} skipped.`);
      queryClient.invalidateQueries({
        queryKey: ["attendance-records", activeClubId, selectedEventId, selectedSessionId],
      });
      queryClient.invalidateQueries({ queryKey: ["dashboard-overview", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Bulk import failed"),
  });

  const correctMutation = useMutation({
    mutationFn: ({ recordId, toStatus }: { recordId: string; toStatus: "PRESENT" | "ABSENT" | "EXCUSED" }) =>
      apiRequest(`/api/v1/clubs/${activeClubId}/attendance-records/${recordId}`, {
        method: "PATCH",
        body: JSON.stringify({
          status: toStatus,
          reason: correctionReason.trim() || "Updated via Admin Attendance Console",
        }),
      }),
    onSuccess: () => {
      setFeedback("Attendance corrected with audit reason.");
      queryClient.invalidateQueries({
        queryKey: ["attendance-records", activeClubId, selectedEventId, selectedSessionId],
      });
      queryClient.invalidateQueries({ queryKey: ["dashboard-overview", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Correction failed"),
  });

  return (
    <AdminShell>
      <div className="space-y-5">
        <div className="border-b border-[var(--jb-border-subtle)] pb-4">
          <h1 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">{t("att.title")}</h1>
          <p className="mt-0.5 text-xs text-[var(--jb-text-secondary)]">{t("att.subtitle")}</p>
        </div>

        <FeedbackBanner message={feedback} onDismiss={() => setFeedback(null)} />

        <Card>
          <CardHeader>
            <CardTitle>{t("att.selectCardTitle")}</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-wrap gap-3 items-end">
            <div className="space-y-1 w-72">
              <Label htmlFor="att-event-select">{t("att.eventLabel")}</Label>
              <Select
                id="att-event-select"
                value={selectedEventId}
                onChange={(e) => {
                  setSelectedEventId(e.target.value);
                  setSelectedSessionId("");
                }}
              >
                <option value="">{t("att.selectEvent")}</option>
                {(eventsQuery.data?.data ?? []).map((ev) => (
                  <option key={ev.id} value={ev.id}>
                    {ev.title} ({ev.status})
                  </option>
                ))}
              </Select>
            </div>
            {selectedEventId && (
              <div className="flex flex-wrap gap-2 items-end">
                <div className="space-y-1">
                  <Label htmlFor="att-new-session">{t("att.newSessionLabel")}</Label>
                  <Input id="att-new-session" value={sessionName} onChange={(e) => setSessionName(e.target.value)} />
                </div>
                <Button onClick={() => createSessionMutation.mutate()} disabled={!sessionName.trim()}>
                  {t("att.createSession")}
                </Button>
              </div>
            )}
          </CardContent>
        </Card>

        {selectedEventId && (
          <Card>
            <CardHeader>
              <CardTitle>{t("att.sessionsTitle")}</CardTitle>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("att.col.name")}</TableHead>
                    <TableHead>{t("att.col.type")}</TableHead>
                    <TableHead>{t("att.col.status")}</TableHead>
                    <TableHead className="text-right">{t("att.col.actions")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(sessionsQuery.data?.data ?? []).map((s) => (
                    <TableRow
                      key={s.id}
                      className={selectedSessionId === s.id ? "bg-[var(--jb-selection)]/40" : undefined}
                    >
                      <TableCell className="font-medium">{s.name}</TableCell>
                      <TableCell className="font-mono text-xs">{s.session_type}</TableCell>
                      <TableCell>
                        <Badge variant={s.status === "OPEN" ? "success" : "secondary"}>{s.status}</Badge>
                      </TableCell>
                      <TableCell className="text-right space-x-1.5">
                        {s.status === "SCHEDULED" && (
                          <Button size="sm" onClick={() => sessionTransitionMutation.mutate({ id: s.id, action: "open" })}>
                            {t("att.openBtn")}
                          </Button>
                        )}
                        {s.status === "OPEN" && (
                          <Button
                            size="sm"
                            variant="outline"
                            onClick={() => sessionTransitionMutation.mutate({ id: s.id, action: "close" })}
                          >
                            {t("att.closeBtn")}
                          </Button>
                        )}
                        <Button size="sm" variant="ghost" onClick={() => setSelectedSessionId(s.id)}>
                          {t("att.recordsBtn")}
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        )}

        {selectedSessionId && recordsQuery.data && (
          <Card>
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-3">
              <div>
                <CardTitle>
                  {t("att.recordsTitle")} — {recordsQuery.data.session.name}
                </CardTitle>
                <CardDescription className="font-mono">
                  Status: {recordsQuery.data.session.status} | Corrections logged: {recordsQuery.data.change_history.length}
                </CardDescription>
              </div>
              <Button variant="secondary" size="sm" onClick={() => bulkImportMutation.mutate()}>
                {t("att.importBtn")}
              </Button>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="flex flex-wrap gap-2 items-end">
                <div className="flex-1 min-w-56 space-y-1">
                  <Label htmlFor="att-member-picker">{t("att.memberLabel")}</Label>
                  <Select
                    id="att-member-picker"
                    value={memberId}
                    onChange={(e) => setMemberId(e.target.value)}
                  >
                    <option value="">{t("att.selectMember")}</option>
                    {(membersQuery.data?.data ?? []).map((m) => (
                      <option key={m.id} value={m.id}>
                        {m.member_code} — {m.full_name}
                      </option>
                    ))}
                  </Select>
                </div>
                <div className="w-40 space-y-1">
                  <Label htmlFor="att-status-select">{t("att.statusLabel")}</Label>
                  <Select
                    id="att-status-select"
                    value={status}
                    onChange={(e) => setStatus(e.target.value as "PRESENT" | "ABSENT" | "EXCUSED")}
                  >
                    <option value="PRESENT">PRESENT</option>
                    <option value="ABSENT">ABSENT</option>
                    <option value="EXCUSED">EXCUSED</option>
                  </Select>
                </div>
                <Button onClick={() => recordSingleMutation.mutate()} disabled={!memberId}>
                  {t("att.recordBtn")}
                </Button>
              </div>

              {isClubWideAdmin && (
                <div className="rounded-[6px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] p-3 space-y-1.5">
                  <Label htmlFor="att-correction-reason">{t("att.reasonLabel")}</Label>
                  <Input
                    id="att-correction-reason"
                    value={correctionReason}
                    onChange={(e) => setCorrectionReason(e.target.value)}
                    placeholder={t("att.reasonPlaceholder")}
                  />
                </div>
              )}

              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("att.col.member")}</TableHead>
                    <TableHead>{t("att.col.status")}</TableHead>
                    <TableHead className="text-right">{t("att.col.correction")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {recordsQuery.data.records.map((r) => {
                    const m = memberById.get(r.member_id);
                    return (
                      <TableRow key={r.id}>
                        <TableCell>
                          <div className="font-mono text-xs font-semibold">
                            {m?.member_code ?? r.member_id}
                          </div>
                          {m && <div className="text-xs text-[var(--jb-text-secondary)]">{m.full_name}</div>}
                        </TableCell>
                        <TableCell>
                          <Badge
                            variant={
                              r.status === "PRESENT"
                                ? "success"
                                : r.status === "EXCUSED"
                                  ? "warning"
                                  : "destructive"
                            }
                          >
                            {r.status}
                          </Badge>
                        </TableCell>
                        <TableCell className="text-right space-x-1.5">
                          {isClubWideAdmin && (
                            <>
                              <Button
                                size="sm"
                                variant="outline"
                                onClick={() => correctMutation.mutate({ recordId: r.id, toStatus: "PRESENT" })}
                              >
                                {t("att.markPresent")}
                              </Button>
                              <Button
                                size="sm"
                                variant="outline"
                                onClick={() => correctMutation.mutate({ recordId: r.id, toStatus: "EXCUSED" })}
                              >
                                {t("att.markExcused")}
                              </Button>
                              <Button
                                size="sm"
                                variant="ghost"
                                onClick={() => correctMutation.mutate({ recordId: r.id, toStatus: "ABSENT" })}
                              >
                                {t("att.markAbsent")}
                              </Button>
                            </>
                          )}
                        </TableCell>
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>

              {recordsQuery.data.change_history.length > 0 && (
                <div className="space-y-2 pt-2">
                  <div className="text-xs font-semibold text-[var(--jb-text)]">{t("att.auditTrailTitle")}</div>
                  <div className="space-y-1.5">
                    {recordsQuery.data.change_history.map((ch) => {
                      const rec = recordById.get(ch.attendance_record_id);
                      const m = rec ? memberById.get(rec.member_id) : undefined;
                      return (
                        <div
                          key={ch.id}
                          className="flex flex-wrap items-center justify-between gap-2 rounded-[5px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] px-3 py-2 text-xs"
                        >
                          <div>
                            <span className="font-mono font-semibold">
                              {m?.member_code ?? ch.attendance_record_id.slice(0, 8)}
                            </span>
                            <span className="mx-2 font-mono text-[var(--jb-text-secondary)]">
                              {ch.from_status ?? "INIT"} → {ch.to_status}
                            </span>
                            <span className="text-[var(--jb-text-secondary)]">— {ch.reason}</span>
                          </div>
                          <span className="font-mono text-[11px] text-[var(--jb-text-muted)]">
                            {new Date(ch.changed_at).toLocaleString()}
                          </span>
                        </div>
                      );
                    })}
                  </div>
                </div>
              )}
            </CardContent>
          </Card>
        )}
      </div>
    </AdminShell>
  );
}
