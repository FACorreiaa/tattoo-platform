import type { ComponentProps, MouseEvent, ReactElement, ReactNode, Ref } from "react";
import { useCallback } from "react";

import { Button as ShadcnButton } from "@/components/ui/button.tsx";
import { cn } from "@/lib/cn.ts";
import { m } from "@/paraglide/messages.js";

import type { ButtonVariant } from "./buttonStyles.ts";
import { SHADCN_VARIANT } from "./buttonStyles.ts";

/**
 * The rest of a native button's attributes pass through, so a Radix `…Trigger asChild` can add its
 * `aria-expanded`, `data-state` and `onClick` (which runs before `onPress`).
 */
type NativeButtonProps = Omit<ComponentProps<"button">, "children" | "className" | "disabled" | "ref" | "type">;

interface ButtonProps extends NativeButtonProps {
  children?: ReactNode;
  /** `primary` is the one vermilion action on a screen, `secondary` a section's own; everything else is `ghost`. */
  variant?: ButtonVariant;
  /** Called on click, and so on Enter and Space, as a native button does. */
  onPress?: (() => void) | undefined;
  isDisabled?: boolean | undefined;
  /** Shows a spinner over the label and ignores presses; the button stays focusable. */
  isPending?: boolean | undefined;
  /** `button` unless asked: a Button inside a form never submits it by accident. */
  type?: "button" | "submit" | "reset" | undefined;
  className?: string | undefined;
  /** The `button` itself, for moving focus back to it. */
  ref?: Ref<HTMLButtonElement> | undefined;
}

/** A 20 px, 1.5 px-stroke arc in `currentColor`. A looping animation DESIGN.md allows (section 10). */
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
 * instead (`common_loading`, in the active locale).
 */
function Pending({ children }: { children: ReactNode }): ReactElement {
  return (
    <>
      <span className="inline-flex items-center gap-2 opacity-0">{children}</span>
      <span aria-hidden="true" className="absolute inset-0 flex items-center justify-center">
        <Spinner />
        <span data-slot="pending-label" className="hidden motion-reduce:inline">
          {m.common_loading()}
        </span>
      </span>
    </>
  );
}

/**
 * The shadcn button with our props: 44 px tall, the shared focus ring. Pending is `aria-disabled`, not
 * `disabled`, so focus stays on the button; it ignores clicks, and a pending submit becomes `type="button"`
 * so Enter in a field cannot send the form twice.
 */
function Button({
  variant = "ghost",
  onPress,
  isDisabled = false,
  isPending = false,
  type = "button",
  className,
  children,
  ref,
  onClick,
  ...native
}: ButtonProps): ReactElement {
  const click = useCallback(
    (event: MouseEvent<HTMLButtonElement>) => {
      if (isPending) {
        event.preventDefault();
        return;
      }
      onClick?.(event);
      onPress?.();
    },
    [isPending, onClick, onPress],
  );
  return (
    <ShadcnButton
      {...native}
      ref={ref}
      type={isPending ? "button" : type}
      disabled={isDisabled}
      aria-busy={isPending || undefined}
      aria-disabled={isPending || undefined}
      data-pending={isPending || undefined}
      onClick={click}
      variant={SHADCN_VARIANT[variant]}
      className={cn(isPending && "cursor-progress", className)}
    >
      {isPending ? <Pending>{children}</Pending> : children}
    </ShadcnButton>
  );
}

export type { ButtonProps, ButtonVariant };
export { Button };
