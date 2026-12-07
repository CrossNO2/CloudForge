"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { ArrowRight, Play, Plus, RefreshCw } from "lucide-react";
import { createWorkflow, fetchWorkflows, startWorkflow } from "@/lib/hub-client";
import type { WorkflowSummary } from "@/lib/types";
import { StatusBadge } from "./status-badge";

export function WorkflowsDashboard() {
  const [workflows, setWorkflows] = useState<WorkflowSummary[]>([]);
  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [title, setTitle] = useState("");
  const [taskDescription, setTaskDescription] = useState("");
  const [mode, setMode] = useState<"multi_agent" | "single_agent">("multi_agent");
  const [budgetUsd, setBudgetUsd] = useState("0.50");
  const [startImmediately, setStartImmediately] = useState(true);

  const loadWorkflows = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const list = await fetchWorkflows();
      setWorkflows(list);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load workflows");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadWorkflows();
  }, [loadWorkflows]);

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setSubmitting(true);
    setError(null);
    try {
      const parsedBudget = Number.parseFloat(budgetUsd);
      const created = await createWorkflow({
        title: title.trim(),
        task_description: taskDescription.trim(),
        mode,
        budget_usd: Number.isFinite(parsedBudget) && parsedBudget > 0 ? parsedBudget : 0.5,
      });

      if (startImmediately) {
        await startWorkflow(created.id);
      }

      setTitle("");
      setTaskDescription("");
      await loadWorkflows();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to create workflow");
    } finally {
      setSubmitting(false);
    }
  }

  async function handleStartExisting(workflowId: string) {
    setError(null);
    try {
      await startWorkflow(workflowId);
      await loadWorkflows();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to start workflow");
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold tracking-tight text-slate-100">
            Workflow Manager & Execution History
          </h1>
          <p className="mt-1 text-sm text-slate-400">
            Submit multi-agent or single-agent ClubHub tasks, inspect checkpoints, and manage HITL approval gates.
          </p>
        </div>
        <button
          type="button"
          onClick={() => void loadWorkflows()}
          className="inline-flex items-center gap-2 rounded-lg border border-slate-700 bg-slate-800/80 px-3 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-700"
        >
          <RefreshCw className="h-3.5 w-3.5" />
          Refresh
        </button>
      </div>

      {error && (
        <div
          role="alert"
          className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-300"
        >
          {error}
        </div>
      )}

      <section className="rounded-xl border border-slate-800 bg-[#0e121a] p-5">
        <h2 className="mb-4 flex items-center gap-2 text-sm font-semibold text-slate-200">
          <Plus className="h-4 w-4 text-cyan-400" />
          New Engineering Workflow
        </h2>
        <form onSubmit={handleSubmit} className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div>
            <label htmlFor="wf-title" className="mb-1.5 block text-xs font-medium text-slate-300">
              Workflow Title
            </label>
            <input
              id="wf-title"
              required
              minLength={3}
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="e.g. Member Department Filter & CSV Export"
              className="w-full rounded-lg border border-slate-700 bg-[#090b10] px-3 py-2 text-sm text-slate-100 placeholder:text-slate-500 focus:border-cyan-500 focus:outline-none"
            />
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label htmlFor="wf-mode" className="mb-1.5 block text-xs font-medium text-slate-300">
                Execution Mode
              </label>
              <select
                id="wf-mode"
                value={mode}
                onChange={(e) => setMode(e.target.value as "multi_agent" | "single_agent")}
                className="w-full rounded-lg border border-slate-700 bg-[#090b10] px-3 py-2 text-sm text-slate-100 focus:border-cyan-500 focus:outline-none"
              >
                <option value="multi_agent">multi_agent (4 roles)</option>
                <option value="single_agent">single_agent (baseline)</option>
              </select>
            </div>
            <div>
              <label htmlFor="wf-budget" className="mb-1.5 block text-xs font-medium text-slate-300">
                Budget Cap (USD)
              </label>
              <input
                id="wf-budget"
                type="number"
                step="0.01"
                min="0.01"
                max="10"
                value={budgetUsd}
                onChange={(e) => setBudgetUsd(e.target.value)}
                className="w-full rounded-lg border border-slate-700 bg-[#090b10] px-3 py-2 font-mono text-sm text-slate-100 focus:border-cyan-500 focus:outline-none"
              />
            </div>
          </div>

          <div className="md:col-span-2">
            <label htmlFor="wf-task" className="mb-1.5 block text-xs font-medium text-slate-300">
              Task Specification
            </label>
            <textarea
              id="wf-task"
              required
              minLength={5}
              rows={2}
              value={taskDescription}
              onChange={(e) => setTaskDescription(e.target.value)}
              placeholder="Describe ClubHub backend/frontend requirements, authorization scopes, and acceptance checks..."
              className="w-full rounded-lg border border-slate-700 bg-[#090b10] px-3 py-2 text-sm text-slate-100 placeholder:text-slate-500 focus:border-cyan-500 focus:outline-none"
            />
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3 md:col-span-2">
            <label className="inline-flex items-center gap-2 text-xs text-slate-300">
              <input
                type="checkbox"
                checked={startImmediately}
                onChange={(e) => setStartImmediately(e.target.checked)}
                className="h-4 w-4 rounded border-slate-600 bg-slate-900 accent-cyan-500"
              />
              Start workflow immediately (Analyze &amp; Plan until PLAN_APPROVAL gate)
            </label>

            <button
              type="submit"
              disabled={submitting}
              className="inline-flex items-center gap-2 rounded-lg bg-cyan-500 px-4 py-2 text-sm font-semibold text-slate-950 hover:bg-cyan-400 disabled:opacity-50"
            >
              <Plus className="h-4 w-4" />
              {submitting ? "Submitting..." : "Create Workflow"}
            </button>
          </div>
        </form>
      </section>

      <section className="overflow-hidden rounded-xl border border-slate-800 bg-[#0e121a]">
        <div className="border-b border-slate-800 px-5 py-3.5">
          <h2 className="text-sm font-semibold text-slate-200">
            Workflows ({workflows.length})
          </h2>
        </div>

        {loading ? (
          <div className="p-6 text-sm text-slate-400">Loading workflows from agent_hub_db...</div>
        ) : workflows.length === 0 ? (
          <div className="p-6 text-sm text-slate-400">No workflows created yet. Submit one above to begin.</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-slate-800 bg-[#0b0e14] text-xs uppercase text-slate-400">
                <tr>
                  <th className="px-4 py-3">Title &amp; Skills</th>
                  <th className="px-4 py-3">Mode</th>
                  <th className="px-4 py-3">State</th>
                  <th className="px-4 py-3">Steps / Rev</th>
                  <th className="px-4 py-3">Spent / Budget</th>
                  <th className="px-4 py-3 text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/80">
                {workflows.map((wf) => (
                  <tr key={wf.id} className="hover:bg-slate-800/30">
                    <td className="px-4 py-3.5">
                      <Link
                        href={`/workflows/${wf.id}`}
                        className="font-medium text-cyan-300 hover:underline"
                      >
                        {wf.title}
                      </Link>
                      <p className="mt-0.5 line-clamp-1 max-w-md text-xs text-slate-400">
                        {wf.task_description}
                      </p>
                      {wf.selected_skills.length > 0 && (
                        <div className="mt-1.5 flex flex-wrap gap-1">
                          {wf.selected_skills.map((skill) => (
                            <span
                              key={skill}
                              className="rounded bg-slate-800 px-1.5 py-0.5 font-mono text-[10px] text-slate-300"
                            >
                              {skill}
                            </span>
                          ))}
                        </div>
                      )}
                    </td>
                    <td className="px-4 py-3.5">
                      <StatusBadge value={wf.mode} />
                    </td>
                    <td className="px-4 py-3.5">
                      <StatusBadge value={wf.state} />
                    </td>
                    <td className="px-4 py-3.5 font-mono text-xs text-slate-300">
                      {wf.step_count} / r{wf.revision_count}
                    </td>
                    <td className="px-4 py-3.5 font-mono text-xs text-slate-300">
                      ${wf.spent_usd.toFixed(6)} / ${wf.budget_usd.toFixed(2)}
                    </td>
                    <td className="px-4 py-3.5 text-right">
                      <div className="inline-flex items-center gap-2">
                        {wf.state === "RECEIVED" && (
                          <button
                            type="button"
                            onClick={() => void handleStartExisting(wf.id)}
                            className="inline-flex items-center gap-1 rounded-md border border-cyan-500/40 bg-cyan-500/15 px-2.5 py-1 text-xs font-medium text-cyan-200 hover:bg-cyan-500/25"
                          >
                            <Play className="h-3 w-3" />
                            Start
                          </button>
                        )}
                        <Link
                          href={`/workflows/${wf.id}`}
                          className="inline-flex items-center gap-1 rounded-md border border-slate-700 bg-slate-800 px-2.5 py-1 text-xs text-slate-200 hover:bg-slate-700"
                        >
                          Inspect
                          <ArrowRight className="h-3 w-3" />
                        </Link>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}
