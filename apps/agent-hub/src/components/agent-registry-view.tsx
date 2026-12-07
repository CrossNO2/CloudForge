"use client";

import React, { useEffect, useState } from "react";
import { Bot, Shield, Wrench } from "lucide-react";
import { fetchAgents } from "@/lib/hub-client";
import type { AgentSpec } from "@/lib/types";
import { StatusBadge } from "./status-badge";

export function AgentRegistryView() {
  const [agents, setAgents] = useState<AgentSpec[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    fetchAgents()
      .then((res) => {
        if (active) setAgents(res);
      })
      .catch((err) => {
        if (active) setError(err instanceof Error ? err.message : "Failed to load agents");
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold tracking-tight text-slate-100">Agent Registry</h1>
        <p className="mt-1 text-sm text-slate-400">
          Versioned role contracts, assigned model IDs, linked skills, and default-deny tool allowlists.
        </p>
      </div>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-4 text-sm text-rose-300">
          {error}
        </div>
      )}

      {loading ? (
        <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-6 text-sm text-slate-400">
          Loading agent contracts...
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
          {agents.map((agent) => (
            <article key={agent.agent_id} className="rounded-xl border border-slate-800 bg-[#0e121a] p-5">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="flex items-center gap-2.5">
                  <div className="flex h-9 w-9 items-center justify-center rounded-lg border border-cyan-500/30 bg-cyan-500/10 text-cyan-300">
                    <Bot className="h-4 w-4" />
                  </div>
                  <div>
                    <h2 className="text-sm font-semibold text-slate-100">{agent.name}</h2>
                    <p className="font-mono text-xs text-slate-400">
                      {agent.agent_id} · v{agent.version}
                    </p>
                  </div>
                </div>
                <StatusBadge value={agent.status} />
              </div>

              <p className="mt-3 text-xs font-medium text-cyan-300">{agent.role}</p>
              <p className="mt-1 text-xs leading-relaxed text-slate-400">{agent.description}</p>

              <div className="mt-4 space-y-2.5 border-t border-slate-800/80 pt-3.5 text-xs">
                <div>
                  <span className="text-slate-500">Model: </span>
                  <span className="font-mono text-slate-200">{agent.model_id}</span>
                </div>

                <div>
                  <p className="mb-1 flex items-center gap-1.5 text-slate-500">
                    <Shield className="h-3.5 w-3.5 text-emerald-400" />
                    Linked Skills
                  </p>
                  <div className="flex flex-wrap gap-1.5">
                    {agent.skills.map((skill) => (
                      <span
                        key={skill}
                        className="rounded border border-slate-700 bg-slate-800/80 px-2 py-0.5 font-mono text-[11px] text-slate-200"
                      >
                        {skill}
                      </span>
                    ))}
                  </div>
                </div>

                <div>
                  <p className="mb-1 flex items-center gap-1.5 text-slate-500">
                    <Wrench className="h-3.5 w-3.5 text-cyan-400" />
                    Allowed Tools (Default-Deny Allowlist)
                  </p>
                  <div className="flex flex-wrap gap-1.5">
                    {agent.allowed_tools.length === 0 ? (
                      <span className="font-mono text-[11px] text-slate-500">None (read-context only)</span>
                    ) : (
                      agent.allowed_tools.map((tool) => (
                        <span
                          key={tool}
                          className="rounded border border-cyan-500/30 bg-cyan-500/10 px-2 py-0.5 font-mono text-[11px] text-cyan-200"
                        >
                          {tool}
                        </span>
                      ))
                    )}
                  </div>
                </div>
              </div>
            </article>
          ))}
        </div>
      )}
    </div>
  );
}
