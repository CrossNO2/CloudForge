"use client";

import React, { useCallback, useEffect, useState } from "react";
import { BarChart3, RefreshCw, ShieldAlert } from "lucide-react";
import { fetchTelemetrySummary, fetchWorkflows, fetchWorkflowTraces } from "@/lib/hub-client";
import type { TelemetrySummaryResponse, WorkflowSummary, WorkflowTracesResponse } from "@/lib/types";
import { StatusBadge } from "./status-badge";

export function TelemetryView() {
  const [summary, setSummary] = useState<TelemetrySummaryResponse | null>(null);
  const [workflows, setWorkflows] = useState<WorkflowSummary[]>([]);
  const [selectedWfId, setSelectedWfId] = useState<string>("");
  const [traces, setTraces] = useState<WorkflowTracesResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [sum, wfs] = await Promise.all([fetchTelemetrySummary(), fetchWorkflows()]);
      setSummary(sum);
      setWorkflows(wfs);
      if (wfs.length > 0 && !selectedWfId) {
        setSelectedWfId(wfs[0].id);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load telemetry summary");
    } finally {
      setLoading(false);
    }
  }, [selectedWfId]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  useEffect(() => {
    if (!selectedWfId) return;
    let active = true;
    fetchWorkflowTraces(selectedWfId)
      .then((res) => {
        if (active) setTraces(res);
      })
      .catch(() => {
        if (active) setTraces(null);
      });
    return () => {
      active = false;
    };
  }, [selectedWfId]);

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold tracking-tight text-slate-100">
            Governance &amp; Agent Observability
          </h1>
          <p className="mt-1 text-sm text-slate-400">
            Token/cost attribution, OpenTelemetry workflow spans, and default-deny tool security metrics.
          </p>
        </div>
        <button
          type="button"
          onClick={() => void loadData()}
          className="inline-flex items-center gap-2 rounded-lg border border-slate-700 bg-slate-800/80 px-3 py-1.5 text-xs text-slate-200 hover:bg-slate-700"
        >
          <RefreshCw className="h-3.5 w-3.5" />
          Refresh
        </button>
      </div>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-4 text-sm text-rose-300">
          {error}
        </div>
      )}

      {loading || !summary ? (
        <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-6 text-sm text-slate-400">
          Loading telemetry metrics...
        </div>
      ) : (
        <>
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-4">
              <p className="text-xs text-slate-400">Workflows (Completed / Failed)</p>
              <p className="mt-1 font-mono text-lg font-semibold text-slate-100">
                {summary.workflows_total}{" "}
                <span className="text-xs text-emerald-400">({summary.workflows_completed} ok</span>
                <span className="text-xs text-rose-400"> / {summary.workflows_failed} err)</span>
              </p>
            </div>
            <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-4">
              <p className="text-xs text-slate-400">Cumulative Tokens</p>
              <p className="mt-1 font-mono text-lg font-semibold text-slate-100">
                {summary.total_tokens.toLocaleString()}
              </p>
            </div>
            <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-4">
              <p className="text-xs text-slate-400">Estimated Cost (USD)</p>
              <p className="mt-1 font-mono text-lg font-semibold text-cyan-300">
                ${summary.total_cost_usd.toFixed(6)}
              </p>
            </div>
            <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-4">
              <p className="flex items-center gap-1.5 text-xs text-slate-400">
                <ShieldAlert className="h-3.5 w-3.5 text-amber-400" />
                Tool Audits (OK / Denied)
              </p>
              <p className="mt-1 font-mono text-lg font-semibold text-slate-100">
                <span className="text-emerald-300">{summary.tool_calls_ok}</span> /{" "}
                <span className="text-rose-300">{summary.tool_calls_denied}</span>
              </p>
            </div>
          </div>

          <section className="rounded-xl border border-slate-800 bg-[#0e121a] p-5">
            <h2 className="mb-3 flex items-center gap-2 text-sm font-semibold text-slate-200">
              <BarChart3 className="h-4 w-4 text-cyan-400" />
              Per-Agent Cost &amp; Latency Breakdown
            </h2>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-slate-800 text-slate-400">
                  <tr>
                    <th className="py-2 pr-4">Agent</th>
                    <th className="py-2 pr-4">Executions</th>
                    <th className="py-2 pr-4">Succeeded / Failed</th>
                    <th className="py-2 pr-4">Tokens</th>
                    <th className="py-2 pr-4">Cost (USD)</th>
                    <th className="py-2 pr-4">Avg Latency</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800/70">
                  {summary.by_agent.map((row) => (
                    <tr key={row.agent_id}>
                      <td className="py-2.5 pr-4 font-mono text-cyan-300">{row.agent_id}</td>
                      <td className="py-2.5 pr-4 font-mono text-slate-200">{row.executions}</td>
                      <td className="py-2.5 pr-4 font-mono">
                        <span className="text-emerald-300">{row.succeeded}</span> /{" "}
                        <span className="text-rose-300">{row.failed}</span>
                      </td>
                      <td className="py-2.5 pr-4 font-mono text-slate-300">{row.total_tokens}</td>
                      <td className="py-2.5 pr-4 font-mono text-slate-300">
                        ${row.total_cost_usd.toFixed(6)}
                      </td>
                      <td className="py-2.5 pr-4 font-mono text-slate-400">{row.avg_duration_ms} ms</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>

          <section className="rounded-xl border border-slate-800 bg-[#0e121a] p-5">
            <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
              <h2 className="text-sm font-semibold text-slate-200">Workflow Trace Inspector</h2>
              <select
                value={selectedWfId}
                onChange={(e) => setSelectedWfId(e.target.value)}
                className="max-w-md rounded-lg border border-slate-700 bg-[#090b10] px-3 py-1.5 text-xs text-slate-100"
              >
                {workflows.map((wf) => (
                  <option key={wf.id} value={wf.id}>
                    {wf.title} ({wf.state})
                  </option>
                ))}
              </select>
            </div>

            {traces ? (
              <div className="space-y-3">
                <p className="font-mono text-xs text-slate-400">
                  In-memory OTel spans: {traces.otel_spans.length} · DB execution spans:{" "}
                  {traces.execution_spans.length}
                </p>
                <div className="space-y-2">
                  {traces.execution_spans.map((sp) => (
                    <div
                      key={sp.execution_id}
                      className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-800 bg-[#090b10] px-3.5 py-2 text-xs"
                    >
                      <div className="flex items-center gap-2">
                        <span className="font-mono font-semibold text-cyan-300">{sp.agent_id}</span>
                        <span className="font-mono text-slate-400">{sp.step_id}</span>
                        <StatusBadge value={sp.status} />
                      </div>
                      <span className="font-mono text-slate-300">
                        {sp.token_usage?.total_tokens ?? 0} tok · ${sp.estimated_cost_usd.toFixed(6)} ·{" "}
                        {sp.duration_ms} ms
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            ) : (
              <p className="text-xs text-slate-500">Select a workflow to inspect execution &amp; OTel spans.</p>
            )}
          </section>
        </>
      )}
    </div>
  );
}
