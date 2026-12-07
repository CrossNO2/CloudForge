"use client";

import React, { useEffect, useState } from "react";
import { Check, Copy, FileText, X } from "lucide-react";
import { fetchArtifact } from "@/lib/hub-client";
import type { ArtifactContentResponse } from "@/lib/types";

interface ArtifactModalProps {
  artifactId: string | null;
  onClose: () => void;
}

function formatContent(raw: string): string {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

export function ArtifactModal({ artifactId, onClose }: ArtifactModalProps) {
  const [data, setData] = useState<ArtifactContentResponse | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!artifactId) {
      setData(null);
      setError(null);
      return;
    }

    let cancelled = false;
    setLoading(true);
    setError(null);
    fetchArtifact(artifactId)
      .then((res) => {
        if (!cancelled) setData(res);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : "Failed to load artifact");
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [artifactId]);

  if (!artifactId) return null;

  async function handleCopy() {
    if (!data?.content) return;
    try {
      await navigator.clipboard.writeText(formatContent(data.content));
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      // Clipboard API may be unavailable in headless environments
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-sm"
      role="dialog"
      aria-modal="true"
      aria-label="Artifact Inspector"
    >
      <div className="flex max-h-[85vh] w-full max-w-4xl flex-col overflow-hidden rounded-xl border border-slate-700/80 bg-[#0f131b] shadow-2xl">
        <div className="flex items-center justify-between border-b border-slate-800 px-5 py-3.5">
          <div className="flex items-center gap-2.5">
            <FileText className="h-4 w-4 text-cyan-400" />
            <div>
              <h3 className="text-sm font-semibold text-slate-100">
                {data?.metadata.title ?? "Loading artifact..."}
              </h3>
              <p className="font-mono text-xs text-slate-400">ID: {artifactId}</p>
            </div>
          </div>
          <div className="flex items-center gap-2">
            {data && (
              <button
                type="button"
                onClick={handleCopy}
                className="inline-flex items-center gap-1.5 rounded-md border border-slate-700 bg-slate-800/80 px-2.5 py-1 text-xs text-slate-200 hover:bg-slate-700"
              >
                {copied ? <Check className="h-3.5 w-3.5 text-emerald-400" /> : <Copy className="h-3.5 w-3.5" />}
                {copied ? "Copied" : "Copy"}
              </button>
            )}
            <button
              type="button"
              onClick={onClose}
              aria-label="Close artifact inspector"
              className="rounded-md p-1.5 text-slate-400 hover:bg-slate-800 hover:text-slate-100"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        </div>

        {data && (
          <div className="grid grid-cols-1 gap-2 border-b border-slate-800/80 bg-[#0b0e14] px-5 py-2.5 text-xs sm:grid-cols-3">
            <div>
              <span className="text-slate-400">Type: </span>
              <span className="font-mono text-cyan-300">{data.metadata.artifact_type}</span>
            </div>
            <div>
              <span className="text-slate-400">Size: </span>
              <span className="font-mono text-slate-200">{data.metadata.byte_size} bytes</span>
            </div>
            <div className="truncate">
              <span className="text-slate-400">SHA-256: </span>
              <span className="font-mono text-slate-300">{data.metadata.sha256}</span>
            </div>
          </div>
        )}

        <div className="flex-1 overflow-auto p-5">
          {loading && <p className="text-sm text-slate-400">Loading redacted artifact payload...</p>}
          {error && (
            <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-sm text-rose-300">
              {error}
            </div>
          )}
          {data && (
            <pre className="overflow-x-auto rounded-lg border border-slate-800 bg-[#07090e] p-4 font-mono text-xs leading-relaxed text-slate-200">
              {formatContent(data.content)}
            </pre>
          )}
        </div>
      </div>
    </div>
  );
}
