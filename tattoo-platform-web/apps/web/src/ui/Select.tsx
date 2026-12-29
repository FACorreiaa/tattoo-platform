import type { ChangeEvent, ReactElement } from "react";
import { useCallback } from "react";

import { Label } from "@/components/ui/label.tsx";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select.tsx";
import { cn } from "@/lib/cn.ts";

import { errorText, useFieldMessageIds } from "./fieldMessage.ts";
import { FieldMessage } from "./FieldMessage.tsx";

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
  /** Help text below the field; the error takes its place while there is one. */
  description?: string | undefined;
  name?: string | undefined;
  isDisabled?: boolean | undefined;
  className?: string | undefined;
}

/**
 * A labelled shadcn native-select, styled as a TextField (`muted`, `input` border, 44 px, the shared focus
 * ring): phones get their own picker and no menu code ships. Invalid shows a `destructive` border, icon and
 * message below, as a TextField does.
 */
function Select({
  label,
  value,
  onChange,
  options,
  error,
  description,
  name,
  isDisabled,
  className,
}: SelectProps): ReactElement {
  const message = errorText(error);
  const ids = useFieldMessageIds(message, description);
  const change = useCallback(
    (event: ChangeEvent<HTMLSelectElement>) => {
      onChange(event.target.value);
    },
    [onChange],
  );
  return (
    <div className={cn("flex min-w-0 flex-col gap-2", className)}>
      <Label htmlFor={ids.control}>{label}</Label>
      <NativeSelect
        id={ids.control}
        name={name}
        value={value}
        onChange={change}
        disabled={isDisabled}
        aria-invalid={message === undefined ? undefined : true}
        aria-describedby={ids.describedBy}
      >
        {options.map((option) => (
          <NativeSelectOption key={option.value} value={option.value}>
            {option.label}
          </NativeSelectOption>
        ))}
      </NativeSelect>
      <FieldMessage ids={ids} error={message} description={description} />
    </div>
  );
}

export type { SelectOption, SelectProps };
export { Select };
