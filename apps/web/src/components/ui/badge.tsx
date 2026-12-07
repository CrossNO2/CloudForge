import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

const badgeVariants = cva(
  "inline-flex items-center gap-1 rounded-[4px] border px-2 py-0.5 text-[11px] font-medium leading-tight transition-colors duration-150",
  {
    variants: {
      variant: {
        default:
          "border-[var(--jb-accent)]/35 bg-[var(--jb-accent-tint)] text-[var(--jb-accent)]",
        success:
          "border-[var(--jb-success-border)] bg-[var(--jb-success-bg)] text-[var(--jb-success-text)]",
        warning:
          "border-[var(--jb-warning-border)] bg-[var(--jb-warning-bg)] text-[var(--jb-warning-text)]",
        destructive:
          "border-[var(--jb-danger-border)] bg-[var(--jb-danger-bg)] text-[var(--jb-danger-text)]",
        purple:
          "border-[var(--jb-purple-border)] bg-[var(--jb-purple-bg)] text-[var(--jb-purple-text)]",
        secondary:
          "border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] text-[var(--jb-text-secondary)]",
      },
    },
    defaultVariants: {
      variant: "default",
    },
  },
);

export interface BadgeProps
  extends React.HTMLAttributes<HTMLSpanElement>,
    VariantProps<typeof badgeVariants> {}

export function Badge({ className, variant, ...props }: BadgeProps) {
  return <span className={cn(badgeVariants({ variant }), className)} {...props} />;
}
