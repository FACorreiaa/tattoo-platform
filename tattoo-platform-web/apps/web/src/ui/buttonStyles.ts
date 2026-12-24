import { buttonVariants } from "@/components/ui/button.tsx";
import { cn } from "@/lib/cn.ts";

type ButtonVariant = "primary" | "secondary" | "ghost" | "quiet" | "link";

/**
 * Our variants on shadcn's: `primary` is its `default` (the one ink action on a screen), `secondary` the filled
 * action of a section, `ghost` its `outline` (a 1px `input` border), `quiet` its `ghost` (no border, for the icon
 * buttons of a row), `link` a quiet action in the ink's text colour. All but `link` are the same size side by side.
 */
const SHADCN_VARIANT = {
  primary: "default",
  secondary: "secondary",
  ghost: "outline",
  quiet: "ghost",
  link: "link",
} as const satisfies Record<ButtonVariant, string>;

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
