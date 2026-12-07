"use client";

import React, { useEffect, useState } from "react";
import { BookOpen } from "lucide-react";
import { fetchSkills } from "@/lib/hub-client";
import type { SkillSummary } from "@/lib/types";
import { StatusBadge } from "./status-badge";

export function SkillsRegistryView() {
  const [skills, setSkills] = useState<SkillSummary[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    fetchSkills()
      .then((res) => {
        if (active) setSkills(res);
      })
      .catch((err) => {
        if (active) setError(err instanceof Error ? err.message : "Failed to load skills");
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
        <h1 className="text-xl font-semibold tracking-tight text-slate-100">Skills Registry</h1>
        <p className="mt-1 text-sm text-slate-400">
          Repository-local <code className="text-cyan-300">skills/</code> modules validated against{" "}
          <code className="text-cyan-300">skill.schema.json</code>.
        </p>
      </div>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-4 text-sm text-rose-300">
          {error}
        </div>
      )}

      {loading ? (
        <div className="rounded-xl border border-slate-800 bg-[#0e121a] p-6 text-sm text-slate-400">
          Validating repository skills...
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {skills.map((skill) => (
            <article key={skill.name} className="rounded-xl border border-slate-800 bg-[#0e121a] p-5">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="flex items-center gap-2.5">
                  <div className="flex h-9 w-9 items-center justify-center rounded-lg border border-indigo-500/30 bg-indigo-500/10 text-indigo-300">
                    <BookOpen className="h-4 w-4" />
                  </div>
                  <div>
                    <h2 className="font-mono text-sm font-semibold text-slate-100">{skill.name}</h2>
                    <p className="font-mono text-xs text-slate-400">v{skill.version}</p>
                  </div>
                </div>
                <StatusBadge value={skill.valid ? "VALID" : "INVALID"} />
              </div>

              <p className="mt-3 text-xs leading-relaxed text-slate-300">{skill.description}</p>

              <div className="mt-4 space-y-2.5 border-t border-slate-800/80 pt-3.5 text-xs">
                <div>
                  <p className="mb-1 text-slate-500">Activation Conditions</p>
                  <div className="flex flex-wrap gap-1.5">
                    {skill.activation_conditions.map((cond) => (
                      <span
                        key={cond}
                        className="rounded border border-slate-700 bg-slate-900 px-2 py-0.5 font-mono text-[11px] text-slate-300"
                      >
                        {cond}
                      </span>
                    ))}
                  </div>
                </div>

                <div>
                  <p className="mb-1 text-slate-500">Allowed Tags</p>
                  <div className="flex flex-wrap gap-1.5">
                    {skill.allowed_tags.map((tag) => (
                      <span
                        key={tag}
                        className="rounded border border-indigo-500/30 bg-indigo-500/10 px-2 py-0.5 font-mono text-[11px] text-indigo-200"
                      >
                        {tag}
                      </span>
                    ))}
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
