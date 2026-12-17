import type { ReactElement } from "react";
import type { DateValue } from "react-aria-components";
import {
  DateField as AriaDateField,
  DateInput,
  DateSegment,
  FieldError,
  I18nProvider,
  Label,
  Text,
} from "react-aria-components";

import { cn } from "@/lib/cn.ts";
import { getLocale } from "@/paraglide/runtime.js";

import { ErrorIcon } from "./ErrorNote.tsx";

interface DateFieldProps {
  /** Always visible above the field. */
  label: string;
  /** The day, or null while the field is empty or only part-typed. */
  value: DateValue | null;
  onChange: (value: DateValue | null) => void;
  /** Marks the field invalid and shows this message below it, linked with `aria-describedby`. */
  error?: string | undefined;
  description?: string | undefined;
  name?: string | undefined;
  isRequired?: boolean | undefined;
  className?: string | undefined;
}

/**
 * A labelled React Aria date field, styled as a TextField: `muted`, a `input` border,
 * 44 px. Each part (day, month, year) is typed or stepped with the arrow keys, in the order of the
 * active language, and takes the shared focus ring. Invalid shows a danger border, icon and message.
 */
function DateField({
  label,
  value,
  onChange,
  error,
  description,
  name,
  isRequired,
  className,
}: DateFieldProps): ReactElement {
  const message = error === "" ? undefined : error;
  return (
    <I18nProvider locale={getLocale()}>
      <AriaDateField
        value={value}
        onChange={onChange}
        granularity="day"
        {...(name === undefined ? {} : { name })}
        {...(isRequired === undefined ? {} : { isRequired })}
        {...(message === undefined ? {} : { isInvalid: true })}
        className={cn("flex flex-col gap-2", className)}
      >
        {({ isInvalid }) => (
          <>
            <Label className="text-sm font-medium text-muted-foreground">{label}</Label>
            <DateInput className="flex min-h-11 w-full items-center rounded-md border border-input bg-muted px-3 text-base text-foreground tabular-nums transition-colors duration-fast ease-out data-invalid:border-destructive">
              {(segment) => (
                <DateSegment
                  segment={segment}
                  className="rounded-sm px-0.5 data-focused:bg-popover data-placeholder:text-subtle-foreground"
                />
              )}
            </DateInput>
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
      </AriaDateField>
    </I18nProvider>
  );
}

export type { DateFieldProps };
export { DateField };
