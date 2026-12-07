"use client";

import React, { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { CalendarPlus, UsersRound } from "lucide-react";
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
import type { EventListPage, EventParticipantView, EventView, MemberListPage } from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n/locale";

const createEventSchema = z.object({
  title: z.string().min(2, "Title is required"),
  location: z.string().optional(),
  capacity: z.number().int().min(1, "Capacity must be >= 1"),
  starts_at: z.string().min(1),
  ends_at: z.string().min(1),
});

type CreateEventValues = z.infer<typeof createEventSchema>;

export default function EventsPage() {
  const { activeClubId } = useAuth();
  const { t } = useLocale();
  const queryClient = useQueryClient();
  const [selectedEventId, setSelectedEventId] = useState<string | null>(null);
  const [memberIdInput, setMemberIdInput] = useState("");
  const [feedback, setFeedback] = useState<string | null>(null);

  const eventsQuery = useQuery({
    queryKey: ["events", activeClubId],
    enabled: Boolean(activeClubId),
    queryFn: () => apiRequest<EventListPage>(`/api/v1/clubs/${activeClubId}/events?page=1&page_size=20`),
  });

  const membersQuery = useQuery({
    queryKey: ["event-members-picker", activeClubId],
    enabled: Boolean(activeClubId),
    queryFn: () => apiRequest<MemberListPage>(`/api/v1/clubs/${activeClubId}/members?page=1&page_size=100`),
  });

  const participantsQuery = useQuery({
    queryKey: ["event-participants", activeClubId, selectedEventId],
    enabled: Boolean(activeClubId && selectedEventId),
    queryFn: () =>
      apiRequest<{ data: EventParticipantView[] }>(
        `/api/v1/clubs/${activeClubId}/events/${selectedEventId}/participants`,
      ),
  });

  const memberById = useMemo(
    () => new Map((membersQuery.data?.data ?? []).map((m) => [m.id, m])),
    [membersQuery.data],
  );

  const selectedEvent = useMemo(
    () => (eventsQuery.data?.data ?? []).find((e) => e.id === selectedEventId) ?? null,
    [eventsQuery.data, selectedEventId],
  );

  const form = useForm<CreateEventValues>({
    resolver: zodResolver(createEventSchema),
    defaultValues: {
      title: "",
      location: "",
      capacity: 30,
      starts_at: new Date(Date.now() + 86_400_000).toISOString().slice(0, 16),
      ends_at: new Date(Date.now() + 97_200_000).toISOString().slice(0, 16),
    },
  });

  const createMutation = useMutation({
    mutationFn: (v: CreateEventValues) =>
      apiRequest<EventView>(`/api/v1/clubs/${activeClubId}/events`, {
        method: "POST",
        body: JSON.stringify({
          title: v.title,
          location: v.location || undefined,
          capacity: v.capacity,
          starts_at: new Date(v.starts_at).toISOString(),
          ends_at: new Date(v.ends_at).toISOString(),
        }),
      }),
    onSuccess: (ev) => {
      form.reset();
      setSelectedEventId(ev.id);
      setFeedback(`Event "${ev.title}" created in DRAFT.`);
      queryClient.invalidateQueries({ queryKey: ["events", activeClubId] });
      queryClient.invalidateQueries({ queryKey: ["dashboard-overview", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Failed to create event"),
  });

  const transitionMutation = useMutation({
    mutationFn: ({ id, action }: { id: string; action: "publish" | "cancel" | "complete" }) =>
      apiRequest<EventView>(`/api/v1/clubs/${activeClubId}/events/${id}/${action}`, {
        method: "POST",
        body: action === "cancel" ? JSON.stringify({ reason: "Cancelled by admin" }) : undefined,
      }),
    onSuccess: (ev) => {
      setFeedback(`Event "${ev.title}" transitioned to ${ev.status}.`);
      queryClient.invalidateQueries({ queryKey: ["events", activeClubId] });
      queryClient.invalidateQueries({ queryKey: ["dashboard-overview", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Transition failed"),
  });

  const addParticipantMutation = useMutation({
    mutationFn: () =>
      apiRequest<EventParticipantView>(
        `/api/v1/clubs/${activeClubId}/events/${selectedEventId}/participants`,
        {
          method: "POST",
          idempotencyKey: makeIdempotencyKey("event-add"),
          body: JSON.stringify({ member_id: memberIdInput.trim() }),
        },
      ),
    onSuccess: () => {
      setMemberIdInput("");
      setFeedback("Participant registered atomically.");
      queryClient.invalidateQueries({ queryKey: ["event-participants", activeClubId, selectedEventId] });
      queryClient.invalidateQueries({ queryKey: ["events", activeClubId] });
      queryClient.invalidateQueries({ queryKey: ["dashboard-overview", activeClubId] });
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Registration failed"),
  });

  return (
    <AdminShell>
      <div className="space-y-5">
        <div className="border-b border-[var(--jb-border-subtle)] pb-4">
          <h1 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">{t("events.title")}</h1>
          <p className="mt-0.5 text-xs text-[var(--jb-text-secondary)]">{t("events.subtitle")}</p>
        </div>

        <FeedbackBanner message={feedback} onDismiss={() => setFeedback(null)} />

        <div className="grid gap-5 lg:grid-cols-3">
          <Card className="lg:col-span-2">
            <CardHeader>
              <CardTitle>{t("events.listTitle")}</CardTitle>
              <CardDescription>{t("events.listDesc")}</CardDescription>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("events.col.title")}</TableHead>
                    <TableHead className="w-40">{t("events.col.capacity")}</TableHead>
                    <TableHead>{t("events.col.status")}</TableHead>
                    <TableHead className="text-right">{t("events.col.actions")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(eventsQuery.data?.data ?? []).length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={4} className="text-center text-xs text-[var(--jb-text-secondary)]">
                        {t("events.empty")}
                      </TableCell>
                    </TableRow>
                  ) : (
                    (eventsQuery.data?.data ?? []).map((ev) => {
                      const pct = Math.min(100, Math.round((ev.registered_count / Math.max(1, ev.capacity)) * 100));
                      return (
                        <TableRow
                          key={ev.id}
                          className={selectedEventId === ev.id ? "bg-[var(--jb-selection)]/40" : undefined}
                        >
                          <TableCell>
                            <div className="font-medium text-[var(--jb-text)]">{ev.title}</div>
                            {ev.location && (
                              <div className="text-[11px] text-[var(--jb-text-secondary)]">{ev.location}</div>
                            )}
                          </TableCell>
                          <TableCell>
                            <div className="space-y-1">
                              <div className="font-mono text-xs tabular-nums">
                                {ev.registered_count} / {ev.capacity}
                              </div>
                              <div className="h-1.5 w-28 overflow-hidden rounded-full bg-[var(--jb-surface-subtle)]">
                                <div
                                  className="h-full rounded-full bg-[var(--jb-accent)]"
                                  style={{ width: `${pct}%` }}
                                />
                              </div>
                            </div>
                          </TableCell>
                          <TableCell>
                            <Badge
                              variant={
                                ev.status === "PUBLISHED"
                                  ? "success"
                                  : ev.status === "CANCELLED"
                                    ? "destructive"
                                    : "secondary"
                              }
                            >
                              {ev.status}
                            </Badge>
                          </TableCell>
                          <TableCell className="text-right space-x-1.5">
                            {ev.status === "DRAFT" && (
                              <Button
                                size="sm"
                                onClick={() => transitionMutation.mutate({ id: ev.id, action: "publish" })}
                              >
                                {t("events.publish")}
                              </Button>
                            )}
                            {ev.status === "PUBLISHED" && (
                              <Button
                                size="sm"
                                variant="outline"
                                onClick={() => transitionMutation.mutate({ id: ev.id, action: "complete" })}
                              >
                                {t("events.complete")}
                              </Button>
                            )}
                            <Button size="sm" variant="ghost" onClick={() => setSelectedEventId(ev.id)}>
                              {t("events.rosterBtn")}
                            </Button>
                          </TableCell>
                        </TableRow>
                      );
                    })
                  )}
                </TableBody>
              </Table>
            </CardContent>
          </Card>

          <div className="space-y-5">
            <Card>
              <CardHeader>
                <div className="flex items-center gap-2">
                  <CalendarPlus className="h-4 w-4 text-[var(--jb-accent)]" />
                  <CardTitle>{t("events.createTitle")}</CardTitle>
                </div>
              </CardHeader>
              <CardContent>
                <form onSubmit={form.handleSubmit((v) => createMutation.mutate(v))} className="space-y-3">
                  <div className="space-y-1">
                    <Label htmlFor="ev-title">{t("events.field.title")}</Label>
                    <Input id="ev-title" placeholder="Outdoor Sketching" {...form.register("title")} />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="ev-location">{t("events.field.location")}</Label>
                    <Input id="ev-location" placeholder="HAU Courtyard" {...form.register("location")} />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="ev-capacity">{t("events.field.capacity")}</Label>
                    <Input
                      id="ev-capacity"
                      type="number"
                      {...form.register("capacity", { valueAsNumber: true })}
                    />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="ev-starts">{t("events.field.startsAt")}</Label>
                    <Input id="ev-starts" type="datetime-local" {...form.register("starts_at")} />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="ev-ends">{t("events.field.endsAt")}</Label>
                    <Input id="ev-ends" type="datetime-local" {...form.register("ends_at")} />
                  </div>
                  <Button type="submit" className="w-full" disabled={createMutation.isPending}>
                    {t("events.createBtn")}
                  </Button>
                </form>
              </CardContent>
            </Card>

            {selectedEventId && (
              <Card>
                <CardHeader>
                  <div className="flex items-center gap-2">
                    <UsersRound className="h-4 w-4 text-[var(--jb-success-text)]" />
                    <CardTitle>{t("events.rosterTitle")}</CardTitle>
                  </div>
                  <CardDescription>{selectedEvent?.title ?? selectedEventId}</CardDescription>
                </CardHeader>
                <CardContent className="space-y-3">
                  <div className="flex gap-2">
                    <Select
                      aria-label="Select member to register"
                      value={memberIdInput}
                      onChange={(e) => setMemberIdInput(e.target.value)}
                    >
                      <option value="">{t("events.selectMember")}</option>
                      {(membersQuery.data?.data ?? []).map((m) => (
                        <option key={m.id} value={m.id}>
                          {m.member_code} — {m.full_name}
                        </option>
                      ))}
                    </Select>
                    <Button
                      size="sm"
                      onClick={() => addParticipantMutation.mutate()}
                      disabled={!memberIdInput || addParticipantMutation.isPending}
                    >
                      {t("events.registerBtn")}
                    </Button>
                  </div>
                  <div className="space-y-1.5 max-h-52 overflow-y-auto text-xs">
                    {(participantsQuery.data?.data ?? []).length === 0 ? (
                      <div className="text-[var(--jb-text-muted)]">{t("events.noParticipants")}</div>
                    ) : (
                      (participantsQuery.data?.data ?? []).map((p) => {
                        const member = memberById.get(p.member_id);
                        return (
                          <div
                            key={p.id}
                            className="flex items-center justify-between gap-2 rounded-[5px] border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] p-2"
                          >
                            <div className="min-w-0 truncate">
                              <span className="font-mono font-semibold text-[var(--jb-text)]">
                                {member?.member_code ?? p.member_id.slice(0, 8)}
                              </span>
                              {member && (
                                <span className="ml-1.5 text-[var(--jb-text-secondary)]">{member.full_name}</span>
                              )}
                            </div>
                            <Badge variant={p.status === "REGISTERED" ? "success" : "secondary"}>{p.status}</Badge>
                          </div>
                        );
                      })
                    )}
                  </div>
                </CardContent>
              </Card>
            )}
          </div>
        </div>
      </div>
    </AdminShell>
  );
}
