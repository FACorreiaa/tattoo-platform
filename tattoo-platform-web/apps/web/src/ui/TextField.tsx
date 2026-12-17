import type { ReactElement, Ref } from "react";
import type { TextFieldProps as AriaTextFieldProps } from "react-aria-components";
import { FieldError, Input, Label, Text, TextField as AriaTextField } from "react-aria-components";

import { cn } from "@/lib/cn.ts";

import { ErrorIcon } from "./ErrorNote.tsx";

interface TextFieldProps extends Omit<AriaTextFieldProps, "children" | "className" | "isInvalid"> {
  /** Always visible above the field. A placeholder never replaces it. */
  label: string;
  /** Marks the field invalid and shows this message below it, linked with `aria-describedby`. */
  error?: string | undefined;
  /** Help text below the field; the error takes its place while there is one. */
  description?: string | undefined;
  placeholder?: string | undefined;
  className?: string | undefined;
  /** The `input` itself, for moving focus to the field (the component's own ref is its wrapper). */
  inputRef?: Ref<HTMLInputElement> | undefined;
}

/** The danger icon and message: the `error` prop if given, else React Aria's own validation messages. */
function ErrorMessage({ error }: { error: string | undefined }): ReactElement {
  return (
    <FieldError className="flex items-start gap-2 text-sm text-destructive">
      {({ validationErrors }) => (
        <>
          <ErrorIcon />
          <span>{error ?? validationErrors.join(" ")}</span>
        </>
      )}
    </FieldError>
  );
}

/**
 * A labelled React Aria text field. Invalid shows a danger border, icon and message, never a fill. An
 * `error` prop forces it invalid; without one, React Aria's own validation (`isRequired`, `type`,
 * `validate`) still applies, so `isInvalid` is passed only when there is an error.
 */
function TextField({
  label,
  error,
  description,
  placeholder,
  className,
  inputRef,
  ...props
}: TextFieldProps): ReactElement {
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
          <Input
            {...(placeholder === undefined ? {} : { placeholder })}
            ref={inputRef}
            className="min-h-11 w-full rounded-md border border-input bg-muted px-3 text-base text-foreground transition-colors duration-fast ease-out placeholder:text-subtle-foreground data-disabled:cursor-not-allowed data-disabled:text-subtle-foreground data-invalid:border-destructive"
          />
          <ErrorMessage error={message} />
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

export type { TextFieldProps };
export { TextField };
