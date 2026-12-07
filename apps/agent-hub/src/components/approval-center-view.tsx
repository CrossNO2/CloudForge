"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { CheckCircle2, FileSearch, RefreshCw, RotateCcw, XCircle } from "lucide-react";
import { decideApproval, fetchApprovals } from "@/lib/hub-client";
import type { ApprovalDecision, ApprovalRequestView } from "@/lib/types";
import { ArtifactModal } from "./artifact-modal";
import { StatusBadge } from "./status-badge";

export function ApprovalCenterView() {
  const [filter, setFilter] = useState<"PENDING" | "ALL">("PENDING");
  const [approvals, setApprovals] = useState<ApprovalRequestView[]>([]);
  const [loading, setLoading] = useState(true);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [actorByApproval, setActorByApproval] = useState<Record<string, string>>({});
  const [commentByApproval, setCommentByApproval] = useState<Record<string, string>>({});
  const [inspectArtifactId, setInspectArtifactId] = useState<string | null>(null);

  const loadApprovals = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const list = await fetchApprovals({ status: filter });
      setApprovals(list);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load approval requests");
    } finally {
      setLoading(false);
    }
  }, [filter]);

  useEffect(() => {
    void loadApprovals();
  }, [loadApprovals]);

  async function handleDecision(approvalId: string, decision: ApprovalDecision) {
    const comment = (commentByApproval[approvalId] ?? "").trim();
    const actor = (actorByApproval[approvalId] ?? "Cross").trim() || "Cross";

    if (comment.length < 2) {
      setError("Comment must contain at least 2 characters before recording an audit decision.");
      return;
    }

    setBusyId(approvalId);
    setError(null);
    try {
      await decideApproval(approvalId, { decision, actor, comment });
      setCommentByApproval((prev) => ({ ...prev, [approvalId]: "" }));
      await loadApprovals();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to submit approval decision");
    } finally {
      setBusyId(null);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold tracking-tight text-slate-100">Approval Center (HITL)</h1>
          <p className="mt-1 text-sm text-slate-400">
            Review architecture plans and final security verification reports; every decision writes to{" "}
            <code className="text-cyan-300">approval_audit_logs</code>.
          </p>
        </div>

        <div className="flex items-center gap-2">
          <div className="inline-flex rounded-lg border border-slate-800 bg-[#0e121a] p-0.5 text-xs">
            {(["PENDING", "ALL"] as const).map((tab) => (
              <button
                key={tab}
                type="button"
                onClick={() => setFilter(tab)}
                className={`rounded-md px-3 py-1.5 font-medium ${
                  filter === tab ? "bg-cyan-500 text-slate-950" : "text-slate-300 hover:text-white"
                }`}
              >
                {tab}
              </button>
            ))}
          </div>
          <button
            type="button"
            onClick={() => void loadApprovals()}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-800/80 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-700"
          >
            <RefreshCw className="h-3.5 w-3.5" />
            Refresh
          </button>
        </div>
      </div>

      {error && (
        <div
          role="alert"
          className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-300"
        >
          {error}
        </div>
      )}

      {loading ? (
        <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-6 text-sm text-slate-400">
          Loading approval requests...
        </div>
      ) : approvals.length === 0 ? (
        <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-6 text-sm text-slate-400">
          No {filter === "PENDING" ? "pending " : ""}approval requests found.
        </div>
      ) : (
        <div className="space-y-4">
          {approvals.map((req) => {
            const isPending = req.status === "PENDING";
            const actorValue = actorByApproval[req.id] ?? "Cross";
            const commentValue = commentByApproval[req.id] ?? "";
            const isBusy = busyId === req.id;

            return (
              <article
                key={req.id}
                className="rounded-xl border border-slate-800 bg-[#0e121a] p-5"
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="space-y-1.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <StatusBadge value={req.gate} />
                      <StatusBadge value={req.status} />
                      <span className="font-mono text-xs text-cyan-300">
                        by {req.requested_by_agent}
                      </span>
                    </div>
                    <p className="text-sm font-medium text-slate-100">{req.summary}</p>
                    <p className="font-mono text-xs text-slate-500">
                      Workflow:{" "}
                      <Link href={`/workflows/${req.workflow_id}`} className="text-cyan-400 hover:underline">
                        {req.workflow_id}
                      </Link>
                    </p>
                  </div>

                  {req.artifact_id && (
                    <button
                      type="button"
                      onClick={() => setInspectArtifactId(req.artifact_id ?? null)}
                      className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-800 px-3 py-1.5 text-xs font-medium text-cyan-200 hover:bg-slate-700"
                    >
                      <FileSearch className="h-3.5 w-3.5" />
                      Inspect Artifact
                    </button>
                  )}
                </div>

                {isPending ? (
                  <div className="mt-4 space-y-3 border-t border-slate-800 pt-4">
                    <div className="grid grid-cols-1 gap-3 md:grid-cols-4">
                      <div>
                        <label
                          htmlFor={`actor-${req.id}`}
                          className="mb-1 block text-xs text-slate-400"
                        >
                          Reviewer Actor
                        </label>
                        <input
                          id={`actor-${req.id}`}
                          value={actorValue}
                          onChange={(e) =>
                            setActorByApproval((prev) => ({ ...prev, [req.id]: e.target.value }))
                          }
                          className="w-full rounded-lg border border-slate-700 bg-[#090b10] px-3 py-2 text-sm text-slate-100"
                        />
                      </div>
                      <div className="md:col-span-3">
                        <label
                          htmlFor={`comment-${req.id}`}
                          className="mb-1 block text-xs text-slate-400"
                        >
                          Audit Comment (required)
                        </label>
                        <textarea
                          id={`comment-${req.id}`}
                          rows={2}
                          value={commentValue}
                          onChange={(e) =>
                            setCommentByApproval((prev) => ({ ...prev, [req.id]: e.target.value }))
                          }
                          placeholder="Document rationale for approval, revision, or rejection..."
                          className="w-full rounded-lg border border-slate-700 bg-[#090b10] px-3 py-2 text-sm text-slate-100 placeholder:text-slate-500"
                        />
                      </div>
                    </div>

                    <div className="flex flex-wrap items-center gap-2">
                      <button
                        type="button"
                        disabled={isBusy}
                        onClick={() => void handleDecision(req.id, "APPROVED")}
                        className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-2 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
                      >
                        <CheckCircle2 className="h-3.5 w-3.5" />
                        Approve
                      </button>

                      {req.gate === "FINAL_ACCEPTANCE" && (
                        <button
                          type="button"
                          disabled={isBusy}
                          onClick={() => void handleDecision(req.id, "REVISION_REQUESTED")}
                          className="inline-flex items-center gap-1.5 rounded-lg border border-orange-500/40 bg-orange-500/15 px-3.5 py-2 text-xs font-semibold text-orange-200 hover:bg-orange-500/25 disabled:opacity-50"
                        >
                          <RotateCcw className="h-3.5 w-3.5" />
                          Request Revision
                        </button>
                      )}

                      <button
                        type="button"
                        disabled={isBusy}
                        onClick={() => void handleDecision(req.id, "REJECTED")}
                        className="inline-flex items-center gap-1.5 rounded-lg border border-rose-500/40 bg-rose-500/15 px-3.5 py-2 text-xs font-semibold text-rose-200 hover:bg-rose-500/25 disabled:opacity-50"
                      >
                        <XCircle className="h-3.5 w-3.5" />
                        Reject
                      </button>
                    </div>
                  </div>
                ) : (
                  <div className="mt-4 rounded-lg border border-slate-800/80 bg-[#090b10] p-3 text-xs text-slate-300">
                    <span className="font-semibold text-slate-200">Decided by {req.decided_by || "Unknown"}:</span>{" "}
                    {req.decision_comment || "No comment"}
                  </div>
                )}
              </article>
            );
          })}
        </div>
      )}

      <ArtifactModal
        artifactId={inspectArtifactId}
        onClose={() => setInspectArtifactId(null)}
      />
    </div>
  );
}
