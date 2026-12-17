import { cva } from "class-variance-authority";

import { cn } from "@/lib/cn.ts";

type ButtonVariant = "primary" | "ghost";

// Both variants carry a 1px border (transparent on primary) so they are the same size side by side.
// Disabled reads from the label colour, the fill and the cursor, and the element is `disabled`.
const button = cva(
  "relative inline-flex min-h-11 items-center justify-center gap-2 rounded-md border px-4 font-sans text-base font-medium transition-colors duration-fast ease-out data-disabled:cursor-not-allowed data-disabled:border-transparent data-disabled:bg-muted data-disabled:text-subtle-foreground data-pending:cursor-progress",
  {
    variants: {
      variant: {
        primary:
          "border-transparent bg-primary text-primary-foreground data-hovered:bg-primary-hover data-pressed:bg-primary-pressed",
        ghost: "border-input bg-transparent text-foreground data-hovered:bg-muted data-pressed:bg-popover",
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
  primary: "hover:bg-primary-hover active:bg-primary-pressed",
  ghost: "hover:bg-muted active:bg-popover",
};

/** `buttonStyles` for a router `Link` that looks like a button. */
function linkButtonStyles(variant: ButtonVariant, className?: string): string {
  return buttonStyles(variant, cn(LINK_STATES[variant], className));
}

export type { ButtonVariant };
export { buttonStyles, linkButtonStyles };
