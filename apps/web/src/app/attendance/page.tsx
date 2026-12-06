"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AdminShell } from "@/components/layout/admin-shell";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ApiError, apiRequest } from "@/lib/api/client";
import type { AttendanceSessionView, EventListPage, SessionAttendanceView } from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";

export default function AttendancePage() {
  const { activeClubId, isClubWideAdmin } = useAuth();
  const queryClient = useQueryClient();

  const [selectedEventId, setSelectedEventId] = useState("");
  const [selectedSessionId, setSelectedSessionId] = useState("");
  const [sessionName, setSessionName] = useState("Morning Session");
  const [memberId, setMemberId] = useState("");
  const [status, setStatus] = useState<"PRESENT" | "ABSENT" | "EXCUSED">("PRESENT");
  const [feedback, setFeedback] = useState<string | null>(null);

  const eventsQuery = useQuery({
    queryKey: ["events", activeClubId],
    enabled: Boolean(activeClubId),
    queryFn: () => apiRequest<EventListPage>(`/api/v1/clubs/${activeClubId}/events?page=1&page_size=20`),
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
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Bulk import failed"),
  });

  const correctMutation = useMutation({
    mutationFn: ({ recordId, toStatus }: { recordId: string; toStatus: "PRESENT" | "ABSENT" | "EXCUSED" }) =>
      apiRequest(`/api/v1/clubs/${activeClubId}/attendance-records/${recordId}`, {
        method: "PATCH",
        body: JSON.stringify({ status: toStatus, reason: "Updated via Admin Attendance Console" }),
      }),
    onSuccess: () => {
      setFeedback("Attendance corrected with audit reason.");
      queryClient.invalidateQueries({
        queryKey: ["attendance-records", activeClubId, selectedEventId, selectedSessionId],
      });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Correction failed"),
  });

  return (
    <AdminShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-white">Admin-Managed Attendance</h1>
          <p className="text-sm text-slate-400">
            Manage multi-session attendance (`SCHEDULED` → `OPEN` → `CLOSED`), import registered participants, and audit corrections.
          </p>
        </div>

        {feedback && (
          <div className="rounded-md border border-blue-500/30 bg-blue-500/10 px-4 py-2 text-sm text-blue-200">
            {feedback}
          </div>
        )}

        <Card>
          <CardHeader>
            <CardTitle>Select Event &amp; Session</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-wrap gap-3 items-end">
            <div className="space-y-1 w-72">
              <Label>Event</Label>
              <Select
                value={selectedEventId}
                onChange={(e) => {
                  setSelectedEventId(e.target.value);
                  setSelectedSessionId("");
                }}
              >
                <option value="">Select event...</option>
                {(eventsQuery.data?.data ?? []).map((ev) => (
                  <option key={ev.id} value={ev.id}>
                    {ev.title} ({ev.status})
                  </option>
                ))}
              </Select>
            </div>
            {selectedEventId && (
              <div className="flex gap-2 items-end">
                <div className="space-y-1">
                  <Label>New Session Name</Label>
                  <Input value={sessionName} onChange={(e) => setSessionName(e.target.value)} />
                </div>
                <Button onClick={() => createSessionMutation.mutate()}>Create Session</Button>
              </div>
            )}
          </CardContent>
        </Card>

        {selectedEventId && (
          <Card>
            <CardHeader>
              <CardTitle>Sessions</CardTitle>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Name</TableHead>
                    <TableHead>Type</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead className="text-right">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(sessionsQuery.data?.data ?? []).map((s) => (
                    <TableRow key={s.id}>
                      <TableCell className="font-medium text-white">{s.name}</TableCell>
                      <TableCell>{s.session_type}</TableCell>
                      <TableCell>
                        <Badge variant={s.status === "OPEN" ? "success" : "secondary"}>{s.status}</Badge>
                      </TableCell>
                      <TableCell className="text-right space-x-2">
                        {s.status === "SCHEDULED" && (
                          <Button size="sm" onClick={() => sessionTransitionMutation.mutate({ id: s.id, action: "open" })}>
                            Open
                          </Button>
                        )}
                        {s.status === "OPEN" && (
                          <Button size="sm" variant="outline" onClick={() => sessionTransitionMutation.mutate({ id: s.id, action: "close" })}>
                            Close
                          </Button>
                        )}
                        <Button size="sm" variant="ghost" onClick={() => setSelectedSessionId(s.id)}>
                          Records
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
            <CardHeader className="flex flex-row items-center justify-between">
              <div>
                <CardTitle>Session Records — {recordsQuery.data.session.name}</CardTitle>
                <CardDescription>
                  Status: {recordsQuery.data.session.status} | Corrections logged: {recordsQuery.data.change_history.length}
                </CardDescription>
              </div>
              <Button variant="secondary" size="sm" onClick={() => bulkImportMutation.mutate()}>
                Import Registered Participants
              </Button>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="flex gap-2">
                <Input placeholder="Member UUID..." value={memberId} onChange={(e) => setMemberId(e.target.value)} />
                <Select value={status} onChange={(e) => setStatus(e.target.value as "PRESENT" | "ABSENT" | "EXCUSED")} className="w-40">
                  <option value="PRESENT">PRESENT</option>
                  <option value="ABSENT">ABSENT</option>
                  <option value="EXCUSED">EXCUSED</option>
                </Select>
                <Button onClick={() => recordSingleMutation.mutate()} disabled={!memberId}>
                  Record
                </Button>
              </div>

              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Member ID</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead className="text-right">Correction (Club-wide Admin)</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {recordsQuery.data.records.map((r) => (
                    <TableRow key={r.id}>
                      <TableCell className="font-mono text-xs">{r.member_id}</TableCell>
                      <TableCell>
                        <Badge variant={r.status === "PRESENT" ? "success" : "warning"}>{r.status}</Badge>
                      </TableCell>
                      <TableCell className="text-right space-x-2">
                        {isClubWideAdmin && (
                          <>
                            <Button
                              size="sm"
                              variant="outline"
                              onClick={() => correctMutation.mutate({ recordId: r.id, toStatus: "EXCUSED" })}
                            >
                              Mark Excused
                            </Button>
                            <Button
                              size="sm"
                              variant="ghost"
                              onClick={() => correctMutation.mutate({ recordId: r.id, toStatus: "PRESENT" })}
                            >
                              Mark Present
                            </Button>
                          </>
                        )}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        )}
      </div>
    </AdminShell>
  );
}
