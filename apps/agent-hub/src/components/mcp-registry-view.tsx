"use client";

import React, { useEffect, useState } from "react";
import { Lock, Server } from "lucide-react";
import { fetchMcpServers } from "@/lib/hub-client";
import type { McpServerSummary } from "@/lib/types";
import { StatusBadge } from "./status-badge";

export function McpRegistryView() {
  const [servers, setServers] = useState<McpServerSummary[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    fetchMcpServers()
      .then((res) => {
        if (active) setServers(res);
      })
      .catch((err) => {
        if (active) setError(err instanceof Error ? err.message : "Failed to load MCP servers");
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
        <h1 className="text-xl font-semibold tracking-tight text-slate-100">MCP Registry</h1>
        <p className="mt-1 text-sm text-slate-400">
          Controlled read-only MCP tool servers (zero database DSNs, credentials, or env secrets exposed to the UI).
        </p>
      </div>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-4 text-sm text-rose-300">
          {error}
        </div>
      )}

      {loading ? (
        <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-6 text-sm text-slate-400">
          Loading configured MCP servers...
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {servers.map((srv) => (
            <article key={srv.server_id} className="rounded-xl border border-slate-800 bg-[#0e121a] p-5">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="flex items-center gap-2.5">
                  <div className="flex h-9 w-9 items-center justify-center rounded-lg border border-cyan-500/30 bg-cyan-500/10 text-cyan-300">
                    <Server className="h-4 w-4" />
                  </div>
                  <div>
                    <h2 className="font-mono text-sm font-semibold text-slate-100">{srv.server_id}</h2>
                    <p className="font-mono text-xs text-slate-400">transport: {srv.transport}</p>
                  </div>
                </div>
                <div className="flex items-center gap-1.5">
                  <StatusBadge value={srv.permission_mode} />
                  <StatusBadge value={srv.status} />
                </div>
              </div>

              <p className="mt-3 text-xs leading-relaxed text-slate-300">{srv.description}</p>

              <div className="mt-4 border-t border-slate-800/80 pt-3.5 text-xs">
                <p className="mb-1.5 flex items-center gap-1.5 text-slate-500">
                  <Lock className="h-3.5 w-3.5 text-cyan-400" />
                  Read-Only Tool Catalog
                </p>
                <div className="flex flex-wrap gap-1.5">
                  {srv.tools.map((tool) => (
                    <span
                      key={tool}
                      className="rounded border border-cyan-500/30 bg-cyan-500/10 px-2 py-0.5 font-mono text-[11px] text-cyan-200"
                    >
                      {tool}
                    </span>
                  ))}
                </div>
              </div>
            </article>
          ))}
        </div>
      )}
    </div>
  );
}
