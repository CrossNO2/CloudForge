"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import {
  AlertTriangle,
  ArrowLeft,
  Ban,
  FileCode2,
  GitBranch,
  Play,
  RotateCcw,
} from "lucide-react";
import {
  cancelWorkflow,
  decideApproval,
  fetchWorkflowDetail,
  resumeWorkflow,
  startWorkflow,
} from "@/lib/hub-client";
import type { ApprovalDecision, WorkflowDetailResponse } from "@/lib/types";
import { ArtifactModal } from "./artifact-modal";
import { StatusBadge } from "./status-badge";

export function WorkflowDetailView({ workflowId }: { workflowId: string }) {
  const [detail, setDetail] = useState<WorkflowDetailResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [selectedArtifactId, setSelectedArtifactId] = useState<string | null>(null);
  const [actor, setActor] = useState("Cross");
  const [comment, setComment] = useState("");

  const loadDetail = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await fetchWorkflowDetail(workflowId);
      setDetail(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load workflow detail");
    } finally {
      setLoading(false);
    }
  }, [workflowId]);

  useEffect(() => {
    void loadDetail();
  }, [loadDetail]);

  async function runAction(fn: () => Promise<WorkflowDetailResponse>) {
    setBusy(true);
    setError(null);
    try {
      const updated = await fn();
      setDetail(updated);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Workflow action failed");
    } finally {
      setBusy(false);
    }
  }

  async function handleInlineApproval(approvalId: string, decision: ApprovalDecision) {
    if (comment.trim().length < 2) {
      setError("Please enter an audit comment (at least 2 characters) before deciding.");
      return;
    }
    await runAction(async () => {
      const updated = await decideApproval(approvalId, {
        decision,
        actor: actor.trim() || "Cross",
        comment: comment.trim(),
      });
      setComment("");
      return updated;
    });
  }

  if (loading) {
    return <p className="text-sm text-slate-400">Loading workflow checkpoints &amp; executions...</p>;
  }

  if (!detail) {
    return (
      <div className="space-y-3">
        <Link href="/" className="inline-flex items-center gap-1.5 text-sm text-cyan-300 hover:underline">
          <ArrowLeft className="h-4 w-4" /> Back to Workflows
        </Link>
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-4 text-sm text-rose-300">
          {error || "Workflow not found."}
        </div>
      </div>
    );
  }

  const { workflow, checkpoints, executions, artifacts, approvals } = detail;
  const totalTokens = executions.reduce((acc, e) => acc + (e.token_usage?.total_tokens ?? 0), 0);
  const pendingApproval = approvals.find((a) => a.status === "PENDING");
  const isTerminal = workflow.state === "COMPLETED" || workflow.state === "CANCELLED";

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <Link href="/" className="mb-2 inline-flex items-center gap-1.5 text-xs text-cyan-300 hover:underline">
            <ArrowLeft className="h-3.5 w-3.5" /> Workflows
          </Link>
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-xl font-semibold text-slate-100">{workflow.title}</h1>
            <StatusBadge value={workflow.state} />
            <StatusBadge value={workflow.mode} />
          </div>
          <p className="mt-1.5 max-w-3xl text-sm text-slate-400">{workflow.task_description}</p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {workflow.state === "RECEIVED" && (
            <button
              type="button"
              disabled={busy}
              onClick={() => void runAction(() => startWorkflow(workflow.id))}
              className="inline-flex items-center gap-1.5 rounded-lg bg-cyan-500 px-3.5 py-2 text-xs font-semibold text-slate-950 hover:bg-cyan-400 disabled:opacity-50"
            >
              <Play className="h-3.5 w-3.5" /> Start Workflow
            </button>
          )}
          {workflow.state === "FAILED" && (
            <button
              type="button"
              disabled={busy}
              onClick={() => void runAction(() => resumeWorkflow(workflow.id))}
              className="inline-flex items-center gap-1.5 rounded-lg bg-amber-500 px-3.5 py-2 text-xs font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
            >
              <RotateCcw className="h-3.5 w-3.5" /> Resume from Checkpoint
            </button>
          )}
          {!isTerminal && workflow.state !== "FAILED" && (
            <button
              type="button"
              disabled={busy}
              onClick={() => void runAction(() => cancelWorkflow(workflow.id))}
              className="inline-flex items-center gap-1.5 rounded-lg border border-rose-500/40 bg-rose-500/15 px-3 py-2 text-xs font-medium text-rose-200 hover:bg-rose-500/25 disabled:opacity-50"
            >
              <Ban className="h-3.5 w-3.5" /> Cancel
            </button>
          )}
        </div>
      </div>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">
          {error}
        </div>
      )}

      {workflow.last_error && (
        <div className="flex items-start gap-2.5 rounded-lg border border-rose-500/40 bg-rose-500/10 p-4 text-sm text-rose-200">
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-rose-400" />
          <div>
            <p className="font-semibold">Last Error</p>
            <p className="mt-0.5 font-mono text-xs">{workflow.last_error}</p>
          </div>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-4">
          <p className="text-xs text-slate-400">Spend / Budget</p>
          <p className="mt-1 font-mono text-lg font-semibold text-slate-100">
            ${workflow.spent_usd.toFixed(6)}{" "}
            <span className="text-xs font-normal text-slate-500">/ ${workflow.budget_usd.toFixed(2)}</span>
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-4">
          <p className="text-xs text-slate-400">Total Tokens</p>
          <p className="mt-1 font-mono text-lg font-semibold text-slate-100">{totalTokens}</p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-4">
          <p className="text-xs text-slate-400">Steps / Checkpoints</p>
          <p className="mt-1 font-mono text-lg font-semibold text-slate-100">
            {workflow.step_count} / {checkpoints.length}
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-4">
          <p className="text-xs text-slate-400">Revisions / Artifacts</p>
          <p className="mt-1 font-mono text-lg font-semibold text-slate-100">
            {workflow.revision_count} / {artifacts.length}
          </p>
        </div>
      </div>

      {pendingApproval && (
        <section className="rounded-xl border border-amber-500/40 bg-amber-500/5 p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <StatusBadge value={pendingApproval.gate} />
              <h2 className="text-sm font-semibold text-amber-200">HITL Decision Required</h2>
            </div>
            {pendingApproval.artifact_id && (
              <button
                type="button"
                onClick={() => setSelectedArtifactId(pendingApproval.artifact_id ?? null)}
                className="rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1 text-xs text-cyan-300 hover:bg-slate-800"
              >
                Inspect Linked Artifact
              </button>
            )}
          </div>
          <p className="mt-2 text-sm text-slate-300">{pendingApproval.summary}</p>
          <div className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-4">
            <input
              value={actor}
              onChange={(e) => setActor(e.target.value)}
              placeholder="Actor name"
              className="rounded-lg border border-slate-700 bg-[#090b10] px-3 py-2 text-sm text-slate-100"
            />
            <input
              value={comment}
              onChange={(e) => setComment(e.target.value)}
              placeholder="Audit comment (required)"
              className="rounded-lg border border-slate-700 bg-[#090b10] px-3 py-2 text-sm text-slate-100 md:col-span-3"
            />
          </div>
          <div className="mt-3 flex flex-wrap gap-2">
            <button
              type="button"
              disabled={busy}
              onClick={() => void handleInlineApproval(pendingApproval.id, "APPROVED")}
              className="rounded-lg bg-emerald-500 px-3.5 py-1.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
            >
              Approve
            </button>
            {pendingApproval.gate === "FINAL_ACCEPTANCE" && (
              <button
                type="button"
                disabled={busy}
                onClick={() => void handleInlineApproval(pendingApproval.id, "REVISION_REQUESTED")}
                className="rounded-lg border border-orange-500/40 bg-orange-500/15 px-3.5 py-1.5 text-xs font-semibold text-orange-200 hover:bg-orange-500/25 disabled:opacity-50"
              >
                Request Revision
              </button>
            )}
            <button
              type="button"
              disabled={busy}
              onClick={() => void handleInlineApproval(pendingApproval.id, "REJECTED")}
              className="rounded-lg border border-rose-500/40 bg-rose-500/15 px-3.5 py-1.5 text-xs font-semibold text-rose-200 hover:bg-rose-500/25 disabled:opacity-50"
            >
              Reject
            </button>
          </div>
        </section>
      )}

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <section className="rounded-xl border border-slate-800 bg-[#0e121a] p-5">
          <h2 className="mb-3 flex items-center gap-2 text-sm font-semibold text-slate-200">
            <FileCode2 className="h-4 w-4 text-cyan-400" />
            Non-Overlapping File Ownership
          </h2>
          {Object.keys(workflow.file_ownership).length === 0 ? (
            <p className="text-xs text-slate-500">File ownership not locked yet.</p>
          ) : (
            <div className="space-y-3">
              {Object.entries(workflow.file_ownership).map(([agentId, paths]) => (
                <div key={agentId} className="rounded-lg border border-slate-800 bg-[#090b10] p-3">
                  <p className="font-mono text-xs font-semibold text-cyan-300">{agentId}</p>
                  <ul className="mt-1.5 space-y-1 font-mono text-xs text-slate-300">
                    {paths.map((p) => (
                      <li key={p}>{p}</li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="rounded-xl border border-slate-800 bg-[#0e121a] p-5">
          <h2 className="mb-3 text-sm font-semibold text-slate-200">
            Linked Artifacts ({artifacts.length})
          </h2>
          {artifacts.length === 0 ? (
            <p className="text-xs text-slate-500">No artifacts recorded yet.</p>
          ) : (
            <div className="space-y-2">
              {artifacts.map((art) => (
                <button
                  key={art.id}
                  type="button"
                  onClick={() => setSelectedArtifactId(art.id)}
                  className="flex w-full items-center justify-between rounded-lg border border-slate-800 bg-[#090b10] px-3.5 py-2.5 text-left hover:border-cyan-500/40"
                >
                  <div>
                    <p className="text-xs font-semibold text-slate-200">{art.title}</p>
                    <p className="mt-0.5 font-mono text-[11px] text-slate-400">
                      {art.artifact_type} · {art.byte_size}B
                    </p>
                  </div>
                  <span className="font-mono text-xs text-cyan-300">View</span>
                </button>
              ))}
            </div>
          )}
        </section>
      </div>

      <section className="rounded-xl border border-slate-800 bg-[#0e121a] p-5">
        <h2 className="mb-3 text-sm font-semibold text-slate-200">
          Agent Execution Contracts ({executions.length})
        </h2>
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-slate-800 text-slate-400">
              <tr>
                <th className="py-2 pr-4">Step</th>
                <th className="py-2 pr-4">Agent</th>
                <th className="py-2 pr-4">Status</th>
                <th className="py-2 pr-4">Tokens</th>
                <th className="py-2 pr-4">Cost</th>
                <th className="py-2 pr-4">Latency</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70">
              {executions.map((ex) => (
                <tr key={ex.execution_id}>
                  <td className="py-2.5 pr-4 font-mono text-slate-200">{ex.step_id}</td>
                  <td className="py-2.5 pr-4 font-mono text-cyan-300">{ex.agent_id}</td>
                  <td className="py-2.5 pr-4">
                    <StatusBadge value={ex.status} />
                  </td>
                  <td className="py-2.5 pr-4 font-mono text-slate-300">
                    {ex.token_usage?.total_tokens ?? 0}
                  </td>
                  <td className="py-2.5 pr-4 font-mono text-slate-300">
                    ${ex.estimated_cost_usd.toFixed(6)}
                  </td>
                  <td className="py-2.5 pr-4 font-mono text-slate-400">{ex.duration_ms} ms</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      <section className="rounded-xl border border-slate-800 bg-[#0e121a] p-5">
        <h2 className="mb-3 flex items-center gap-2 text-sm font-semibold text-slate-200">
          <GitBranch className="h-4 w-4 text-cyan-400" />
          Checkpoints Timeline ({checkpoints.length})
        </h2>
        <div className="space-y-2">
          {checkpoints.map((cp) => (
            <div
              key={cp.id}
              className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-800 bg-[#090b10] px-3.5 py-2 text-xs"
            >
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-mono font-semibold text-slate-200">{cp.step_name}</span>
                <span className="font-mono text-slate-500">
                  {cp.from_state ?? "INIT"} -&gt; {cp.to_state}
                </span>
              </div>
              <span className="font-mono text-[11px] text-slate-500">{cp.idempotency_key}</span>
            </div>
          ))}
        </div>
      </section>

      <ArtifactModal
        artifactId={selectedArtifactId}
        onClose={() => setSelectedArtifactId(null)}
      />
    </div>
  );
}
