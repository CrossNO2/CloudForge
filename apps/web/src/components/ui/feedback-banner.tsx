"use client";

import React from "react";
import { AlertCircle, CheckCircle2, Info, X } from "lucide-react";
import { cn } from "@/lib/utils";

export type FeedbackTone = "info" | "success" | "error";

interface FeedbackBannerProps {
  message: string | null;
  tone?: FeedbackTone;
  onDismiss?: () => void;
  className?: string;
}

export function FeedbackBanner({
  message,
  tone = "info",
  onDismiss,
  className,
}: FeedbackBannerProps) {
  if (!message) return null;

  const isError =
    tone === "error" ||
    /fail|error|denied|invalid|unable|required/i.test(message);
  const resolvedTone: FeedbackTone = isError ? "error" : tone;

  const styles =
    resolvedTone === "error"
      ? "border-[var(--jb-danger-border)] bg-[var(--jb-danger-bg)] text-[var(--jb-danger-text)]"
      : resolvedTone === "success"
        ? "border-[var(--jb-success-border)] bg-[var(--jb-success-bg)] text-[var(--jb-success-text)]"
        : "border-[var(--jb-accent)]/40 bg-[var(--jb-accent-tint)] text-[var(--jb-text)]";

  const Icon =
    resolvedTone === "error" ? AlertCircle : resolvedTone === "success" ? CheckCircle2 : Info;

  return (
    <div
      role={resolvedTone === "error" ? "alert" : "status"}
      aria-live="polite"
      className={cn(
        "flex items-center justify-between gap-3 rounded-[6px] border px-3.5 py-2 text-xs font-medium",
        styles,
        className,
      )}
    >
      <div className="flex items-center gap-2 min-w-0">
        <Icon className="h-4 w-4 shrink-0" />
        <span className="truncate whitespace-normal">{message}</span>
      </div>
      {onDismiss && (
        <button
          type="button"
          onClick={onDismiss}
          aria-label="Dismiss notification"
          className="cursor-pointer rounded p-0.5 opacity-75 hover:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jb-accent)]"
        >
          <X className="h-3.5 w-3.5" />
        </button>
      )}
    </div>
  );
}
