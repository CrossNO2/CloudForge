import React from "react";

const TONE_MAP: Record<string, string> = {
  COMPLETED: "border-emerald-500/40 bg-emerald-500/15 text-emerald-300",
  APPROVED: "border-emerald-500/40 bg-emerald-500/15 text-emerald-300",
  SUCCEEDED: "border-emerald-500/40 bg-emerald-500/15 text-emerald-300",
  ACTIVE: "border-emerald-500/40 bg-emerald-500/15 text-emerald-300",
  VALID: "border-emerald-500/40 bg-emerald-500/15 text-emerald-300",
  CONFIGURED: "border-emerald-500/40 bg-emerald-500/15 text-emerald-300",
  READ_ONLY: "border-cyan-500/40 bg-cyan-500/15 text-cyan-300",
  AWAITING_PLAN_APPROVAL: "border-amber-500/40 bg-amber-500/15 text-amber-300",
  AWAITING_ACCEPTANCE: "border-amber-500/40 bg-amber-500/15 text-amber-300",
  PENDING: "border-amber-500/40 bg-amber-500/15 text-amber-300",
  REVISION_REQUESTED: "border-orange-500/40 bg-orange-500/15 text-orange-300",
  FAILED: "border-rose-500/40 bg-rose-500/15 text-rose-300",
  REJECTED: "border-rose-500/40 bg-rose-500/15 text-rose-300",
  INVALID: "border-rose-500/40 bg-rose-500/15 text-rose-300",
  CANCELLED: "border-zinc-500/40 bg-zinc-500/15 text-zinc-300",
  DISABLED: "border-zinc-500/40 bg-zinc-500/15 text-zinc-400",
  EXECUTING: "border-sky-500/40 bg-sky-500/15 text-sky-300",
  ANALYZING: "border-sky-500/40 bg-sky-500/15 text-sky-300",
  PLANNING: "border-sky-500/40 bg-sky-500/15 text-sky-300",
  DECOMPOSING: "border-sky-500/40 bg-sky-500/15 text-sky-300",
  TESTING: "border-indigo-500/40 bg-indigo-500/15 text-indigo-300",
  REVIEWING: "border-indigo-500/40 bg-indigo-500/15 text-indigo-300",
  PLAN_APPROVAL: "border-amber-500/40 bg-amber-500/10 text-amber-200",
  FINAL_ACCEPTANCE: "border-violet-500/40 bg-violet-500/15 text-violet-300",
  multi_agent: "border-cyan-500/40 bg-cyan-500/10 text-cyan-200",
  single_agent: "border-zinc-500/40 bg-zinc-500/10 text-zinc-300",
};

export function StatusBadge({ value }: { value: string }) {
  const tone = TONE_MAP[value] ?? "border-slate-600 bg-slate-800/70 text-slate-300";
  return (
    <span
      className={`inline-flex items-center rounded-md border px-2 py-0.5 font-mono text-[11px] font-medium tracking-wide ${tone}`}
    >
      {value}
    </span>
  );
}
