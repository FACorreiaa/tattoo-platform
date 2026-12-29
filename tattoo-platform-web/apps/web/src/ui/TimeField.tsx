import type { ChangeEvent, ReactElement, Ref } from "react";
import { useCallback } from "react";

import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import { cn } from "@/lib/cn.ts";

import { errorText, useFieldMessageIds } from "./fieldMessage.ts";
import { FieldMessage } from "./FieldMessage.tsx";

interface TimeFieldProps {
  /** Always visible above the field. */
  label: string;
  /** `HH:MM`, or "" while the field is empty or only part-typed. */
  value: string;
  onChange: (value: string) => void;
  /** Marks the field invalid and shows this message below it, linked with `aria-describedby`. */
  error?: string | undefined;
  /** The id of a message shown elsewhere, for fields that share one (a start and its end): marks the field invalid too. */
  errorId?: string | undefined;
  /** Help text below the field; the error takes its place while there is one. */
  description?: string | undefined;
  className?: string | undefined;
  /** The `input` itself, for moving focus to the field. */
  inputRef?: Ref<HTMLInputElement> | undefined;
}

/**
 * A labelled native time input on the shadcn Input, as `DateField`: the browser draws its parts, in 12 or 24
 * hours as the visitor's locale has it, and a phone opens its own time wheel.
 */
function TimeField({
  label,
  value,
  onChange,
  error,
  errorId,
  description,
  className,
  inputRef,
}: TimeFieldProps): ReactElement {
  const message = errorText(error);
  const ids = useFieldMessageIds(message, description);
  const change = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange(event.target.value);
    },
    [onChange],
  );
  return (
    <div className={cn("flex min-w-0 flex-col gap-2", className)}>
      <Label htmlFor={ids.control}>{label}</Label>
      <Input
        id={ids.control}
        ref={inputRef}
        type="time"
        value={value}
        onChange={change}
        aria-invalid={message === undefined && errorId === undefined ? undefined : true}
        aria-describedby={errorId === undefined || message !== undefined ? ids.describedBy : errorId}
        className="tabular-nums"
      />
      <FieldMessage ids={ids} error={message} description={description} />
    </div>
  );
}

export type { TimeFieldProps };
export { TimeField };
