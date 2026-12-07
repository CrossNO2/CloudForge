"use client";

import React, { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import {
  Activity,
  BarChart3,
  Bot,
  BookOpen,
  CheckSquare,
  Cpu,
  Database,
  Server,
  ShieldCheck,
} from "lucide-react";
import { fetchApprovals, fetchReadyz } from "@/lib/hub-client";
import type { ReadyzResponse } from "@/lib/types";

const NAV_ITEMS = [
  { href: "/", label: "Workflows", icon: Activity },
  { href: "/approvals", label: "Approval Center", icon: CheckSquare },
  { href: "/agents", label: "Agent Registry", icon: Bot },
  { href: "/skills", label: "Skills Registry", icon: BookOpen },
  { href: "/mcp", label: "MCP Registry", icon: Server },
  { href: "/telemetry", label: "Observability", icon: BarChart3 },
];

export function ConsoleShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const [readyz, setReadyz] = useState<ReadyzResponse | null>(null);
  const [pendingCount, setPendingCount] = useState<number>(0);

  useEffect(() => {
    let active = true;

    async function refreshStatus() {
      try {
        const [r, approvals] = await Promise.all([
          fetchReadyz(),
          fetchApprovals({ status: "PENDING" }),
        ]);
        if (active) {
          setReadyz(r);
          setPendingCount(approvals.length);
        }
      } catch {
        if (active) {
          setReadyz({ status: "unreachable", database: "unknown", provider: "unknown" });
        }
      }
    }

    refreshStatus();
    const timer = setInterval(refreshStatus, 8000);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [pathname]);

  const isHealthy = readyz?.status === "ready";

  return (
    <div className="flex min-h-screen bg-[#090b10] text-slate-100">
      <aside className="flex w-64 shrink-0 flex-col border-r border-slate-800/90 bg-[#0c0f16]">
        <div className="border-b border-slate-800/80 px-5 py-4">
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg border border-cyan-500/40 bg-cyan-500/15 text-cyan-300">
              <Cpu className="h-4 w-4" />
            </div>
            <div>
              <p className="text-sm font-semibold tracking-tight text-slate-100">CloudForge</p>
              <p className="font-mono text-[11px] text-cyan-400">Agent Hub Console</p>
            </div>
          </div>
        </div>

        <nav className="flex-1 space-y-1 p-3" aria-label="Agent Hub Navigation">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            const active =
              item.href === "/"
                ? pathname === "/" || pathname.startsWith("/workflows")
                : pathname.startsWith(item.href);

            return (
              <Link
                key={item.href}
                href={item.href}
                className={`flex items-center justify-between rounded-lg px-3 py-2 text-sm font-medium transition-colors ${
                  active
                    ? "border border-cyan-500/35 bg-cyan-500/12 text-cyan-200"
                    : "border border-transparent text-slate-400 hover:bg-slate-800/60 hover:text-slate-100"
                }`}
              >
                <span className="flex items-center gap-2.5">
                  <Icon className="h-4 w-4" />
                  {item.label}
                </span>
                {item.href === "/approvals" && pendingCount > 0 && (
                  <span className="rounded-full bg-amber-500/20 px-2 py-0.5 font-mono text-[11px] font-semibold text-amber-300">
                    {pendingCount}
                  </span>
                )}
              </Link>
            );
          })}
        </nav>

        <div className="border-t border-slate-800/80 p-4 text-xs text-slate-400">
          <div className="flex items-center gap-2 text-slate-300">
            <ShieldCheck className="h-3.5 w-3.5 text-emerald-400" />
            <span>Decoupled Control Plane</span>
          </div>
          <p className="mt-1 font-mono text-[11px] text-slate-500">
            Same-origin allowlisted BFF (:3001)
          </p>
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-800/80 bg-[#0b0e14]/90 px-6 py-3">
          <div className="flex items-center gap-2 text-xs text-slate-400">
            <span className="font-mono text-slate-500">RUNTIME</span>
            <span className="rounded border border-slate-800 bg-slate-900 px-2 py-0.5 font-mono text-slate-300">
              AI-06 MVP
            </span>
          </div>

          <div className="flex flex-wrap items-center gap-2.5 text-xs">
            <span
              className={`inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 font-mono ${
                isHealthy
                  ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-300"
                  : "border-amber-500/40 bg-amber-500/10 text-amber-300"
              }`}
            >
              <span
                className={`h-2 w-2 rounded-full ${
                  isHealthy ? "bg-emerald-400" : "bg-amber-400"
                }`}
              />
              {readyz?.status ?? "checking..."}
            </span>
            <span className="inline-flex items-center gap-1.5 rounded-md border border-slate-800 bg-slate-900/90 px-2.5 py-1 font-mono text-slate-300">
              <Database className="h-3.5 w-3.5 text-cyan-400" />
              {readyz?.database ?? "agent_hub_db"}
            </span>
            <span className="rounded-md border border-slate-800 bg-slate-900/90 px-2.5 py-1 font-mono text-slate-300">
              provider: {readyz?.provider ?? "..."}
            </span>
          </div>
        </header>

        <main className="flex-1 p-6">{children}</main>
      </div>
    </div>
  );
}
