import type { ReactElement } from "react";

import { cn } from "@/lib/cn.ts";

/** The DESIGN.md danger mark: a 1.5 px outline circle with an exclamation, in `currentColor`. */
function ErrorIcon(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="size-5 shrink-0"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <circle cx="10" cy="10" r="7.25" />
      <path d="M10 6.5v4M10 13.5h.01" />
    </svg>
  );
}

/**
 * A failure said in words next to where it happened: the danger icon and `destructive` text, never a red
 * fill (DESIGN.md section 3). It is an `alert`, so it is announced when it appears.
 */
function ErrorNote({ children, className }: { children: string; className?: string | undefined }): ReactElement {
  return (
    <p role="alert" className={cn("flex items-start gap-2 text-sm text-destructive", className)}>
      <ErrorIcon />
      <span>{children}</span>
    </p>
  );
}

export { ErrorIcon, ErrorNote };
