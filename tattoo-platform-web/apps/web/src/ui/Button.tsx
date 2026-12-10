import type { JSX, ReactElement, ReactNode, Ref } from "react";
import type { ButtonProps as AriaButtonProps, ButtonRenderProps } from "react-aria-components";
import { Button as AriaButton, composeRenderProps } from "react-aria-components";

import { m } from "@/paraglide/messages.js";

import type { ButtonVariant } from "./buttonStyles.ts";
import { buttonStyles } from "./buttonStyles.ts";

interface ButtonProps extends AriaButtonProps {
  /** `primary` is the one vermilion action on a screen; everything else is `ghost`. */
  variant?: ButtonVariant;
  /** The `button` itself, for moving focus back to it. */
  ref?: Ref<HTMLButtonElement> | undefined;
}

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
 * instead (`common_loading`, in the active locale). React Aria keeps the button focusable, ignores presses and sets `aria-disabled`.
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
 * React Aria drops `aria-busy` from passed props, so it is set on the rendered element instead. Its own
 * `type` comes through `dom` (`button` by default; a pending submit becomes `button`, so Enter in a
 * field cannot submit the form twice).
 */
function renderButton(dom: JSX.IntrinsicElements["button"], { isPending }: ButtonRenderProps): ReactElement {
  return <button {...dom} aria-busy={isPending || undefined} />;
}

/** A React Aria button: 44 px tall, the shared focus ring, hover and press from its data attributes. */
function Button({ variant = "ghost", className, children, ...props }: ButtonProps): ReactElement {
  return (
    <AriaButton
      {...props}
      render={renderButton}
      className={composeRenderProps(className, (custom) => buttonStyles(variant, custom))}
    >
      {composeRenderProps(children, (content, { isPending }) => (isPending ? <Pending>{content}</Pending> : content))}
    </AriaButton>
  );
}

export type { ButtonProps, ButtonVariant };
export { Button };
