import type { CalendarDate } from "@internationalized/date";
import { parseDate } from "@internationalized/date";
import type { ChangeEvent, FocusEvent, ReactElement } from "react";
import { useCallback } from "react";

import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import { cn } from "@/lib/cn.ts";

import { errorText, useFieldMessageIds } from "./fieldMessage.ts";
import { FieldMessage } from "./FieldMessage.tsx";

interface DateFieldProps {
  /** Always visible above the field. */
  label: string;
  /** The day, or null while the field is empty or only part-typed. */
  value: CalendarDate | null;
  onChange: (value: CalendarDate | null) => void;
  /** The focus left a day that is only part-typed. The browser calls that no change, so `onChange` may not be called. */
  onPartial?: (() => void) | undefined;
  /** Marks the field invalid and shows this message below it, linked with `aria-describedby`. */
  error?: string | undefined;
  description?: string | undefined;
  name?: string | undefined;
  isRequired?: boolean | undefined;
  className?: string | undefined;
}

/** The input's `YYYY-MM-DD`, or null while it is empty or not a whole day. */
function toDate(text: string): CalendarDate | null {
  if (text === "") {
    // oxlint-disable-next-line unicorn/no-null -- the field's contract: null is "no day"
    return null;
  }
  try {
    return parseDate(text);
  } catch {
    // oxlint-disable-next-line unicorn/no-null -- the field's contract: null is "no day"
    return null;
  }
}

/**
 * A labelled native date input on the shadcn Input: `muted`, an `input` border, 44 px. The browser draws
 * its own parts and picker, in the visitor's locale, and a phone opens its own date wheel. Invalid shows
 * a `destructive` border, icon and message.
 */
function DateField({
  label,
  value,
  onChange,
  onPartial,
  error,
  description,
  name,
  isRequired = false,
  className,
}: DateFieldProps): ReactElement {
  const message = errorText(error);
  const ids = useFieldMessageIds(message, description);
  const change = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange(toDate(event.target.value));
    },
    [onChange],
  );
  const leave = useCallback(
    (event: FocusEvent<HTMLInputElement>) => {
      if (event.target.validity.badInput) {
        onPartial?.();
      }
    },
    [onPartial],
  );
  return (
    <div className={cn("flex min-w-0 flex-col gap-2", className)}>
      <Label htmlFor={ids.control}>{label}</Label>
      <Input
        id={ids.control}
        type="date"
        name={name}
        value={value === null ? "" : value.toString()}
        onChange={change}
        onBlur={leave}
        required={isRequired}
        aria-invalid={message === undefined ? undefined : true}
        aria-describedby={ids.describedBy}
        className="tabular-nums"
      />
      <FieldMessage ids={ids} error={message} description={description} />
    </div>
  );
}

export type { DateFieldProps };
export { DateField };
