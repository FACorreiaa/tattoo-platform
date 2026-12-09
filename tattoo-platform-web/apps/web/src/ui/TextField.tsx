import type { ReactElement } from "react";
import type { TextFieldProps as AriaTextFieldProps } from "react-aria-components";
import { FieldError, Input, Label, Text, TextField as AriaTextField } from "react-aria-components";

import { cn } from "@/lib/cn.ts";

interface TextFieldProps extends Omit<AriaTextFieldProps, "children" | "className" | "isInvalid"> {
  /** Always visible above the field. A placeholder never replaces it. */
  label: string;
  /** Marks the field invalid and shows this message below it, linked with `aria-describedby`. */
  error?: string | undefined;
  /** Help text below the field; the error takes its place while there is one. */
  description?: string | undefined;
  placeholder?: string | undefined;
  className?: string | undefined;
}

/** The DESIGN.md danger mark: a 1.5 px outline circle with an exclamation, in `currentColor`. */
function ErrorIcon(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="size-5 shrink-0"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <circle cx="10" cy="10" r="7.25" />
      <path d="M10 6.5v4M10 13.5h.01" />
    </svg>
  );
}

/** The danger icon and message: the `error` prop if given, else React Aria's own validation messages. */
function ErrorMessage({ error }: { error: string | undefined }): ReactElement {
  return (
    <FieldError className="flex items-start gap-2 text-sm text-danger">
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
function TextField({ label, error, description, placeholder, className, ...props }: TextFieldProps): ReactElement {
  const message = error === "" ? undefined : error;
  return (
    <AriaTextField
      {...props}
      {...(message === undefined ? {} : { isInvalid: true })}
      className={cn("flex flex-col gap-2", className)}
    >
      {({ isInvalid }) => (
        <>
          <Label className="text-sm font-medium text-fg-muted">{label}</Label>
          <Input
            {...(placeholder === undefined ? {} : { placeholder })}
            className="min-h-11 w-full rounded-md border border-line-strong bg-surface-raised px-3 text-base text-fg transition-colors duration-fast ease-out placeholder:text-fg-subtle data-disabled:cursor-not-allowed data-disabled:text-fg-subtle data-invalid:border-danger"
          />
          <ErrorMessage error={message} />
          {isInvalid || description === undefined ? undefined : (
            <Text slot="description" className="text-sm text-fg-muted">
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
