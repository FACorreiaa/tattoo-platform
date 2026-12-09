import { cva } from "class-variance-authority";
import type { JSX, ReactElement, ReactNode } from "react";
import type { ButtonProps as AriaButtonProps, ButtonRenderProps } from "react-aria-components";
import { Button as AriaButton, composeRenderProps } from "react-aria-components";

import { cn } from "@/lib/cn.ts";

type ButtonVariant = "primary" | "ghost";

interface ButtonProps extends AriaButtonProps {
  /** `primary` is the one vermilion action on a screen; everything else is `ghost`. */
  variant?: ButtonVariant;
  /** Shown instead of the spinner under reduced motion. Task 11 moves it to a Paraglide message. */
  pendingLabel?: string;
}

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

/** A 20 px, 1.5 px-stroke arc in `currentColor`. The one looping animation DESIGN.md allows. */
function Spinner(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      data-slot="spinner"
      className="size-5 animate-spin motion-reduce:hidden"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d="M17.25 10A7.25 7.25 0 1 1 10 2.75" />
    </svg>
  );
}

/**
 * Pending (DESIGN.md section 8): the label stays in place at zero opacity, so the width and the
 * accessible name do not change, and a spinner sits over it; under reduced motion, a static label
 * instead. React Aria keeps the button focusable, ignores presses and sets `aria-disabled`.
 */
function Pending({ label, children }: { label: string; children: ReactNode }): ReactElement {
  return (
    <>
      <span className="inline-flex items-center gap-2 opacity-0">{children}</span>
      <span aria-hidden="true" className="absolute inset-0 flex items-center justify-center">
        <Spinner />
        <span data-slot="pending-label" className="hidden motion-reduce:inline">
          {label}
        </span>
      </span>
    </>
  );
}

/**
 * React Aria drops `aria-busy` from passed props, so it is set on the rendered element instead. Its own
 * `type` comes through `dom` (`button` by default; a pending submit becomes `button`, so Enter in a
 * field cannot submit the form twice).
 */
function renderButton(dom: JSX.IntrinsicElements["button"], { isPending }: ButtonRenderProps): ReactElement {
  return <button {...dom} aria-busy={isPending || undefined} />;
}

/** A React Aria button: 44 px tall, the shared focus ring, hover and press from its data attributes. */
function Button({
  variant = "ghost",
  pendingLabel = "A carregar…",
  className,
  children,
  ...props
}: ButtonProps): ReactElement {
  return (
    <AriaButton
      {...props}
      render={renderButton}
      className={composeRenderProps(className, (custom) => cn(button({ variant }), custom))}
    >
      {composeRenderProps(children, (content, { isPending }) =>
        isPending ? <Pending label={pendingLabel}>{content}</Pending> : content,
      )}
    </AriaButton>
  );
}

export type { ButtonProps, ButtonVariant };
export { Button };
