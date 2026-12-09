import { cva } from "class-variance-authority";
import type { ReactElement } from "react";
import type { ButtonProps as AriaButtonProps } from "react-aria-components";
import { Button as AriaButton, composeRenderProps } from "react-aria-components";

import { cn } from "@/lib/cn.ts";

type ButtonVariant = "primary" | "ghost";

interface ButtonProps extends AriaButtonProps {
  /** `primary` is the one vermilion action on a screen; everything else is `ghost`. */
  variant?: ButtonVariant;
}

// Both variants carry a 1px border (transparent on primary) so they are the same size side by side.
// Disabled reads from the label colour, the fill and the cursor, and the element is `disabled`.
const button = cva(
  "inline-flex min-h-11 items-center justify-center gap-2 rounded-md border px-4 font-ui text-base font-medium transition-colors duration-fast ease-out data-disabled:cursor-not-allowed data-disabled:border-transparent data-disabled:bg-surface-raised data-disabled:text-fg-subtle",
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

/** A React Aria button: 44 px tall, the shared focus ring, hover and press from its data attributes. */
function Button({ variant = "ghost", className, ...props }: ButtonProps): ReactElement {
  return (
    <AriaButton {...props} className={composeRenderProps(className, (custom) => cn(button({ variant }), custom))} />
  );
}

export type { ButtonProps, ButtonVariant };
export { Button };
