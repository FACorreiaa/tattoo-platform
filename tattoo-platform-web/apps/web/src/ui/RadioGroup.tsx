import type { ReactElement } from "react";
import { useId } from "react";

import { Label } from "@/components/ui/label.tsx";
import { RadioGroup as ShadcnRadioGroup, RadioGroupItem } from "@/components/ui/radio-group.tsx";

import { errorText, useFieldMessageIds } from "./fieldMessage.ts";
import { FieldMessage } from "./FieldMessage.tsx";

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
  /** One option per line, for long labels (a poll's answers). Side by side, wrapping, when left out. */
  isStacked?: boolean | undefined;
}

/**
 * The shadcn radio group. Each option (circle and words) is a 44 px row in a label; the circle carries an
 * `input` border on `muted` and, chosen, a `foreground` dot. Arrow keys move between options.
 */
function RadioGroup({ label, value, onChange, options, error, isStacked = false }: RadioGroupProps): ReactElement {
  const message = errorText(error);
  const ids = useFieldMessageIds(message, undefined);
  const labelId = useId();
  return (
    <div className="flex flex-col gap-2">
      <span id={labelId} className="text-sm font-medium text-muted-foreground">
        {label}
      </span>
      <ShadcnRadioGroup
        value={value}
        onValueChange={onChange}
        aria-labelledby={labelId}
        aria-invalid={message === undefined ? undefined : true}
        aria-describedby={ids.describedBy}
        className={isStacked ? "flex flex-col gap-2" : "flex flex-wrap gap-x-6 gap-y-2"}
      >
        {options.map((option) => (
          <Label key={option.value} className="min-h-11 cursor-pointer gap-3 text-base font-normal text-foreground">
            <RadioGroupItem value={option.value} />
            <span>{option.label}</span>
          </Label>
        ))}
      </ShadcnRadioGroup>
      <FieldMessage ids={ids} error={message} description={undefined} />
    </div>
  );
}

export type { RadioGroupProps, RadioOption };
export { RadioGroup };
