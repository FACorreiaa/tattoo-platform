import type { ReactElement, ReactNode } from "react";
import { useCallback } from "react";

import { Checkbox } from "@/ui/Checkbox.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

interface Option<Value extends string> {
  value: Value;
  label: string;
}

interface OptionBoxProps<Value extends string> {
  option: Option<Value>;
  isSelected: boolean;
  onToggle: (value: Value, isSelected: boolean) => void;
}

function OptionBox<Value extends string>({ option, isSelected, onToggle }: OptionBoxProps<Value>): ReactElement {
  const { value, label } = option;
  const change = useCallback(
    (next: boolean) => {
      onToggle(value, next);
    },
    [onToggle, value],
  );
  return <Checkbox label={label} isSelected={isSelected} onChange={change} className="w-full wrap-anywhere" />;
}

interface CheckboxGridProps<Value extends string> {
  options: readonly Option<Value>[];
  selected: readonly Value[];
  onToggle: (value: Value, isSelected: boolean) => void;
}

/** One checkbox per option, in one, two or three columns. */
function CheckboxGrid<Value extends string>({ options, selected, onToggle }: CheckboxGridProps<Value>): ReactElement {
  return (
    <div className="grid gap-x-6 sm:grid-cols-2 lg:grid-cols-3">
      {options.map((option) => (
        <div key={option.value} className="min-w-0">
          <OptionBox option={option} isSelected={selected.includes(option.value)} onToggle={onToggle} />
        </div>
      ))}
    </div>
  );
}

interface RuleSetProps {
  legend: string;
  /** What is wrong with the choices, or amounts, as a whole. */
  error?: string | undefined;
  children: ReactNode;
}

/** Fields that answer one question together, under its words. */
function RuleSet({ legend, error, children }: RuleSetProps): ReactElement {
  return (
    <fieldset className="flex min-w-0 flex-col gap-2">
      <legend className="pb-2 text-base font-semibold text-foreground">{legend}</legend>
      {children}
      {error === undefined ? undefined : <ErrorNote>{error}</ErrorNote>}
    </fieldset>
  );
}

export type { Option };
export { CheckboxGrid, RuleSet };
