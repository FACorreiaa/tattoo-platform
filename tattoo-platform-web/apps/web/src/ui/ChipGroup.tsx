import type { ReactElement, ReactNode } from "react";
import { useCallback, useId, useMemo } from "react";

import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group.tsx";

import type { FieldMessageIds } from "./fieldMessage.ts";
import { errorText, useFieldMessageIds } from "./fieldMessage.ts";
import { FieldMessage } from "./FieldMessage.tsx";

interface ChipOption<Value extends string> {
  value: Value;
  label: string;
}

interface ChipFrameProps {
  label: string;
  labelId: string;
  ids: FieldMessageIds;
  message: string | undefined;
  children: ReactNode;
}

/** The words above the chips and the message below them, as a TextField has. */
function ChipFrame({ label, labelId, ids, message, children }: ChipFrameProps): ReactElement {
  return (
    <div className="flex flex-col gap-2">
      <span id={labelId} className="text-sm font-medium text-muted-foreground">
        {label}
      </span>
      {children}
      <FieldMessage ids={ids} error={message} description={undefined} />
    </div>
  );
}

interface ChipsProps<Value extends string> {
  options: readonly ChipOption<Value>[];
  isInvalid?: boolean | undefined;
}

function Chips<Value extends string>({ options, isInvalid = false }: ChipsProps<Value>): ReactElement {
  return (
    <>
      {options.map((option) => (
        <ToggleGroupItem
          key={option.value}
          value={option.value}
          // The group has no edge of its own: its chips carry the error's, as a field does.
          className={isInvalid ? "border-destructive" : undefined}
        >
          {option.label}
        </ToggleGroupItem>
      ))}
    </>
  );
}

interface ChipGroupProps<Value extends string> {
  /** Always visible above the chips. */
  label: string;
  /** The chosen chip, "" for none. */
  value: "" | Value;
  onChange: (value: "" | Value) => void;
  options: readonly ChipOption<Value>[];
  /** Marks the group invalid and shows this message below it. */
  error?: string | undefined;
  /** An optional question: pressing the chosen chip again takes the answer back. */
  isClearable?: boolean | undefined;
}

/**
 * One choice among a few short ones, as shadcn toggles 44 px tall that wrap. Arrow keys move between them,
 * Space and Enter choose.
 */
function ChipGroup<Value extends string>(props: ChipGroupProps<Value>): ReactElement {
  const { label, value, onChange, options, error, isClearable = false } = props;
  const message = errorText(error);
  const ids = useFieldMessageIds(message, undefined);
  const labelId = useId();
  const change = useCallback(
    (next: string) => {
      const chosen = options.find((option) => option.value === next)?.value ?? "";
      if (chosen !== "" || isClearable) {
        onChange(chosen);
      }
    },
    [isClearable, onChange, options],
  );
  return (
    <ChipFrame label={label} labelId={labelId} ids={ids} message={message}>
      <ToggleGroup
        type="single"
        role="radiogroup"
        variant="outline"
        value={value}
        onValueChange={change}
        aria-labelledby={labelId}
        aria-invalid={message === undefined ? undefined : true}
        aria-describedby={ids.describedBy}
      >
        <Chips options={options} isInvalid={message !== undefined} />
      </ToggleGroup>
    </ChipFrame>
  );
}

interface ChipSetProps<Value extends string> {
  label: string;
  values: readonly Value[];
  onChange: (values: readonly Value[]) => void;
  options: readonly ChipOption<Value>[];
}

/** Any number of short choices, in the order the options have. */
function ChipSet<Value extends string>({ label, values, onChange, options }: ChipSetProps<Value>): ReactElement {
  const ids = useFieldMessageIds(undefined, undefined);
  const labelId = useId();
  const pressed = useMemo(() => [...values], [values]);
  const change = useCallback(
    (next: string[]) => {
      onChange(options.map((option) => option.value).filter((value) => next.includes(value)));
    },
    [onChange, options],
  );
  return (
    <ChipFrame label={label} labelId={labelId} ids={ids} message={undefined}>
      <ToggleGroup type="multiple" variant="outline" value={pressed} onValueChange={change} aria-labelledby={labelId}>
        <Chips options={options} />
      </ToggleGroup>
    </ChipFrame>
  );
}

export type { ChipGroupProps, ChipOption, ChipSetProps };
export { ChipGroup, ChipSet };
