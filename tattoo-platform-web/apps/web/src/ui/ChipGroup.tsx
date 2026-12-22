import type { ReactElement, ReactNode } from "react";
import { useCallback, useId, useMemo } from "react";

import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group.tsx";
import { cn } from "@/lib/cn.ts";

import type { FieldMessageIds } from "./fieldMessage.ts";
import { errorText, useFieldMessageIds } from "./fieldMessage.ts";
import { FieldMessage } from "./FieldMessage.tsx";

interface ChipOption<Value extends string> {
  value: Value;
  label: string;
  /** What the option is one of; the names show when there is more than one. */
  group?: string | undefined;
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

/** A chip can be a name of the studio's own, 40 characters long: on a phone it wraps inside its control. */
const WRAPS = "max-w-full shrink whitespace-normal wrap-anywhere py-2";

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
          className={cn(WRAPS, isInvalid && "border-destructive")}
        >
          {option.label}
        </ToggleGroupItem>
      ))}
    </>
  );
}

/** The options of each group, in the order the groups first appear. */
function groupsOf<Value extends string>(options: readonly ChipOption<Value>[]): Map<string, ChipOption<Value>[]> {
  const groups = new Map<string, ChipOption<Value>[]>();
  for (const option of options) {
    const { group = "" } = option;
    groups.set(group, [...(groups.get(group) ?? []), option]);
  }
  return groups;
}

/** Whether the options are of more than one group: only then do the names say anything. */
function isGrouped(options: readonly ChipOption<string>[]): boolean {
  return options.some(({ group }) => group !== options[0]?.group);
}

/** The chips of one group under its name. The choice, and the arrow keys, are still the whole field's. */
function NamedChips<Value extends string>({ name, ...chips }: ChipsProps<Value> & { name: string }): ReactElement {
  return (
    <fieldset className="max-w-full min-w-0">
      <legend className="pb-2 text-sm wrap-anywhere text-muted-foreground">{name}</legend>
      <div className="flex flex-wrap items-center gap-2">
        <Chips options={chips.options} isInvalid={chips.isInvalid} />
      </div>
    </fieldset>
  );
}

/** Every chip, under its group's name when there is more than one group. */
function GroupedChips<Value extends string>({ options, isInvalid }: ChipsProps<Value>): ReactElement {
  if (!isGrouped(options)) {
    return <Chips options={options} isInvalid={isInvalid} />;
  }
  return (
    <>
      {[...groupsOf(options)].map(([name, chips]) => (
        <NamedChips key={name} name={name} options={chips} isInvalid={isInvalid} />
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
        className={isGrouped(options) ? "gap-4 pt-2" : undefined}
      >
        <GroupedChips options={options} isInvalid={message !== undefined} />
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
