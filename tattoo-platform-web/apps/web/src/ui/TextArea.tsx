import type { ChangeEvent, ReactElement, Ref } from "react";
import { useCallback } from "react";

import { Label } from "@/components/ui/label.tsx";
import { Textarea } from "@/components/ui/textarea.tsx";
import { cn } from "@/lib/cn.ts";

import { errorText, useFieldMessageIds } from "./fieldMessage.ts";
import { FieldMessage } from "./FieldMessage.tsx";

const DEFAULT_ROWS = 6;

interface TextAreaProps {
  /** Always visible above the field. */
  label: string;
  value?: string | undefined;
  onChange?: ((value: string) => void) | undefined;
  /** Marks the field invalid and shows this message below it, linked with `aria-describedby`. */
  error?: string | undefined;
  /** Help text below the field; the error takes its place while there is one. */
  description?: string | undefined;
  rows?: number | undefined;
  name?: string | undefined;
  isRequired?: boolean | undefined;
  isDisabled?: boolean | undefined;
  className?: string | undefined;
  /** The `textarea` itself, for reading the caret and moving focus. */
  textAreaRef?: Ref<HTMLTextAreaElement> | undefined;
}

/** A labelled shadcn textarea, styled and described as `TextField`. */
function TextArea({
  label,
  value,
  onChange,
  error,
  description,
  rows = DEFAULT_ROWS,
  name,
  isRequired = false,
  isDisabled = false,
  className,
  textAreaRef,
}: TextAreaProps): ReactElement {
  const message = errorText(error);
  const ids = useFieldMessageIds(message, description);
  const change = useCallback(
    (event: ChangeEvent<HTMLTextAreaElement>) => {
      onChange?.(event.target.value);
    },
    [onChange],
  );
  return (
    <div className={cn("flex min-w-0 flex-col gap-2", className)}>
      <Label htmlFor={ids.control}>{label}</Label>
      <Textarea
        id={ids.control}
        ref={textAreaRef}
        rows={rows}
        name={name}
        value={value}
        onChange={change}
        required={isRequired}
        disabled={isDisabled}
        aria-invalid={message === undefined ? undefined : true}
        aria-describedby={ids.describedBy}
        className="field-sizing-fixed"
      />
      <FieldMessage ids={ids} error={message} description={description} />
    </div>
  );
}

export type { TextAreaProps };
export { TextArea };
