import { buttonVariants } from "@/components/ui/button.tsx";
import { cn } from "@/lib/cn.ts";

type ButtonVariant = "primary" | "ghost";

/**
 * Our two variants on shadcn's: `primary` is its `default` (the one ink action on a screen), `ghost` is its
 * `outline` (a 1px `input` border, so both are the same size side by side).
 */
const SHADCN_VARIANT = { primary: "default", ghost: "outline" } as const satisfies Record<ButtonVariant, string>;

/**
 * The button look: for `Button`, and for something that navigates (a router `Link`) and must look like
 * one. Same size, colours and focus ring; hover and press come from `:hover` and `:active`.
 */
function buttonStyles(variant: ButtonVariant = "ghost", className?: string): string {
  return cn(buttonVariants({ variant: SHADCN_VARIANT[variant] }), className);
}

/** `buttonStyles` for a router `Link` that looks like a button. */
function linkButtonStyles(variant: ButtonVariant, className?: string): string {
  return buttonStyles(variant, className);
}

export type { ButtonVariant };
export { SHADCN_VARIANT, buttonStyles, linkButtonStyles };
