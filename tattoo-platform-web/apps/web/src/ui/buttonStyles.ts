import { cva } from "class-variance-authority";

import { cn } from "@/lib/cn.ts";

type ButtonVariant = "primary" | "ghost";

// Both variants carry a 1px border (transparent on primary) so they are the same size side by side.
// Disabled reads from the label colour, the fill and the cursor, and the element is `disabled`.
const button = cva(
  "relative inline-flex min-h-11 items-center justify-center gap-2 rounded-md border px-4 font-ui text-base font-medium transition-colors duration-fast ease-out data-disabled:cursor-not-allowed data-disabled:border-transparent data-disabled:bg-surface-raised data-disabled:text-fg-subtle data-pending:cursor-progress",
  {
    variants: {
      variant: {
        primary:
          "border-transparent bg-accent text-on-accent data-hovered:bg-accent-hover data-pressed:bg-accent-pressed",
        ghost:
          "border-line-strong bg-transparent text-fg data-hovered:bg-surface-raised data-pressed:bg-surface-overlay",
      },
    },
    defaultVariants: { variant: "ghost" },
  },
);

/**
 * The button look: for `Button`, and for something that navigates (a router `Link`) and must look like
 * one. Same size, colours and focus ring.
 */
function buttonStyles(variant: ButtonVariant = "ghost", className?: string): string {
  return cn(button({ variant }), className);
}

/** A link has no React Aria hover or press state, so it takes the same colours from `:hover` and `:active`. */
const LINK_STATES: Record<ButtonVariant, string> = {
  primary: "hover:bg-accent-hover active:bg-accent-pressed",
  ghost: "hover:bg-surface-raised active:bg-surface-overlay",
};

/** `buttonStyles` for a router `Link` that looks like a button. */
function linkButtonStyles(variant: ButtonVariant, className?: string): string {
  return buttonStyles(variant, cn(LINK_STATES[variant], className));
}

export type { ButtonVariant };
export { buttonStyles, linkButtonStyles };
