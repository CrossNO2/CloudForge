import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

const buttonVariants = cva(
  "inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-[6px] text-sm font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jb-accent)] focus-visible:ring-offset-1 focus-visible:ring-offset-[var(--jb-canvas)] disabled:pointer-events-none disabled:opacity-50 cursor-pointer",
  {
    variants: {
      variant: {
        default: "bg-[var(--jb-accent)] text-white hover:bg-[var(--jb-accent-hover)] shadow-xs",
        destructive:
          "bg-[var(--jb-danger-text)] text-white hover:opacity-90 shadow-xs",
        outline:
          "border border-[var(--jb-border)] bg-[var(--jb-surface)] text-[var(--jb-text)] hover:bg-[var(--jb-hover)]",
        secondary:
          "border border-[var(--jb-border-subtle)] bg-[var(--jb-surface-subtle)] text-[var(--jb-text)] hover:bg-[var(--jb-hover)]",
        ghost:
          "text-[var(--jb-text-secondary)] hover:bg-[var(--jb-hover)] hover:text-[var(--jb-text)]",
      },
      size: {
        default: "h-9 px-3.5 py-2",
        sm: "h-8 rounded-[5px] px-2.5 text-xs",
        lg: "h-10 rounded-[6px] px-5",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  },
);

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {}

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, ...props }, ref) => (
    <button ref={ref} className={cn(buttonVariants({ variant, size, className }))} {...props} />
  ),
);
Button.displayName = "Button";
