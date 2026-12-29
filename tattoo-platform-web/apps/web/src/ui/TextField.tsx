import type { ChangeEvent, HTMLAttributes, HTMLInputTypeAttribute, ReactElement, Ref } from "react";
import { useCallback } from "react";

import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import { cn } from "@/lib/cn.ts";

import { errorText, useFieldMessageIds } from "./fieldMessage.ts";
import { FieldMessage } from "./FieldMessage.tsx";

interface TextFieldProps {
  /** Always visible above the field. A placeholder never replaces it. */
  label: string;
  value?: string | undefined;
  onChange?: ((value: string) => void) | undefined;
  /** Marks the field invalid and shows this message below it, linked with `aria-describedby`. */
  error?: string | undefined;
  /** Help text below the field; the error takes its place while there is one. */
  description?: string | undefined;
  placeholder?: string | undefined;
  type?: HTMLInputTypeAttribute | undefined;
  /** The on-screen keyboard to show (`numeric`, `url`…), without the browser's own validation. */
  inputMode?: HTMLAttributes<HTMLInputElement>["inputMode"] | undefined;
  name?: string | undefined;
  autoComplete?: string | undefined;
  isRequired?: boolean | undefined;
  isDisabled?: boolean | undefined;
  /** Shown and selectable, not editable: a link to copy. */
  isReadOnly?: boolean | undefined;
  className?: string | undefined;
  /** The `input` itself, for moving focus to the field. */
  inputRef?: Ref<HTMLInputElement> | undefined;
}

/**
 * A labelled shadcn input. Invalid shows a `destructive` border, icon and message, never a fill; the
 * message is the `error` prop (forms validate themselves and pass it in).
 */
function TextField({
  label,
  value,
  onChange,
  error,
  description,
  placeholder,
  type = "text",
  inputMode,
  name,
  autoComplete,
  isRequired = false,
  isDisabled = false,
  isReadOnly = false,
  className,
  inputRef,
}: TextFieldProps): ReactElement {
  const message = errorText(error);
  const ids = useFieldMessageIds(message, description);
  const change = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange?.(event.target.value);
    },
    [onChange],
  );
  return (
    <div className={cn("flex min-w-0 flex-col gap-2", className)}>
      <Label htmlFor={ids.control}>{label}</Label>
      <Input
        id={ids.control}
        ref={inputRef}
        type={type}
        inputMode={inputMode}
        name={name}
        autoComplete={autoComplete}
        placeholder={placeholder}
        value={value}
        onChange={change}
        required={isRequired}
        disabled={isDisabled}
        readOnly={isReadOnly}
        aria-invalid={message === undefined ? undefined : true}
        aria-describedby={ids.describedBy}
      />
      <FieldMessage ids={ids} error={message} description={description} />
    </div>
  );
}

export type { TextFieldProps };
export { TextField };
