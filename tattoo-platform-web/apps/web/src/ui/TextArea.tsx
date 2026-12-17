import type { ReactElement, Ref } from "react";
import type { TextFieldProps as AriaTextFieldProps } from "react-aria-components";
import { FieldError, Label, Text, TextArea as AriaTextArea, TextField as AriaTextField } from "react-aria-components";

import { cn } from "@/lib/cn.ts";

import { ErrorIcon } from "./ErrorNote.tsx";

const DEFAULT_ROWS = 6;

interface TextAreaProps extends Omit<AriaTextFieldProps, "children" | "className" | "isInvalid"> {
  /** Always visible above the field. */
  label: string;
  /** Marks the field invalid and shows this message below it, linked with `aria-describedby`. */
  error?: string | undefined;
  /** Help text below the field; the error takes its place while there is one. */
  description?: string | undefined;
  rows?: number | undefined;
  className?: string | undefined;
  /** The `textarea` itself, for reading the caret and moving focus. */
  textAreaRef?: Ref<HTMLTextAreaElement> | undefined;
}

/** A labelled React Aria multi-line text field, styled and validated as `TextField`. */
function TextArea({
  label,
  error,
  description,
  rows = DEFAULT_ROWS,
  className,
  textAreaRef,
  ...props
}: TextAreaProps): ReactElement {
  const message = error === "" ? undefined : error;
  return (
    <AriaTextField
      {...props}
      {...(message === undefined ? {} : { isInvalid: true })}
      className={cn("flex flex-col gap-2", className)}
    >
      {({ isInvalid }) => (
        <>
          <Label className="text-sm font-medium text-muted-foreground">{label}</Label>
          <AriaTextArea
            ref={textAreaRef}
            rows={rows}
            className="min-h-11 w-full rounded-md border border-input bg-muted px-3 py-2 text-base text-foreground transition-colors duration-fast ease-out data-disabled:cursor-not-allowed data-disabled:text-subtle-foreground data-invalid:border-destructive"
          />
          <FieldError className="flex items-start gap-2 text-sm text-destructive">
            {({ validationErrors }) => (
              <>
                <ErrorIcon />
                <span>{message ?? validationErrors.join(" ")}</span>
              </>
            )}
          </FieldError>
          {isInvalid || description === undefined ? undefined : (
            <Text slot="description" className="text-sm text-muted-foreground">
              {description}
            </Text>
          )}
        </>
      )}
    </AriaTextField>
  );
}

export type { TextAreaProps };
export { TextArea };
