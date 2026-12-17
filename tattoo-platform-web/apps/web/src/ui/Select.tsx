import type { ChangeEvent, ReactElement } from "react";
import { useCallback, useId } from "react";

import { cn } from "@/lib/cn.ts";

import { ErrorIcon } from "./ErrorNote.tsx";

interface SelectOption {
  value: string;
  label: string;
}

interface SelectProps {
  /** Always visible above the field. */
  label: string;
  value: string;
  onChange: (value: string) => void;
  options: readonly SelectOption[];
  /** Marks the field invalid and shows this message below it, linked with `aria-describedby`. */
  error?: string | undefined;
  name?: string | undefined;
  isDisabled?: boolean | undefined;
  className?: string | undefined;
}

/** A 20 px, 1.5 px-stroke chevron in `currentColor`, the same drawing as the locale switcher's. */
function Chevron(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="pointer-events-none absolute top-1/2 right-3 size-5 -translate-y-1/2 text-muted-foreground"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d="m5.5 7.75 4.5 4.5 4.5-4.5" />
    </svg>
  );
}

/**
 * A labelled native `select`, styled as a TextField (`muted`, `input` border, 44 px, the
 * shared focus ring), as the locale switcher is: phones get their own picker and no menu code ships.
 * Invalid shows a danger border, icon and message below, as a TextField does.
 */
function Select({ label, value, onChange, options, error, name, isDisabled, className }: SelectProps): ReactElement {
  const id = useId();
  const errorId = `${id}-error`;
  const change = useCallback(
    (event: ChangeEvent<HTMLSelectElement>) => {
      onChange(event.target.value);
    },
    [onChange],
  );
  const invalid = error !== undefined && error !== "";
  return (
    <div className={cn("flex flex-col gap-2", className)}>
      <label htmlFor={id} className="text-sm font-medium text-muted-foreground">
        {label}
      </label>
      <div className="relative">
        <select
          id={id}
          name={name}
          value={value}
          onChange={change}
          disabled={isDisabled}
          aria-invalid={invalid || undefined}
          aria-describedby={invalid ? errorId : undefined}
          className={cn(
            "min-h-11 w-full appearance-none rounded-md border border-input bg-muted py-0 pr-10 pl-3 text-base text-foreground transition-colors duration-fast ease-out disabled:cursor-not-allowed disabled:text-subtle-foreground",
            invalid && "border-destructive",
          )}
        >
          {options.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
        <Chevron />
      </div>
      {invalid ? (
        <p id={errorId} className="flex items-start gap-2 text-sm text-destructive">
          <ErrorIcon />
          <span>{error}</span>
        </p>
      ) : undefined}
    </div>
  );
}

export type { SelectOption, SelectProps };
export { Select };
