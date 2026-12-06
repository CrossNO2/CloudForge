"use client";

import React, { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { AdminShell } from "@/components/layout/admin-shell";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ApiError, apiRequest, makeIdempotencyKey } from "@/lib/api/client";
import type { EventListPage, EventParticipantView, EventView } from "@/lib/api/types";
import { useAuth } from "@/lib/auth/session";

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
  const queryClient = useQueryClient();
  const [selectedEventId, setSelectedEventId] = useState<string | null>(null);
  const [memberIdInput, setMemberIdInput] = useState("");
  const [feedback, setFeedback] = useState<string | null>(null);

  const eventsQuery = useQuery({
    queryKey: ["events", activeClubId],
    enabled: Boolean(activeClubId),
    queryFn: () => apiRequest<EventListPage>(`/api/v1/clubs/${activeClubId}/events?page=1&page_size=20`),
  });

  const participantsQuery = useQuery({
    queryKey: ["event-participants", activeClubId, selectedEventId],
    enabled: Boolean(activeClubId && selectedEventId),
    queryFn: () =>
      apiRequest<{ data: EventParticipantView[] }>(
        `/api/v1/clubs/${activeClubId}/events/${selectedEventId}/participants`,
      ),
  });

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
    },
    onError: (err) => setFeedback(err instanceof ApiError ? err.message : "Registration failed"),
  });

  return (
    <AdminShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-white">Event Management</h1>
          <p className="text-sm text-slate-400">
            Create events, manage lifecycle transitions, and register active members with atomic capacity protection.
          </p>
        </div>

        {feedback && (
          <div className="rounded-md border border-blue-500/30 bg-blue-500/10 px-4 py-2 text-sm text-blue-200">
            {feedback}
          </div>
        )}

        <div className="grid gap-6 lg:grid-cols-3">
          <Card className="lg:col-span-2">
            <CardHeader>
              <CardTitle>Club Events</CardTitle>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Title</TableHead>
                    <TableHead>Capacity</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead className="text-right">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(eventsQuery.data?.data ?? []).map((ev) => (
                    <TableRow key={ev.id}>
                      <TableCell className="font-medium text-white">{ev.title}</TableCell>
                      <TableCell>
                        {ev.registered_count} / {ev.capacity}
                      </TableCell>
                      <TableCell>
                        <Badge variant={ev.status === "PUBLISHED" ? "success" : "secondary"}>{ev.status}</Badge>
                      </TableCell>
                      <TableCell className="text-right space-x-2">
                        {ev.status === "DRAFT" && (
                          <Button size="sm" onClick={() => transitionMutation.mutate({ id: ev.id, action: "publish" })}>
                            Publish
                          </Button>
                        )}
                        {ev.status === "PUBLISHED" && (
                          <Button size="sm" variant="outline" onClick={() => transitionMutation.mutate({ id: ev.id, action: "complete" })}>
                            Complete
                          </Button>
                        )}
                        <Button size="sm" variant="ghost" onClick={() => setSelectedEventId(ev.id)}>
                          Roster
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>

          <div className="space-y-6">
            <Card>
              <CardHeader>
                <CardTitle>Create Event (DRAFT)</CardTitle>
              </CardHeader>
              <CardContent>
                <form onSubmit={form.handleSubmit((v) => createMutation.mutate(v))} className="space-y-3">
                  <div className="space-y-1">
                    <Label>Title</Label>
                    <Input placeholder="Outdoor Sketching" {...form.register("title")} />
                  </div>
                  <div className="space-y-1">
                    <Label>Location</Label>
                    <Input placeholder="HAU Courtyard" {...form.register("location")} />
                  </div>
                  <div className="space-y-1">
                    <Label>Capacity</Label>
                    <Input type="number" {...form.register("capacity", { valueAsNumber: true })} />
                  </div>
                  <div className="space-y-1">
                    <Label>Starts At</Label>
                    <Input type="datetime-local" {...form.register("starts_at")} />
                  </div>
                  <div className="space-y-1">
                    <Label>Ends At</Label>
                    <Input type="datetime-local" {...form.register("ends_at")} />
                  </div>
                  <Button type="submit" className="w-full" disabled={createMutation.isPending}>
                    Create Event
                  </Button>
                </form>
              </CardContent>
            </Card>

            {selectedEventId && (
              <Card>
                <CardHeader>
                  <CardTitle>Participants Roster</CardTitle>
                  <CardDescription className="font-mono text-xs">{selectedEventId}</CardDescription>
                </CardHeader>
                <CardContent className="space-y-3">
                  <div className="flex gap-2">
                    <Input
                      placeholder="Member UUID..."
                      value={memberIdInput}
                      onChange={(e) => setMemberIdInput(e.target.value)}
                    />
                    <Button size="sm" onClick={() => addParticipantMutation.mutate()} disabled={!memberIdInput}>
                      Register
                    </Button>
                  </div>
                  <div className="space-y-1 max-h-48 overflow-auto text-xs">
                    {(participantsQuery.data?.data ?? []).map((p) => (
                      <div key={p.id} className="flex justify-between rounded bg-slate-950 p-2">
                        <span className="font-mono">{p.member_id}</span>
                        <Badge variant={p.status === "REGISTERED" ? "success" : "secondary"}>{p.status}</Badge>
                      </div>
                    ))}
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
