import type { ReactElement, RefObject } from "react";
import { useCallback, useEffect, useRef } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { RangeFields } from "./RangeFields.tsx";
import type { RangeDraft, WeekDraft } from "./weekForm.ts";
import { MAX_RANGES, nextRange, weekdayName } from "./weekForm.ts";

const NO_ERRORS: Readonly<Record<string, string>> = {};

interface DayFieldsProps {
  index: number;
  ranges: readonly RangeDraft[];
  errors: Readonly<Record<string, string>>;
  onChange: (index: number, ranges: readonly RangeDraft[]) => void;
}

interface DayActions {
  add: () => void;
  remove: (key: string) => void;
  dayRef: RefObject<HTMLFieldSetElement | null>;
  addRef: RefObject<HTMLButtonElement | null>;
}

/** Adding gives focus to the new range's start; removing, to the day's "Adicionar horário", as the pressed button is gone. */
function useDay({ index, ranges, onChange }: DayFieldsProps): DayActions {
  const dayRef = useRef<HTMLFieldSetElement>(null);
  const addRef = useRef<HTMLButtonElement>(null);
  const moved = useRef<"added" | "removed">(undefined);
  // After every render: the one a press causes is the first to have, or to lack, the range.
  useEffect(() => {
    if (moved.current === "added") {
      dayRef.current?.querySelector<HTMLElement>("[data-range]:last-of-type input")?.focus();
    } else if (moved.current === "removed") {
      addRef.current?.focus();
    }
    moved.current = undefined;
  });
  const add = useCallback(() => {
    moved.current = "added";
    onChange(index, [...ranges, nextRange(ranges)]);
  }, [index, onChange, ranges]);
  const remove = useCallback(
    (key: string) => {
      moved.current = "removed";
      onChange(
        index,
        ranges.filter((range) => range.key !== key),
      );
    },
    [index, onChange, ranges],
  );
  return { add, remove, dayRef, addRef };
}

/** One weekday: "Fechado", or its ranges, and the button that adds one while the day has room. */
function DayFields(props: DayFieldsProps): ReactElement {
  const { index, ranges, errors, onChange } = props;
  const { add, remove, dayRef, addRef } = useDay(props);
  const day = weekdayName(index);
  const edit = useCallback(
    (changed: RangeDraft) => {
      onChange(
        index,
        ranges.map((range) => (range.key === changed.key ? changed : range)),
      );
    },
    [index, onChange, ranges],
  );
  return (
    <fieldset ref={dayRef} className="flex min-w-0 flex-col items-start gap-3 border-b border-border py-4">
      <legend className="sr-only">{day}</legend>
      <div className="flex min-h-11 w-full flex-wrap items-center justify-between gap-x-4">
        <span aria-hidden="true" className="text-base font-medium">
          {day}
        </span>
        {ranges.length === 0 ? (
          <span className="flex-1 text-base text-muted-foreground">{m.agenda_closed()}</span>
        ) : undefined}
        {ranges.length < MAX_RANGES ? (
          <Button ref={addRef} aria-label={m.agenda_range_add_named({ day })} onPress={add}>
            {m.agenda_range_add()}
          </Button>
        ) : (
          <span className="text-sm text-muted-foreground">{m.agenda_range_max()}</span>
        )}
      </div>
      {ranges.map((range, place) => (
        <RangeFields
          key={range.key}
          range={range}
          removeLabel={m.agenda_range_remove_named({ number: place + 1, day })}
          error={errors[range.key]}
          onChange={edit}
          onRemove={remove}
        />
      ))}
    </fieldset>
  );
}

interface WeekFieldsProps {
  week: WeekDraft;
  /** What is wrong with a range, by its key. */
  errors: Readonly<Record<string, string>> | undefined;
  /** What the API refused about the week as a whole. */
  error: string | undefined;
  onChange: (week: WeekDraft) => void;
}

/** The hours of a week, Monday first. */
function WeekFields({ week, errors = NO_ERRORS, error, onChange }: WeekFieldsProps): ReactElement {
  const changeDay = useCallback(
    (index: number, ranges: readonly RangeDraft[]) => {
      onChange(week.with(index, ranges));
    },
    [onChange, week],
  );
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-2">
        <h3 className="text-base font-semibold">{m.agenda_week()}</h3>
        <p className="text-sm text-muted-foreground">{m.agenda_week_hint()}</p>
      </div>
      <div className="border-t border-border">
        {week.map((ranges, index) => (
          <DayFields key={weekdayName(index)} index={index} ranges={ranges} errors={errors} onChange={changeDay} />
        ))}
      </div>
      {error === undefined ? undefined : <ErrorNote>{error}</ErrorNote>}
    </div>
  );
}

export { WeekFields };
