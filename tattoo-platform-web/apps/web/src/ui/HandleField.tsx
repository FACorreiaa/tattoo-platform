import type { ChangeEvent, ReactElement } from "react";
import { useCallback } from "react";

import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";

import { errorText, useFieldMessageIds } from "./fieldMessage.ts";
import { FieldMessage } from "./FieldMessage.tsx";

/** The sign every Instagram handle starts with: the same in every language, so not a message. */
const AT = "@";

interface HandleFieldProps {
  /** Always visible above the field. */
  label: string;
  name: string;
  value: string;
  onChange: (value: string) => void;
  /** Marks the field invalid and shows this message below it, linked with `aria-describedby`. */
  error?: string | undefined;
  /** Help text below the field; the error takes its place while there is one. */
  description?: string | undefined;
}

/**
 * An Instagram handle on a public page, with the `@` shown in the field so nobody wonders whether to type it
 * (the API ignores one typed anyway).
 */
function HandleField({ label, name, value, onChange, error, description }: HandleFieldProps): ReactElement {
  const message = errorText(error);
  const ids = useFieldMessageIds(message, description);
  const change = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange(event.target.value);
    },
    [onChange],
  );
  return (
    <div className="flex flex-col gap-2">
      <Label htmlFor={ids.control}>{label}</Label>
      <div className="relative">
        <span
          aria-hidden="true"
          className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-base text-subtle-foreground"
        >
          {AT}
        </span>
        <Input
          id={ids.control}
          name={name}
          className="pl-8"
          autoCapitalize="none"
          autoComplete="off"
          autoCorrect="off"
          spellCheck={false}
          value={value}
          onChange={change}
          aria-invalid={message === undefined ? undefined : true}
          aria-describedby={ids.describedBy}
        />
      </div>
      <FieldMessage ids={ids} error={message} description={description} />
    </div>
  );
}

export type { HandleFieldProps };
export { HandleField };
