import type { ReactElement } from "react";
import { CheckboxButton, CheckboxField } from "react-aria-components";

import { cn } from "@/lib/cn.ts";

interface CheckboxProps {
  /** The visible label, next to the box; it is also the control's name. */
  label: string;
  isSelected: boolean;
  onChange: (isSelected: boolean) => void;
  name?: string | undefined;
  className?: string | undefined;
}

/** 20 px, 1.5 px stroke, `currentColor`: the tick. */
function Tick(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="size-4"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d="m4.75 10.5 3.5 3.5 7-8" />
    </svg>
  );
}

/**
 * A React Aria checkbox. The whole row (box and label) is the 44 px target. The box is `radius-sm`
 * with a `line-strong` border on `surface-raised`; checked, it shows a tick in `fg`. The ink stays for
 * the page's primary action. The input itself is hidden, so the shared focus ring is drawn on the box.
 */
function Checkbox({ label, isSelected, onChange, name, className }: CheckboxProps): ReactElement {
  return (
    <CheckboxField
      isSelected={isSelected}
      onChange={onChange}
      {...(name === undefined ? {} : { name })}
      className={cn("flex flex-col", className)}
    >
      <CheckboxButton className="group flex min-h-11 cursor-default items-center gap-3 text-base text-fg">
        {({ isSelected: checked }) => (
          <>
            <span className="flex size-5 shrink-0 items-center justify-center rounded-sm border border-line-strong bg-surface-raised text-fg group-data-focus-visible:outline-2 group-data-focus-visible:outline-offset-2 group-data-focus-visible:outline-focus group-data-focus-visible:outline-solid">
              {checked ? <Tick /> : undefined}
            </span>
            <span>{label}</span>
          </>
        )}
      </CheckboxButton>
    </CheckboxField>
  );
}

export type { CheckboxProps };
export { Checkbox };
