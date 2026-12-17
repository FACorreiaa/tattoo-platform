import type { ReactElement } from "react";
import { FieldError, Label, RadioButton, RadioField, RadioGroup as AriaRadioGroup } from "react-aria-components";

import { ErrorIcon } from "./ErrorNote.tsx";

interface RadioOption {
  value: string;
  label: string;
}

interface RadioGroupProps {
  /** Always visible above the options. */
  label: string;
  value: string;
  onChange: (value: string) => void;
  options: readonly RadioOption[];
  /** Marks the group invalid and shows this message below it. */
  error?: string | undefined;
}

/**
 * A React Aria radio group. Each option (circle and label) is a 44 px row; the circle carries a
 * `input` border on `muted` and, chosen, an `foreground` dot. The shared focus ring is drawn on
 * the circle, since the input itself is hidden.
 */
function RadioGroup({ label, value, onChange, options, error }: RadioGroupProps): ReactElement {
  const message = error === "" ? undefined : error;
  return (
    <AriaRadioGroup
      value={value}
      onChange={onChange}
      {...(message === undefined ? {} : { isInvalid: true })}
      className="flex flex-col gap-2"
    >
      <Label className="text-sm font-medium text-muted-foreground">{label}</Label>
      <div className="flex flex-wrap gap-x-6 gap-y-2">
        {options.map((option) => (
          <RadioField key={option.value} value={option.value} className="flex flex-col">
            <RadioButton className="group flex min-h-11 cursor-default items-center gap-3 text-base text-foreground">
              <span className="flex size-5 shrink-0 items-center justify-center rounded-full border border-input bg-muted group-data-focus-visible:outline-2 group-data-focus-visible:outline-offset-2 group-data-focus-visible:outline-ring group-data-focus-visible:outline-solid">
                <span className="hidden size-2 rounded-full bg-foreground group-data-selected:block" />
              </span>
              <span>{option.label}</span>
            </RadioButton>
          </RadioField>
        ))}
      </div>
      <FieldError className="flex items-start gap-2 text-sm text-destructive">
        <ErrorIcon />
        <span>{message}</span>
      </FieldError>
    </AriaRadioGroup>
  );
}

export type { RadioGroupProps, RadioOption };
export { RadioGroup };
